"""Run one non-interactive ChatGPT review with no inherited GitHub credentials."""
import json
import os
from pathlib import Path
import shutil
import signal
import subprocess
import tempfile

from .github_client import Stop
from .material import encode, check_size
from .skills import instructions

LIMITS = ["--sandbox", "read-only", "--no-subagents", "--ignore-user-config",
          "--ephemeral", "--skip-git-repo-check", "--strict-config",
          "-c", 'forced_login_method="chatgpt"', "-c", 'approval_policy="never"',
          "-c", 'web_search="disabled"', "-c", 'shell_environment_policy.inherit="none"',
          "-c", "project_doc_max_bytes=0"]
for feature in ("shell_tool", "apps", "plugins", "hooks", "multi_agent", "shell_snapshot"):
    LIMITS.extend(["--disable", feature])


def environment(folder):
    home = Path(os.environ.get("CODEX_HOME", Path.home() / ".codex")).resolve()
    return {"PATH": os.environ["PATH"], "HOME": str(folder), "TMPDIR": str(folder),
            "CODEX_HOME": str(home), "LANG": "C.UTF-8"}


def doctor():
    exe = shutil.which("codex")
    if not exe:
        raise Stop("Codex CLI がありません。")
    with tempfile.TemporaryDirectory() as tmp:
        def inspect(*args):
            result = subprocess.run([exe, *args], cwd=tmp, env=environment(tmp),
                                    capture_output=True, text=True, timeout=15)
            if result.returncode:
                raise Stop("Codex CLI の設定または認証を確認してください。")
            return result.stdout + "\n" + result.stderr

        version = next((line for line in inspect("--version").splitlines()
                        if line.startswith("codex-cli ")), None)
        if not version:
            raise Stop("Codex CLI のバージョンを確認できません。")
        if "logged in using chatgpt" not in inspect("login", "status").lower():
            raise Stop("ChatGPT ログインが必要です。APIキー認証での実行は停止します。")
        help_text = inspect("exec", "--help")
        for option in [*LIMITS, "--output-schema", "--json"]:
            if option.startswith("--") and option not in help_text:
                raise Stop(f"CLI が {option} に対応していません。")
    return version


def events(stdout):
    message = usage = None
    for raw in stdout.splitlines():
        if usage is not None:
            raise Stop("推論完了後に追加の出力がありました。")
        event = json.loads(raw)
        kind = event["type"]
        if kind == "item.completed" and event["item"]["type"] == "agent_message":
            if message is not None:
                raise Stop("推論結果が複数あります。")
            message = event["item"]["text"]
        elif kind == "turn.completed":
            usage = event.get("usage")
        elif kind in ("thread.started", "turn.started"):
            continue
        elif kind == "item.completed" and event["item"]["type"] == "reasoning":
            continue
        else:
            raise Stop("CLIがエラーまたは想定外の操作を返しました。投稿を停止します。")
    if not isinstance(message, str) or not isinstance(usage, dict) or any(
            type(usage.get(k)) is not int or usage[k] < 0 for k in ("input_tokens", "output_tokens")):
        raise Stop("推論結果が未完了または利用量不明です。後続の推論を保留します。")
    return json.loads(message), usage


def infer(data):
    return infer_with(data, *instructions(data))


def infer_with(data, prompt, output_schema):
    check_size(data)
    with tempfile.TemporaryDirectory(prefix="pr-review-") as tmp:
        schema = Path(tmp) / "schema.json"
        schema.write_text(encode(output_schema))
        args = ["codex", "exec", *LIMITS, "-c", "sqlite_home=" + json.dumps(tmp),
                "--json", "--output-schema", str(schema), "-"]
        with subprocess.Popen(args, cwd=tmp, env=environment(tmp), stdin=subprocess.PIPE,
                              stdout=subprocess.PIPE, stderr=subprocess.PIPE,
                              start_new_session=True) as proc:
            try:
                output, diagnostic = proc.communicate((prompt + "\n" + encode(data)).encode(), timeout=180)
            except (subprocess.TimeoutExpired, KeyboardInterrupt) as exc:
                os.killpg(proc.pid, signal.SIGKILL)
                proc.communicate()
                raise Stop("推論を中断しました。利用量不明です。") from exc
            if proc.returncode:
                # Do not print arbitrary model output or authentication details on failures.
                detail = (diagnostic + output).lower()
                detail = b"\n".join(line for line in detail.splitlines() if not line.startswith(b"warning:"))
                for pattern, reason in (
                    (b"rate_limit", "Codexの利用制限"),
                    (b"usage_limit", "Codexの利用枠到達"),
                    (b"sqlite", "Codex内部DBの初期化失敗"),
                    (b"read-only file system", "CLIの保存先への書き込み失敗"),
                    (b"config", "CLI設定の不一致"),
                    (b"login", "ログインの確認が必要"),
                    (b"network", "Codexへの接続失敗"),
                ):
                    if pattern in detail:
                        raise Stop(reason + "。自動再試行はありません。")
                raise Stop("Codex実行失敗。利用上限、認証、CLI設定を確認してください。自動再試行はありません。")
        try:
            return events(output)
        except (KeyError, TypeError, ValueError) as exc:
            raise Stop("構造化出力または利用量を確認できません。") from exc
