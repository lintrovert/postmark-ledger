const assert = require('node:assert/strict');
const path = require('node:path');
const {chromium} = require(process.env.QSL_NODE_MODULES ? path.join(process.env.QSL_NODE_MODULES, 'playwright') : 'playwright');
const base = process.env.QSL_TEST_URL || 'http://127.0.0.1:8090';
if (!['127.0.0.1', 'localhost'].includes(new URL(base).hostname)) throw new Error('Live test is restricted to localhost.');
(async () => {
  const browser = await chromium.launch({headless: true, channel: 'chrome'});
  const context = await browser.newContext(); const created = [];
  try {
    for (const call of ['LABELTESTA', 'LABELTESTB']) {
      const response = await context.request.post(`${base}/backend/api/cards.php`, {data: {call_sign: call, sent_date: '2026-11-04', address: 'Temporary label regression fixture'}});
      assert.equal(response.status(), 201); created.push((await response.json()).data);
    }
    const page = await context.newPage();
    await page.goto(`${base}/frontend/shipments.html`); await page.locator('#shipmentSearch').fill('LABELTEST');
    await page.waitForFunction(() => document.querySelectorAll('#shipmentRows tr').length === 2);
    assert.equal(await page.locator('#shipmentRows .received').count(), 0);
    await page.locator(`#shipmentRows tr[data-card-id="${created[0].id}"] button`).click();
    await page.waitForFunction(() => !document.querySelector('#labelPrint').disabled);
    const link = await page.locator('#labelPrintRoot .qsl-print-label').getAttribute('data-url');
    assert.equal(new URL(link).searchParams.get('token'), created[0].public_token);
    const visitor = await context.newPage(); await visitor.goto(link);
    await visitor.locator('#visitorMessage').fill('Temporary label test'); await visitor.locator('#confirmButton').click();
    await visitor.waitForFunction(() => document.querySelector('#visitorResult').textContent.includes('已确认收件'));
    await page.locator('#labelClose').click(); await page.locator('#shipmentRefresh').click();
    await page.waitForFunction(() => document.querySelectorAll('#shipmentRows .received').length === 1);
    await page.locator('[data-status="sent"]').click(); assert.equal(await page.locator('#shipmentRows tr').count(), 1);
    await page.locator('[data-status="received"]').click(); assert.equal(await page.locator('#shipmentRows tr').count(), 1);
    await page.locator('#shipmentRows a').click();
    await page.waitForFunction(id => document.querySelector('#cardId')?.value === String(id), created[0].id);
    assert.match(await page.locator('#qrImage').getAttribute('src'), /^data:image\/svg\+xml/);
    assert.ok((await page.locator('#recordPrintLink').getAttribute('href')).endsWith(`card=${created[0].id}`));
    console.log('PASS: local MySQL create -> label -> public receipt -> status filter -> editor; test records removed.');
  } finally {
    for (const card of created) {
      const response = await context.request.delete(`${base}/backend/api/cards.php?id=${card.id}`);
      assert.equal(response.ok(), true, 'Fixture cleanup failed');
    }
    await browser.close();
  }
})().catch(error => {console.error(error); process.exit(1);});
