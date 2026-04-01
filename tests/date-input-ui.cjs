const assert = require('node:assert/strict');
const path = require('node:path');
const os = require('node:os');
const {chromium} = require(process.env.QSL_NODE_MODULES ? path.join(process.env.QSL_NODE_MODULES, 'playwright') : 'playwright');
(async () => {
  const browser = await chromium.launch({headless: true, channel: 'chrome'});
  try {
    for (const width of [1280, 390, 320]) {
      const page = await browser.newPage({viewport: {width, height: 900}});
      const errors = []; page.on('pageerror', error => errors.push(error.message));
      let cards = []; let payload;
      await page.route('**/backend/api/**', async route => {
        const url = new URL(route.request().url()); let data;
        if (url.pathname.endsWith('/site.php')) data = {site_name: 'QSL Test', account_login: false};
        else if (url.pathname.endsWith('/settings.php')) data = {return_address: ''};
        else if (url.pathname.endsWith('/card-images.php')) data = [];
        else if (url.pathname.endsWith('/cards.php')) {
          if (route.request().method() === 'GET') data = cards;
          else {
            payload = route.request().postDataJSON();
            data = {...payload, id: 1, record_no: 'DATE-TEST', public_token: 'fixture', status: 'sent'}; cards = [data];
          }
        } else throw new Error('Unexpected API: ' + url.pathname);
        await route.fulfill({json: {data}});
      });
      await page.goto('http://127.0.0.1:8090/frontend/index.html');
      assert.equal(await page.locator('#receivedDate, #receivedYear').count(), 0);
      for (const prefix of ['sent']) {
        await page.locator(`#${prefix}Year`).fill('123456');
        assert.equal(await page.locator(`#${prefix}Year`).inputValue(), '1234');
        await page.locator(`#${prefix}Year`).focus();
        await page.keyboard.type('20261031');
        assert.equal(await page.locator(`#${prefix}Date`).inputValue(), '2026-10-31');
        assert.equal(await page.locator(`#${prefix}Month`).inputValue(), '10');
        assert.equal(await page.locator(`#${prefix}Day`).inputValue(), '31');
      }
      await page.locator('#incomingCardReceived').check();
      const today = await page.evaluate(() => {
        const d = new Date(); return [d.getFullYear(), String(d.getMonth() + 1).padStart(2, '0'), String(d.getDate()).padStart(2, '0')].join('-');
      });
      assert.equal(await page.locator('#incomingReceivedAt').inputValue(), today);
      await page.locator('#incomingYear').focus();
      await page.keyboard.type('20261031');
      assert.equal(await page.locator('#incomingYear').inputValue(), '2026');
      assert.equal(await page.locator('#incomingMonth').inputValue(), '10');
      assert.equal(await page.locator('#incomingDay').inputValue(), '31');
      assert.equal(await page.locator('#incomingReceivedAt').inputValue(), '2026-10-31');
      await page.keyboard.type('999');
      assert.equal(await page.locator('#incomingDay').inputValue(), '31');
      await page.locator('#incomingMonth').focus();
      await page.keyboard.type('ab');
      assert.equal(await page.locator('#incomingMonth').inputValue(), '10');
      await page.keyboard.type('02');
      assert.equal(await page.locator('#incomingReceivedAt').inputValue(), '');
      assert.equal(await page.locator('#incomingDay').evaluate(el => el.checkValidity()), false);
      await page.locator('#incomingYear').evaluate(el => {
        const data = new DataTransfer(); data.setData('text', '20240229');
        el.dispatchEvent(new ClipboardEvent('paste', {clipboardData: data, bubbles: true, cancelable: true}));
      });
      assert.equal(await page.locator('#incomingReceivedAt').inputValue(), '2024-02-29');
      await page.locator('#incomingYear').focus(); await page.keyboard.type('2023');
      assert.equal(await page.locator('#incomingReceivedAt').inputValue(), '');
      await page.locator('#incomingMonth').fill('3'); await page.locator('#incomingDay').focus();
      assert.equal(await page.locator('#incomingMonth').inputValue(), '03');
      await page.locator('#incomingToday').click();
      assert.equal(await page.locator('#incomingReceivedAt').inputValue(), today);
      await page.locator('#incomingYear').focus(); await page.keyboard.type('20261031');
      await page.locator('#callSign').fill('TESTDATE'); await page.locator('#address').fill('Test address');
      await page.locator('#cardForm button[type=submit]').click();
      await page.waitForFunction(() => document.getElementById('cardId').value === '1' && document.getElementById('incomingYear').value === '2026');
      assert.equal(payload.incoming_received_at, '2026-10-31');
      assert.equal(payload.sent_date, '2026-10-31');
      assert.equal(Object.hasOwn(payload, 'received_date'), false);
      await page.waitForFunction(() => !document.querySelector('#cardForm button[type=submit]').disabled);
      await page.locator('#incomingCardReceived').uncheck();
      await page.locator('#cardForm button[type=submit]').click();
      await page.waitForFunction(() => !document.querySelector('#cardForm button[type=submit]').disabled);
      assert.equal(payload.incoming_received_at, '2026-10-31');
      await page.locator('#newBtn').click();
      await page.locator('#callSign').fill('NOTRECEIVED'); await page.locator('#address').fill('Test');
      await page.locator('#cardForm button[type=submit]').click();
      await page.waitForFunction(() => !document.querySelector('#cardForm button[type=submit]').disabled);
      assert.equal(payload.incoming_received_at, null);
      assert.equal(Object.hasOwn(payload, 'received_date'), false);
      await page.locator('#incomingCardReceived').check();
      await page.locator('#incomingDateParts').scrollIntoViewIfNeeded();
      assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth));
      const bounds = await page.locator('#incomingDateParts').boundingBox();
      assert.ok(bounds.x >= 0 && bounds.x + bounds.width <= width);
      for (const group of await page.locator('.date-parts').all()) {
        assert.ok(await group.evaluate(el => el.scrollWidth <= el.clientWidth), 'Date controls overflow');
      }
      await page.screenshot({path: path.join(os.tmpdir(), `qsl-date-${width}.png`), fullPage: true});
      await page.evaluate(() => sessionStorage.setItem('qsl_selected_qso', JSON.stringify({id: 9, call: 'TESTQSO', qso_date: '2026-10-01'})));
      await page.reload();
      assert.equal(await page.locator('#sentYear').inputValue(), '');
      assert.equal(await page.locator('#sentDate').inputValue(), '');
      assert.equal(await page.locator('#sentYear').evaluate(el => el.checkValidity()), false);
      assert.deepEqual(errors, []); await page.close();
    }
    console.log('PASS: date segments, default today, continuous typing, paste, digit limits, leap dates, padding, date-only save, disabled-state preservation, desktop/mobile. Mock API.');
  } finally { await browser.close(); }
})().catch(error => {console.error(error); process.exitCode = 1;});
