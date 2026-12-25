"""単発のPRレビューとテスト投稿。実レビューは review サブコマンドで実行。"""
import argparse
import fcntl
from contextlib import closing
import hashlib
import json
import os
import re
import subprocess
import sys
import tomllib

from . import ROOT
from .output import compose
from .skills import SKILLS
from .github_client import GitHub, Rejected, Stop
from .storage import claim_review, database, mark_rejected, mark_sent, pending, saved_review


def select(client, author, target, branch):
    if target:
        url = f"https://github.com/{client.repo}/pull/"
        match = re.fullmatch(r"(?:#|" + re.escape(url) + r")?([1-9][0-9]*)/?", target)
        if not match:
            raise Stop("対象リポジトリのPR番号またはURLを指定してください。")
        return int(match[1])
    candidates = [p for p in client.pages("?state=open")
                  if p["user"]["id"] == author and not p["draft"]]
    if not candidates:
        raise Stop("本人のレビュー可能なPRがありません。")
    matches = [p for p in candidates if branch and p["head"]["ref"] == branch]
    if len(matches or candidates) != 1:
        raise Stop("候補が複数あります。PR番号を指定してください。")
    return (matches or candidates)[0]["number"]


def version(pr, repo, number, author):
    if (pr["number"] != number or pr["base"]["repo"]["full_name"] != repo
            or pr["user"]["id"] != author or pr["state"] != "open" or pr["draft"]):
        raise Stop("対象外のPRです。投稿先・作成者・公開状態を確認してください。")
    return pr["head"]["sha"], pr["base"]["sha"]


def added_line(patch):
    line = None
    for row in patch.split("\n"):
        hunk = re.match(r"^@@ -\d+(?:,\d+)? \+(\d+)(?:,\d+)? @@", row)
        if hunk:
            line = int(hunk[1])
        elif line is not None:
            if row.startswith("+"):
                return line
            if row.startswith(" "):
                line += 1
    return None


def mock_review(client, number, head, marker):
    body = f"AIレビュー環境の投稿テスト（段階0）\n\n{marker}"
    for file in client.pages(f"/{number}/files"):
        line = added_line(file.get("patch") or "")
        if line:
            return {"commit_id": head, "event": "COMMENT", "body": body,
                    "comments": [{"path": file["filename"], "side": "RIGHT", "line": line,
                                  "body": "【動作確認】この追加行に対する模擬指摘です。修正は不要です。"}]}
    raise Stop("行位置を確認できる追加行がありません。追加行のあるテスト用PRを指定してください。")


def run(client, config, db, target=None, branch="", publish=False):
    author = config["author_id"]
    number = select(client, author, target, branch)
    if number != config["test_pr"]:
        raise Stop(f"PR #{number} は段階0のテスト用PRに指定されていません。")
    path = f"/{number}"
    head, base = version(client.get(path), client.repo, number, author)
    key = f"{client.repo}#{number}:{head}:{base}"
    marker = "<!-- mini-review-" + hashlib.sha256(key.encode()).hexdigest() + " -->"
    saved = saved_review(db, key)
    if saved and saved[1] == "sent":
        return f"投稿済み Review ID {saved[2]}"
    for review in client.pages(path + "/reviews"):
        if (review["user"]["login"] == client.bot and review["user"]["type"] == "Bot"
                and marker in (review["body"] or "") and review["commit_id"] == head):
            mark_sent(db, key, review["id"])
            return f"投稿済み Review ID {review['id']}"
    if saved and saved[1] == "pending":
        raise Stop("投稿中または応答未確認です。既投稿を確認できるまで再投稿を保留します。")
    payload = json.loads(saved[0]) if saved else mock_review(client, number, head, marker)
    if not publish:
        return f"投稿プレビュー {key} {client.bot}\n" + json.dumps(payload, ensure_ascii=False, indent=2)

    if not claim_review(db, key, payload):
        raise Stop("別の実行が処理中または投稿済みです。")
    try:
        if version(client.get(path), client.repo, number, author) != (head, base):
            raise Rejected("レビュー中にPRが更新されました。最新の版で再依頼してください。")
    except (Stop, KeyError, OSError) as exc:
        mark_rejected(db, key, str(exc))
        raise
    try:
        result = client.post(number, payload)
    except Rejected as exc:
        mark_rejected(db, key, str(exc))
        raise
    if (result["user"]["login"] != client.bot or result["user"]["type"] != "Bot"
            or result["commit_id"] != head or result["state"] != "COMMENTED"):
        raise Stop("投稿結果を確認できません。GitHubでの照合まで保留します。")
    mark_sent(db, key, result["id"])
    return f"専用BotがPR #{number} に投稿しました。Review ID {result['id']}"


