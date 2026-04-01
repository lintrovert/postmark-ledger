const assert = require('node:assert/strict');
const path = require('node:path');
const fs = require('node:fs');
const os = require('node:os');
const {execFileSync} = require('node:child_process');
const {chromium} = require(process.env.QSL_NODE_MODULES ? path.join(process.env.QSL_NODE_MODULES, 'playwright') : 'playwright');
const python = process.env.QSL_PYTHON || 'python';
const base = process.env.QSL_TEST_URL || 'http://127.0.0.1:8090';
const out = path.join(os.tmpdir(), 'qsl-label-tests');
fs.mkdirSync(out, {recursive: true});
const cards = Array.from({length: 28}, (_, i) => ({id: i + 1, record_no: `QSL-20261104-${String(i + 1).padStart(8, '0')}`, call_sign: i === 0 ? 'BG5JOE' : `TEST${i}`, public_token: (i + 1).toString(16).padStart(32, '0'), created_at: '2026-10-30 12:34:56', sent_date: '2026-11-01', received_date: i % 3 === 0 ? '2026-11-02' : null, status: i % 3 === 0 ? 'received' : 'sent', incoming_card_received: true}));
let pdfCases = 0;
(async () => {
  const browser = await chromium.launch({headless: true, channel: 'chrome'});
  try {
    const page = await browser.newPage({viewport: {width: 1280, height: 1000}});
    if(process.env.QSL_TEST_THEME==='dark')await page.addInitScript(()=>localStorage.setItem('qsl_theme','dark'));
    const errors = [], writes = [], thirdParty = [];
    page.on('pageerror', e => errors.push(e.message));
    page.on('request', r => {if (!r.url().startsWith(base) && !r.url().startsWith('data:')) thirdParty.push(r.url());});
    await page.route('**/backend/api/**', async route => {
      if (route.request().method() !== 'GET') writes.push(route.request().url());
      const data = route.request().url().includes('site.php') ? {site_name: 'QSL Test', account_login: false} : cards;
      await route.fulfill({json: {data}});
    });
    await page.goto(`${base}/frontend/shipments.html`);
    await page.waitForFunction(() => document.querySelector('#countAll').textContent === '28');
    assert.equal(await page.locator('#shipmentRows tr').count(), 25);
    assert.equal(await page.locator('#countReceived').textContent(), '10');
    await page.locator('[data-status="sent"]').click();
    assert.equal(await page.locator('#shipmentRows tr').count(), 18);
    assert.equal(await page.locator('#shipmentRows .received').count(), 0);
    await page.locator('[data-status="received"]').click();
    assert.equal(await page.locator('#shipmentRows tr').count(), 10);
    await page.locator('[data-status=""]').click();
    await page.locator('#shipmentNext').click(); assert.equal(await page.locator('#shipmentRows tr').count(), 3);
    await page.locator('#shipmentSearch').fill('bg5'); assert.equal(await page.locator('#shipmentRows tr').count(), 1);
    await page.locator('#shipmentSearch').fill('%'); assert.equal(await page.locator('#shipmentRows tr').count(), 0);
    await page.locator('#shipmentSearch').fill('BG5JOE');
    await page.locator('#shipmentRows button').click();
    await page.waitForFunction(() => !document.querySelector('#labelPrint').disabled || document.querySelector('#labelError').textContent);
    await page.addScriptTag({path: path.join(__dirname, 'vendor/jsQR.js')});
    async function valid() {
      assert.equal(await page.locator('#labelError').textContent(), '', 'Label layout error');
      assert.equal(await page.locator('#labelPrint').isEnabled(), true);
      const violations = await page.locator('#labelPreview .qsl-print-label').evaluate(label => {
        const result = [], outer = label.getBoundingClientRect();
        const info = label.querySelector('.label-info').getBoundingClientRect();
        const qr = label.querySelector('.label-qr').getBoundingClientRect();
        const inside = (r, box) => r.left >= box.left - 1 && r.top >= box.top - 1 && r.right <= box.right + 1 && r.bottom <= box.bottom + 1;
        for (const child of label.querySelectorAll('*')) {
          const r = child.getBoundingClientRect();
          if (!inside(r, outer)) result.push('outside label:' + child.className);
          if (child.childNodes.length && child.firstChild.nodeType === Node.TEXT_NODE) {
            const range = document.createRange(); range.selectNodeContents(child);
            for (const rect of range.getClientRects()) if (!inside(rect, info)) result.push({type: 'text overflow:' + child.className, rect: rect.toJSON(), info: info.toJSON()});
          }
        }
        if (Math.min(qr.right, info.right) > Math.max(qr.left, info.left) + 1 && Math.min(qr.bottom, info.bottom) > Math.max(qr.top, info.top) + 1) result.push('qr/text overlap');
        if (Number(label.dataset.moduleDots) < 3) result.push('tiny modules');
        return result;
      });
      assert.deepEqual(violations, []);
      assert.match(await page.locator('#labelPreview').textContent(), /2026-10-30.*12:34:56/s);
    }
    async function pdf(name, width, height, dpi, expected) {
      console.log('Checking', name);
      await valid();
      const file = path.join(out, name + '.pdf');
      const before = await page.locator('#labelPrintRoot .label-info').evaluateAll(nodes => nodes.map(n => n.style.cssText));
      await page.pdf({path: file, preferCSSPageSize: true, printBackground: true, displayHeaderFooter: false});
      assert.deepEqual(await page.locator('#labelPrintRoot .label-info').evaluateAll(nodes => nodes.map(n => n.style.cssText)), before, 'Printing must preserve validated layout');
      const result = JSON.parse(execFileSync(python, [path.join(__dirname, 'label-pdf.py'), file, String(width), String(height), String(dpi), String(expected.length)], {encoding: 'utf8'}));
      for (let i = 0; i < result.images.length; i++) {
        const data = 'data:image/png;base64,' + fs.readFileSync(result.images[i]).toString('base64');
        const decoded = await page.evaluate(async data => {
          const img = new Image(); img.src = data; await img.decode();
          const canvas = document.createElement('canvas'); canvas.width = img.width; canvas.height = img.height;
          const ctx = canvas.getContext('2d'); ctx.drawImage(img, 0, 0);
          return jsQR(ctx.getImageData(0, 0, img.width, img.height).data, img.width, img.height)?.data;
        }, data);
        assert.equal(decoded, expected[i], `Decode ${name} page ${i + 1}`);
        const card = cards.find(card => new URL(expected[i]).searchParams.get('token') === card.public_token);
        assert.ok(result.texts[i].replace(/\s/g, '').includes(card.record_no), `ID text ${name}`);
        assert.ok(result.texts[i].includes('2026-10-30') && result.texts[i].includes('12:34:56'), `Timestamp ${name}`);
      }
      pdfCases++;
    }
    const link = await page.locator('#labelPrintRoot .qsl-print-label').first().getAttribute('data-url');
    for (const dpi of [203, 300]) {
      await page.locator('#labelDpi').selectOption(String(dpi));
      for (const [w, h] of [[40, 30], [50, 30], [60, 40], [60, 80]]) {
        await page.locator('#labelPreset').selectOption(`${w}x${h}`);
        await pdf(`${w}x${h}-${dpi}`, w, h, dpi, [link]);
      }
    }
    await page.locator('#labelPreset').selectOption('custom');
    for (const [w, h] of [[45.5, 35.5], [80, 40], [40, 80], [150, 200]]) {
      await page.locator('#labelWidth').fill(String(w)); await page.locator('#labelHeight').fill(String(h));
      await pdf(`${w}x${h}-300`, w, h, 300, [link]);
    }
    for (const [w, h] of [[20, 20], [0, 30], [151, 30], [50, 201], [40.55, 30]]) {
      await page.locator('#labelWidth').fill(String(w)); await page.locator('#labelHeight').fill(String(h));
      assert.equal(await page.locator('#labelPrint').isDisabled(), true);
      assert.equal(await page.locator('#labelPrintRoot .qsl-print-label').count(), 0);
      assert.notEqual(await page.locator('#labelError').textContent(), '');
    }
    await page.locator('#labelPreset').selectOption('50x30');
    for (const dpi of [203, 300]) {
      await page.locator('#labelDpi').selectOption(String(dpi));
      for (const preset of ['40x30', '50x30', '60x40', '60x80']) {
        await page.locator('#labelPreset').selectOption(preset);
        for (const offset of [-1.5, 1.5]) {
          await page.locator('#labelOffsetX').fill(String(offset)); await page.locator('#labelOffsetY').fill(String(offset));
          const [w, h] = preset.split('x').map(Number);
          await pdf(`${preset}-${dpi}-offset${offset}`, w, h, dpi, [link]);
        }
        await page.locator('#labelOffsetX').fill('0'); await page.locator('#labelOffsetY').fill('0');
      }
    }
    await page.locator('#labelPreset').selectOption('50x30');
    const beforeOffset = await page.locator('#labelPreview .label-qr').boundingBox();
    await page.locator('#labelOffsetX').fill('1'); await page.locator('#labelOffsetY').fill('-1');
    const afterOffset = await page.locator('#labelPreview .label-qr').boundingBox();
    assert.ok(beforeOffset, 'Initial QR preview missing: ' + await page.locator('#labelError').textContent());
    assert.ok(afterOffset, 'Offset QR preview missing: ' + await page.locator('#labelError').textContent());
    assert.ok(Math.abs(afterOffset.x - beforeOffset.x - 2 * 96 / 25.4) < .1);
    assert.ok(Math.abs(afterOffset.y - beforeOffset.y + 2 * 96 / 25.4) < .1);
    await page.reload();
    await page.locator('#shipmentSearch').fill('BG5JOE'); await page.locator('#shipmentRows button').click();
    await page.waitForFunction(() => !document.querySelector('#labelPrint').disabled);
    assert.equal(await page.locator('#labelOffsetX').inputValue(), '1'); assert.equal(await page.locator('#labelOffsetY').inputValue(), '-1');
    await page.addScriptTag({path: path.join(__dirname, 'vendor/jsQR.js')});
    for (const value of ['20', '-20', '21', '0.15', '']) {
      await page.locator('#labelOffsetX').fill(value); assert.equal(await page.locator('#labelPrint').isDisabled(), true);
      assert.equal(await page.locator('#labelPrintRoot .qsl-print-label').count(), 0);
    }
    await page.locator('#labelOffsetX').fill('0'); await page.locator('#labelOffsetY').fill('0');
    await page.evaluate(() => {window.printCalls = 0; window.print = () => window.printCalls++;});
    await page.locator('#labelPrint').click(); assert.equal(await page.evaluate(() => window.printCalls), 1);
    await page.locator('#labelClose').click();
    await page.locator('#shipmentSearch').fill('');
    await page.locator('#shipmentRows input[type=checkbox]').nth(0).check();
    await page.locator('#shipmentRows input[type=checkbox]').nth(1).check();
    await page.locator('#printSelected').click();
    await page.locator('#labelCopies').fill('2');
    const links = await page.locator('#labelPrintRoot .qsl-print-label').evaluateAll(labels => labels.map(l => l.dataset.url));
    assert.equal(links.length, 4);
    await pdf('batch-two-copies', 50, 30, 300, links);
    await page.locator('#labelNext').click(); assert.equal(await page.locator('#labelCounter').textContent(), '2 / 2');
    await page.locator('#labelCopies').fill('21'); assert.equal(await page.locator('#labelPrint').isDisabled(), true);
    await page.locator('#labelCopies').fill('1');
    for (const width of [1280, 390, 320]) {
      await page.setViewportSize({width, height: 900}); await valid();
      assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), true, `viewport ${width}`);
      await page.screenshot({path: path.join(out, `dialog-${width}.png`), fullPage: true});
    }
    await page.locator('#labelClose').click();
    await page.goto(`${base}/frontend/shipments.html?card=1`);
    await page.waitForFunction(() => document.querySelector('#labelDialog').open && !document.querySelector('#labelPrint').disabled);
    await page.locator('#labelClose').click();
    assert.equal(await page.locator('#labelPrintRoot .qsl-print-label').count(), 0);
    await page.locator('#selectAll').check();
    assert.equal(await page.locator('#selectedCount').textContent(), '25');
    await page.locator('#printSelected').click(); await page.locator('#labelCopies').fill('9');
    assert.equal(await page.locator('#labelPrint').isDisabled(), true);
    assert.match(await page.locator('#labelError').textContent(), /200/);
    await page.locator('#labelCopies').fill('1'); await page.locator('#labelClose').click();
    const originalPublicPage = await page.evaluate(() => QSL_CONFIG.publicPage);
    const edgeCases = await page.evaluate(card => {
      const host = document.querySelector('#labelMeasure'), results = [];
      const check = (name, action, shouldThrow) => {
        let threw = false; try {action();} catch {threw = true;} finally {host.replaceChildren();}
        results.push({name, ok: threw === shouldThrow});
      };
      check('invalid token', () => QslQr.url({...card, public_token: 'bad'}), true);
      QSL_CONFIG.publicPage = 'javascript:alert(1)'; check('unsafe scheme', () => QslQr.url(card), true);
      QSL_CONFIG.publicPage = 'https://user:password@example.com/confirm'; check('credentials', () => QslQr.url(card), true);
      QSL_CONFIG.publicPage = 'https://qsl.example.com/confirm.html?lang=zh#ignored';
      const url = QslQr.url(card); results.push({name: 'query and fragment', ok: url.includes('lang=zh&token=') && !url.includes('#')});
      check('long identity', () => QslLabel.create({...card, call_sign: 'A'.repeat(32), record_no: 'Z'.repeat(32)}, {width: 60, height: 80, dpi: 203}, host), false);
      check('missing time', () => QslLabel.create({...card, created_at: ''}, {width: 60, height: 80, dpi: 203}, host), true);
      QSL_CONFIG.publicPage = 'https://qsl.example.com/' + 'a'.repeat(900);
      check('dense QR too small', () => QslLabel.create(card, {width: 40, height: 30, dpi: 203}, host), true);
      return results;
    }, cards[0]);
    assert.deepEqual(edgeCases.filter(c => !c.ok), []);
    await page.evaluate(value => {QSL_CONFIG.publicPage = value;}, originalPublicPage);
    await page.route('**/backend/api/shipments.php*', route => route.fulfill({status: 500, json: {error: 'Fixture unavailable'}}));
    await page.locator('#shipmentRefresh').click();
    await page.waitForFunction(() => document.querySelector('#shipmentStatus').textContent === 'Fixture unavailable');
    assert.equal(await page.locator('#shipmentRows tr').count(), 0);
    await page.route('**/backend/api/shipments.php*', route => route.fulfill({status: 401, json: {error: 'Login required'}}));
    await page.route('**/backend/api/site.php', route => route.fulfill({json: {data: {site_name: 'Test', account_login: true}}}));
    await page.goto(`${base}/frontend/shipments.html?card=1`); await page.waitForURL('**/login.html');
    assert.equal(await page.evaluate(() => sessionStorage.getItem('qsl_login_return')), 'shipments.html');
    assert.equal(await page.evaluate(() => sessionStorage.getItem('qsl_print_card')), '1');
    assert.deepEqual(errors, []); assert.deepEqual(writes, []); assert.deepEqual(thirdParty, []);
    console.log(JSON.stringify({ok: true, pdfCases, output: out, viewportWidths: [1280, 390, 320]}));
  } finally {await browser.close();}
})().catch(error => {console.error(error); process.exit(1);});
