import subprocess
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))

from pr_review.github_client import Stop
from pr_review.setup_bot import setup


if __name__ == "__main__":
    try:
        setup()
    except (KeyboardInterrupt, EOFError):
        sys.exit("初期設定を中断しました。再開するには python3 .ai-review/scripts/setup_bot.py を実行してください。")
    except (Stop, OSError, ValueError, KeyError, subprocess.SubprocessError, ImportError) as error:
        sys.exit(f"設定を停止しました。{error}")
