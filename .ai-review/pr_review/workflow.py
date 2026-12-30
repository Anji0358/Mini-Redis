"""One explicit request, one PR revision, one reviewer, recoverable GitHub writes."""
import json
import sqlite3
import subprocess

from .github_client import Rejected, Stop
from .inference import doctor, infer
from .material import NoReviewFiles, check_size, describe, digest, encode, history, snapshot
from .review import select, version
from .skills import ROLE_VERSION, instructions
from .output import compose
from .storage import claim_review, mark_rejected, mark_sent, saved_review


def marker(key):
    return "<!-- senior-v1-" + digest(key) + " -->"


def bot_item(client, item):
    user = item.get("user") or {}
    return user.get("login") == client.bot and user.get("type") == "Bot"


def publish_one(client, db, key, number, payload, current, thread=None):
    saved = saved_review(db, key)
    if saved and saved[1] == "sent":
        return saved[2]
    tag = marker(key)
    conversation = thread and thread.startswith(("new-", "issue-"))
    if conversation:
        items = client.conversation(number)
    else:
        suffix = "comments" if thread else "reviews"
        items = client.pages(f"/{number}/{suffix}")

    def matches(item):
        if not bot_item(client, item) or tag not in (item.get("body") or ""):
            return False
        if conversation:
            return item.get("issue_url") == f"https://api.github.com/repos/{client.repo}/issues/{number}"
        if thread:
            return item.get("in_reply_to_id") == int(thread)
        return item.get("commit_id") == payload["commit_id"] and item.get("state") == "COMMENTED"

    for item in items:
        if matches(item):
            mark_sent(db, key, item["id"])
            return item["id"]
    if saved and saved[1] == "pending":
        raise Stop("投稿の成否が不明です。照合が済むまで再送を保留します。")
    if not thread:
        payload = dict(payload, comments=[dict(comment, body=comment["body"] + "\n\n" + tag)
                                          for comment in payload["comments"]])
    payload = dict(payload, body=payload["body"] + "\n\n" + tag)
    if not claim_review(db, key, payload):
        raise Stop("同じ投稿を処理中です。")
    try:
        current()
    except (Stop, OSError, ValueError, KeyError) as exc:
        mark_rejected(db, key, "対象を再確認できません。")
        raise Stop("対象を再確認できません。投稿を中止しました。") from exc
    try:
        if conversation:
            response = client.comment(number, payload)
        elif thread:
            response = client.reply(number, int(thread), payload)
        else:
            response = client.post(number, payload)
    except Rejected as exc:
        mark_rejected(db, key, str(exc))
        raise
    if not matches(response):
        raise Stop("Botの投稿結果が不明です。次回の照合まで保留します。")
    mark_sent(db, key, response["id"])
    return response["id"]


def prepare(db):
    db.execute("""CREATE TABLE IF NOT EXISTS senior_runs (
        revision TEXT PRIMARY KEY, fingerprint TEXT, role TEXT, cli TEXT, status TEXT,
        payload TEXT, usage TEXT, threads TEXT, started TEXT DEFAULT CURRENT_TIMESTAMP
    )""")


def generate(db, key, data, fingerprint, retry):
    role = ROLE_VERSION + ":" + digest(instructions(data))
    saved = db.execute("SELECT fingerprint,role,status,payload FROM senior_runs WHERE revision=?",
                       (key,)).fetchone()
    if saved and saved[2] == "ready":
        if fingerprint == saved[0] and (role == saved[1] or saved_review(db, key)):
            return json.loads(saved[3])
        if not retry or saved_review(db, key):
            raise Stop("保存した入力と異なります。投稿処理の開始前なら --retry で再生成できます。")
    elif saved and (not retry or saved[2] not in ("failed", "running")):
        raise Stop("前回の推論が未完了です。利用量を確認後 --retry で明示的に再依頼してください。")
    cli = doctor()
    if retry and saved:
        db.execute("DELETE FROM senior_runs WHERE revision=? AND fingerprint=? AND status=?",
                   (key, saved[0], saved[2]))
    try:
        db.execute("""INSERT INTO senior_runs(revision,fingerprint,role,cli,status,threads)
            VALUES (?,?,?,?,'running',?)""", (key, fingerprint, role, cli, encode(data["threads"])))
    except sqlite3.IntegrityError as exc:
        raise Stop("同じ版の推論を処理中です。") from exc
    try:
        result, usage = infer(data)
        db.execute("UPDATE senior_runs SET usage=? WHERE revision=?", (encode(usage), key))
        review, replies = compose(data, result)
    except (Stop, OSError, KeyError, ValueError, TypeError, subprocess.SubprocessError) as exc:
        db.execute("UPDATE senior_runs SET status='failed' WHERE revision=?", (key,))
        raise Stop("レビュー失敗。自動再試行を停止しました。" + (str(exc) if isinstance(exc, Stop) else "")) from exc
    db.execute("UPDATE senior_runs SET status='ready',payload=? WHERE revision=?",
               (encode([review, replies]), key))
    return review, replies


def individual_posts(review, replies):
    for index, body in enumerate(review.get("conversation", []), 1):
        yield f"new-{index}", body
    yield from replies.items()


def answers(threads):
    return {uid: bodies for uid, thread in threads.items()
            if (bodies := [body for who, body in thread["discussion"] if who == "本人"])}


