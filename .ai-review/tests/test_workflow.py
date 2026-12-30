import json
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest
from argparse import Namespace
from unittest.mock import patch

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))

from test_review import CONFIG, Fake
from pr_review import inference, workflow
from pr_review.github_client import Rejected, Stop
from pr_review.material import added_lines, allowed, check_size, safe_text, source
from pr_review.skills import RANK
from pr_review.output import compose
from pr_review.storage import database, pending


def issue(**kwargs):
    item = dict(skill="senior", path="a.go", line=9, quote="new", reference="", evidence="",
                category=RANK[0], condition="条件", impact="影響", certainty="事実",
                assumption="前提", question="なぜですか？")
    return item | kwargs


def answer(*findings, replies=None):
    return dict(scope="差分のみ確認", focus="正確性とテスト：振る舞いを確認", findings=list(findings), replies=replies or [])


class API(Fake):
    def __init__(self):
        super().__init__()
        self.pr.update(title="test", body="intent", changed_files=1)
        self.pr["head"]["repo"] = {"full_name": self.repo}
        self.files[0].update(changes=1, additions=1, deletions=0)
        self.comments = []
        self.general = []

        self.user = {"login": self.bot, "type": "Bot", "id": 123}

    def conversation(self, number):
        return iter(self.general)

    def comment(self, number, payload):
        comment = dict(id=50 + len(self.general), user=self.user,
                       issue_url=f"https://api.github.com/repos/{self.repo}/issues/{number}", **payload)
        self.general.append(comment)
        return comment

    def modes(self, sha):
        return {item["filename"]: "100644" for item in self.files}

    def pages(self, path):
        if path.endswith("/comments"):
            return self.comments
        return super().pages(path)

    def post(self, number, payload):
        result = super().post(number, payload)
        result["id"] = 100 + self.calls
        for comment in payload["comments"]:
            self.comments.append(dict(id=10 + len(self.comments), user=self.user,
                                      original_line=comment["line"], **comment))
        return result

    def reply(self, number, thread, payload):
        comment = dict(id=20 + len(self.comments), user=self.user, in_reply_to_id=thread, **payload)
        self.comments.append(comment)
        return comment


