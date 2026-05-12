const assert = require('node:assert/strict');
const fs = require('node:fs/promises');
const os = require('node:os');
const path = require('node:path');
const { chromium } = require(path.join(process.env.QSL_NODE_MODULES, 'playwright'));
const base = 'http://127.0.0.1:8090';
const minute = 60000, day = 1440 * minute;

(async () => {
  const profile = await fs.mkdtemp(path.join(os.tmpdir(), 'postmark-session-ui-'));
  let context, now = Date.now(), expires = 0, idle, marker, activity = 0, generation = 0;
  async function openBrowser() {
    context = await chromium.launchPersistentContext(profile, { channel: 'chrome', headless: true });
    await context.clock.install({ time: new Date(now) });
    await context.route('**/api/**', async route => {
      const req = route.request(), url = new URL(req.url());
      if (url.pathname !== '/api/auth') {
        const data = url.pathname === '/api/site' ? { product: 'postmark', account_login: true } : [];
        return route.fulfill({ json: { data } });
      }
      const action = url.searchParams.get('action');
      if (!action) {
        idle = !req.postDataJSON().remember_browser;
        marker = 'browser-' + (++generation).toString(16).padStart(32, '0');
        expires = now + (idle ? 60 * minute : 30 * day);
        return route.fulfill({
          headers: { 'Set-Cookie': 'fixture=valid; Path=/api/; SameSite=Strict; HttpOnly' + (idle ? '' : '; Max-Age=2592000') },
          json: { data: { browser_session: marker, idle, ttl: (expires - now) / 1000 } }
        });
      }
      const headers = await req.allHeaders();
      if (headers['x-admin-token'] !== marker || !headers.cookie?.includes('fixture=valid') || now >= expires) {
        return route.fulfill({ status: 401, json: { error: 'expired' } });
      }
      if (action === 'logout') {
        expires = 0;
        return route.fulfill({ json: { data: { logged_out: true } } });
      }
      if (action === 'activity') {
        activity++;
        if (idle) expires = Math.max(expires, now + 60 * minute - req.postDataJSON().age_seconds * 1000);
      }
      return route.fulfill({ json: { data: { idle, ttl: Math.floor((expires - now) / 1000) } } });
    });
    return context.pages()[0];
  }
  async function login(page, remember) {
    await page.bringToFront();
    await page.goto(base + '/login');
    assert.equal(await page.locator('#rememberBrowser').isChecked(), false);
    await page.locator('#username').fill('fixture');
    await page.locator('#password').fill('fixture');
    if (remember) await page.locator('#rememberBrowser').check();
    await page.locator('#loginForm button[type=submit]').click();
    await page.waitForURL(base + '/letters');
    await page.locator('.logout-button').waitFor();
  }
  async function advance(ms) {
    now += ms;
    await context.clock.fastForward(ms);
  }
  try {
    let page = await openBrowser();
    await login(page, false);
    const second = await context.newPage();
    await second.goto(base + '/letters');
    await advance(40 * minute);
    assert.equal(activity, 0);
    await second.keyboard.press('Shift');
    await second.waitForFunction(() => {
      const id = JSON.parse(localStorage.getItem('postmark.browser-session')).id;
      return Number(localStorage.getItem('postmark.session-expiry.' + id)) - Date.now() > 59 * 60000;
    });
    assert.equal(activity, 1);
    await advance(30 * minute);
    for (const tab of [page, second]) assert.equal(tab.url(), base + '/letters');
    await advance(31 * minute);
    await Promise.all([page, second].map(tab => tab.waitForURL(base + '/login')));
    assert.equal(activity, 1);

    await login(page, true);
    await context.close();
    page = await openBrowser();
    const validated = page.waitForResponse(r => r.url().endsWith('/auth?action=session') && r.status() === 200);
    await page.goto(base + '/letters');
    await validated;
    await advance(15 * day);
    await page.keyboard.press('Shift');
    await advance(14 * day);
    assert.equal(page.url(), base + '/letters');
    assert.equal(activity, 1);
    await advance(day + minute);
    await page.waitForURL(base + '/login');

    await login(page, true);
    const sibling = await context.newPage();
    await sibling.goto(base + '/letters');
    await page.locator('.logout-button').click();
    await Promise.all([page, sibling].map(tab => tab.waitForURL(base + '/login')));
    console.log('PASS: idle activity across tabs, idle expiry, remembered browser restart, fixed 30-day expiry and shared logout.');
  } finally {
    if (context) await context.close();
    await fs.rm(profile, { recursive: true, force: true });
  }
})().catch(error => { console.error(error); process.exitCode = 1; });
