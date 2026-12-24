import json
from pathlib import Path
import sqlite3
import sys
import tempfile
import unittest
from unittest.mock import patch

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
from pr_review import learning, workflow
from pr_review.github_client import Stop
from pr_review.storage import database


class TestLearning(unittest.TestCase):
    def setUp(self):
        folder = tempfile.TemporaryDirectory()
        self.addCleanup(folder.cleanup)
        self.db = database(Path(folder.name) / "state.sqlite3")
        self.addCleanup(self.db.close)

    def test_record_search_and_delete(self):
        uid = learning.add_note(self.db, "期限", "store", "未登録キー", "副作用を確認", "未解消")
        self.assertEqual(learning.search(self.db, "副作用")[0]["condition"], "未登録キー")
        self.assertEqual(learning.search(self.db, "未解消")[0]["id"], uid)
        comparison = learning.compare_conditions(self.db, uid, "期限切れキー")
        self.assertEqual(comparison["previous"]["condition"], "未登録キー")
        self.assertEqual(comparison["current_condition"], "期限切れキー")
        learning.delete_note(self.db, uid)
        self.assertEqual(learning.search(self.db, "期限"), [])
        with self.assertRaises(Stop):
            learning.delete_note(self.db, uid)

    def test_search_only_sent_reviews_and_keeps_unknown_status(self):
        workflow.prepare(self.db)
        thread = {"10": {"path": "store.go", "original": "期限の問い",
                         "discussion": [["本人", "期限前後を確認する"]]}}
        payload = [{"comments": [{"path": "store.go", "body": "期限の指摘"}]}, {}]
        for revision, state in (("senior:repo#2:h:b", "sent"), ("senior:repo#3:h:b", "pending")):
            self.db.execute("INSERT INTO reviews(key,status) VALUES(?,?)", (revision, state))
            self.db.execute("INSERT INTO senior_runs(revision,status,threads,payload) VALUES(?,?,?,?)",
                            (revision, "ready", json.dumps(thread), json.dumps(payload)))
        result = learning.search(self.db, "期限")
        self.assertEqual(len(result), 2)
        self.assertTrue(all(item["status"] == "不明" and "repo#2" in item["revision"] for item in result))
        self.assertIn("期限前後を確認する", json.dumps(result, ensure_ascii=False))

    def test_comparison_is_explicit_single_call_and_fails_on_invalid_output(self):
        result = {"summary": "比較", "unknowns": "対象の負荷は不明", "options": [
            dict(category="テスト", name="境界値", conditions="固定時刻", benefits="再現性",
                 costs="条件の指定", relation="期限判定") ]}
        with patch("pr_review.inference.doctor", return_value="cli"), patch(
                "pr_review.inference.infer_with", return_value=(result, {"input_tokens": 5})) as model:
            self.assertEqual(learning.compare("方法", "現状は不明")["result"], result)
            model.assert_called_once()
        with patch("pr_review.inference.doctor", return_value="cli"), patch(
                "pr_review.inference.infer_with", return_value=({"options": []}, {})):
            with self.assertRaises(Stop):
                learning.compare("方法", "現状は不明")

    def test_scoped_options_allow_no_suggestion_and_reject_other_categories(self):
        no_options = {"summary": "範囲外の依頼です", "unknowns": "テストか構文を指定してください", "options": []}
        bad = {"summary": "候補", "unknowns": "なし", "options": [
            dict(category="OSS", name="例", conditions="条件", benefits="利点", costs="注意", relation="関連")]}
        with patch("pr_review.inference.doctor", return_value="cli"), patch(
                "pr_review.inference.infer_with", return_value=(no_options, {})) as model:
            self.assertEqual(learning.compare("代替設計", "用途")["result"], no_options)
            self.assertIn("代替設計", model.call_args.args[1])
            self.assertIn("外部ライブラリ", model.call_args.args[1])
        with patch("pr_review.inference.doctor", return_value="cli"), patch(
                "pr_review.inference.infer_with", return_value=(bad, {})):
            with self.assertRaises(Stop):
                learning.compare("OSS", "用途")

    def test_rejects_secret_and_empty_input(self):
        with self.assertRaises(Stop):
            learning.add_note(self.db, "", "store", "条件", "判断", "不明")
        with self.assertRaises(Stop):
            learning.add_note(self.db, "期限", "store", "条件", "password=examplepassword", "不明")

    def test_sqlite_backup_restores_notes_and_posting_ledger(self):
        learning.add_note(self.db, "期限", "store", "未登録", "副作用を確認", "保留")
        self.db.execute("INSERT INTO reviews(key,status,review_id) VALUES('revision','sent',12)")
        with tempfile.TemporaryDirectory() as folder:
            backup = sqlite3.connect(Path(folder) / "backup.sqlite3")
            self.addCleanup(backup.close)
            self.db.backup(backup)
            self.assertEqual(learning.search(backup, "副作用")[0]["status"], "保留")
            self.assertEqual(backup.execute("SELECT status,review_id FROM reviews").fetchone(), ("sent", 12))


if __name__ == "__main__":
    unittest.main()
