"""Test the deployed console with the Go test bundles. All requests stay in this process."""
import json
import mimetypes
import os
import sys
from pathlib import Path
from urllib.parse import urlparse, parse_qs

from playwright.sync_api import sync_playwright, expect

dist = Path(__file__).resolve().parents[2] / "backend/internal/web/dist"
fixtures = Path(sys.argv[1])
user = dict(id=48, email='demo@example.invalid', username='demo', role='user', status='active',
            balance=0, concurrency=1, run_mode='standard')


def check(browser, site, width, starting_path, client, preferred, login=False):
    profile = json.loads((fixtures / (site + '.json')).read_text())
    origin = profile['origin']
    ctx = browser.new_context(viewport=dict(width=width, height=900), locale='zh-CN', service_workers='block')
    ctx.set_default_timeout(7500)
    page = ctx.new_page()
    settings = dict(site_name=profile['site_name'], api_base_url=profile['gateway'], hide_ccs_import_button=False,
                    registration_enabled=True, custom_menu_items=[], custom_endpoints=[], server_timezone='Asia/Shanghai')
    groups = [profile['general_group_id'], profile['image_group_id']]
    if preferred:
        groups.append(profile['preferred_group_id'])
    text, image = groups[-1] if preferred else groups[0], groups[1]
    rows, errors, writes = [], [], []
    page.on('pageerror', lambda e: errors.append(str(e)[:180]))
    ctx.add_init_script("""window.open = url => {window.forTest = url;return null}
    Object.defineProperty(navigator, 'clipboard', {value:{
      write: async ([item]) => {window.startWrite = true;window.forCopy = await (await item.getType('text/plain')).text()},
      writeText: async value => {window.forCopy=value}}})
    if (!%s) { localStorage.setItem('auth_token','mock-session')
    localStorage.setItem('auth_user',JSON.stringify(%s)) }
    localStorage.setItem('sub2api_locale','zh')""" % (json.dumps(login), json.dumps(user)))

    def route(handle):
        req = handle.request
        url = urlparse(req.url)
        path, params = url.path, parse_qs(url.query)
        if url.netloc != urlparse(origin).netloc:
            if 'authorization' in req.headers:
                errors.append('External authorization header')
            return handle.abort()
        if req.resource_type == 'document':
            html = (dist / 'index.html').read_text().replace('<head>', '<head><script>window.__APP_CONFIG__=' +
                                                           json.dumps(settings) + '</script>')
            return handle.fulfill(body=html, content_type='text/html')
        if path == '/v1/models':
            assert req.headers['authorization'] == 'Bearer demo-fixture-value-' + str(text)
            return handle.fulfill(json={'data': [{'id': profile['text_model']}, {'id': 'image-model'}]})
        if path.startswith('/api/v1/'):
            endpoint = path[len('/api/v1/'):]
            data = {'settings/public': settings, 'auth/me': user, 'user/profile': user,
                    'setup-assistant': profile, 'announcements': [], 'user/platform-quotas': [],
                    'groups/available': [dict(id=n, name='Mock group', allow_image_generation=n == image,
                         status='active', platform='openai', is_exclusive=n == profile['preferred_group_id'],
                         rate_multiplier=profile['image_rate']) for n in groups]}.get(endpoint, {})
            if endpoint == 'auth/login':
                data = dict(user=user, access_token='mock-session', token_type='Bearer')
            if endpoint == 'setup-assistant/skill.zip':
                assert params['revision'] == [profile['revision']]
                return handle.fulfill(path=fixtures / (site + '.zip'), content_type='application/zip')
            if endpoint == 'keys' and req.method == 'GET':
                match = [r for r in rows if (not params.get('search') or params['search'][0] == r['name'])
                         and (not params.get('group_id') or params['group_id'][0] == str(r['group_id']))]
                data = dict(items=match, total=len(match), pages=1, page=1, page_size=20)
            elif endpoint == 'keys' and req.method == 'POST':
                value = req.post_data_json
                n = value['group_id']
                assert req.headers.get('idempotency-key') == f'setup-assistant-v1-48-{n}'
                writes.append(n)
                data = dict(id=n+100, key='demo-fixture-value-'+str(n), user_id=user['id'], status='active', **value)
                rows.append(data)
            elif req.method != 'GET' and endpoint.startswith(('keys', 'setup-assistant')):
                errors.append('unexpected write ' + endpoint)
            return handle.fulfill(json=dict(code=0, data=data))
        file = dist / path.lstrip('/')
        if file.is_file():
            return handle.fulfill(path=file, content_type=mimetypes.guess_type(file.name)[0])
        return handle.fulfill(status=200, json={'data': {'needs_setup': False}, 'code': 0})

    ctx.route('**/*', route)
    flow = page.locator('.assistant-flow')
    def click(label):
        flow.get_by_text(label, exact=True).last.click()
    def audit(name):
        assert flow.evaluate("el=>el.scrollWidth<=el.clientWidth+1"), name
        assert '倍率' not in flow.inner_text() and '教师' not in flow.inner_text()
        page.wait_for_function('''() => {
            const rect = document.querySelector('.assistant-flow')?.getBoundingClientRect()
            return rect && rect.left >= -1 && rect.right <= window.innerWidth + 1
        }''')
        page.screenshot(path=fixtures / (name + '-' + str(width) + '.png'), animations='disabled')
    try:
        page.goto(origin + starting_path, wait_until='domcontentloaded')
        if login:
            page.locator('form.auth-form input[name=email]').fill(user['email'])
            assert parse_qs(urlparse(page.url).query)['redirect'] == [starting_path]
            page.locator('form.auth-form input[name=password]').fill('mock-login-only')
            page.locator('form.auth-form button[type=submit]').click()
            expect(page).to_have_url(origin + starting_path)
        if starting_path in ('/dashboard', '/keys'):
            page.locator('[data-test=setup-assistant]').click()
            expect(flow.locator('.assistant-message')).to_be_visible()
            if starting_path == '/keys':
                assert page.url == origin + '/keys'
                expect(page.locator('.ant-drawer .assistant-flow')).to_be_visible()
            else:
                expect(page.locator('.assistant-page')).to_be_visible()
            audit('start')
            with page.expect_download() as download:
                flow.locator('button').filter(has_text='下载接入包').click()
            assert download.value.path().read_bytes() == (fixtures / (site + '.zip')).read_bytes()
            click('我自己配置')
            click('Magpie' if client == 'magpie' else 'CC Switch')
        expect(flow.locator('.assistant-clients [aria-pressed=true]')).to_have_text('Magpie' if client == 'magpie' else 'CC Switch')
        assert not writes
        audit('confirm')
        click('确认并继续')
        expect(flow.locator('dd').first).to_contain_text(profile['site_name'])
        assert writes == [text, image]
        page.evaluate("""() => window.dispatchEvent(new StorageEvent('storage',{key:'auth_user',newValue:JSON.stringify({id:48,balance:5})}))""")
        audit('connect')
        click('导入到 ' + ('Magpie' if client == 'magpie' else 'CC Switch'))
        page.wait_for_function('!!window.forTest')
        link = urlparse(page.evaluate('window.forTest'))
        assert link.scheme == client
        args = parse_qs(link.query)
        assert args['responses' if client == 'magpie' else 'endpoint'] == [profile['gateway'] + '/v1']
        assert rows[0]['key'] in link.query and rows[1]['key'] not in link.query
        click('已核对，配置生图')
        audit('image')
        click('复制给 Codex')
        expect(flow.get_by_text('已复制，去 Codex 粘贴')).to_be_visible()
        assert page.evaluate('window.startWrite')
        expected = profile['prompt'].replace('{{IMAGE_KEY}}', rows[1]['key'])
        assert page.evaluate('window.forCopy') == expected
        assert rows[1]['key'] not in flow.inner_text()
        click('允许在本次私聊展示完整提示词')
        expect(flow.locator('textarea')).to_have_value(expected)
        if starting_path == '/keys':
            click('结束并清空页面上的密钥')
            expect(flow).to_have_count(0)
            page.locator('[data-test=setup-assistant]').click()
        else:
            page.goto(origin + '/setup-assistant', wait_until='domcontentloaded')
        click('检查配置')
        expect(flow.get_by_text('两把密钥状态正常', exact=False)).to_be_visible()
        click('重新获取生图提示词')
        click('允许在本次私聊展示完整提示词')
        expect(flow.locator('textarea')).to_have_value(expected)
        page.evaluate("""() => window.dispatchEvent(new StorageEvent('storage',{key:'auth_user',newValue:JSON.stringify({id:49})}))""")
        expect(flow.locator('textarea')).to_have_count(0)
        assert writes == [text, image]
        assert not errors, errors
        print('PASS', site, width, starting_path, client, writes)
    except Exception:
        page.screenshot(path=fixtures / 'failed.png')
        print('Failed', page.url, errors[:4], page.locator('body').inner_text()[:360])
        raise
    finally:
        ctx.close()


with sync_playwright() as pw:
    if os.getenv('WEBKIT_EXECUTABLE'):
        browser = pw.webkit.launch(executable_path=os.environ['WEBKIT_EXECUTABLE'])
        check(browser, 'apple', 380, '/setup-assistant?from=skill&client=ccswitch', 'ccswitch', True)
        browser.close()
        sys.exit(0)
    browser = pw.chromium.launch(executable_path=pw.chromium.executable_path)
    check(browser, 'apple', 1360, '/dashboard', 'ccswitch', True)
    check(browser, 'lime', 1300, '/keys', 'magpie', False)
    check(browser, 'apple', 375, '/setup-assistant?from=skill&client=magpie', 'magpie', False)
    check(browser, 'lime', 375, '/teacher-setup/start.html?client=ccswitch', 'ccswitch', False)
    check(browser, 'apple', 414, '/setup-assistant?from=skill&client=magpie', 'magpie', True, login=True)
    check(browser, 'lime', 360, '/keys', 'ccswitch', False)
    browser.close()
