const assert = require('node:assert/strict');
const path = require('node:path');
const os = require('node:os');
const {chromium} = require(process.env.QSL_NODE_MODULES ? path.join(process.env.QSL_NODE_MODULES, 'playwright') : 'playwright');
(async () => {
  const browser = await chromium.launch({headless: true, channel: 'chrome'});
  try {
    for (const width of [1280, 390]) {
      const page = await browser.newPage({viewport: {width, height: 900}});
      const errors = []; page.on('pageerror', error => errors.push(error.message));
      let grid = 'OL78XP'; let writes = 0;
      await page.route('**/backend/api/site.php', route => route.fulfill({json: {data: {site_name: 'QSL Test', account_login: true}}}));
      await page.route('**/backend/api/account.php', async route => {
        if (route.request().method() === 'PUT') {
          const data = route.request().postDataJSON();
          assert.deepEqual(Object.keys(data), ['station_grid']); grid = data.station_grid; writes++;
        }
        await route.fulfill({json: {data: {username: 'testadmin', email: '', station_grid: grid}}});
      });
      await page.goto('http://127.0.0.1:8090/frontend/account.html');
      await page.waitForFunction(() => !document.getElementById('accountFields').disabled);
      assert.equal(await page.locator('#accountUsername').textContent(), 'testadmin');
      assert.equal(await page.locator('#accountEmail').textContent(), '未设置');
      await page.locator('#stationGrid').fill('ZZ00');
      await page.getByRole('button', {name: '保存', exact: true}).click();
      assert.equal(writes, 0);
      for (const value of ['ol78', 'ol78xp', 'ol78xp12']) {
        await page.locator('#stationGrid').fill(value);
        await page.getByRole('button', {name: '保存', exact: true}).click();
        await page.waitForFunction(() => document.getElementById('accountStatus').textContent === '台站位置已保存');
        assert.equal(await page.locator('#stationGrid').inputValue(), value.toUpperCase());
      }
      assert.equal(writes, 3);
      assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth));
      await page.screenshot({path: path.join(os.tmpdir(), `qsl-account-${width}.png`), fullPage: true});
      assert.deepEqual(errors, []);
      await page.unroute('**/backend/api/account.php');
      await page.route('**/backend/api/account.php', route => route.fulfill({status: 401, json: {error: 'Unauthorized'}}));
      await page.reload();
      await page.waitForURL('**/login.html');
      assert.equal(await page.evaluate(() => sessionStorage.getItem('qsl_login_return')), 'account.html');
      await page.close();
    }
    console.log('PASS: account UI desktop/mobile, 4/6/8 grids, validation, save normalization, login redirect. Mock API only; user settings unchanged.');
  } finally { await browser.close(); }
})().catch(error => {console.error(error); process.exitCode = 1;});
