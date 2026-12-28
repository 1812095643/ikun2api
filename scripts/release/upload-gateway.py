#!/usr/bin/env python3
"""Verify and upload a gateway and its deployment manifest to a staging directory."""
import argparse
import hashlib
import json
from pathlib import Path
import shutil
import subprocess
import tempfile

from verify_revision import verify_revision


def upload(stage: Path, commit: str, destination: str) -> None:
    # Upload private copies so a concurrent rebuild cannot replace checked bytes.
    with tempfile.TemporaryDirectory(prefix='ikun-upload-') as tmp:
        binary = Path(tmp) / 'gateway'
        manifest = Path(tmp) / 'manifest.json'
        shutil.copyfile(stage / 'gateway', binary)
        shutil.copyfile(stage / 'manifest.json', manifest)
        binary.chmod(0o700)
        manifest.chmod(0o600)
        verify_revision(binary, commit)
        metadata = json.loads(manifest.read_bytes())
        if metadata.get('revision') != commit:
            raise ValueError('deployment manifest revision does not match the release commit')
        with binary.open('rb') as stream:
            digest = hashlib.file_digest(stream, 'sha256').hexdigest()
        if metadata.get('sha256') != digest:
            raise ValueError('gateway SHA-256 does not match the deployment manifest')
        subprocess.run(['scp', '--', str(binary), str(manifest), destination], check=True)


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('stage', type=Path, help='directory containing gateway and manifest.json')
    parser.add_argument('--commit', required=True)
    parser.add_argument('--destination', required=True, help='SCP destination staging directory')
    args = parser.parse_args()
    try:
        upload(args.stage, args.commit, args.destination)
    except (OSError, ValueError, subprocess.CalledProcessError) as exc:
        parser.exit(1, f'gateway upload failed: {exc}\n')