def main():
    if sys.argv[1:2] in (["history"], ["options"]):
        return learning_main(sys.argv[1:])
    parser = argparse.ArgumentParser(
        description=__doc__, epilog="PRレビューの使い方は review --help で確認してください。")
    is_review = sys.argv[1:2] == ["review"]
    parser.add_argument("target", nargs="?", help="PR番号またはURL")
    mode = parser.add_mutually_exclusive_group()
    if is_review:
        parser.prog += " review"
        mode.add_argument("--publish", action="store_true", help="専用Botで投稿（既定はプレビュー）")
        mode.add_argument("--plan", action="store_true", help="入力の構成とハッシュのみ確認")
        parser.add_argument("--sample", choices=("expire", "parens"), help="評価用差分（投稿不可）")
        parser.add_argument("--again", action="store_true", help="投稿済みPRの修正・行指摘への回答を再確認")
        parser.add_argument("--retry", action="store_true", help="停止した推論を明示的に再依頼")
        parser.add_argument("--intent", default="", help="設計意図")
        parser.add_argument("--skill", action="append", choices=list(SKILLS), help="専門スキル（複数指定可、省略時は自動選択）")
        parser.add_argument("--focus", default="", help="希望観点")
        parser.add_argument("--doc", action="append", default=[], help="base SHAの関連仕様・テスト")
        parser.add_argument("--expect", help="planで確認した資料のsha256")
    else:
        mode.add_argument("--publish-test", action="store_true", help="テスト用PRに模擬指摘を投稿")
        mode.add_argument("--pending", action="store_true", help="未完了一覧（ローカルのみ）")
        mode.add_argument("--doctor", action="store_true", help="推論なしでCodexの認証と機能を確認")
        mode.add_argument("--smoke", action="store_true", help="固定した架空差分で1回だけ推論")
    args = parser.parse_args(sys.argv[2:] if is_review else None)
    os.umask(0o077)
    with closing(database(ROOT / "data" / "state.sqlite3")) as db:
        from . import workflow
        if is_review and args.sample:
            from .material import describe, sample
            if (args.publish or args.target or args.again or args.doc or args.intent or args.focus or args.skill
                    or args.expect or args.retry):
                parser.error("--sample は --plan との併用だけ可能です。")
            data = sample(args.sample)
            print(describe(dict(data, base=data["head"]), []))
            if not args.plan:
                from .inference import doctor, infer
                print(doctor())
                result, usage = infer(data)
                print(json.dumps(compose(data, result), ensure_ascii=False, indent=2), usage)
            return
        if not is_review and (args.doctor or args.smoke):
            from .inference import doctor, infer
            print(doctor(), "ChatGPT認証。保有残高は照会しません。")
            if args.smoke:
                sample = dict(head="sample", patches={"a.go": "@@ -1 +1 @@\n-f((x))\n+f(x)"},
                              references={}, threads={})
                result, usage = infer(sample)
                print(compose(sample, result)[0]["body"], usage)
            return
        if not is_review and args.pending:
            workflow.prepare(db)
            for row in db.execute("SELECT revision,status FROM senior_runs WHERE status!='ready'"):
                print(*row)
            for row in pending(db):
                print(*row)
            return
        settings = ROOT / "config.toml"
        if not settings.is_file():
            raise Stop("初期設定が必要です。.ai-review/README.md を参照してください。")
        config = tomllib.loads(settings.read_text())
        for field in ("author_id", "test_pr", "app_id"):
            if type(config[field]) is not int or config[field] < 1:
                raise Stop(f"config.toml の {field} に正の整数を指定してください。")
        # Match the PR against the target checkout, not the tool's own Git branch.
        checkout = ROOT.parent
        branch = subprocess.run(["git", "branch", "--show-current"], cwd=checkout,
                                capture_output=True, text=True, check=True).stdout.strip()
        if is_review:
            # The OS releases this lock on a crash. Only an explicit retry may reclaim a run.
            with (ROOT / "data" / "review.lock").open("a") as lock:
                try:
                    fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
                except BlockingIOError as exc:
                    raise Stop("別のレビューが実行中です。") from exc
                print(workflow.execute(GitHub(config), config, db, args, branch))
            return
        print(run(GitHub(config), config, db, args.target, branch, args.publish_test))


def learning_main(argv):
    from . import learning
    parser = argparse.ArgumentParser(description="学習履歴と技術的な選択肢")
    sub = parser.add_subparsers(dest="command", required=True)
    history = sub.add_parser("history", help="ローカル履歴の検索と本人の記録")
    actions = history.add_subparsers(dest="action", required=True)
    search = actions.add_parser("search")
    search.add_argument("query", help="検索する文字列")
    note = actions.add_parser("add")
    for flag in ("topic", "target", "condition", "decision"):
        note.add_argument("--" + flag, required=True)
    note.add_argument("--status", choices=("未解消", "解消", "保留", "不明"), required=True)
    remove = actions.add_parser("delete")
    remove.add_argument("id", type=int, help="本人の記録のID")
    compare = actions.add_parser("compare")
    compare.add_argument("id", type=int, help="本人の記録のID")
    compare.add_argument("--current", required=True, help="今回の条件")
    options = sub.add_parser("options", help="指定した課題のテスト手法・言語構文を提案")
    options.add_argument("topic")
    options.add_argument("--context", required=True, help="対象と前提。送信される内容")
    args = parser.parse_args(argv)
    os.umask(0o077)
    if args.command == "options":
        print(json.dumps(learning.compare(args.topic, args.context), ensure_ascii=False, indent=2))
        return
    with closing(database(ROOT / "data" / "state.sqlite3")) as db:
        if args.action == "search":
            print(json.dumps(learning.search(db, args.query), ensure_ascii=False, indent=2))
        elif args.action == "add":
            uid = learning.add_note(db, args.topic, args.target, args.condition, args.decision, args.status)
            print(f"本人の記録 ID {uid} を保存しました。")
        elif args.action == "delete":
            learning.delete_note(db, args.id)
            print(f"本人の記録 ID {args.id} を削除しました。")
        else:
            print(json.dumps(learning.compare_conditions(db, args.id, args.current), ensure_ascii=False, indent=2))
