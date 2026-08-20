const fixturePassword = require('./fixture-password.cjs');
const assert=require('node:assert/strict'),path=require('node:path'),os=require('node:os');
const {chromium}=require(path.join(process.env.QSL_NODE_MODULES,'playwright'));
(async()=>{
 const browser=await chromium.launch({headless:true,channel:'chrome'});
 try{
  for(const width of [1280,390,320]){
   const page=await browser.newPage({viewport:{width,height:900},locale:'zh-CN'}),errors=[];
   let release;
   page.on('pageerror',e=>errors.push(e.message));
   await page.route('**/api/**',async route=>{
    if(route.request().method()==='GET')return route.fulfill({json:{data:{site_name:'求戳信管理系统'}}});
    assert.ok(route.request().url().endsWith('/auth'));
    assert.deepEqual(route.request().postDataJSON(),{username:'FixtureUser',password:fixturePassword('login'),remember_browser:false});
    await new Promise(resolve=>{release=resolve;});
    return route.fulfill({status:401,json:{error:'账号或密码错误。'}});
   });
   await page.goto('http://127.0.0.1:8090/login');await page.waitForFunction(()=>!!window.QSL_FEATURES);
   await page.screenshot({path:path.join(os.tmpdir(),`qsl-login-${width}.png`),fullPage:true});
   assert.equal(await page.locator('#siteNavigation').count(),0);
   assert.ok(await page.locator('img').evaluateAll(images=>images.every(img=>img.complete&&img.naturalWidth>0)));
   await page.locator('#username').fill('FixtureUser');await page.locator('#password').fill(fixturePassword('login'));
   for(const lang of ['en','ja','fr','ru','zh']){
    await page.locator('#languageToggle').click();await page.locator(`[data-language="${lang}"]`).click();
    assert.equal(await page.locator('#username').inputValue(),'FixtureUser');assert.equal(await page.locator('#password').inputValue(),fixturePassword('login'));
    assert.ok(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth));
    assert.ok(await page.locator('.login-content').evaluate(el=>el.scrollWidth<=el.clientWidth));
   }
   await page.locator('#password').press('Enter');
   await page.waitForFunction(()=>document.getElementById('loginForm').getAttribute('aria-busy')==='true');
   assert.ok(await page.locator('.login-submit').isDisabled());
   for(let i=0;i<100&&!release;i++)await new Promise(r=>setTimeout(r,10));assert.ok(release);release();
   await page.waitForFunction(()=>document.getElementById('loginError').textContent.length>0);
   assert.equal(await page.locator('#loginForm').getAttribute('aria-busy'),'false');assert.equal(await page.locator('.login-submit').isDisabled(),false);
   assert.equal(await page.locator('#loginError').textContent(),'账号或密码错误。');
   assert.ok(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth));
   await page.evaluate(()=>QslI18n.setLanguage('en'));
   await page.getByText('Incorrect username or password.',{exact:true}).waitFor();
   await page.evaluate(()=>QslI18n.setLanguage('zh'));
   await page.screenshot({path:path.join(os.tmpdir(),`qsl-login-error-${width}.png`),fullPage:true});
   await page.evaluate(()=>sessionStorage.setItem('qsl_password_changed','1'));await page.reload();
   assert.ok(await page.locator('.login-notice').isVisible());
   await page.locator('[data-site-name]').evaluate(el=>el.textContent='VeryLongStationNameWithoutAnySpaces'.repeat(3));
   assert.ok(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth));
   assert.ok(await page.evaluate(()=>{const a=document.querySelector('.login-brand').getBoundingClientRect(),b=document.querySelector('#languageToggle').getBoundingClientRect();return a.right<=b.left;}));
   assert.deepEqual(errors,[]);await page.close();
  }
  console.log('PASS: login desktop/390/320px, five languages, assets, keyboard submit, busy/error recovery, password-change notice, long brand, input preservation. Mock API only.');
 }finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
