import subprocess
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))

from pr_review.github_client import Stop
from pr_review.stage2 import main


if __name__ == "__main__":
    try:
        main()
    except (Stop, KeyError, ValueError, OSError, subprocess.SubprocessError) as error:
        sys.exit(f"段階2の準備を停止しました。{error}")
