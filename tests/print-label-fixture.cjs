const path = require('node:path');
const fs = require('node:fs');
const os = require('node:os');
const {execFileSync} = require('node:child_process');
const {chromium} = require(process.env.QSL_NODE_MODULES ? path.join(process.env.QSL_NODE_MODULES, 'playwright') : 'playwright');
(async () => {
  const browser = await chromium.launch({headless: true, channel: 'chrome'});
  try {
    const page = await browser.newPage();
    await page.route('**/api/**',r=>r.fulfill({json:{data:{cards:[],counts:{},page:1,pages:1,total:0,mail_enabled:false}}}));
    await page.goto('http://127.0.0.1:8090/shipments');
    await page.locator('#shipmentTestLabel').click(); await page.locator('#labelPreset').selectOption('40x30'); await page.locator('#labelDpi').selectOption('300');
    await page.waitForFunction(() => !document.querySelector('#labelPrint').disabled);
    const out = path.join(os.tmpdir(), 'qsl-label-tests'); fs.mkdirSync(out, {recursive: true});
    const pdf = path.join(out, 'DP30P-40x30-TEST.pdf');
    await page.pdf({path: pdf, preferCSSPageSize: true, printBackground: true, displayHeaderFooter: false});
    const result = JSON.parse(execFileSync(process.env.QSL_PYTHON || 'python', [path.join(__dirname, 'label-pdf.py'), pdf, '40', '30', '300', '1'], {encoding: 'utf8'}));
    await page.addScriptTag({path: path.join(__dirname, 'vendor/jsQR.js')});
    const decoded = await page.evaluate(async data => {
      const img = new Image(); img.src = data; await img.decode();
      const canvas = document.createElement('canvas'); canvas.width = img.width; canvas.height = img.height;
      const ctx = canvas.getContext('2d'); ctx.drawImage(img, 0, 0);
      return jsQR(ctx.getImageData(0, 0, img.width, img.height).data, img.width, img.height)?.data;
    }, 'data:image/png;base64,' + fs.readFileSync(result.images[0]).toString('base64'));
    if (decoded !== 'https://example.com/qsl-print-test?token=' + '0'.repeat(32)) throw new Error('Test QR decoding failed');
    console.log(JSON.stringify({...result, decoded}));
  } finally {await browser.close();}
})().catch(error => {console.error(error); process.exit(1);});
