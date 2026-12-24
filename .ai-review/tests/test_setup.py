import base64
from html.parser import HTMLParser
import io
import json
from pathlib import Path
import sys
import tempfile
import tomllib
import unittest
from unittest.mock import patch, MagicMock

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
from pr_review import setup_bot as setup


class SetupTests(unittest.TestCase):
    def setUp(self):
        folder = tempfile.TemporaryDirectory()
        self.addCleanup(folder.cleanup)
        root = Path(folder.name)
        self.key = root / "app.pem"
        self.config = root / "config.toml"
        self.repo = "example/Mini-Redis"
        self.user = {"login": "example", "id": 123}
        self.pr = {"user": self.user, "state": "open", "draft": False, "number": 12,
                   "head": {"sha": "new", "repo": {"full_name": self.repo}}}
        self.compare = {"ahead_by": 1, "files": [{"filename": setup.FILE, "status": "added"}],
                        "commits": [{"author": self.user}]}

    def test_manifest(self):
        server = MagicMock()
        server.server_port = 4321
        def respond():
            req = MagicMock()
            req.headers = {"Host": "127.0.0.1:4321"}
            req.path = "/callback?code=one&state=invalid"
            handler.do_GET(req)
            req.send_error.assert_called_once_with(403)
            req.path = "/state-value"
            handler.do_GET(req)
            data = req.wfile.write.call_args.args[0]
            class ManifestForm(HTMLParser):
                def handle_starttag(self, tag, attrs):
                    fields = dict(attrs)
                    if tag == "input" and fields.get("name") == "manifest":
                        self.manifest = json.loads(fields["value"])

            form = ManifestForm()
            form.feed(data.decode())
            self.assertEqual(form.manifest["url"], f"https://github.com/{self.repo}")
            self.assertNotIn("hook_attributes", form.manifest)
            self.assertEqual(form.manifest["default_permissions"],
                             {"pull_requests": "write", "contents": "read"})
            req.path = "/callback?code=one&state=state-value"
            handler.do_GET(req)
        server.handle_request.side_effect = respond
        app = {"id": 5, "slug": "dedicated", "pem": "fake-key", "owner": self.user}
        with (patch.object(setup, "KEY", self.key), patch.object(setup, "CONFIG", self.config),
              patch.object(setup.secrets, "token_urlsafe", return_value="state-value"),
              patch.object(setup, "HTTPServer") as factory, patch("builtins.print"),
              patch.object(setup, "urlopen") as exchange):
            def create(address, cls):
                nonlocal handler
                handler = cls
                return server
            handler = None
            factory.side_effect = create
            server.__enter__.return_value = server
            exchange.return_value.__enter__.return_value = io.StringIO(json.dumps(app))
            config = setup.register(self.repo, self.user["id"])
        self.assertEqual(config["bot"], "dedicated[bot]")
        self.assertEqual(self.key.read_text(), "fake-key")
        self.assertNotIn("fake-key", self.config.read_text())

    def test_new_pr(self):
        responses = [[], {"object": {"sha": "base"}}, {}, {"object": {"sha": "base"}},
                     {"ahead_by": 0, "behind_by": 0}, {"object": {"sha": "new"}},
                     self.compare, {"content": base64.b64encode(setup.SAMPLE.encode())}, [], self.pr]
        with patch.object(setup, "gh", side_effect=responses) as gh, patch("subprocess.run") as put:
            self.assertEqual(setup.test_pr(self.repo, self.user), 12)
            self.assertEqual(gh.call_args.args[1]["base"], "main")
            self.assertEqual(json.loads(put.call_args.kwargs["input"])["branch"], setup.BRANCH)

    def test_existing_branch_not_modified(self):
        refs = [{"ref": "refs/heads/" + setup.BRANCH}]
        for value in ({"ahead_by": 0}, {"ahead_by": 3}):
            with (patch.object(setup, "gh", side_effect=[refs, {"object": {"sha":"head"}}, value]),
                  patch("subprocess.run") as put, self.assertRaises(setup.Stop)):
                setup.test_pr(self.repo, self.user)
            put.assert_not_called()

    def test_resume_to_preview(self):
        self.config.write_text('repo="example/Mini-Redis"\napp_id=5\nauthor_id=123\ntest_pr = 0\n')
        with (patch.object(setup, "CONFIG", self.config), patch.object(setup, "GitHub") as bot,
              patch.object(setup, "gh", side_effect=[self.user, {"default_branch": "main"}]),
              patch("builtins.input", return_value="PR"), patch("builtins.print") as messages,
              patch.object(setup, "test_pr", return_value=12), patch("subprocess.run") as cli):
            setup.setup()
            self.assertIn("再開", messages.call_args_list[0].args[0])
            self.assertEqual(bot.call_args.args[0]["app_id"], 5)
            self.assertIs(bot.call_args.kwargs["progress"], setup.progress)
            self.assertEqual(tomllib.loads(self.config.read_text())["test_pr"], 12)
            self.assertEqual(cli.call_args.args[0][-1], "12")
            self.assertNotIn("--publish-test", cli.call_args.args[0])
