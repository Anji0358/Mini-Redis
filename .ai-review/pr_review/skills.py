"""Load trusted review instructions into a single isolated Codex session."""
import re
from pathlib import Path

from .github_client import Stop

RANK = ("MUST", "SHOULD", "QUESTION", "KNOWLEDGE", "PERSPECTIVE", "ALTERNATIVE", "GOOD")
FIELDS = ("path", "line", "quote", "reference", "evidence", "category", "condition",
          "impact", "certainty", "assumption", "question")


def record(**fields):
    return dict(type="object", properties=fields, required=list(fields), additionalProperties=False)


STRING = {"type": "string"}
FINDING = record(**{key: {"type": "integer"} if key == "line" else STRING for key in FIELDS})

ROLE_VERSION = "skills-v1"
SKILLS = {
    "senior": "Senior Engineer",
    "systems": "Systems Engineer",
    "architect": "Architect",
    "qa": "QA Engineer",
    "tech-lead": "Tech Lead",
}
ROOT = Path(__file__).resolve().parents[1] / "skills"


def select_skills(data):
    if data.get("skills"):
        return data["skills"]
    focus = data.get("focus", "")
    requested = {
        "senior": "シニア|senior|可読性|実装方法|言語仕様",
        "systems": "システム|systems?|内部|ランタイム|並行|通信|メモリ|ネットワーク",
        "architect": "アーキテクト|architect|責務|依存|設計",
        "qa": "qa|テスト|境界|異常系|品質",
        "tech-lead": "テックリード|tech[ -]?lead|技術選定|優先|運用",
    }
    chosen = [name for name, pattern in requested.items() if re.search(pattern, focus, re.I)]
    if chosen:
        return chosen
    patches = data["patches"]
    changes = "\n".join(row[1:] for diff in patches.values() for row in diff.splitlines()
                         if row.startswith(("+", "-")))
    selected = []
    if any(path.endswith(".go") and not path.endswith("_test.go") for path in patches):
        selected.append("senior")
    if any(path.endswith("_test.go") for path in patches) or "func Test" in changes:
        selected.append("qa")
    if re.search(r"\b(go|chan|select|sync|net|io|context|atomic|unsafe|goroutine)\b|Deadline|Mutex", changes):
        selected.append("systems")
    if re.search(r"\binterface\b|責務|依存関係|(?:^|\n)import .*/internal/", changes):
        selected.append("architect")
    if any(path in ("go.mod", "go.sum") or "運用" in path for path in patches):
        selected.append("tech-lead")
    return selected or ["senior"]


def instructions(data):
    names = select_skills(data)
    if any(name not in SKILLS for name in names):
        raise Stop("未知の専門スキルです。")
    prompt = "\n".join((ROOT / name / "SKILL.md").read_text(encoding="utf-8")
                       for name in ["pr-review", *names])
    skill = dict(type="string", enum=names)
    fields = dict(FINDING["properties"], category=dict(type="string", enum=list(RANK)))
    finding = record(**fields, skill=skill)
    schema = record(scope=STRING, focus=STRING, findings=dict(type="array", items=finding),
                    replies=dict(type="array", items=record(thread=STRING, body=STRING, skill=skill)))
    return prompt, schema
