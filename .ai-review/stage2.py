"""Prepare a disposable stage 2 PR from GitHub main, independently of the checkout."""
import argparse
import base64
import re
import subprocess
import sys
import tomllib
from urllib.parse import urlencode

from pr_review.github_client import Stop
from pr_review.setup_bot import CONFIG, gh

BRANCH = "ai-review/stage-2"
REF = "refs/heads/" + BRANCH
FILE = "internal/reviewfixture/window_test.go"
TITLE = "AIレビュー環境の結合試験（段階2・マージ不要）"
BODY = """専用Botの初回レビューと修正後の再レビューを確認するための独立したテストです。
資料の行位置、意図に対する指摘、本人への質問を確認します。実装への取り込みは不要です。"""
INITIAL = """package reviewfixture

import "testing"

// accepts returns true for batch sizes from 1 through 8, inclusive.
func accepts(size int) bool {
	return size >= 1 && size < 8
}

func TestAccepts(t *testing.T) {
	if !accepts(4) || accepts(0) || accepts(9) {
		t.Fatal("unexpected batch size decision")
	}
}
"""
FIXED = INITIAL.replace("size < 8", "size <= 8").replace("!accepts(4)", "!accepts(1) || !accepts(4) || !accepts(8)")


def write_commit(api, parent, fix):
    tree = api(f"/git/commits/{parent}")["tree"]["sha"]
    new = api("/git/trees", {"base_tree": tree, "tree": [
        {"path": FILE, "mode": "100644", "type": "blob", "content": FIXED if fix else INITIAL}
    ]})
    message = "Cover both ends of the sample range" if fix else "Add isolated PR review fixture"
    return api("/git/commits", {"message": message, "tree": new["sha"], "parents": [parent]})["sha"]


def check_branch(api, base, head, author):
    diff = api(f"/compare/{base}...{head}")
    files = diff.get("files", [])
    commits = diff["commits"]
    if (diff["behind_by"] or len(commits) not in (1, 2) or len(commits) != diff["ahead_by"]
            or len(files) != 1 or files[0]["filename"] != FILE or files[0]["status"] != "added"
            or any((c.get("author") or {}).get("id") != author for c in commits)):
        raise Stop("専用ブランチの変更、作成者、またはベースが想定と異なります。")
    content = api(f"/contents/{FILE}?ref={head}")
    expected = INITIAL if len(commits) == 1 else FIXED
    if content["type"] != "file" or base64.b64decode(content["content"]) != expected.encode():
        raise Stop("テストファイルの内容が一致しません。")
    return len(commits) == 2


def check_pr(pr, repo, author, head, base):
    if (pr["user"]["id"] != author or pr["state"] != "open" or pr["draft"]
            or pr["title"] != TITLE or pr["head"]["repo"]["full_name"] != repo
            or pr["base"]["repo"]["full_name"] != repo or pr["head"]["ref"] != BRANCH
            or pr["base"]["ref"] != "main" or pr["head"]["sha"] != head or pr["base"]["sha"] != base):
        raise Stop("試験用PRの対象、状態または版が異なります。")


def prepare(config, fix):
    user = gh("/user")
    repo = config["repo"]
    if (not re.fullmatch(r"[\w.-]+/[\w.-]+", repo) or ".." in repo
            or user["id"] != config["author_id"]):
        raise Stop("本人のGitHub CLIと対象リポジトリを確認してください。")
    prefix = f"/repos/{repo}"

    def api(path, *args, **kwargs):
        return gh(prefix + path, *args, **kwargs)

    base = api("/git/ref/heads/main")["object"]["sha"]
    query = urlencode(dict(state="all", head=user["login"] + ":" + BRANCH, base="main"))
    prs = api("/pulls?" + query)
    refs = api("/git/matching-refs/heads/" + BRANCH)
    ref = next((item for item in refs if item["ref"] == REF), None)
    if len(prs) > 1 or (not ref and (prs or fix)):
        raise Stop("既存のPRとブランチの対応を確認できません。")
    if not ref:
        head = write_commit(api, base, False)
        # A create-only ref prevents overwriting a branch created by another client.
        api("/git/refs", {"ref": REF, "sha": head})
    else:
        head = ref["object"]["sha"]
    fixed = check_branch(api, base, head, user["id"])
    if not prs:
        if fix or fixed:
            raise Stop("修正対象の試験用PRが見つかりません。")
        prs = [api("/pulls", {"title": TITLE, "head": BRANCH, "base": "main", "body": BODY})]
    pr = prs[0]
    check_pr(pr, repo, user["id"], head, base)
    if fix and not fixed:
        head = write_commit(api, head, True)
        api("/git/refs/heads/" + BRANCH, {"sha": head, "force": False}, method="PATCH")
        check_pr(api(f"/pulls/{pr['number']}"), repo, user["id"], head, base)
    return pr["number"], fixed or fix


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    action = parser.add_mutually_exclusive_group()
    action.add_argument("--create", action="store_true", help="GitHubに試験用ブランチとPRを作成")
    action.add_argument("--fix", action="store_true", help="本人の返信後に専用ブランチの題材だけを修正")
    args = parser.parse_args()
    config = tomllib.loads(CONFIG.read_text())
    print(f"{config['repo']}  main → {BRANCH}  {FILE}", flush=True)
    if not (args.create or args.fix):
        print(INITIAL)
        print("作成する場合は --create を指定してください。")
        return
    number, fixed = prepare(config, args.fix)
    print(f"https://github.com/{config['repo']}/pull/{number}", flush=True)
    extra = ["--again"] if fixed else []
    subprocess.run([sys.executable, str(CONFIG.parent / "review.py"), "review", str(number),
                    *extra, "--plan"], check=True, timeout=180)


if __name__ == "__main__":
    try:
        main()
    except (Stop, KeyError, ValueError, OSError, subprocess.SubprocessError) as error:
        sys.exit(f"段階2の準備を停止しました。{error}")
