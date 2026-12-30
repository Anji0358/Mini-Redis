"""Freeze an allowlisted PR snapshot. Never read project working files."""
import hashlib
import json
import re
import subprocess

from . import ROOT
from .github_client import Stop
from .skills import select_skills

MAX_BYTES = 96_000
COMMANDS = "docs/仕様/コマンド仕様.md"
SECRET = re.compile(
    r"-----BEGIN [\w ]*PRIVATE KEY-----|(?:gh[pousr]_|github_pat_|sk-|AKIA)[\w-]{12,}"
    r"|(?i:\b(?:api[_-]?key|password|secret|access[_-]?token|authorization|client_secret)"
    r"""\s*["']?\s*[:=]\s*["']?[^\s"']{6,})""")


def encode(value):
    return json.dumps(value, ensure_ascii=False, sort_keys=True, separators=(",", ":"))


def digest(value):
    return hashlib.sha256(encode(value).encode()).hexdigest()


def safe_text(value):
    if not isinstance(value, str) or "\0" in value or SECRET.search(value):
        raise Stop("認証情報の疑いまたは不正な入力を検出しました。送信を停止します。")
    return value


def allowed(path):
    if not re.fullmatch(r"[\w. /-]+", path) or SECRET.search(path):
        return False
    parts = path.split("/")
    if any(part.casefold() in {"personal", "notes", "scratch"} for part in parts):
        return False
    if (any(not part or part.startswith(".") for part in parts)
            or re.search(r"[\x00-\x1f\\]|作業ログ|個人メモ|(?i:password|credential|secret|private[_-]?key)", path)):
        return False
    if any(part.casefold() in {"personal", "local", "vendor", "node_modules"} for part in parts):
        return False
    if path.startswith("docs/"):
        return path.startswith(("docs/仕様/", "docs/アーキテクチャ/", "docs/運用/")) and path.endswith(".md")
    return (path in ("go.mod", "go.sum", "README.md")
            or (path.endswith(".go") and (len(parts) == 1 or parts[0] in ("internal", "cmd", "pkg"))))


def git(*args):
    return subprocess.run(["git", "--no-replace-objects", *args], cwd=ROOT.parent,
                          capture_output=True, check=True).stdout


def source(sha, path):
    if not re.fullmatch("[0-9a-f]{40}", sha) or not allowed(path):
        raise Stop("資料の版またはパスが対象外です。")
    entry = git("ls-tree", "-z", sha, "--", path)
    if not entry.startswith((b"100644 blob ", b"100755 blob ")):
        raise Stop("指定した版に通常ファイルがありません。関連資料のパスを確認してください。")
    oid = entry.split(b"\t")[0].split()[2].decode()
    if int(git("cat-file", "-s", oid)) > MAX_BYTES:
        raise Stop("関連資料が入力上限を超えます。")
    return safe_text(git("cat-file", "blob", oid).decode())


def added_lines(patch):
    """Return only verifiable RIGHT-side additions and reject incomplete hunks."""
    added = {}
    old = new = 0
    line = None
    for row in patch.split("\n"):
        match = re.match(r"^@@ -\d+(?:,(\d+))? \+(\d+)(?:,(\d+))? @@", row)
        if match:
            if old or new:
                raise Stop("差分が途中で切れています。")
            old, line, new = int(match[1] or 1), int(match[2]), int(match[3] or 1)
        elif row.startswith("\\ No newline") or not row:
            continue
        elif line is None or row[0] not in "+- ":
            raise Stop("差分の形式を確認できません。")
        else:
            if row[0] == "+":
                added[line] = row[1:]
            if row[0] != "+":
                old -= 1
            if row[0] != "-":
                new -= 1
                line += 1
            if min(old, new) < 0:
                raise Stop("差分の行数が一致しません。")
    if old or new or line is None:
        raise Stop("差分を最後まで取得できません。")
    return added


def history(client, path, author):
    comments = list(client.pages(path + "/comments"))
    roots = {c["id"]: c for c in comments if not c.get("in_reply_to_id")
             and (c.get("user") or {}).get("login") == client.bot and c["user"]["type"] == "Bot"
             and (c["body"] or "").startswith(("**シニア", "**統合レビュアー", "**PRレビュー｜")) and allowed(c["path"])}
    threads = {}
    for uid, root in roots.items():
        discussion = []
        for c in comments:
            if c.get("in_reply_to_id") != uid:
                continue
            user = c.get("user") or {}
            if user.get("id") == author:
                who = "本人"
            elif user.get("type") == "Bot" and user["login"] == client.bot:
                who = "シニア"
            else:
                continue
            discussion.append([who, safe_text(c["body"])])
        threads[str(uid)] = dict(path=root["path"], line=root.get("original_line"),
                                 original=safe_text(root["body"]), commit=root.get("original_commit_id"),
                                 hunk=safe_text(root.get("diff_hunk", "")), discussion=discussion)
    number = int(path.lstrip("/"))
    link = f"https://github.com/{client.repo}/pull/{number}#issuecomment-"
    reference = re.compile(re.escape(link) + r"([0-9]+)\b")
    for item in client.conversation(number):
        user = item.get("user") or {}
        bot = user.get("type") == "Bot" and user.get("login") == client.bot
        body = item.get("body") or ""
        if bot and body.startswith("**PRレビュー｜") and "<!-- senior-v1-" in body:
            threads[f"issue-{item['id']}"] = dict(path="", line=0, original=safe_text(body),
                                                 commit=None, hunk="", discussion=[])
        elif bot or user.get("id") == author:
            # Only explicit references identify replies in the flat PR conversation.
            for target in set(reference.findall(body)):
                thread = threads.get("issue-" + target)
                if thread:
                    message = body.removeprefix(link + target + "\n\n") if bot else body
                    thread["discussion"].append(["シニア" if bot else "本人", safe_text(message)])
    return threads


