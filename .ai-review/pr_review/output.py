"""Review result validation and GitHub rendering."""
import re

from .github_client import Stop
from .material import added_lines, safe_text
from .skills import FIELDS, RANK, SKILLS, select_skills


def prose(value):
    if not safe_text(value).strip() or len(value) > 800 or re.search(
            r"<!--|https?://|!\[|\]\(|[\x00-\x1f]|^/|<[^>]+>", value, re.I):
        raise Stop("出力に空欄、長文または投稿対象外の書式があります。")
    return value.replace("@", "＠")


def render(item, lines, docs, skills):
    if (not isinstance(item, dict) or set(item) != set(FIELDS) | {"skill"} or type(item["line"]) != int
            or item["category"] not in RANK or item["certainty"] not in ("事実", "推測", "未検証")):
        raise Stop("指摘の形式・分類が不正です。")
    path, line, quote = item["path"], item["line"], item["quote"]
    ref, evidence = item["reference"], item["evidence"]
    if not all(isinstance(v, str) for v in (path, quote, ref, evidence)):
        raise Stop("引用の形式が不正です。")
    verified = bool(path and quote.strip() and lines.get(path, {}).get(line) == quote)
    location = "PR全体"
    if verified:
        location = f"{path}:{line}"
    elif path or line or quote:
        location = "行番号または差分の引用を照合できませんでした。"
    if ref or evidence:
        if ref in docs and evidence.strip() and evidence in docs[ref].splitlines():
            location += f" / {ref}:{docs[ref].splitlines().index(evidence)+1}"
        else:
            location += " / 資料の引用を照合できませんでした。"
            verified = False
    category = item["category"]
    if category == RANK[0] and (not verified or item["certainty"] != "事実"):
        category = "KNOWLEDGE"
    certainty = item["certainty"] if verified else "未検証"
    condition, impact, assumption, question = (
        prose(item[k]) for k in ("condition", "impact", "assumption", "question"))
    body = (f"**PRレビュー｜{skills[item["skill"]]}｜{category}** （{certainty}） {location}\n\n"
            f"条件　{condition}\n\n影響　{impact}\n\n前提　{assumption}\n\n質問　{question}")
    return category, body, verified


def compose(data, result):
    skills = {name: SKILLS[name] for name in select_skills(data)}
    if (not isinstance(result, dict) or set(result) != {"scope", "focus", "findings", "replies"}
            or not isinstance(result["findings"], list) or not isinstance(result["replies"], list)
            or len(result["findings"]) + len(result["replies"]) > 30):
        raise Stop("レビュー結果の形式・件数が不正です。")
    focus = prose(result["focus"])
    summary = ["**PRレビュー**　" + prose(result["scope"]),
               "専門スキル　" + "、".join(skills.values()), "重点　" + focus]
    lines = {name: added_lines(diff) for name, diff in data["patches"].items()}
    notes, comments, replies = [], [], {}
    seen = set()
    for item in result["findings"]:
        if not isinstance(item, dict) or item.get("skill") not in skills:
            raise Stop("選択外の専門スキルです。")
        category, body, verified = render(item, lines, data["references"], skills)
        if body in seen:
            continue
        seen.add(body)
        path, line = item["path"], item["line"]
        if any(t["original"].split("<!--")[0].strip() == body or
               (verified and t["path"] == path and t["line"] == line)
               for t in data["threads"].values()):
            raise Stop("既存の指摘と重複する可能性があります。元スレッドを確認してください。")
        notes.append((RANK.index(category), body, verified, path, line))
    ordered = sorted(notes, key=lambda note: note[0])
    remaining = 0
    for index, (rank, body, verified, path, line) in enumerate(ordered, 1):
        if verified:
            comments.append(dict(path=path, line=line, side="RIGHT", body=body))
            if index <= 3 or rank == 0:
                summary.append(f"{index}. {body.split('｜')[1]}｜{RANK[rank]}　{path}:{line}　" + body.split("質問　")[-1])
            else:
                remaining += 1
        else:
            summary.append(body)
    for reply in result["replies"]:
        if (not isinstance(reply, dict) or set(reply) != {"thread", "body", "skill"}
                or reply["skill"] not in skills):
            raise Stop("返信形式が不正です。")
        uid = reply["thread"]
        if not isinstance(uid, str) or uid not in data["threads"] or uid in replies:
            raise Stop("返信先が重複または対象外です。")
        message = f"**{skills[reply['skill']]}**　" + prose(reply["body"])
        if any(who == "シニア" and message == old.split("\n\n<!--")[0]
               for who, old in data["threads"][uid]["discussion"]):
            raise Stop("過去の返信と重複しています。")
        replies[uid] = message
    summary.insert(1, f"新規指摘 {len(notes)}件、既存スレッドへの返信 {len(replies)}件。")
    if remaining:
        summary.append(f"残り{remaining}件は Files changed の行コメントを参照してください。")
    return {"commit_id": data["head"], "event": "COMMENT", "body": "\n\n".join(summary),
            "comments": comments}, replies