def execute(client, config, db, args, branch):
    author = config["author_id"]
    number = select(client, author, args.target, branch)
    path = f"/{number}"
    pr = client.get(path)
    head, base = version(pr, client.repo, number, author)
    prefix = f"senior:{client.repo}#{number}:"
    key = prefix + head + ":" + base
    prepare(db)
    if pr.get("head", {}).get("repo", {}).get("full_name") != client.repo:
        raise Stop("同じリポジトリのブランチだけを対象にします。")
    # Follow-ups append a digest without adding a colon (reserved for reply IDs).
    latest = None
    if args.again:
        latest = db.execute("""SELECT revision,threads FROM senior_runs
            WHERE revision=? OR substr(revision,1,?)=? ORDER BY rowid DESC LIMIT 1""",
            (key, len(key) + 1, key + "@")).fetchone()
        if latest:
            key = latest[0]
    saved = saved_review(db, key)
    if saved and saved[1] == "sent":
        row = db.execute("SELECT payload FROM senior_runs WHERE revision=?", (key,)).fetchone()
        if not row or all((saved_review(db, key + ":" + uid) or (None, ""))[1] == "sent"
                          for uid, _ in individual_posts(*json.loads(row[0]))):
            if not args.again or not latest:
                return f"投稿済み Review ID {saved[2]}"
            discussion = answers(history(client, path, author))
            previous = answers(json.loads(latest[1] or "{}"))
            if not any(previous.get(uid) != bodies for uid, bodies in discussion.items()):
                return f"投稿済み Review ID {saved[2]}。新しい修正・回答はありません。"
            key = key.split("@")[0] + "@" + digest([key, discussion])
            if saved_review(db, key):
                raise Stop("回答の投稿状態が更新されました。再確認してください。")
    previous = db.execute("""SELECT key FROM reviews WHERE substr(key,1,?)=? AND status='sent'
                           AND review_id IS NOT NULL AND key!=?""", (len(prefix), prefix, key))
    prior = any(k.count(":") == 3 for (k,) in previous)
    if prior and not args.again:
        raise Stop("レビュー履歴があります。修正後は --again で再依頼してください。")
    if args.again and not prior:
        raise Stop("このPRに初回のレビュー記録がありません。")

    prior_body = None
    if args.again:
        last = db.execute("""SELECT s.payload FROM senior_runs s JOIN reviews r ON r.key=s.revision
            WHERE substr(s.revision,1,?)=? AND s.revision!=? AND r.status='sent'
            ORDER BY s.rowid DESC LIMIT 1""", (len(prefix), prefix, key)).fetchone()
        if last:
            prior_body = json.loads(last[0])[0]["body"]

    def read_input(current):
        data, omitted = snapshot(client, number, current, args.intent, args.focus, args.doc, args.again)
        # Ignore replies already delivered by this run when verifying the next write.
        data["threads"] = {uid: t for uid, t in data["threads"].items()
                           if marker(key) not in t["original"]}
        for uid, thread in data["threads"].items():
            tag = marker(key + ":" + uid)
            thread["discussion"] = [[who, body] for who, body in thread["discussion"]
                                    if who != "シニア" or tag not in body]
        if prior_body:
            data["previous_review"] = prior_body
        if getattr(args, "skill", None):
            data["skills"] = list(dict.fromkeys(args.skill))
        check_size(data)
        return data, omitted

    try:
        data, omitted = read_input(pr)
    except NoReviewFiles as exc:
        if not args.plan:
            raise
        return encode(dict(number=number, base=base, head=head, files=[], references=[],
                           excluded=exc.excluded, threads=[], bytes=0, calls=0,
                           sha256=None, reason=str(exc)))
    if args.plan:
        return describe(data, omitted)
    fingerprint = digest(data)
    if args.expect and args.expect != fingerprint:
        raise Stop("plan の入力から変更されています。")
    if omitted and not args.expect:
        raise Stop("対象外の変更があります。--plan で除外を確認し --expect にsha256を指定してください。")

    def current():
        latest = client.get(path)
        if version(latest, client.repo, number, author) != (head, base):
            raise Stop("PRの版が変わりました。")
        fresh, _ = read_input(latest)
        if digest(fresh) != fingerprint:
            raise Stop("本文、返信、資料が更新されました。再確認してください。")

    current()
    review, replies = generate(db, key, data, fingerprint, args.retry)
    if omitted:
        review = dict(review, body=review["body"] + f"\n\n対象外の変更 {len(omitted)}件を除外しました。")
    if not args.publish:
        current()
        return "プレビュー（未投稿）\n" + json.dumps([review, replies], ensure_ascii=False, indent=2)
    posts = list(individual_posts(review, replies))
    review = dict(review)
    review.pop("conversation", None)
    review_id = publish_one(client, db, key, number, review, current)
    for uid, message in posts:
        if uid.startswith("new-"):
            message += "\n\n" + marker(key)
        elif uid.startswith("issue-"):
            message = f"https://github.com/{client.repo}/pull/{number}#issuecomment-{uid[6:]}\n\n" + message
        publish_one(client, db, key + ":" + uid, number, {"body": message}, current, uid)
    return f"PR #{number}　{client.bot}　Review ID {review_id}\n" + review["body"]