class NoReviewFiles(Stop):
    def __init__(self, number, omitted):
        from .setup_bot import FILE

        self.excluded = omitted
        reason = "変更ファイルがすべてレビュー対象外です。"
        if omitted == [FILE]:
            reason = "段階0の投稿テスト用文書だけが変更されています。"
        super().__init__(f"PR #{number}　{reason} Goの差分があるPRを番号で指定してください。")


def snapshot(client, number, pr, intent, focus, docs, again):
    path = f"/{number}"
    files = list(client.pages(path + "/files"))
    if not files or len(files) != pr["changed_files"]:
        raise Stop("PR差分の取得が不完全です。")
    patches = {}
    omitted = []
    for file in files:
        name = file["filename"]
        if not allowed(name) or not allowed(file.get("previous_filename", name)):
            omitted.append(name)
            continue
        if name in patches:
            raise Stop("ページ間でPR差分が重複しました。")
        patch = file.get("patch")
        if not patch or re.search(r"^\+?Subproject commit ", patch, re.M):
            raise Stop("バイナリまたは不完全な差分を含みます。")
        side = "base" if file.get("status") == "removed" else "head"
        if client.modes(pr[side]["sha"]).get(name) not in ("100644", "100755"):
            raise Stop("リンクまたは通常ファイルと確認できない差分があります。")
        if side == "head" and file.get("status") != "added":
            old_name = file.get("previous_filename", name)
            if client.modes(pr["base"]["sha"]).get(old_name) not in ("100644", "100755"):
                raise Stop("変更前のパスを通常ファイルと確認できません。")
        lines = added_lines(safe_text(patch))
        if len(lines) != file["additions"] or file["deletions"] != sum(
                row.startswith("-") for row in patch.split("\n")):
            raise Stop("差分が省略されています。")
        patches[name] = patch
    if not patches:
        raise NoReviewFiles(number, omitted)
    base = pr["base"]["sha"]
    for p in docs:
        if not allowed(p):
            raise Stop("関連資料のパスが対象外です。")
    data = dict(number=number, base=base, head=pr["head"]["sha"],
                title=safe_text(pr["title"]), body=safe_text(pr["body"] or ""),
                intent=safe_text(intent), focus=safe_text(focus), patches=patches,
                references={p: source(base, p) for p in sorted(set(docs))},
                threads=history(client, path, pr["user"]["id"]) if again else {})
    safe_text(encode(data))
    check_size(data)
    return data, omitted


def check_size(data):
    size = len(encode(data).encode())
    if size > MAX_BYTES:
        raise Stop(f"入力上限 {MAX_BYTES} バイトを超えました。")
    return size


def describe(data, omitted):
    return encode(dict(number=data.get("number"), base=data["base"], head=data["head"],
                       files=list(data["patches"]), skills=select_skills(data),
                       references=list(data["references"]), excluded=omitted,
                       threads=list(data["threads"]), bytes=check_size(data),
                       sha256=digest(data), calls=1))


def sample(name):
    """Fixed committed material for the two acceptance cases, never a GitHub target."""
    import difflib

    if name == "expire":
        head = "a962d17e008ee01944c79419c95fab32bbe0a185"
        patches = {}
        for path in ("internal/store/store.go", "internal/store/store_test.go"):
            patch = git("diff", "--no-ext-diff", "--no-textconv", head+"^", head, "--", path).decode()
            patches[path] = safe_text(patch[patch.index("@@ "):].rstrip("\n"))
        docs = {COMMANDS: source(head, COMMANDS)}
    elif name == "parens":
        head = "48636742d32530a30ff2bd7a49932f06dca9c062"
        path = "internal/resp/reader_test.go"
        before = source(head, path).splitlines()
        after = [re.sub(r"\(\(([a-zA-Z_]\w*)\)\)", r"(\1)", row) for row in before]
        if after == before:
            raise Stop("比較用差分を生成できません。")
        patches = {path: "\n".join(list(difflib.unified_diff(before, after, lineterm=""))[2:])}
        docs = {}
    else:
        raise Stop("評価題材が不明です。")
    for patch in patches.values():
        added_lines(patch)
    data = dict(head=head, patches=patches, references=docs, threads={})
    check_size(data)
    return data
