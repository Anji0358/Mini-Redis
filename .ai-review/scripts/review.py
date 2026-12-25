import sqlite3
import subprocess
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))

from pr_review.github_client import Stop
from pr_review.review import main


if __name__ == "__main__":
    try:
        main()
    except (Stop, OSError, KeyError, ValueError, sqlite3.Error, ImportError,
            subprocess.SubprocessError, TypeError) as exc:
        sys.exit(f"停止しました。{exc}")
