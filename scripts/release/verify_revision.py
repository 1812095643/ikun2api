#!/usr/bin/env python3
"""Check the same embedded revision that the running gateway reports."""
import argparse
import json
import os
from pathlib import Path
import re
import subprocess


def verify_revision(binary: Path, commit: str) -> None:
    if not re.fullmatch(r'(?:[0-9a-f]{40}|[0-9a-f]{64})', commit):
        raise ValueError('expected a full Git commit ID')
    if not binary.is_file():
        raise ValueError(f'gateway binary is not a file: {binary}')
    raw = subprocess.check_output([
        os.environ.get('GO_BINARY', 'go'), 'version', '-m', '-json', str(binary.resolve())
    ])
    info = json.loads(raw)
    settings = {item['Key']: item.get('Value', '') for item in info.get('Settings') or []}
    actual = settings.get('vcs.revision')
    if settings.get('vcs') != 'git' or actual != commit:
        raise ValueError(f'{binary.name}: expected Git vcs.revision {commit}, found {actual or "missing"}')


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('binary', type=Path)
    parser.add_argument('--commit', required=True)
    args = parser.parse_args()
    try:
        verify_revision(args.binary, args.commit)
    except (OSError, ValueError, subprocess.CalledProcessError) as exc:
        parser.exit(1, f'revision verification failed: {exc}\n')
