const assert = require('node:assert/strict');
const path = require('node:path');
const os = require('node:os');
const {chromium} = require(path.join(process.env.QSL_NODE_MODULES, 'playwright'));
const cards = Array.from({length: 63}, (_, i) => ({
  id: i + 1, record_no: `QSL-20261113-${String(i + 1).padStart(8, '0')}`, call_sign: i === 0 ? 'BG5JOE/PORTABLE' : `TEST${64 - i}`,
  created_at: '2026-11-13 12:30:00', sent_date: '2026-11-13', received_date: i % 2 ? null : '2026-11-13',
  status: i % 2 ? 'sent' : 'received', incoming_card_received: i % 2 ? 0 : 1,
  incoming_received_at: '2026-11-13 00:00:00', public_token: (i + 1).toString(16).padStart(32, '0'), address: 'Fixture address'
}));
(async () => {
  const browser = await chromium.launch({headless: true, channel: 'chrome'});
  try {
    for (const width of [1440, 1100, 768, 390, 320]) {
      const page = await browser.newPage({viewport: {width, height: 900}, locale: 'zh-CN'});
      const errors = [], writes = []; let fail = false, delay = false, release, data = cards;
      page.on('pageerror', e => errors.push(e.message));
      await page.route('**/backend/api/**', async route => {
        if (route.request().method() !== 'GET') writes.push(route.request().url());
        if (route.request().url().includes('shipments.php')) {
          if (delay) await new Promise(resolve => {release = resolve;});
          return route.fulfill(fail ? {status: 503, json: {error: 'Fixture database unavailable'}} : {json: {data}});
        }
        return route.fulfill({json: {data: {site_name: 'QSL Station', return_address: ''}}});
      });
      await page.goto('http://127.0.0.1:8090/frontend/shipments.html');
      await page.waitForFunction(() => document.getElementById('countAll').textContent === '63');
      assert.equal(await page.locator('#shipmentFilters').isVisible(), false);
      assert.equal(await page.locator('#shipmentRows tr').count(), 25);
      await page.locator('#selectFiltered').click();
      assert.equal(await page.locator('#selectedCount').textContent(), '63');
      assert.match(await page.locator('#shipmentSelection').textContent(), /其他页 38 张/);
      assert.equal(await page.locator('#selectFiltered').isDisabled(), true);
      await page.locator('#clearSelected').click();
      await page.locator('#selectAll').check();
      assert.equal(await page.locator('.is-selected').count(), 25);
      await page.locator('#shipmentNext').click();
      assert.match(await page.locator('#shipmentSelection').textContent(), /其他页 25 张/);
      await page.locator('#shipmentRows input').first().check();
      assert.equal(await page.locator('#selectAll').evaluate(el => el.indeterminate), true);
      assert.equal(await page.locator('#selectedCount').textContent(), '26');
      await page.locator('#shipmentPageSize').selectOption('50');
      assert.equal(await page.locator('#shipmentRows tr').count(), 50);
      assert.equal(await page.locator('.is-selected').count(), 26);
      await page.locator('#clearSelected').click();
      assert.equal(await page.locator('#selectedCount').textContent(), '0');
      assert.equal(await page.locator('#printSelected').isDisabled(), true);
      await page.locator('#shipmentPageSize').selectOption('100');
      assert.equal(await page.locator('#shipmentRows tr').count(), 63);
      await page.locator('#shipmentPageSize').selectOption('25');
      await page.locator('#shipmentFilterPanel summary').click();
      await page.locator('#shipmentIncoming').selectOption('1');
      assert.equal(await page.locator('#shipmentFilterCount').textContent(), '(1)');
      await page.locator('#shipmentFilterPanel summary').click();
      assert.equal(await page.locator('#shipmentFilterCount').textContent(), '(1)');
      await page.locator('#shipmentFilterPanel summary').click();await page.locator('#shipmentReset').click();
      await page.locator('#shipmentFilterPanel summary').click();
      await page.locator('#shipmentSearch').fill('TEST6');
      await page.locator('#shipmentFilterPanel summary').click();
      await page.locator('#shipmentSort').selectOption('call_asc');
      await page.locator('#shipmentFilterPanel summary').click();
      await page.locator('#selectFiltered').click();
      const orderedCalls = await page.locator('#shipmentRows td:nth-child(2) strong').allTextContents();
      await page.locator('#printSelected').click();
      await page.waitForFunction(() => !document.getElementById('labelPrint').disabled);
      assert.deepEqual(await page.locator('#labelPrintRoot .label-call').allTextContents(), orderedCalls, 'Batch print follows displayed sort order');
      await page.locator('#labelClose').click();
      await page.locator('#shipmentSearch').fill('BG5JOE');
      await page.locator('#shipmentRows input').check();
      for (const theme of ['light', 'dark']) {
        if (await page.locator('html').getAttribute('data-theme') !== theme) await page.locator('#themeToggle').click();
        for (const lang of ['zh', 'ru']) {
          await page.locator('#languageToggle').click();await page.locator(`[data-language="${lang}"]`).click();
          assert.equal(await page.locator('#shipmentRows tr').count(), 1);
          assert.equal(await page.locator('#selectedCount').textContent(), '1');
          assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth));
          if (width <= 540) {
            assert.ok((await page.locator('#shipmentExportScope').boundingBox()).width >= 180, 'Export scope has readable width');
            assert.ok(await page.locator('.shipment-results').evaluate(el => el.scrollWidth <= el.clientWidth + 1));
            const identity = await page.locator('#shipmentRows td:nth-child(2) strong').boundingBox();
            const status = await page.locator('#shipmentRows .badge').boundingBox();
            assert.ok(identity.x + identity.width <= status.x + 1, 'Callsign and status do not overlap');
          }
          await page.evaluate(() => scrollTo(0, 0));
          await page.screenshot({path: path.join(os.tmpdir(), `qsl-shipment-layout-${width}-${theme}-${lang}.png`), fullPage: true});
        }
      }
      await page.locator('#languageToggle').click();await page.locator('[data-language="zh"]').click();
      await page.locator('#printSelected').click();
      await page.waitForFunction(() => !document.getElementById('labelPrint').disabled);
      assert.equal(await page.locator('#labelPrintRoot .qsl-print-label').count(), 1);
      await page.locator('#labelClose').click();
      data = Array.from({length: 103}, (_, i) => ({...cards[i % cards.length], id: i + 1, record_no: `BATCH-${i + 1}`}));
      await page.locator('#shipmentSearch').fill('');await page.locator('#shipmentRefresh').click();
      await page.waitForFunction(() => document.getElementById('countAll').textContent === '103');
      await page.locator('#selectFiltered').click();
      assert.equal(await page.locator('#selectedCount').textContent(), '103');
      assert.equal(await page.locator('#printSelected').isDisabled(), true);
      assert.match(await page.locator('#shipmentBatchLimit').textContent(), /103.*100/);
      await page.locator('#shipmentExportScope').selectOption('selected');
      assert.equal(await page.locator('#shipmentExport').isDisabled(), false);
      await page.locator('#clearSelected').click();
      assert.equal(await page.locator('#shipmentBatchLimit').isVisible(), false);
      data = cards;await page.locator('#shipmentRefresh').click();
      await page.waitForFunction(() => document.getElementById('countAll').textContent === '63');
      await page.locator('#shipmentSearch').fill('BG5');await page.locator('#selectFiltered').click();
      delay = true;
      await page.locator('#shipmentRefresh').click();
      await page.waitForFunction(() => document.querySelector('.shipment-table').getAttribute('aria-busy') === 'true');
      assert.equal(await page.locator('#printSelected').isDisabled(), true);
      assert.equal(await page.locator('#shipmentExport').isDisabled(), true);
      assert.equal(await page.locator('#shipmentRows button').isDisabled(), true);
      await page.locator('#shipmentSearch').fill('TEST');
      assert.equal(await page.locator('#shipmentStatus').textContent(), '正在读取');
      while (!release) await new Promise(resolve => setTimeout(resolve, 10));
      fail = true; delay = false; release();
      await page.waitForFunction(() => document.getElementById('shipmentStatus').textContent.includes('Fixture database'));
      await page.locator('#shipmentSearch').fill('BG5');
      assert.match(await page.locator('#shipmentStatus').textContent(), /Fixture database/);
      fail = false;await page.locator('#shipmentRefresh').click();
      await page.waitForFunction(() => document.querySelectorAll('#shipmentRows tr').length === 1);
      assert.equal(await page.locator('#shipmentStatus').textContent(), '');
      assert.equal(await page.locator('#selectedCount').textContent(), '0');
      await page.emulateMedia({media: 'print'});
      assert.equal(await page.locator('.shipment-batch-bar').isVisible(), false);
      assert.deepEqual(writes, []);assert.deepEqual(errors, []);await page.close();
    }
    console.log('PASS: shipment responsive layout at 1440/1100/768/390/320, light/dark, Chinese/Russian, select all matching pages, 100-card print limit without blocking export, print sort order, cross-page selections, 25/50/100 paging, filter summary, loading locks, error persistence/retry, print preview and print exclusions. Mock APIs only; no mail or physical printing.');
  } finally {await browser.close();}
})().catch(error => {console.error(error);process.exitCode = 1;});
