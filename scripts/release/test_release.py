#!/usr/bin/env python3
"""Offline regression tests for version, notes and archive compatibility."""
import hashlib
import json
import os
from pathlib import Path
import shutil
import subprocess
import tarfile
import tempfile
import unittest
import zipfile

ROOT = Path(__file__).resolve().parents[2]

class ReleaseTest(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.root = Path(self.tmp.name)
        for target in ['backend/scripts', 'backend/cmd/server', 'changelog/0.2.7', 'dist', 'deploy', 'backend/resources', 'frontend/studio', 'bin']:
            (self.root / target).mkdir(parents=True)
        shutil.copy(ROOT / 'backend/scripts/resolve-version.sh', self.root / 'backend/scripts')
        (self.root / 'backend/cmd/server/VERSION').write_text('0.2.7\n')
        (self.root / 'changelog/0.2.7/CHANGELOG.md').write_text('# v0.2.7\n\n## \u65b0\u589e\u529f\u80fd\n\n- \u5b9e\u9645\u66f4\u65b0\n')
        (self.root / 'LICENSE').write_text('fixture')
        (self.root / 'frontend/studio/LICENSE').write_text('MIT fixture')
        (self.root / 'COPYING.GPL').write_text('fixture')
        (self.root / 'NOTICE.md').write_text('fixture')
        (self.root / 'README.md').write_text('fixture')
        self.env = {**os.environ, 'DOCKERHUB_USERNAME': 'Example', 'DOCKERHUB_TOKEN': 'test-only',
                    'GITHUB_REPOSITORY': '1812095643/ikun2api', 'GITHUB_OUTPUT': str(self.root / 'output'),
                    'VERSION': '0.2.7', 'COMMIT': 'abc123', 'BUILD_DATE': '2026-09-19T00:00:00Z',
                    'GHCR_IMAGE': 'ghcr.io/1812095643/ikun2api', 'DOCKERHUB_IMAGE': 'example/ikun2api',
                    'IMAGE_DIGEST': 'sha256:test'}
        self.git('init', '-q')
        self.git('add', '.')
        self.git('-c', 'user.name=Test', '-c', 'user.email=test@example.invalid', 'commit', '-qm', 'fixture')

    def git(self, *args):
        return subprocess.run(['git', *args], cwd=self.root, capture_output=True, check=True)

    def prepare(self):
        return subprocess.run(['bash', str(ROOT / 'scripts/release/prepare.sh')], cwd=self.root,
                              env=self.env, capture_output=True, text=True)

    def test_file_version_and_registry_names(self):
        self.env['GITHUB_REPOSITORY'] = '1812095643/IKUN2api'
        result = self.prepare()
        self.assertEqual(result.returncode, 0, result.stderr)
        output = (self.root / 'output').read_text()
        self.assertIn('version=0.2.7\n', output)
        self.assertIn('ghcr=ghcr.io/1812095643/ikun2api', output)
        self.assertNotIn('dockerhub=', output)

    def test_exact_tag_wins(self):
        self.git('tag', 'v0.2.8')
        (self.root / 'changelog/0.2.8').mkdir()
        (self.root / 'changelog/0.2.8/CHANGELOG.md').write_text('New version notes')
        result = self.prepare()
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn('version=0.2.8', (self.root / 'output').read_text())

    def test_missing_notes_empty_body_and_credentials_stop_early(self):
        notes = self.root / 'changelog/0.2.7/CHANGELOG.md'
        for text in ['', '# v0.2.7\n', '# v0.2.7\n\n## \u65b0\u589e\u529f\u80fd\n']:
            notes.write_text(text)
            self.assertNotEqual(self.prepare().returncode, 0)
        notes.unlink()
        self.assertNotEqual(self.prepare().returncode, 0)
        self.env['GITHUB_OUTPUT'] = ''
        self.assertIn('GITHUB_OUTPUT', self.prepare().stderr)

    def test_notes_render(self):
        subprocess.run(['python3', str(ROOT / 'scripts/release/notes.py')], cwd=self.root, env=self.env, check=True)
        text = (self.root / 'dist/release-notes.md').read_text()
        for expected in ['\u5b9e\u9645\u66f4\u65b0', '## \U0001f4e5 Installation', '## \U0001f4da Documentation', '1812095643/ikun2api', 'abc123', 'sha256:test']:
            self.assertIn(expected, text)
        self.assertNotIn('Wei-Shaw', text)

    def gateway_fixture(self):
        (self.root / 'backend/go.mod').write_text('module example.invalid/gateway\ngo 1.22\n')
        (self.root / 'backend/cmd/server/main.go').write_text('package main\nfunc main() {}\n')
        self.git('add', 'backend')
        self.git('-c', 'user.name=Test', '-c', 'user.email=test@example.invalid',
                 'commit', '-qm', 'gateway fixture')
        return self.git('rev-parse', 'HEAD').stdout.decode().strip()

    def test_all_archives_contain_verified_gateway_and_checksums(self):
        self.env['COMMIT'] = self.gateway_fixture()
        subprocess.run(['bash', str(ROOT / 'scripts/release/build-archives.sh')], cwd=self.root, env=self.env, check=True)
        output = self.root / 'dist/release'
        self.assertEqual(len(list(output.glob('*.tar.gz'))), 4)
        self.assertEqual(len(list(output.glob('*.zip'))), 1)
        with tarfile.open(output / 'ikun2api_0.2.7_linux_amd64.tar.gz') as archive:
            self.assertIn('./ikun2api', archive.getnames())
        with zipfile.ZipFile(output / 'ikun2api_0.2.7_windows_amd64.zip') as archive:
            self.assertIn('ikun2api.exe', archive.namelist())
        subprocess.run(['sha256sum', '-c', 'checksums.txt'], cwd=output, check=True, stdout=subprocess.DEVNULL)

    def test_build_rejects_source_archive_and_wrong_release_commit(self):
        license_path = Path('third-party-licenses/basellm-model-catalog-Apache-2.0.txt')
        license_file = self.root / 'backend/resources' / license_path
        license_file.parent.mkdir(parents=True, exist_ok=True)
        shutil.copyfile(ROOT / 'backend/resources' / license_path, license_file)
        commit = self.gateway_fixture()
        release = self.root / 'scripts/release'
        release.mkdir(parents=True)
        for script in ('build.py', 'verify_frontend.py', 'verify_revision.py'):
            shutil.copy(ROOT / 'scripts/release' / script, release)
        dist = self.root / 'backend/internal/web/dist'
        (dist / 'image-studio').mkdir(parents=True)
        (dist / 'main.js').write_text('console.log(1)')
        for page in ('index.html', 'image-studio/index.html'):
            (dist / page).write_text('<script src="/main.js"></script>')
        output = self.root / 'archives'
        command = ['python3', str(release / 'build.py'), '--target', 'linux_amd64',
                   '--version', self.env['VERSION'], '--output', str(output), '--commit']
        result = subprocess.run(command + [self.git('rev-parse', 'HEAD^').stdout.decode().strip()],
                                capture_output=True, text=True)
        self.assertNotEqual(result.returncode, 0)
        self.assertIn('vcs.revision', result.stderr)
        subprocess.run(command + [commit], check=True, capture_output=True)
        archive, = output.glob('*.tar.gz')
        with tarfile.open(archive) as bundle:
            self.assertEqual(bundle.extractfile(str(license_path)).read(), license_file.read_bytes())
        archive.unlink()

        shutil.rmtree(self.root / '.git')
        result = subprocess.run(command + [commit], capture_output=True, text=True)
        self.assertNotEqual(result.returncode, 0)
        self.assertFalse(list(output.iterdir()))

    def test_upload_checks_actual_binary_before_running_scp(self):
        commit = self.gateway_fixture()
        stage = self.root / 'stage'
        stage.mkdir()
        binary = stage / 'gateway'
        scp = self.root / 'bin/scp'
        scp.write_text('#!/bin/sh\ntouch "$UPLOAD_MARKER"\n')
        scp.chmod(0o755)
        marker = self.root / 'uploaded'
        env = {**self.env, 'UPLOAD_MARKER': str(marker), 'PATH': str(scp.parent) + os.pathsep + os.environ['PATH']}
        other = self.git('rev-parse', 'HEAD^').stdout.decode().strip()

        def attempt(stamp, expected, declared, wrong_digest=False):
            subprocess.run(['go', 'build', '-buildvcs=' + stamp, '-o', str(binary), './cmd/server'],
                           cwd=self.root / 'backend', env=self.env, check=True)
            digest = hashlib.sha256(binary.read_bytes()).hexdigest()
            (stage / 'manifest.json').write_text(json.dumps({
                'revision': declared, 'sha256': '0' * 64 if wrong_digest else digest}))
            return subprocess.run(['python3', str(ROOT / 'scripts/release/upload-gateway.py'),
                                   str(stage), '--commit', expected, '--destination', 'example:/stage/'],
                                  env=env, capture_output=True, text=True)

        for stamp, expected, declared, wrong_digest, error in [
            ('false', commit, commit, False, 'missing'),
            ('true', other, other, False, 'vcs.revision'),
            ('true', commit, other, False, 'manifest revision'),
            ('true', commit, commit, True, 'SHA-256'),
        ]:
            with self.subTest(error=error):
                result = attempt(stamp, expected, declared, wrong_digest)
                self.assertNotEqual(result.returncode, 0)
                self.assertIn(error, result.stderr)
                self.assertFalse(marker.exists())
        result = attempt('true', commit, commit)
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertTrue(marker.exists())

if __name__ == '__main__':
    unittest.main()
