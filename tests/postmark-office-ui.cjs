const assert = require('node:assert/strict');
const path = require('node:path');
const {chromium} = require(process.env.QSL_NODE_MODULES ? path.join(process.env.QSL_NODE_MODULES,'playwright') : 'playwright');

(async () => {
  const browser = await chromium.launch({channel:'chrome'});
  try {
    for (const width of [1280,390]) {
      const page = await browser.newPage({viewport:{width,height:850}});
      await page.addInitScript(() => sessionStorage.setItem('qsl_admin_token', 'ui-fixture'));
      const row = {id:'office-example',name:'示例邮局',region:'示例市',address:'示例路',postal_code:'012345',revision:0};
      await page.route('**/api/**', async route => {
        const url = new URL(route.request().url());
        let data = {};
        if (url.pathname.endsWith('/post-offices')) data = {rows:[row],count:1,matched:1,has_more:false};
        if (url.pathname.endsWith('/office-directory')) data = url.searchParams.has('downloaded') ? {path:[{scope:'all',name:'全国'}],children:[]} : {can_manage:true};
        if (url.pathname.endsWith('/site')) data = {authenticated:true,installed:true};
        await route.fulfill({json:{data}});
      });
      await page.goto(new URL('/address-book',process.env.POSTMARK_TEST_URL || 'http://127.0.0.1:8090').href);
      await page.locator('.catalog-search input').fill('012345');
      await page.getByText(row.name,{exact:true}).waitFor();
      await page.getByRole('button',{name:'修改地址'}).click();
      assert.equal(await page.locator('input[pattern]').inputValue(),'012345');
      await page.getByRole('button',{name:'取消',exact:true}).click();
      await page.close();
    }
  } finally { await browser.close(); }
})().catch(error=>{console.error(error.message);process.exitCode=1;});
