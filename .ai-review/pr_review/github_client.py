"""GitHub App authentication and GitHub CLI transport for a single repository."""
from http.client import HTTPException, HTTPSConnection
import json
import os
from pathlib import Path
import re
import subprocess
import tempfile
import time


class Stop(Exception):
    pass


class Rejected(Stop):
    """GitHub explicitly rejected the request before creating a review."""


def app_request(signed, endpoint, data=None):
    """App JWTs require Bearer. Keep the signed JWT out of gh's command line."""
    if not signed:
        raise Stop("GitHub Appの認証情報が空です。")
    headers = {"Authorization": f"Bearer {signed}", "Accept": "application/vnd.github+json",
               "User-Agent": "mini-redis-review"}
    body = None
    if data is not None:
        headers["Content-Type"] = "application/json"
        body = json.dumps(data).encode()
    connection = HTTPSConnection("api.github.com", timeout=30)
    try:
        connection.request("POST" if data is not None else "GET", endpoint,
                           headers=headers, body=body)
        response = connection.getresponse()
        if response.status == 401:
            raise Rejected("GitHub App HTTP 401。WSLの時刻、App ID、秘密鍵の対応を確認してください。")
        if response.status == 404:
            raise Rejected("GitHub App HTTP 404。対象リポジトリへのAppのインストールを確認してください。")
        if response.status not in (200, 201):
            raise Stop(f"GitHub App HTTP {response.status}。権限と利用制限を確認してください。")
        return json.loads(response.read())
    except (HTTPException, OSError, ValueError) as exc:
        raise Stop("GitHub Appの認証応答を取得できません。通信状態を確認してください。") from exc
    finally:
        connection.close()


def request(token, endpoint, data=None):
    if not token:
        raise Stop("認証情報が空です。")
    args = ["gh", "api", "--hostname", "github.com", endpoint]
    if data is not None:
        args.extend(["--method", "POST", "--input", "-"])
    with tempfile.TemporaryDirectory() as config:
        env = {"PATH": os.environ["PATH"], "GH_TOKEN": token, "GH_CONFIG_DIR": config,
               "GH_PROMPT_DISABLED": "1", "GH_NO_UPDATE_NOTIFIER": "1"}
        try:
            result = subprocess.run(args, env=env, capture_output=True, timeout=30,
                                    input=json.dumps(data).encode() if data is not None else b"")
        except (OSError, subprocess.TimeoutExpired) as exc:
            raise Stop("gh の実行失敗またはタイムアウト。通信状態を確認してください。") from exc
    if result.returncode:
        match = re.search(rb"\(HTTP (\d{3})\)", result.stderr)
        status = int(match[1]) if match else None
        if status in (401, 403, 404, 422, 429):
            raise Rejected(f"GitHub HTTP {status}。認証・権限・対象・利用制限を確認してください。")
        raise Stop("GitHubの応答を確認できません。時間を置いて再確認してください。")
    try:
        return json.loads(result.stdout)
    except ValueError as exc:
        raise Stop("GitHubの応答形式が不正です。") from exc


class GitHub:
    def __init__(self, config, *, progress=None):
        import jwt

        self.repo = config["repo"]
        if not re.fullmatch(r"[\w.-]+/[\w.-]+", self.repo) or ".." in self.repo:
            raise Stop("リポジトリ設定が不正です。")
        key = Path(config["key_file"]).expanduser()
        if key.stat().st_mode & 0o077:
            raise Stop("秘密鍵の読み取り権限を本人だけに限定してください。")
        now = int(time.time())
        try:
            signed = jwt.encode({"iat": now - 60, "exp": now + 480, "iss": str(config["app_id"])},
                                key.read_bytes(), algorithm="RS256")
        except (jwt.PyJWTError, ValueError) as exc:
            raise Stop("GitHub Appの秘密鍵を確認してください。") from exc
        if progress:
            progress("Bot設定 1/3　GitHub Appの認証（通信は最大30秒）")
        app = app_request(signed, "/app")
        self.bot = config["bot"]
        if (app["id"] != config["app_id"] or app["slug"] + "[bot]" != self.bot
                or app.get("owner", {}).get("type") == "Enterprise"):
            raise Stop("指定した専用Botを確認できません。")
        if progress:
            progress("Bot設定 2/3　対象リポジトリへのインストール確認（通信は最大30秒）")
        installation = app_request(signed, f"/repos/{self.repo}/installation")
        if installation["app_id"] != app["id"] or installation.get("suspended_at"):
            raise Stop("対象のGitHub Appが利用できません。")
        if progress:
            progress("Bot設定 3/3　専用Botのアクセストークン取得（通信は最大30秒）")
        access = app_request(signed, f"/app/installations/{installation['id']}/access_tokens", {
            "repositories": [self.repo.split("/")[1]],
            "permissions": {"pull_requests": "write", "contents": "read"},
        })
        if [r["full_name"] for r in access["repositories"]] != [self.repo]:
            raise Stop("トークンの対象が一致しません。")
        self.token = access["token"]

    def get(self, path):
        return request(self.token, f"/repos/{self.repo}/pulls{path}")

    def conversation(self, number):
        return self.pages(f"/{number}/comments", resource="issues")

    def comment(self, number, payload):
        return request(self.token, f"/repos/{self.repo}/issues/{number}/comments", payload)

    def pages(self, path, *, resource="pulls"):
        sep = "&" if "?" in path else "?"
        page = 1
        while True:
            items = request(self.token, f"/repos/{self.repo}/{resource}{path}{sep}per_page=100&page={page}")
            yield from items
            if len(items) < 100:
                return
            page += 1

    def modes(self, sha):
        if not re.fullmatch("[a-f0-9]{40}", sha):
            raise Stop("Git tree の版が不正です。")
        if not hasattr(self, "_trees"):
            self._trees = {}
        if sha not in self._trees:
            tree = request(self.token, f"/repos/{self.repo}/git/trees/{sha}?recursive=1")
            if tree["truncated"]:
                raise Stop("Git tree を最後まで取得できません。")
            self._trees[sha] = {entry["path"]: entry["mode"] for entry in tree["tree"]}
        return self._trees[sha]

    def post(self, number, payload):
        return request(self.token, f"/repos/{self.repo}/pulls/{number}/reviews", payload)

    def reply(self, number, thread, payload):
        return request(self.token, f"/repos/{self.repo}/pulls/{number}/comments/{thread}/replies", payload)
