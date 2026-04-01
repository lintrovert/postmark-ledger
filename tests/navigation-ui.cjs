const assert=require('node:assert/strict'),path=require('node:path'),os=require('node:os');
const {chromium}=require(path.join(process.env.QSL_NODE_MODULES,'playwright'));
(async()=>{
 const browser=await chromium.launch({headless:true,channel:'chrome'});
 try{
  for(const width of [1280,390,320]){
   const page=await browser.newPage({viewport:{width,height:950},locale:'en-GB'}),errors=[];
   let features=true,failSite=false,posts=0;
   page.on('pageerror',e=>errors.push(e.message));
   await page.route('**/*.js*',route=>{
    const name=new URL(route.request().url()).pathname.split('/').pop();
    if(['appearance.js','site.js','i18n.js','i18n-catalog.js','config.js','config.example.js','integration.js','integration-form.js'].includes(name))return route.continue();
    return route.fulfill({contentType:'application/javascript',body:''});
   });
   await page.route('**/backend/api/**',route=>{
    const req=route.request();if(req.method()!=='GET')posts++;
    if(req.url().includes('site.php'))return route.fulfill(failSite?{status:503,json:{error:'Unavailable'}}:{json:{data:{site_name:'Fixture Station',tenant_id:'a'.repeat(32),wavelog_available:features,requests_available:features,mail_enabled:true,account_login:true}}});
    return route.fulfill({json:{data:{mode:'own',configured:true,is_admin:true}}});
   });
   await page.goto('http://127.0.0.1:8090/frontend/integration.html');
   await page.waitForFunction(()=>!!window.QSL_FEATURES);
   if(width<1101){
    assert.equal(await page.locator('#siteNavigation').isVisible(),false);
    await page.locator('#navigationToggle').click();assert.equal(await page.locator('#navigationToggle').getAttribute('aria-expanded'),'true');
    await page.keyboard.press('Escape');assert.equal(await page.locator('#siteNavigation').isVisible(),false);
    await page.locator('#navigationToggle').click();
   }
   assert.equal(await page.locator('#languageOptions [aria-checked="true"]').getAttribute('data-language'),'en');
   await page.locator('#languageToggle').focus();await page.keyboard.press('ArrowDown');
   await page.keyboard.press('End');assert.equal(await page.locator('[data-language="ru"]').evaluate(el=>el===document.activeElement),true);
   await page.keyboard.press('ArrowDown');assert.equal(await page.locator('[data-language="zh"]').evaluate(el=>el===document.activeElement),true);
   await page.keyboard.press('Home');await page.keyboard.press('Escape');
   assert.equal(await page.locator('#languageOptions').isVisible(),false);
   await page.locator('#languageToggle').click();await page.keyboard.press('Tab');
   assert.equal(await page.locator('#languageOptions').isVisible(),false);
   await page.locator('[name=wl_mode]').selectOption('own');
   await page.locator('[name=wl_site_url]').fill('https://draft.example.test');
   const count=await page.locator('#siteNavigation .navigation-group a').count();assert.equal(count,10);
   assert.equal(await page.locator('#siteNavigation .navigation-brand').getAttribute('href'),'index.html');
   for(const language of ['zh','en','ja','fr','ru','zh']){
    await page.locator('#languageToggle').click();await page.locator(`[data-language="${language}"]`).click();
    assert.equal(await page.locator('#languageOptions').isVisible(),false);
    assert.equal(await page.evaluate(()=>QslI18n.language),language);
    assert.equal(await page.locator('[name=wl_site_url]').inputValue(),'https://draft.example.test');
    assert.equal(await page.locator('#siteNavigation a[href="shipments.html"]').textContent(),await page.evaluate(()=>QslI18n.t('卡片寄送')));
    assert.ok(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth),'No viewport overflow');
    assert.ok(await page.locator('#siteNavigation a:visible').evaluateAll(links=>links.every(a=>a.scrollWidth<=a.clientWidth+1)),'Labels fit');
    if(language==='ru'&&width===390)await page.screenshot({path:path.join(os.tmpdir(),'qsl-navigation-ru.png'),fullPage:true});
   }
   await page.screenshot({path:path.join(os.tmpdir(),`qsl-navigation-${width}.png`),fullPage:true});
   for(const name of ['index','shipments','received','wavelog','eqsl','qso-receipt','account','notifications','platform']){
    await page.goto(`http://127.0.0.1:8090/frontend/${name}.html`);await page.waitForFunction(()=>!!window.QSL_FEATURES);
    if(width<1101)await page.locator('#navigationToggle').click();
    assert.equal(await page.locator('#siteNavigation').count(),1);
    assert.equal(await page.locator('#siteNavigation .navigation-group a').count(),10);
    assert.equal(await page.locator('#siteNavigation [aria-current="page"]').getAttribute('href'),(name==='qso-receipt'?'wavelog':name)+'.html');
    assert.equal(await page.locator('#languageOptions [aria-checked="true"]').getAttribute('data-language'),'zh');
    const request=page.locator('#siteNavigation a[href^="request.html"]');
    assert.equal(await request.getAttribute('href'),'request.html?tenant='+'a'.repeat(32));
    assert.equal(await request.getAttribute('target'),null,'Keep sessionStorage login in the current tab');
    if(name==='index'){assert.equal(await page.locator('#newBtn').count(),1);assert.equal(await page.locator('#refreshBtn').count(),1);}
    if(name==='shipments'){
     await page.emulateMedia({media:'print'});
     assert.equal(await page.locator('#siteNavigation').isVisible(),false,'Navigation must not appear on labels');
     await page.emulateMedia({media:'screen'});
    }
   }
   features=false;await page.goto('http://127.0.0.1:8090/frontend/integration.html');await page.waitForFunction(()=>!!window.QSL_FEATURES);
   assert.equal(await page.locator('#siteNavigation [data-requires]:visible').count(),0);
   failSite=true;await page.reload();await page.locator('#languageToggle').click();await page.locator('[data-language="fr"]').click();
   assert.equal(await page.locator('#siteNavigation [data-requires]:visible').count(),0);
   failSite=false;
   for(const name of ['request','confirm','login','register']){
    await page.goto(`http://127.0.0.1:8090/frontend/${name}.html`);await page.waitForFunction(()=>!!window.QSL_FEATURES);
    assert.equal(await page.locator('#siteNavigation').count(),0);
    assert.equal(await page.locator('#languageToggle').count(),name==='request'?0:1);
    assert.equal(await page.locator('.header-actions button').count(),0,'No admin controls on public pages');
    if(name==='request')assert.equal(await page.locator('#pageLanguage').count(),1);
    assert.ok(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth));
   }
   assert.equal(posts,0,'Language and navigation must not save or send mail');assert.deepEqual(errors,[]);await page.close();
  }
  console.log('PASS: unified navigation across 10 admin pages; 5 languages, 1280/390/320px, draft preservation, tenant links, feature gating, site failure, public separation and no POST. Business scripts isolated except integration.');
 }finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
