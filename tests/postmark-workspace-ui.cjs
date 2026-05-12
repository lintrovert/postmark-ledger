const assert = require('node:assert/strict');
const path = require('node:path');
const os = require('node:os');
const {chromium} = require(path.join(process.env.QSL_NODE_MODULES, 'playwright'));
const base = 'http://127.0.0.1:8090';
const routes = ['letters','postcards','shipments','received','dispatch','my-pool','address-book','account','notifications',
  'platform','login','register','password-reset','parcel','return-parcel','confirm','recover','install'];

(async () => {
  const browser = await chromium.launch({channel:'chrome', headless:true});
  try {
    for (const width of [1440,320]) {
      const page = await browser.newPage({viewport:{width,height:840}, locale:'zh-CN', reducedMotion:'reduce',colorScheme:width===320?'dark':'light'});
      const errors = [], writes = [];
      page.on('pageerror', e => errors.push(e.message));
      await page.route('**/api/**', async route => {
        const name = new URL(route.request().url()).pathname;
        if (name==='/api/post-offices' && route.request().postDataJSON()?.action==='spb-search') return route.fulfill({json:{data:{rows:[],has_more:false,count:0,complete:false}}});
        if (name==='/api/office-directory' && route.request().method()==='GET') return route.fulfill({json:{data:{can_manage:false}}});
        if (route.request().method() !== 'GET') writes.push(name);
        if (name === '/api/site') return route.fulfill({json:{data:{site_name:'求戳信管理系统',account_login:true}}});
        if (name === '/api/register') return route.fulfill({json:{data:{registration_open:true}}});
        if (name === '/api/letters' && new URL(route.request().url()).searchParams.get('view') === 'list')
          return route.fulfill({json:{data:{rows:[{id:1,letter_no:'PM-1',institution_name:'纪念邮局',requested_postmark:'城市纪念戳',sent_date:'2026-11-17',status:'sent'}],pages:1,page:1,total:1}}});
        if (name === '/api/letters' || name === '/api/letter-images')
          return route.fulfill({json:{data:{rows:[],cards:[],counts:{},pages:1,page:1,total:0}}});
        return route.fulfill({status:503,json:{error:'测试数据暂不可用'}});
      });
      for (const name of routes) {
        await page.goto(base+'/'+name);
        await page.locator('.site-footer[data-v-app]').waitFor({state:'attached'});
        assert(await page.locator('main[data-v-app], main [data-v-app]').count()>=1, name+' business Vue app: '+errors.join(' | '));
        assert.equal(await page.locator('main').count(),1,name+' main landmark');
        if (['letters','postcards','shipments','received','dispatch','my-pool','address-book','account','notifications','platform'].includes(name)) {
          const cover = page.locator('main .ledger-cover');
          await cover.waitFor();
          assert.equal(await cover.locator('h1').innerText(), await page.locator('.app-header').getAttribute('data-heading'));
          assert.equal(await page.locator('h1:visible').count(),1,name+' single page heading');
          assert(await cover.locator('.postal-art').isVisible(),name+' envelope artwork');
        }
        if (name === 'shipments') {
          const tabs=await page.locator('.shipment-toolbar .shipment-tabs').boundingBox();
          const search=await page.locator('#shipmentSearch').boundingBox(), refresh=await page.locator('#shipmentRefresh').boundingBox();
          assert(Math.abs(search.y+search.height-refresh.y-refresh.height)<=1,'寄送搜索与刷新底边对齐');
          assert(width===320 ? tabs.y+tabs.height<=search.y : Math.abs(tabs.y+tabs.height-search.y-search.height)<=1,'状态栏响应式对齐');
          assert.equal(await page.locator('.shipment-batch-panel #shipmentBatchHelp').count(),1);
          assert.equal(await page.locator('.shipment-batch-panel #shipmentSyncStatus').count(),1);
          assert.equal(await page.locator('.shipment-result-panel #shipmentStatus').count(),1);
          assert(await page.locator('.shipment-pagination').isHidden());
        }
        if (name === 'dispatch') {
          assert.equal(await page.locator('.return-panel #returnHeading').count(),1);
          assert.equal(await page.locator('.return-panel #dispatchBatches').count(),1);
        }
        assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1),name+' '+width+' horizontal overflow');
        if (process.env.POSTMARK_UI_CAPTURES) {
          await page.screenshot({path:path.join(process.env.POSTMARK_UI_CAPTURES,name+'-'+width+'.png'),animations:'disabled'});
        }
        const layout = await page.evaluate(() => {
          const box = selector => document.querySelector(selector).getBoundingClientRect();
          const theme = box('#themeToggle'), language = box('#languageToggle');
          const credit = box('.footer-credit'), footer = box('.site-footer');
          return {
            vue:Vue.version, count:document.querySelectorAll('.footer-credit').length,
            href:document.querySelector('.footer-credit a').href,
            adjacent:theme.right <= language.left+1 && language.left-theme.right < 20 && Math.abs(theme.top-language.top) < 2,
            right:innerWidth-language.right <= 64, top:language.top < 48,
            creditRight:footer.right-credit.right < 55 && credit.right <= footer.right+1,
            bottom:footer.bottom >= innerHeight-1 && Math.abs(document.documentElement.scrollHeight-footer.bottom) <= 2
          };
        });
        assert.equal(layout.vue, '3.4.27');
        assert.equal(layout.count, 1);
        assert.equal(layout.href, 'https://www.npcteam.com/');
        for (const key of ['adjacent','right','top','creditRight','bottom']) assert(layout[key], name+' '+width+' '+key);
      }
      await page.goto(base+'/letters');
      if (width===1440) {
        assert.equal(await page.locator('.app-header .site-home-link').isVisible(),false);
        assert.equal(await page.locator('.navigation-brand').isVisible(),true);
      }
      const oldTheme = await page.locator('html').getAttribute('data-theme');
      await page.locator('#themeToggle').click();
      assert.notEqual(await page.locator('html').getAttribute('data-theme'), oldTheme);
      await page.reload();
      assert.notEqual(await page.locator('html').getAttribute('data-theme'), oldTheme);
      await page.locator('#records .record-entry').waitFor();
      assert.equal(await page.locator('.record-entry').evaluate(el => getComputedStyle(el).display), width === 320 ? 'grid' : 'table-row');
      assert(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1));
      await page.screenshot({path:path.join(os.tmpdir(),'postmark-workspace-'+width+'.png'), animations:'disabled'});
      await page.locator('#languageToggle').press('ArrowDown');
      await page.locator('[data-language="en"]').click();
      assert.equal(await page.locator('html').getAttribute('lang'), 'en');
      assert.equal(await page.locator('#languageToggle').getAttribute('aria-expanded'), 'false');
      await page.locator('#newLetter').click();
      const date = page.locator('[name="sent_date"]');
      await date.fill('20260231');
      await date.press('Tab');
      assert.equal(await date.getAttribute('aria-invalid'),'true');
      await date.fill('20260131');
      await date.press('Tab');
      assert.equal(await date.inputValue(),'2026-01-31');
      assert.equal(await date.getAttribute('aria-invalid'), null);
      assert.deepEqual(errors, []);
      assert.deepEqual(writes, []);
      await page.close();
    }
    console.log('PASS: '+routes.length+' routes at 1440/320px; header controls and footer alignment, persistence, language keyboard access, date feedback and read-only opening.');
  } finally { await browser.close(); }
})().catch(error => { console.error(error); process.exitCode=1; });
