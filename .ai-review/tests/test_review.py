import copy
import json
from pathlib import Path
import tempfile
import sys
import unittest
from unittest.mock import patch

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))

from pr_review.github_client import GitHub, Rejected, Stop, request
from pr_review import review
from pr_review.review import run
from pr_review.storage import database

CONFIG = {"author_id": 1, "test_pr": 7}


class Fake:
    repo = "owner/repo"
    bot = "review[bot]"

    def __init__(self):
        self.pr = {"number": 7, "user": {"id": 1}, "state": "open", "draft": False,
                   "head": {"ref": "topic", "sha": "abc"},
                   "base": {"repo": {"full_name": self.repo}, "sha": "def"}}
        self.items = [self.pr]
        self.reviews = []
        self.calls = 0
        self.files = [{"filename": "a.go", "patch": "@@ -1 +8,2 @@\n context\n+new"}]

    def pages(self, path):
        if path.startswith("?"):
            return self.items
        if path.endswith("/files"):
            return self.files
        return self.reviews

    def get(self, path):
        assert path == "/7"
        return self.pr

    def post(self, number, payload):
        self.calls += 1
        self.payload = payload
        result = {"id": 42, "user": {"type": "Bot", "login": self.bot}, "state": "COMMENTED",
                  "body": payload["body"], "commit_id": payload["commit_id"]}
        self.reviews.append(result)
        return result


