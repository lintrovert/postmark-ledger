const assert = require('node:assert/strict');
const path = require('node:path'), os = require('node:os');
const {chromium} = require(path.join(process.env.QSL_NODE_MODULES, 'playwright'));
(async () => {
  const browser = await chromium.launch({headless:true,channel:'chrome'});
  try {
    for (const width of [1280,390]) {
      const page = await browser.newPage({viewport:{width,height:900},locale:'zh-CN'});
      const errors = [], queries = [];
      page.on('pageerror', error => errors.push(error.message));
      let releaseSite;
      const ready = new Promise(resolve => { releaseSite = resolve; });
      await page.addInitScript(() => {
        sessionStorage.setItem('qsl_admin_token', 'a'.repeat(32)+'.fixture');
        sessionStorage.setItem('qsl-brand-v1:../backend/api:'+'a'.repeat(32), JSON.stringify({at:Date.now(),site_name:'Cached station',footer:{}}));
      });
      await page.route('**/backend/api/**', async route => {
        const url = new URL(route.request().url());
        if (url.pathname.endsWith('/site.php')) {
          await ready;
          return route.fulfill({json:{data:{site_name:'Current station',wavelog_available:true,requests_available:true,account_login:true,footer:{}}}});
        }
        if (url.pathname.endsWith('/wavelog.php')) {
          queries.push(url.searchParams.get('refresh'));
          return route.fulfill({json:{data:{rows:[{id:1,call:'BG5TEST',qso_date:'2026-11-13 10:20:00',band:'20m',mode:'FT8',receipt_indicators:{paper_image:false,eqsl_image:false,paper_received:true,eqsl_received:false}}],meta:{total:1,total_pages:1,has_more:false}}}});
        }
        throw new Error('Unexpected API: '+url.pathname);
      });
      await page.goto('http://127.0.0.1:8090/frontend/wavelog.html', {waitUntil:'domcontentloaded'});
      assert.equal(await page.locator('[data-site-name]').first().textContent(), 'Cached station');
      assert.equal(await page.evaluate(() => !!window.QSL_FEATURES), false, 'Cached brand cannot grant features');
      releaseSite();
      await page.waitForFunction(() => window.QSL_FEATURES?.site_name === 'Current station');
      assert.equal(await page.locator('[data-site-name]').first().textContent(), 'Current station');
      await page.waitForFunction(() => document.querySelectorAll('#wlRows tr').length === 1);
      await page.locator('#wlRefresh').click();
      await page.waitForFunction(() => !document.getElementById('wlRefresh').disabled);
      assert.deepEqual(queries, [null,'1']);
      const cached = await page.evaluate(() => JSON.parse(sessionStorage.getItem('qsl-brand-v1:../backend/api:'+'a'.repeat(32))));
      assert.deepEqual(Object.keys(cached).sort(), ['at','footer','site_name']);
      assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth));
      assert.deepEqual(errors, []);
      await page.screenshot({path:path.join(os.tmpdir(),`qsl-performance-${width}.png`),fullPage:true});
      await page.close();
    }
    console.log('PASS: cached branding before slow settings, live branding refresh, no cached permissions, manual QSO refresh, desktop/mobile layout and no JavaScript errors. Mock APIs only.');
  } finally { await browser.close(); }
})().catch(error => { console.error(error); process.exitCode = 1; });
