const assert = require('node:assert/strict');
const path = require('node:path');
const os = require('node:os');
const {chromium} = require(process.env.QSL_NODE_MODULES ? path.join(process.env.QSL_NODE_MODULES, 'playwright') : 'playwright');
const base = process.env.QSL_TEST_URL || 'http://127.0.0.1:8090';
const fixture = {id: 1, record_no: 'QSL-20261105-00000001', call_sign: 'VR2ABC', public_token: '1'.repeat(32), created_at: '2026-11-05 10:00:00', sent_date: '2026-11-05', address: 'Fixture', status: 'sent', notification_email: 'visitor@example.test', notification_status: 'draft'};
(async () => {
  const browser = await chromium.launch({headless: true, channel: 'chrome'});
  try {
    for (const width of [1280, 390, 320]) {
      const page = await browser.newPage({locale: 'zh-CN', viewport: {width, height: 900}});
      const errors = [], actions = [];
      let card = {...fixture}, settings = {enabled: true, subject_zh: 'QSL {card_id}', body_zh: 'QSL {callsign}', subject_en: 'QSL {card_id}', body_en: 'QSL {callsign}'};
      for (const code of ['ja','fr','ru']) {settings['subject_'+code]='QSL {card_id}'; settings['body_'+code]='QSL {callsign}';}
      page.on('pageerror', error => errors.push(error.message));
      await page.addInitScript(() => { window.print = () => {window.printCalls = (window.printCalls || 0) + 1;}; });
      await page.route('**/backend/api/**', async route => {
        const req = route.request(), url = new URL(req.url()); let data;
        const input = req.method() === 'GET' ? null : req.postDataJSON();
        if (url.pathname.endsWith('/site.php')) data = {site_name: 'QSL Test', account_login: false};
        else if (url.pathname.endsWith('/settings.php')) data = {return_address: ''};
        else if (url.pathname.endsWith('/card-images.php')) data = [];
        else if (url.pathname.endsWith('/cards.php')||url.pathname.endsWith('/shipments.php')) {
          if (input) {card = {...card, ...input, notification_email: input.notification?.email || card.notification_email}; data = card;}
          else data = url.searchParams.has('id') ? card : [card];
        } else if (url.pathname.endsWith('/notification-settings.php')) {
          if (input) settings = input;
          data = {settings, defaults: settings, mail_ready: true, from_address: 'fixture@example.test'};
        } else if (url.pathname.endsWith('/notifications.php')) {
          if(url.searchParams.get('action')==='status')data={enabled:true,rows:[{id:1,status:card.notification_status,last_error:'',attempts:1,stale:false}]};
          else if (!input) data = [{id: 42, date: '2026-01-01', time: '12:00', band: '20m', mode: 'SSB', station_id: 1, email: 'request@example.test'}];
          else {
            actions.push(input.action);
            if (input.action === 'print') {card.notification_status = 'pending'; data = [{id: 1, status: 'pending'}];}
            else {card.notification_status = 'sent'; data = {status: 'sent', last_error: ''};}
          }
        } else throw new Error('Unexpected API ' + url.pathname);
        await route.fulfill({json: {data}});
      });
      await page.goto(`${base}/frontend/shipments.html`);
      await page.locator('#shipmentRows button[aria-label^="打印"]').click();
      await page.waitForFunction(() => !document.getElementById('labelPrint').disabled);
      assert.deepEqual(actions, [], 'Preview must not send');
      await page.locator('#labelPreset').selectOption('50x30');
      assert.deepEqual(actions, [], 'Changing size must not send');
      await page.locator('#labelPrint').click();
      await page.waitForFunction(() => document.getElementById('labelNotificationStatus').textContent.includes('已提交发信服务 1'));
      assert.deepEqual(actions, ['print', 'dispatch']);
      await page.locator('#labelPrint').click();
      assert.deepEqual(actions, ['print', 'dispatch'], 'Reprint sent again');
      assert.equal(await page.evaluate(() => window.printCalls), 2);
      await page.locator('#labelClose').click();
      await page.locator('#shipmentTestLabel').click();
      await page.waitForFunction(() => !document.getElementById('labelPrint').disabled);
      await page.locator('#labelPrint').click();
      assert.deepEqual(actions, ['print', 'dispatch'], 'Calibration notified visitor');
      card = {...fixture}; actions.length = 0;
      await page.goto(`${base}/frontend/index.html`);
      await page.waitForFunction(() => typeof QslNotice !== 'undefined');
      await page.evaluate(card => fillForm(card), card);
      await page.locator('#notificationSection summary').click();
      assert.equal(await page.locator('#notificationRetry').textContent(), '发送通知');
      assert.deepEqual(actions, [], 'Editor triggered notification');
      await page.locator('#notificationEmail').fill('changed@example.test');
      await page.locator('#notificationRetry').click();
      assert.match(await page.locator('#notificationStatus').textContent(), /先保存/);
      assert.deepEqual(actions, []);
      await page.locator('#notificationEmail').fill(card.notification_email);
      await page.locator('#notificationRetry').click();
      await page.waitForFunction(() => document.getElementById('notificationRetry').hidden);
      assert.deepEqual(actions, ['send']);
      assert.equal(await page.locator('#notificationEmail').isDisabled(), true);
      card = {...fixture}; await page.evaluate(card => fillForm(card), card);
      await page.locator('#notificationLookup').click();
      await page.locator('#notificationRequest').selectOption('42');
      assert.equal(await page.locator('#notificationEmail').inputValue(), 'request@example.test');
      assert.equal(await page.locator('#notificationEmail').getAttribute('readonly'), '');
      assert.deepEqual(await page.evaluate(() => QslNotice.payload()), {email: 'request@example.test', request_id: 42});
      card={...fixture,notification_status:'pending'};await page.evaluate(card=>fillForm(card),card);
      assert.equal(await page.locator('#notificationRetry').textContent(),'继续发送');await page.locator('#notificationRetry').click();await page.waitForFunction(()=>document.getElementById('notificationRetry').hidden);assert.equal(actions.at(-1),'dispatch');
      await page.goto(`${base}/frontend/notifications.html`);
      await page.waitForFunction(() => !document.getElementById('notificationSettingsFields').disabled);
      await page.locator('#subject_en').fill('Custom {card_id}');
      await page.locator('#notificationSettingsForm button[type=submit]').click();
      await page.waitForFunction(() => document.getElementById('notificationSettingsStatus').textContent === '模板已保存');
      assert.equal(settings.subject_en, 'Custom {card_id}');
      assert.equal(await page.locator('#notificationSettingsForm select').count(), 1, 'Unexpected per-notification language selector');
      assert.equal(await page.locator('#notificationSettingsForm select').getAttribute('id'), 'notificationVariable');
      assert.equal(await page.evaluate(() => document.documentElement.scrollWidth > innerWidth), false, 'Horizontal overflow');
      await page.screenshot({path: path.join(os.tmpdir(), `qsl-notifications-${width}.png`), fullPage: true});
      assert.deepEqual(errors, []);
      await page.close();
    }
    console.log('PASS: desktop/mobile print-only trigger, preview/reprint/calibration isolation, manual send, unsaved email guard, OQRS selection, template saving, no per-notification language selector. Mock APIs only.');
  } finally {await browser.close();}
})().catch(error => {console.error(error); process.exitCode = 1;});