class TestWorkflow(unittest.TestCase):
    def setUp(self):
        folder = tempfile.TemporaryDirectory()
        self.addCleanup(folder.cleanup)
        self.db = database(Path(folder.name) / "test.sqlite3")
        self.addCleanup(self.db.close)
        self.client = API()
        self.model = self.enterContext(patch.object(workflow, "infer"))
        self.enterContext(patch.object(workflow, "doctor", return_value="local"))
        self.output(answer(issue()))

    def output(self, result):
        self.model.return_value = result, {"input_tokens": 20, "output_tokens": 10}

    def run_pr(self, **kwargs):
        args = dict(target="7", intent="", focus="", doc=[], again=False, plan=False,
                    expect="", publish=True, retry=False)
        return workflow.execute(self.client, CONFIG, self.db, Namespace(**(args | kwargs)), "")

    def test_preview_publish_idempotent(self):
        self.run_pr(publish=False)
        self.assertEqual(self.client.calls, 0)
        self.run_pr()
        self.run_pr()
        self.assertEqual(self.model.call_count, 1)
        self.assertEqual(self.client.calls, 1)
        self.assertEqual(self.client.payload["comments"][0]["line"], 9)
        self.assertEqual(self.client.payload["event"], "COMMENT")

    def test_stage_zero_plan_explains_empty_input(self):
        from pr_review.setup_bot import FILE
        self.client.files = [{"filename": FILE}]
        plan = json.loads(self.run_pr(plan=True, publish=False))
        self.assertEqual(plan["number"], 7)
        self.assertEqual(plan["files"], [])
        self.assertEqual(plan["excluded"], [FILE])
        self.assertEqual(plan["calls"], 0)
        self.assertIsNone(plan["sha256"])
        self.assertIn("段階0", plan["reason"])
        self.assertEqual(self.client.calls, 0)
        self.model.assert_not_called()

    def test_no_target_cannot_be_approved(self):
        self.client.files = [{"filename": ".personal/memo.md"}]
        for publish in (False, True):
            with self.assertRaisesRegex(Stop, "PR #7"):
                self.run_pr(publish=publish, expect="0"*64)
        self.model.assert_not_called()
        self.assertEqual(self.client.calls, 0)

    def test_plan_covers_body(self):
        plan = json.loads(self.run_pr(plan=True, publish=False))
        self.client.pr["body"] = "updated"
        with self.assertRaises(Stop):
            self.run_pr(expect=plan["sha256"])
        self.model.assert_not_called()

    def test_skip_personal_and_logs(self):
        self.client.files += [{"filename": ".personal/note.go"}, {"filename": "docs/開発/作業ログ.md"}]
        self.client.pr["changed_files"] = 3
        with self.assertRaises(Stop):
            self.run_pr()
        plan = json.loads(self.run_pr(plan=True, publish=False))
        self.assertEqual(plan["number"], 7)
        self.assertEqual(plan["files"], ["a.go"])
        self.run_pr(expect=plan["sha256"])
        self.assertNotIn(".personal", str(self.model.call_args))

    def test_secret_or_incomplete_patch(self):
        for change in (dict(patch=None), dict(additions=2),
                       dict(patch="@@ -0,0 +1 @@\n+password=examplepassword")):
            with patch.dict(self.client.files[0], change), self.assertRaises(Stop):
                self.run_pr()
        self.model.assert_not_called()

    def test_changed_while_running(self):
        def push(data):
            self.client.pr["head"]["sha"] = "updated"
            return answer(), {}
        self.model.side_effect = push
        with self.assertRaises(Stop):
            self.run_pr()
        self.assertEqual(self.client.calls, 0)

    def test_changed_body_before_post(self):
        def edit(data):
            self.client.pr["body"] = "変更"
            return answer(), {}
        self.model.side_effect = edit
        with self.assertRaises(Stop):
            self.run_pr()
        self.assertEqual(self.client.calls, 0)

    def test_zero_findings(self):
        self.output(answer())
        self.assertIn("0件", self.run_pr())
        self.assertEqual(self.client.payload["comments"], [])

    def test_unknown_thread(self):
        self.output(answer(replies=[{"skill": "senior", "thread": "999", "body": "x"}]))
        with self.assertRaises(Stop):
            self.run_pr()
        self.assertEqual(self.client.calls, 0)

    def test_answer_without_push_is_reviewed_once(self):
        self.run_pr()
        self.client.comments.append(dict(id=40, in_reply_to_id=10, user={"id": 1}, body="回答です"))
        self.output(answer(replies=[dict(skill="senior", thread="10", body="上限はどう決めましたか？")]))
        self.run_pr(again=True, publish=False)
        self.run_pr(again=True)
        self.assertEqual(self.client.comments[-1]["in_reply_to_id"], 10)
        self.assertIn("回答です", self.model.call_args.args[0]["threads"]["10"]["discussion"][0])
        self.assertIn("新規指摘", self.model.call_args.args[0]["previous_review"])
        self.run_pr(again=True)
        self.assertEqual(self.client.calls, 2)
        self.client.comments[1]["body"] = "上限も確認しました"
        self.output(answer())
        self.run_pr(again=True)
        self.run_pr(again=True)
        self.assertEqual(self.model.call_count, 3)
        self.assertEqual(self.client.calls, 3)

    def test_only_selected_skills_reach_session(self):
        from pr_review.skills import instructions
        plan = json.loads(self.run_pr(plan=True, focus="QAとアーキテクト"))
        self.assertEqual(set(plan["skills"]), {"qa", "architect"})
        self.model.assert_not_called()
        self.output(answer(issue(skill="qa")))
        self.run_pr(skill=["qa", "qa"], focus="ネットワーク")
        prompt, schema = instructions(self.model.call_args.args[0])
        self.assertIn("name: pr-review", prompt)
        self.assertIn("name: qa", prompt)
        self.assertNotIn("name: systems", prompt)
        self.assertEqual(schema["properties"]["findings"]["items"]["properties"]["skill"]["enum"], ["qa"])
        self.assertIn("｜QA Engineer 🧪｜", self.client.comments[0]["body"])

    def test_unselected_specialty_cannot_publish(self):
        with self.assertRaises(Stop):
            self.run_pr(skill=["architect"])
        self.assertEqual(self.client.calls, 0)

    def test_replies_after_push(self):
        self.run_pr()
        self.client.comments += [
            dict(id=40, in_reply_to_id=10, user={"id": 1}, body="仕様を確認しました"),
            dict(id=41, in_reply_to_id=10, user={"id": 2, "type": "User"}, body="third party")]
        self.client.pr["head"]["sha"] = "next"
        with self.assertRaises(Stop):
            self.run_pr()
        self.assertEqual(self.client.calls, 1)
        self.output(answer(issue(line=10, quote="second"),
                           replies=[{"skill": "senior", "thread": "10", "body": "境界値も確認しましたか？"}]))
        self.client.files[0].update(patch="@@ -1 +8,3 @@\n context\n+new\n+second", changes=2, additions=2)
        self.run_pr(again=True)
        self.run_pr(again=True)
        data = self.model.call_args.args[0]
        self.assertEqual(data["threads"]["10"]["discussion"], [["本人", "仕様を確認しました"]])
        self.assertEqual(len(self.client.payload["comments"]), 1)
        self.assertEqual(self.client.comments[-1]["in_reply_to_id"], 10)
        self.assertTrue(self.client.comments[-1]["body"].startswith("**Senior Engineer 🧑‍💻**"))
        self.assertEqual(self.client.calls, 2)
        self.assertEqual(self.model.call_count, 2)

    def test_legacy_senior_thread_is_available_for_new_review(self):
        self.run_pr()
        self.client.comments[0]["body"] = self.client.comments[0]["body"].replace(
            "**PRレビュー｜Senior Engineer 🧑‍💻｜", "**シニア｜", 1)
        self.client.pr["head"]["sha"] = "next"
        self.output(answer(replies=[{"skill": "senior", "thread": "10", "body": "確認しましたか？"}]))
        self.run_pr(again=True)
        self.assertIn("**シニア｜", self.model.call_args.args[0]["threads"]["10"]["original"])
        self.assertEqual(self.client.comments[-1]["in_reply_to_id"], 10)

    def test_lost_post(self):
        post = self.client.post
        def interrupted(*args):
            post(*args)
            raise Stop("disconnect")
        with patch.object(self.client, "post", interrupted), self.assertRaises(Stop):
            self.run_pr()
        self.run_pr()
        self.assertEqual(self.client.calls, 1)
        self.assertFalse(list(pending(self.db)))
        self.model.assert_called_once()

    def test_rejected_can_resume(self):
        with patch.object(self.client, "post", side_effect=Rejected("422")), self.assertRaises(Stop):
            self.run_pr()
        self.run_pr()
        self.model.assert_called_once()

    def test_lost_reply(self):
        self.run_pr()
        self.client.pr["head"]["sha"] = "next"
        self.output(answer(replies=[{"skill": "senior", "thread": "10", "body": "確認しました"}]))
        reply = self.client.reply
        def interrupted(*args):
            reply(*args)
            raise Stop("network")
        with patch.object(self.client, "reply", interrupted), self.assertRaises(Stop):
            self.run_pr(again=True)
        self.run_pr(again=True)
        self.assertEqual(len(self.client.comments), 2)
        self.assertEqual(self.client.calls, 2)
        self.assertEqual(self.model.call_count, 2)

    def test_quota_no_retry(self):
        self.model.side_effect = Stop("quota")
        for _ in range(2):
            with self.assertRaises(Stop):
                self.run_pr()
        self.model.assert_called_once()
        self.assertEqual(self.client.calls, 0)

    def test_expire_summary_and_unverified_fallback(self):
        must = [issue(assumption=f"前提{i}") for i in range(4)]
        other = issue(category=RANK[1], impact="上限")
        unmatched = issue(category="QUESTION", quote="missing", question="時間の経過は？")
        self.output(answer(*must, other, unmatched))
        self.run_pr()
        body = self.client.payload["body"]
        self.assertEqual(len(self.client.payload["comments"]), 5)
        self.assertNotIn("質問　", body)
        self.assertTrue(all("質問　" not in c["body"] for c in self.client.comments))
        self.assertIn("新規指摘 6件", body)
        self.assertEqual(len(self.client.general), 1)
        self.assertIn("時間の経過は？", self.client.general[0]["body"])

    def test_conversation_transport(self):
        from pr_review.github_client import GitHub
        github = GitHub.__new__(GitHub)
        github.token, github.repo = "test", "owner/repo"
        payload = {"body": "全体の質問"}
        with patch("pr_review.github_client.request", side_effect=[[payload], payload]) as request:
            self.assertEqual(list(github.conversation(7)), [payload])
            self.assertEqual(github.comment(7, payload), payload)
        endpoint = "/repos/owner/repo/issues/7/comments"
        self.assertEqual(request.call_args_list[0].args, ("test", endpoint + "?per_page=100&page=1"))
        self.assertEqual(request.call_args_list[1].args, ("test", endpoint, payload))

    def test_conversation_resume_and_answer(self):
        self.output(answer(issue(category="QUESTION", path="", line=0, quote="", question="全体は？"),
                           issue(category="QUESTION", quote="missing", question="経過は？")))
        comment = self.client.comment

        def lost(*args):
            comment(*args)
            raise Stop("network")

        with patch.object(self.client, "comment", lost), self.assertRaises(Stop):
            self.run_pr()
        from pr_review.learning import search
        self.assertEqual(search(self.db, "全体は？"), [])
        self.run_pr()
        self.run_pr()
        self.assertEqual(len(search(self.db, "全体は？")), 1)
        self.assertEqual(self.client.calls, 1)
        self.assertEqual(len(self.client.general), 2)
        self.assertFalse(list(pending(self.db)))
        self.assertNotIn("conversation", self.client.payload)
        for item in self.client.general:
            self.assertEqual(item["body"].count("質問　"), 1)
            self.assertIn("｜Senior Engineer 🧑‍💻｜QUESTION", item["body"])
        link = "https://github.com/owner/repo/pull/7#issuecomment-50"
        self.client.general.extend([dict(id=52, user={"id": 1}, body="別件"),
                                    dict(id=53, user={"id": 2}, body=link + " 他人")])
        self.run_pr(again=True)
        self.model.assert_called_once()
        self.client.general.append(dict(id=54, user={"id": 1}, body=link + " 回答"))
        self.output(answer(issue(category="QUESTION", quote="missing", question="追加は？"),
                           replies=[dict(skill="senior", thread="issue-50", body="確認しました")]))
        self.run_pr(again=True)
        self.run_pr(again=True)
        self.assertEqual(self.model.call_count, 2)
        threads = self.model.call_args.args[0]["threads"]
        self.assertEqual(threads["issue-50"]["discussion"], [["本人", link + " 回答"]])
        self.assertEqual(threads["issue-51"]["discussion"], [])
        self.assertTrue(self.client.general[-1]["body"].startswith(link))
        self.assertEqual(len(self.client.general), 7)

    def test_tampered_quote(self):
        self.output(answer(issue(quote="missing")))
        self.run_pr()
        self.assertIn("未検証", self.client.general[0]["body"])
        self.assertNotIn(RANK[0], self.client.general[0]["body"])
        self.assertEqual(self.client.payload["comments"], [])

    def test_symlink_in_diff(self):
        with patch.object(self.client, "modes", return_value={"a.go":"120000"}), self.assertRaises(Stop):
            self.run_pr()
        self.model.assert_not_called()

    def test_retry_after_preview_change(self):
        self.run_pr(publish=False)
        self.client.pr["body"] = "変更"
        with self.assertRaises(Stop):
            self.run_pr()
        self.assertEqual(self.client.calls, 0)
        self.run_pr(retry=True)
        self.assertEqual(self.model.call_count, 2)

    def test_ambiguous_post_does_not_resend(self):
        with patch.object(self.client, "post", side_effect=Stop("network")) as post:
            for _ in range(2):
                with self.assertRaises(Stop):
                    self.run_pr()
            post.assert_called_once()
        self.assertTrue(list(pending(self.db)))

    def test_api_login_stops_before_inference(self):
        with patch.object(workflow, "doctor", side_effect=Stop("API key")), self.assertRaises(Stop):
            self.run_pr()
        self.model.assert_not_called()

    def test_no_action_on_edited_review_after_publish(self):
        self.run_pr()
        self.client.pr["body"] = "changed body"
        self.run_pr(again=True)
        self.assertEqual(self.client.calls, 1)
        self.model.assert_called_once()

    def test_no_fork(self):
        self.client.pr["head"]["repo"]["full_name"] = "other/repo"
        with self.assertRaises(Stop):
            self.run_pr()
        self.model.assert_not_called()

    def test_unverified_document_evidence(self):
        self.output(answer(issue(reference="README.md", evidence="不一致")))
        self.run_pr()
        self.assertFalse(self.client.payload["comments"])
        self.assertNotIn(RANK[0], self.client.general[0]["body"])

    def test_pending_inference_needs_explicit_retry(self):
        self.model.side_effect = KeyboardInterrupt()
        with self.assertRaises(KeyboardInterrupt):
            self.run_pr()
        self.model.side_effect = None
        with self.assertRaises(Stop):
            self.run_pr()
        self.run_pr(retry=True)
        self.assertEqual(self.client.calls, 1)
        self.assertEqual(self.model.call_count, 2)

    def test_both_api_and_publication_require_author(self):
        self.client.pr["user"]["id"] = 999
        with self.assertRaises(Stop):
            self.run_pr()
        self.model.assert_not_called()
        self.assertEqual(self.client.calls, 0)

    def test_one_inference_and_role_per_revision(self):
        self.run_pr(publish=False)
        record = self.db.execute("SELECT role,usage FROM senior_runs").fetchone()
        self.assertIn("skills-v1", record[0])
        payload = json.loads(self.db.execute("SELECT payload FROM senior_runs").fetchone()[0])
        self.assertIn("重点　正確性とテスト", payload[0]["body"])
        self.assertEqual(json.loads(record[1])["input_tokens"], 20)
        with self.assertRaises(Stop):
            self.run_pr(focus="別の観点")
        self.model.assert_called_once()

    def test_legacy_pending_post_resumes_without_new_inference(self):
        self.run_pr(publish=False)
        with patch.object(self.client, "post", side_effect=Rejected("422")), self.assertRaises(Stop):
            self.run_pr()
        self.db.execute("UPDATE senior_runs SET role='senior-v1:old'")
        self.run_pr()
        self.model.assert_called_once()
        self.assertEqual(self.client.calls, 1)

    def test_legacy_preview_requires_explicit_retry(self):
        self.run_pr(publish=False)
        self.db.execute("UPDATE senior_runs SET role='senior-v1:old'")
        with self.assertRaises(Stop):
            self.run_pr()
        self.run_pr(retry=True)
        self.assertEqual(self.model.call_count, 2)

    def test_focus_is_required(self):
        result = answer()
        result["focus"] = ""
        self.output(result)
        with self.assertRaises(Stop):
            self.run_pr()
        self.assertEqual(self.client.calls, 0)

    def test_invalid_shape(self):
        self.output({"findings": []})
        with self.assertRaises(Stop):
            self.run_pr()
        self.assertEqual(self.client.calls, 0)


