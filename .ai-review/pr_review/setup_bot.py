"""One-time, interactive GitHub App registration and stage 0 preview."""
import base64
import html
from http.server import BaseHTTPRequestHandler, HTTPServer
import json
import os
from pathlib import Path
import re
import secrets
import subprocess
import sys
import time
import tomllib
from urllib.parse import parse_qs, urlsplit
from urllib.request import Request, urlopen

from .github_client import GitHub, Stop
from . import ROOT

CONFIG = ROOT / "config.toml"
KEY = Path.home() / ".config/mini-redis-review/app.pem"
BRANCH = "ai-review/stage-0"
FILE = "docs/ai-review-stage-0.md"
SAMPLE = "# AIレビュー環境の投稿テスト\n\n専用Botの行コメントを確認するためのテストです。\n"


def gh(endpoint, data=None, *, method="POST"):
    args = ["gh", "api", "--hostname", "github.com", endpoint]
    if data is not None:
        args.extend(["--method", method, "--input", "-"])
    result = subprocess.run(args, input=json.dumps(data).encode() if data else b"",
                            stdout=subprocess.PIPE, check=True, timeout=45)
    return json.loads(result.stdout)


def save(path, data):
    tmp = path.with_suffix(".tmp")
    with tmp.open("x") as stream:
        stream.write(data)
    tmp.replace(path)


def register(repo, owner_id):
    import jwt

    state = secrets.token_urlsafe(32)
    code = None

    class Callback(BaseHTTPRequestHandler):
        def log_message(self, *args):
            pass

        def do_GET(self):
            nonlocal code
            url = urlsplit(self.path)
            if self.headers.get("Host") != host:
                self.send_error(403)
                return
            if url.path == "/" + state:
                body = f"""<!doctype html><meta charset="utf-8">
                <title>Mini-Redis 投稿テスト</title>
                <form method="post" action="https://github.com/settings/apps/new?state={state}">
                <input type="hidden" name="manifest" value="{html.escape(json.dumps(manifest))}">
                <button>GitHubで専用Appを作成する</button></form>"""
            elif url.path == "/callback":
                query = parse_qs(url.query)
                if query.get("state") != [state] or not query.get("code", [""])[0]:
                    self.send_error(403)
                    return
                code = query["code"][0]
                body = '<meta charset="utf-8">WSLの端末に戻ってください。'
            else:
                self.send_error(404)
                return
            self.send_response(200)
            self.send_header("Content-Type", "text/html; charset=utf-8")
            self.send_header("Cache-Control", "no-store")
            self.send_header("Referrer-Policy", "no-referrer")
            self.end_headers()
            self.wfile.write(body.encode())

    with HTTPServer(("127.0.0.1", 0), Callback) as server:
        host = f"127.0.0.1:{server.server_port}"
        manifest = {
            "name": f"Mini-Redis-Review-{secrets.token_hex(4)}",
            "url": f"https://github.com/{repo}",
            "public": False,
            "redirect_url": f"http://{host}/callback",
            "default_permissions": {"pull_requests": "write", "contents": "read"},
        }
        print(f"次のURLを本人のブラウザで開き、App作成を承認してください。\nhttp://{host}/{state}", flush=True)
        server.timeout = 2
        deadline = time.monotonic() + 600
        while code is None and time.monotonic() < deadline:
            server.handle_request()
    if not code or not re.fullmatch("[A-Za-z0-9_-]+", code):
        raise Stop("App登録の確認が取れませんでした。")
    url = f"https://api.github.com/app-manifests/{code}/conversions"
    with urlopen(Request(url, method="POST", headers={"Accept": "application/vnd.github+json"}),
                 timeout=30) as response:
        app = json.load(response)
    if app["owner"]["id"] != owner_id or not re.fullmatch("[a-zA-Z0-9-]+", app["slug"]):
        raise Stop("App所有者またはスラッグを確認できません。")
    with KEY.open("x") as f:
        f.write(app["pem"])
    settings = (f'repo = "{repo}"\nauthor_id = {owner_id}\ntest_pr = 0\n'
                f'app_id = {app["id"]}\nbot = "{app["slug"]}[bot]"\n'
                'key_file = "~/.config/mini-redis-review/app.pem"\n')
    save(CONFIG, settings)
    return tomllib.loads(settings)


