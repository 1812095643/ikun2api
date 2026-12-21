"""No real application, browser, network, or system config is used."""
import json
import sys
import zipfile
import os
import shutil
import subprocess
import tempfile
from pathlib import Path

fixture=Path(sys.argv[1])
site=json.loads(fixture.with_suffix('.json').read_text())['origin']
with tempfile.TemporaryDirectory(prefix='assistant-test-') as directory:
    with zipfile.ZipFile(fixture) as archive:
        archive.extractall(directory)
    base = Path(directory) / 'setup-assistant/scripts'
    home = Path(directory) / '演示 用户'
    home.mkdir()
    for name, body in {
        'open': 'echo "$1" >> "$HOME/opened"',
        'curl': 'echo test > "${!#}"',
        'shasum': 'echo "${TEST_DIGEST}  dummy"'
    }.items():
        path = home / name
        path.write_text('#!/bin/bash\n' + body + '\n')
        path.chmod(0o755)
    script = home / 'test.sh'
    script.write_text((base / 'setup-mac.sh').read_text().replace('in /Applications ', 'in "$HOME/system" '))
    def mac(action, digest='bad', code=0):
        opened = home / 'opened'
        opened.unlink(missing_ok=True)
        env = dict(os.environ, HOME=str(home), PATH=str(home)+':/usr/bin:/bin', TEST_DIGEST=digest)
        run = subprocess.run(['/bin/bash', str(script), action], env=env, capture_output=True, text=True)
        assert run.returncode == code, run.stderr
        return run.stdout, opened.read_text().splitlines() if opened.exists() else []
    assert mac('check') == ('client=missing\n', [])
    assert mac('start', code=1)[1] == []
    urls = mac('start', '29b20f82c0ea21bad40c85b0400cb946ea74ec2aa43e67e7deaa965e88262062')[1]
    assert len(urls) == 2 and urls[0].endswith('.dmg') and urls[1].endswith('client=ccswitch')
    for app, client in [('magpie', 'magpie'), ('CC Switch', 'ccswitch')]:
        bundle = home / 'Applications' / (app+'.app') / 'Contents/MacOS'
        bundle.mkdir(parents=True)
        if client == 'ccswitch':
            assert mac('check') == ('client=magpie\n', [])
        (bundle / app).touch(mode=0o755)
        assert mac('check') == (f'client={client}\n', [])
        assert mac('start')[1] == [f'{site}/setup-assistant?from=skill&client={client}']
    print('macOS detection, priority, verified download, blocked bad digest and browser dispatch passed')
    pwsh = os.environ.get('PWSH') or shutil.which('pwsh')
    if pwsh:
        subprocess.run([pwsh, '-NoProfile', '-File', str(Path(__file__).with_name('assistant-windows.ps1')),
                        str(base / 'setup-windows.ps1'), str(home),site], check=True)
    else:
        print('pwsh unavailable, Windows simulations skipped')
