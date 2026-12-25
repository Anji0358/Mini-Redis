import base64
from pathlib import Path
import sys
import unittest
from unittest.mock import patch

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
from pr_review import stage2
from pr_review.github_client import Stop
from pr_review.material import allowed, added_lines

CONFIG = {"repo": "sample/repo", "author_id": 42}


class TestStage2(unittest.TestCase):
    def setUp(self):
        self.author = {"id": 42, "login": "developer"}
        self.head = None
        self.changes = []
        self.pr = None
        self.content = {}
        self.enterContext(patch.object(stage2, "gh", self.api))

    def api(self, path, data=None, *, method="POST"):
        if path == "/user":
            return self.author
        prefix = "/repos/sample/repo"
        self.assertTrue(path.startswith(prefix + "/"))
        path = path[len(prefix):]
        if data:
            self.changes.append(path)
        if path == "/git/ref/heads/main":
            return {"object": {"sha": "base"}}
        if path.startswith("/pulls?"):
            return [self.pr] if self.pr else []
        if path.startswith("/git/matching-refs/heads/"):
            return [{"ref": stage2.REF, "object": {"sha": self.head}}] if self.head else []
        if path.startswith("/git/commits/"):
            return {"tree": {"sha": "base-tree"}}
        if path == "/git/trees":
            self.assertEqual(len(data["tree"]), 1)
            file = data["tree"][0]
            self.assertEqual(file["path"], stage2.FILE)
            self.content["tree"] = file["content"]
            return {"sha": "tree"}
        if path == "/git/commits":
            self.assertEqual(data["parents"], [self.head or "base"])
            new = "after" if self.head else "before"
            self.content[new] = self.content[data["tree"]]
            return {"sha": new}
        if path == "/git/refs":
            self.assertEqual(data["ref"], stage2.REF)
            self.head = data["sha"]
            return {}
        if path == "/git/refs/heads/" + stage2.BRANCH:
            self.assertEqual(method, "PATCH")
            self.assertIs(data["force"], False)
            self.head = self.pr["head"]["sha"] = data["sha"]
            return {}
        if path.startswith("/compare/base..."):
            n = 1 if self.head == "before" else 2
            return dict(behind_by=0, ahead_by=n, commits=[dict(author=self.author)] * n,
                        files=[dict(filename=stage2.FILE, status="added")])
        if path.startswith("/contents/" + stage2.FILE + "?ref="):
            return dict(type="file", content=base64.b64encode(self.content[self.head].encode()))
        if path == "/pulls":
            self.assertEqual(data["head"], stage2.BRANCH)
            self.assertEqual(data["base"], "main")
            repo = {"full_name": CONFIG["repo"]}
            self.pr = dict(number=8, user=self.author, state="open", draft=False, title=data["title"],
                           head=dict(ref=stage2.BRANCH, repo=repo, sha=self.head),
                           base=dict(ref="main", repo=repo, sha="base"))
            return self.pr
        if path == "/pulls/8":
            return self.pr
        self.fail(path)

    def test_create_and_fix_are_repeatable(self):
        self.assertTrue(allowed(stage2.FILE))
        self.assertEqual(stage2.prepare(CONFIG, False), (8, False))
        self.assertEqual(self.content[self.head], stage2.INITIAL)
        lines = stage2.INITIAL.splitlines()
        patch_text = f"@@ -0,0 +1,{len(lines)} @@\n" + "\n".join("+" + s for s in lines)
        self.assertEqual(len(added_lines(patch_text)), len(lines))
        self.changes.clear()
        self.assertEqual(stage2.prepare(CONFIG, False), (8, False))
        self.assertEqual(self.changes, [])
        self.assertEqual(stage2.prepare(CONFIG, True), (8, True))
        self.assertEqual(self.content[self.head], stage2.FIXED)
        self.changes.clear()
        self.assertEqual(stage2.prepare(CONFIG, True), (8, True))
        self.assertEqual(self.changes, [])

    def test_wrong_user(self):
        with self.assertRaises(Stop):
            stage2.prepare(dict(CONFIG, author_id=3), False)
        self.assertFalse(self.changes)

    def test_fix_without_pr(self):
        with self.assertRaises(Stop):
            stage2.prepare(CONFIG, True)
        self.assertFalse(self.changes)

    def test_unexpected_file_never_overwritten(self):
        stage2.prepare(CONFIG, False)
        self.changes.clear()
        self.content[self.head] = "user changes"
        for action in (True, False):
            with self.assertRaises(Stop):
                stage2.prepare(CONFIG, action)
        self.assertEqual(self.changes, [])

    def test_closed_pr(self):
        stage2.prepare(CONFIG, False)
        self.changes.clear()
        self.pr["state"] = "closed"
        with self.assertRaises(Stop):
            stage2.prepare(CONFIG, True)
        self.assertFalse(self.changes)

    def test_default_only_prints_local_fixture(self):
        with (patch.object(sys, "argv", ["stage2.py"]), patch("builtins.print"),
              patch.object(stage2, "gh") as gh, patch.object(stage2, "CONFIG") as config,
              patch("subprocess.run") as cli):
            config.read_text.return_value = 'repo="sample/repo"'
            stage2.main()
            gh.assert_not_called()
            cli.assert_not_called()