def test_pr(repo, user):
    prefix = f"/repos/{repo}"
    branch = f"{prefix}/git/ref/heads/{BRANCH}"
    branches = gh(f"{prefix}/git/matching-refs/heads/{BRANCH}")
    fresh = not any(item["ref"] == "refs/heads/" + BRANCH for item in branches)
    if fresh:
        base = gh(prefix + "/git/ref/heads/main")["object"]["sha"]
        gh(prefix + "/git/refs", {"ref": "refs/heads/" + BRANCH, "sha": base})
    head = gh(branch)["object"]["sha"]
    commits = gh(f"{prefix}/compare/main...{head}")
    if commits["ahead_by"] == 0 and fresh:
        if commits["behind_by"]:
            raise Stop("テスト用ブランチがmainから遅れています。GitHubで確認してください。")
        payload = {"message": "Add AI review delivery test", "branch": BRANCH,
                   "content": base64.b64encode(SAMPLE.encode()).decode()}
        subprocess.run(["gh", "api", "--hostname", "github.com", prefix + "/contents/" + FILE,
                        "-X", "PUT", "--input", "-"], input=json.dumps(payload).encode(),
                       check=True, stdout=subprocess.DEVNULL, timeout=45)
        head = gh(branch)["object"]["sha"]
        commits = gh(f"{prefix}/compare/main...{head}")
    files = commits.get("files", [])
    if (commits["ahead_by"] != 1 or len(files) != 1 or files[0]["filename"] != FILE
            or files[0]["status"] != "added" or (commits["commits"][-1]["author"] or {}).get("id") != user["id"]):
        raise Stop("既存ブランチが想定したテスト差分と異なります。")
    blob = gh(f"{prefix}/contents/{FILE}?ref={head}")
    if base64.b64decode(blob["content"]) != SAMPLE.encode():
        raise Stop("テストファイルの内容が一致しません。")
    prs = gh(f"{prefix}/pulls?state=all&head={user['login']}:{BRANCH}&base=main")
    if len(prs) > 1:
        raise Stop("同じブランチのPRが複数あります。")
    pr = prs[0] if prs else gh(prefix + "/pulls", {
        "title": "AIレビュー環境の投稿テスト（段階0）", "head": BRANCH, "base": "main",
        "body": "専用Botによる行コメントの投稿位置と重複防止を確認します。",
    })
    if (pr["user"]["id"] != user["id"] or pr["state"] != "open" or pr["draft"]
            or pr["head"]["sha"] != head or pr["head"]["repo"]["full_name"] != repo):
        raise Stop("テスト用PRの版、作成者、状態を確認してください。")
    return pr["number"]


def progress(message):
    print(message, flush=True)


def setup():
    os.umask(0o077)
    settings = tomllib.loads(CONFIG.read_text() if CONFIG.exists()
                             else (ROOT / "config.example.toml").read_text())
    repo = settings["repo"]
    if not re.fullmatch(r"[A-Za-z0-9-]+/Mini-Redis", repo):
        raise Stop("設定のリポジトリ名を確認してください。")
    if not settings["test_pr"]:
        if settings["app_id"]:
            progress("保存済みのGitHub App設定から再開します。")
        progress("GitHub CLIの本人アカウントとリポジトリを確認中です。")
        user = gh("/user")
        if user["login"] != repo.split("/")[0] or gh("/repos/" + repo)["default_branch"] != "main":
            raise Stop("GitHub CLIのログイン名か対象リポジトリが一致しません。")
        if not settings["app_id"]:
            KEY.parent.mkdir(mode=0o700, parents=True, exist_ok=True)
            if KEY.exists() or KEY.is_symlink():
                raise Stop("既存の秘密鍵を保護するため、手動設定を確認してください。")
            settings = register(repo, user["id"])
            slug = settings["bot"].removesuffix("[bot]")
            print(f"https://github.com/apps/{slug}/installations/new")
            input(f"Only select repositories で {repo} だけにインストール後、Enterを押してください。")
        if settings["author_id"] != user["id"]:
            raise Stop("PR作成者が設定と一致しません。")
        GitHub(settings, progress=progress)
        progress("専用Botの認証が完了しました。")
        if input(f"{repo} にテスト用ブランチとPRを作成します。続行するには PR を入力してください。") != "PR":
            raise Stop("PR作成を保留しました。")
        progress("テスト用ブランチとPRを確認し、必要に応じて作成しています。")
        number = test_pr(repo, user)
        print(f"https://github.com/{repo}/pull/{number}")
        save(CONFIG, re.sub(r"(?m)^test_pr *= *0 *$", f"test_pr = {number}", CONFIG.read_text()))
    progress("設定したテスト用PRのプレビューを取得しています。")
    subprocess.run([sys.executable, str(ROOT / "scripts" / "review.py"), str(tomllib.loads(CONFIG.read_text())["test_pr"])], check=True)
