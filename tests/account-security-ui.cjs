const fixturePassword = require('./fixture-password.cjs');
const assert = require('node:assert/strict');
const path = require('node:path');
const os = require('node:os');
const {chromium} = require(process.env.QSL_NODE_MODULES ? path.join(process.env.QSL_NODE_MODULES, 'playwright') : 'playwright');
(async () => {
  const browser = await chromium.launch({headless: true, channel: 'chrome'});
  try {
    for (const theme of ['light', 'dark']) for (const width of [1280, 390, 320]) {
      const page = await browser.newPage({viewport: {width, height: 900}});
      await page.addInitScript(theme => localStorage.setItem('qsl_theme', theme), theme);
      const errors = []; let calls = 0, email = 'original@example.test', mode = 'success', editable = true;
      let otherSession = true, listFailure = false;
      page.on('pageerror', e => errors.push(e.message));
      await page.addInitScript(() => {if (!sessionStorage.getItem('initialized')) {sessionStorage.setItem('qsl_admin_token', 'test-token'); sessionStorage.setItem('initialized', '1');}});
      await page.route('**/api/site', route => route.fulfill({json: {data: {site_name: 'Test', account_login: true}}}));
      await page.route('**/api/account', route => route.fulfill({json: {data: {username: 'testadmin', email, credentials_editable: editable}}}));
      await page.route('**/api/account-sessions', route => route.fulfill(listFailure ? {status:503,json:{error:'会话读取失败'}} : {json:{data:{sessions:[{id:'a'.repeat(64),current:true,expires_at:'2026-11-12T00:00:00Z',created_at:'2026-11-11T16:00:00Z',last_seen_at:'2026-11-11T17:00:00Z',user_agent:'Test Browser <img src=x onerror=alert(1)>'},...(otherSession?[{id:'b'.repeat(64),current:false,expires_at:'2026-11-12T01:00:00Z'}]:[])],has_more:false}}}));
      await page.route('**/api/account-security', async route => {
        calls++; assert.equal(route.request().method(), 'POST'); assert.equal(route.request().headers()['x-admin-token'], 'test-token');
        const input = route.request().postDataJSON(); assert.equal(input.current_password, fixturePassword('current-account'));
        if (mode === 'failure') return route.fulfill({status: 422, json: {error: '当前密码不正确。'}});
        if (mode === 'limited') return route.fulfill({status: 429, json: {error: '当前密码验证失败过多，请稍后再试。'}});
        if (mode === 'expired') return route.fulfill({status: 401, json: {error: 'Expired'}});
        if (input.action === 'email') email = input.email;
        if (input.action === 'password') {assert.equal(input.new_password, fixturePassword('changed-account-ui')); assert.equal(input.new_password_confirm, input.new_password);}
        if (input.action === 'revoke_session') {assert.equal(input.session_id,'b'.repeat(64));otherSession=false;}
        await route.fulfill({json: {data: {reauthenticate: input.action === 'password', email, revoked_sessions: 2}}});
      });
      await page.route('**/api/appearance', route=>route.fulfill({json:{data:{}}}));
      await page.goto('http://127.0.0.1:8090/account?section=email');
      await page.waitForFunction(() => !document.querySelector('#accountEmailFields').disabled);
      await page.locator('.email-editor summary').click();
      const emailButton = page.locator('#accountEmailForm button');
      await page.locator('#adminEmailInput').fill('invalid'); await page.locator('#emailCurrentPassword').fill(fixturePassword('current-account')); await emailButton.click();
      assert.equal(calls, 0);
      await page.locator('#adminEmailInput').fill('new@example.test'); await emailButton.click();
      await page.waitForFunction(() => document.querySelector('#accountEmailStatus').textContent === '管理员邮箱已更新');
      assert.equal(await page.locator('.email-address').textContent(), 'new@example.test');
      assert.equal(await page.locator('#emailCurrentPassword').inputValue(), '');
      await page.locator('#adminEmailInput').fill(''); await page.locator('#emailCurrentPassword').fill(fixturePassword('current-account')); await emailButton.click();
      await page.waitForFunction(() => document.querySelector('.email-address').textContent === '尚未设置邮箱');
      for (const failure of ['failure', 'limited']) {
        mode = failure; await page.locator('#emailCurrentPassword').fill(fixturePassword('current-account')); await emailButton.click();
        await page.waitForFunction(() => document.querySelector('#accountEmailStatus').textContent.includes('当前密码'));
        assert.equal(await page.locator('#adminEmailInput').isEnabled(), true);
        assert.equal(await page.locator('#emailCurrentPassword').inputValue(), '');
      }
      mode = 'success';
      await page.locator('.settings-submenu a[href$="=security"]').click();await page.locator('#sessionDetails summary').click();await page.waitForFunction(()=>document.querySelectorAll('.account-session-row').length===2);
      assert.equal(await page.locator('#sessionList button').count(),1);
      assert.equal(await page.locator('#sessionList img').count(),0);assert.match(await page.locator('#sessionList').textContent(),/浏览器标识：Test Browser/);assert.match(await page.locator('#sessionList').textContent(),/登录时间：未记录/);
      await page.locator('#sessionsCurrentPassword').fill(fixturePassword('current-account'));await page.locator('#sessionList button').click();
      await page.waitForFunction(()=>document.querySelectorAll('.account-session-row').length===1);
      assert.match(await page.locator('#sessionList').textContent(),/本次登录/);assert.equal(await page.locator('#sessionList button').count(),0);
      assert.equal(await page.locator('#sessionsCurrentPassword').inputValue(),'');
      listFailure=true;await page.locator('#sessionsRefresh').click();await page.waitForFunction(()=>document.getElementById('sessionListStatus').textContent==='会话读取失败');assert.equal(await page.locator('.account-session-row').count(),0);
      listFailure=false;await page.locator('#sessionsRefresh').click();await page.waitForFunction(()=>document.querySelectorAll('.account-session-row').length===1);
      const sessionsButton = page.locator('#accountSessionsForm button.primary-button');
      const priorSessionsCalls = calls;
      await sessionsButton.click(); assert.equal(calls, priorSessionsCalls);
      await page.locator('#sessionsCurrentPassword').fill(fixturePassword('current-account')); await sessionsButton.click();
      await page.waitForFunction(() => document.querySelector('#accountSessionsStatus').textContent.includes('已退出 2'));
      assert.equal(await page.locator('#sessionsCurrentPassword').inputValue(), '');
      assert.equal(await page.evaluate(() => sessionStorage.getItem('qsl_admin_token')), 'test-token');
      assert.equal(email,'');
      for (const failure of ['failure', 'limited']) {
        mode = failure; await page.locator('#sessionsCurrentPassword').fill(fixturePassword('current-account')); await sessionsButton.click();
        await page.waitForFunction(() => document.querySelector('#accountSessionsStatus').dataset.error === 'true');
        assert.equal(await page.locator('#sessionsCurrentPassword').inputValue(), '');
        assert.ok(await sessionsButton.isEnabled());
      }
      mode = 'success';
      const passwordButton = page.locator('#accountPasswordForm button');
      await page.locator('#passwordCurrentPassword').fill(fixturePassword('current-account'));
      const before = calls;
      for (const [newPassword, confirm] of [['short', 'short'], ['abcdefghijkl', 'abcdefghijkl'], ['12345678', '12345678'], ['汉'.repeat(25), '汉'.repeat(25)], ['NewPassword!2026', 'MismatchPassword!2026'], [fixturePassword('current-account'), fixturePassword('current-account')]]) {
        await page.locator('#newPassword').fill(newPassword); await page.locator('#newPasswordConfirm').fill(confirm); await passwordButton.click();
        assert.equal(calls, before); assert.notEqual(await page.locator('#accountPasswordStatus').textContent(), '');
      }
      for (const id of ['passwordCurrentPassword', 'newPassword', 'newPasswordConfirm']) await page.locator('#' + id).fill('');
      assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), true);
      await page.screenshot({path: path.join(os.tmpdir(), `qsl-account-security-${theme}-${width}.png`), fullPage: true});
      await page.locator('#passwordCurrentPassword').fill(fixturePassword('current-account')); await page.locator('#newPassword').fill(fixturePassword('changed-account-ui')); await page.locator('#newPasswordConfirm').fill(fixturePassword('changed-account-ui'));
      await passwordButton.click(); await page.waitForURL('**/login');
      assert.equal(await page.evaluate(() => sessionStorage.getItem('qsl_admin_token')), null);
      assert.equal(new URL(page.url()).pathname,'/login');
      assert.match(await page.locator('body').textContent(), /密码已更新/);
      await page.evaluate(() => sessionStorage.setItem('qsl_admin_token', 'test-token'));
      editable = false; await page.goto('http://127.0.0.1:8090/account?section=email');
      await page.locator('#accountApp[data-v-app] .email-editor summary').waitFor();
      assert.equal(await page.locator('#adminEmailInput').isDisabled(), true); await page.locator('.settings-submenu a[href$="=security"]').click();await page.locator('#accountApp[data-v-app] #newPassword').waitFor();assert.equal(await page.locator('#newPassword').isDisabled(), true);
      assert.equal(await page.locator('#sessionsCurrentPassword').isDisabled(), true);
      await page.locator('.settings-submenu a[href$="=profile"]').click();await page.getByText(/尚未安装/).waitFor();assert.match(await page.locator('#credentialAvailability').textContent(), /尚未安装/);
      editable = true; await page.locator('.settings-submenu a[href$="=email"]').click();await page.locator('#accountEmailFields').waitFor({state:'attached'}); await page.waitForFunction(() => !document.querySelector('#accountEmailFields').disabled);
      mode = 'expired'; await page.locator('#emailCurrentPassword').fill(fixturePassword('current-account')); await emailButton.click(); await page.waitForURL('**/login');
      assert.deepEqual(errors, []); await page.close();
    }
    console.log('PASS: email update/clear, current-password errors, rate limit, password byte limits/confirmation, secret-field clearing, logout redirect, legacy disabled mode, desktop/mobile. Mock API; no real credential changes.');
  } finally {await browser.close();}
})().catch(error => {console.error(error); process.exit(1);});