class TestBoundary(unittest.TestCase):
    def test_role_icons_preserve_duplicate_detection_for_old_comments(self):
        data = dict(head="head", skills=["senior"], patches={}, references={}, threads={})
        finding = issue(path="", line=0, quote="", category="QUESTION")
        review, _ = compose(data, answer(finding))
        original = review["conversation"][0].replace("Senior Engineer 🧑‍💻", "Senior Engineer")
        data["threads"]["issue-1"] = dict(original=original, path="", line=0,
                                         discussion=[["シニア", "**Senior Engineer**　確認しました"]])
        with self.assertRaisesRegex(Stop, "既存の指摘と重複"):
            compose(data, answer(finding))
        with self.assertRaisesRegex(Stop, "過去の返信と重複"):
            compose(data, answer(replies=[dict(skill="senior", thread="issue-1", body="確認しました")]))

    def test_acceptance_expire(self):
        from pr_review.material import sample, COMMANDS
        data = sample("expire")
        self.assertEqual(len(data["patches"]), 2)
        self.assertEqual(list(data["references"]), [COMMANDS])
        self.assertNotIn("作業ログ", str(data))
        evidence = next(row for row in data["references"][COMMANDS].splitlines()
                        if "EXPIRE" in row)
        path = next(k for k in data["patches"] if not k.endswith("_test.go"))
        rows = added_lines(data["patches"][path])
        line = next(n for n, row in rows.items() if "Expire(" in row)
        review, _ = compose(data, answer(issue(skill="qa", path=path, line=line, quote=rows[line],
                                             reference=COMMANDS, evidence=evidence)))
        self.assertEqual(review["comments"][0]["line"], line)
        self.assertIn(COMMANDS, review["comments"][0]["body"])

    def test_acceptance_parens(self):
        from pr_review.material import sample
        data = sample("parens")
        self.assertEqual(len(data["patches"]), 1)
        self.assertFalse(data["references"])
        self.assertEqual(compose(data, answer())[0]["comments"], [])

    def test_cli_process_isolation(self):
        with tempfile.TemporaryDirectory() as folder:
            cli = Path(folder) / "codex"
            cli.write_text("""#!/usr/bin/env python3
import sys, json, os
from pathlib import Path
assert Path.cwd() == Path(os.environ["HOME"])
assert not any(k in os.environ for k in ("GH_TOKEN", "GITHUB_TOKEN", "OPENAI_API_KEY"))
assert "--sandbox" in sys.argv and "read-only" in sys.argv
assert "--ignore-user-config" in sys.argv and "--no-subagents" in sys.argv
assert sys.argv[-1] == "-"
request = sys.stdin.read()
assert "fixture-input" in request
assert "name: pr-review" in request and "name: systems" in request
assert "name: qa" not in request and "name: senior" not in request
assert list(Path.cwd().iterdir()) == [Path("schema.json").resolve()]
text = json.dumps(dict(scope="問題なし",focus="正確性：差分を確認",findings=[],replies=[]),ensure_ascii=False)
print(json.dumps({"type":"item.completed","item":{"type":"agent_message","text":text}}))
print(json.dumps({"type":"turn.completed","usage":{"input_tokens":1,"output_tokens":2}}))
""")
            cli.chmod(0o700)
            import os
            with patch.dict(os.environ, dict(PATH=folder+":"+os.environ["PATH"], GH_TOKEN="test",
                                              OPENAI_API_KEY="test")):
                result, usage = inference.infer({"patches": {"a.go": "fixture-input"}, "skills": ["systems"]})
            self.assertEqual(result["findings"], [])
            self.assertEqual(usage["input_tokens"], 1)

    def test_filters(self):
        for path in ("../x.go", "internal/.env", ".ai-review/config.toml", ".personal/x.go",
                     "docs/開発/作業ログ.md", "/tmp/x.go", "internal/../x.go"):
            self.assertFalse(allowed(path))
        with self.assertRaises(Stop):
            source("main", "main.go")
        with self.assertRaises(Stop):
            check_size({"pr": "あ" * 100000})
        with self.assertRaises(Stop):
            safe_text("ghp_" + "x" * 32)

    def test_lines(self):
        self.assertEqual(added_lines("@@ -1 +1 @@\n-a\n+b\n@@ -7 +7,2 @@\n x\n+y"), {1:"b", 8:"y"})
        with self.assertRaises(Stop):
            added_lines("@@ -4,2 +4,2 @@\n x")

    def test_tool_failure_or_no_usage(self):
        for event in ("turn.failed", "error", "item.started", "turn.completed"):
            with self.assertRaises(Stop):
                inference.events(json.dumps({"type": event}))

    def test_cli_json(self):
        output = [{"type": "thread.started"}, {"type": "turn.started"},
                  {"type": "item.completed", "item": {"type": "agent_message", "text": json.dumps(answer())}},
                  {"type": "turn.completed", "usage": {"input_tokens": 3, "output_tokens": 2}}]
        self.assertEqual(inference.events("\n".join(map(json.dumps, output)))[0], answer())

    def test_no_github_environment(self):
        with patch.dict("os.environ", {"GH_TOKEN":"example", "OPENAI_API_KEY":"example"}):
            env = inference.environment("tmp")
        self.assertNotIn("GH_TOKEN", env)
        self.assertNotIn("OPENAI_API_KEY", env)
        self.assertIn("read-only", inference.LIMITS)