class TestReview(unittest.TestCase):
    def setUp(self):
        self.api = Fake()
        folder = tempfile.TemporaryDirectory()
        self.addCleanup(folder.cleanup)
        self.path = Path(folder.name) / "state.sqlite3"
        self.db = database(self.path)
        self.addCleanup(self.db.close)

    def send(self, target=None, branch="", db=None):
        return run(self.api, CONFIG, db or self.db, target, branch, publish=True)

    def test_no_candidates(self):
        self.api.items = []
        with self.assertRaisesRegex(Stop, "ありません"):
            self.send()

    def test_multiple(self):
        other = copy.deepcopy(self.api.pr)
        other["number"] = 8
        other["head"]["ref"] = "other"
        self.api.items.append(other)
        with self.assertRaisesRegex(Stop, "PR番号"):
            self.send()
        self.send(branch="topic")
        self.assertEqual(self.api.calls, 1)

    def test_explicit(self):
        self.api.items = []
        for target in ("https://github.com/other/repo/pull/7", "8", "7?redirect"):
            with self.assertRaises(Stop):
                self.send(target)
        self.send("https://github.com/owner/repo/pull/7")
        self.assertEqual(self.api.calls, 1)

    def test_wrong_target(self):
        for change in ({"draft": True}, {"state": "closed"}, {"user": {"id": 2}},
                       {"base": {"repo": {"full_name": "another/repo"}}}):
            with patch.dict(self.api.pr, change), self.assertRaises(Stop):
                self.send("#7")
        self.assertEqual(self.api.calls, 0)

    def test_preview_and_repeated_request(self):
        run(self.api, CONFIG, self.db)
        self.assertEqual(self.api.calls, 0)
        self.send()
        self.assertEqual(self.api.payload["comments"][0]["line"], 9)
        self.assertEqual(self.api.payload["event"], "COMMENT")
        self.assertEqual(self.api.payload["commit_id"], "abc")
        self.send("7")
        self.assertEqual(self.api.calls, 1)

    def test_no_line(self):
        for patch_text in ("", "@@ -1 +0,0 @@\n-old", "+++ b/file"):
            self.api.files[0]["patch"] = patch_text
            with self.assertRaises(Stop):
                self.send()
        self.assertEqual(self.api.calls, 0)

    def test_changed_before_post(self):
        for key in ("head", "base", "state"):
            updated = copy.deepcopy(self.api.pr)
            if key == "state":
                updated[key] = "closed"
            else:
                updated[key]["sha"] = "new"
            with patch.object(self.api, "get", side_effect=[self.api.pr, updated]):
                with self.assertRaises(Stop):
                    self.send()
        self.assertEqual(self.api.calls, 0)

    def test_concurrent_invocation(self):
        other = database(self.path)
        self.addCleanup(other.close)
        post = self.api.post
        def concurrent(number, payload):
            with self.assertRaises(Stop):
                self.send(db=other)
            return post(number, payload)
        with patch.object(self.api, "post", concurrent):
            self.send()
        self.assertEqual(self.api.calls, 1)

    def test_lost_response_and_restart(self):
        post = self.api.post
        def disconnect(number, payload):
            post(number, payload)
            raise Stop("応答断")
        with patch.object(self.api, "post", disconnect), self.assertRaises(Stop):
            self.send()
        other = database(self.path)
        self.addCleanup(other.close)
        with patch.object(self.api, "reviews", []), self.assertRaises(Stop):
            self.send(db=other)
        self.assertIn("42", self.send(db=other))
        self.assertEqual(self.api.calls, 1)

    def test_permission_failure(self):
        with patch.object(self.api, "post", side_effect=Rejected("403")), self.assertRaises(Rejected):
            self.send()
        self.api.files = []
        self.send()
        self.assertEqual(self.api.calls, 1)

    def test_app_requests_use_bearer(self):
        from pr_review.github_client import app_request
        with patch("pr_review.github_client.HTTPSConnection") as connect:
            conn = connect.return_value
            response = conn.getresponse.return_value
            response.status = 200
            response.read.return_value = b'{"id":10}'
            self.assertEqual(app_request("sample-jwt", "/app"), {"id": 10})
            connect.assert_called_once_with("api.github.com", timeout=30)
            self.assertEqual(conn.request.call_args.args, ("GET", "/app"))
            self.assertEqual(conn.request.call_args.kwargs["headers"]["Authorization"],
                             "Bearer sample-jwt")
            response.status = 201
            app_request("sample-jwt", "/app/installations/22/access_tokens", {"repositories": ["repo"]})
            self.assertEqual(conn.request.call_args.args[0], "POST")
            self.assertEqual(json.loads(conn.request.call_args.kwargs["body"]), {"repositories": ["repo"]})
            self.assertEqual(conn.request.call_args.kwargs["headers"]["Authorization"],
                             "Bearer sample-jwt")
            response.status = 401
            response.read.return_value = b'{"message":"sample-jwt"}'
            with self.assertRaisesRegex(Rejected, "401") as error:
                app_request("sample-jwt", "/app")
            self.assertNotIn("sample-jwt", str(error.exception))
            self.assertEqual(conn.close.call_count, 3)

    def test_wrong_app_or_personal_identity(self):
        import jwt
        config = {"repo": self.api.repo, "key_file": str(self.path),
                  "app_id": 10, "bot": self.api.bot}
        self.path.chmod(0o600)
        for identity in ({"id": 10, "slug": "personal"}, {"id": 11, "slug": "review"}):
            with patch.object(jwt, "encode", return_value="signed"), patch(
                    "pr_review.github_client.app_request", return_value=identity) as req, self.assertRaises(Stop):
                GitHub(config)
            req.assert_called_once_with("signed", "/app")

    def test_app_token(self):
        import jwt
        config = {"repo": self.api.repo, "key_file": str(self.path),
                  "app_id": 10, "bot": self.api.bot}
        self.path.chmod(0o600)
        responses = [{"id": 10, "slug": "review"}, {"id": 22, "app_id": 10},
                     {"repositories": [{"full_name": self.api.repo}], "token": "bot-token"}]
        with patch.object(jwt, "encode", return_value="signed"), patch(
                "pr_review.github_client.app_request", side_effect=responses) as req, patch(
                "pr_review.github_client.request", return_value=[]) as cli:
            client = GitHub(config)
            self.assertEqual(list(client.pages("?state=open")), [])
            self.assertEqual(cli.call_args.args[0], "bot-token")
            self.assertEqual([c.args[0] for c in req.call_args_list], ["signed"] * 3)
            self.assertEqual(req.call_args_list[2].args[2]["repositories"], ["repo"])

    def test_invalid_credentials(self):
        with patch("pr_review.github_client.subprocess.run") as command:
            with self.assertRaises(Stop):
                request("", "/app")
            command.assert_not_called()
            command.return_value.returncode = 1
            command.return_value.stderr = b"gh: Bad credentials (HTTP 401)"
            with self.assertRaises(Rejected):
                request("app-only", "/app")
            self.assertEqual(command.call_count, 1)
            self.assertEqual(command.call_args.kwargs["env"]["GH_TOKEN"], "app-only")

    def test_cli_preview(self):
        checkout = Path(self.path).parent
        install = checkout / ".ai-review"
        install.mkdir(parents=True)
        config = install / "config.toml"
        config.write_text("author_id=1\ntest_pr=7\napp_id=10\n")
        with (patch.object(review, "ROOT", config.parent),
              patch.object(review, "GitHub", return_value=self.api),
              patch.object(sys, "argv", ["review.py", "7"]),
              patch("builtins.print") as output,
              patch("pr_review.review.subprocess.run") as git):
            git.return_value.stdout = "topic"
            review.main()
            self.assertTrue((install / "data" / "state.sqlite3").is_file())
            self.assertEqual(git.call_args.kwargs["cwd"], checkout)
            self.assertIn("review[bot]", output.call_args.args[0])
            self.assertEqual(self.api.calls, 0)
