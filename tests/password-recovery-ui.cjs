const fixturePassword = require('./fixture-password.cjs');
const assert=require('node:assert/strict'),path=require('node:path'),os=require('node:os');
const {chromium}=require(path.join(process.env.QSL_NODE_MODULES,'playwright'));
(async()=>{
 const browser=await chromium.launch({headless:true,channel:'chrome'});
 try{
  for(const theme of ['light','dark'])for(const width of [1280,390,320]){
   const page=await browser.newPage({viewport:{width,height:950},locale:'zh-CN'}),errors=[];
   let calls=0,mode='request',release;
   const identifier=width===390?'verified@example.test':'Fixture';
   page.on('pageerror',e=>errors.push(e.message));
   await page.addInitScript(theme=>{localStorage.setItem('qsl_theme',theme);sessionStorage.setItem('qsl_admin_token','unrelated-session');},theme);
   await page.route('**/backend/api/**',async route=>{
    const req=route.request();
    if(req.method()==='GET')return route.fulfill({json:{data:{site_name:'QSL 卡片寄送管理',account_login:true}}});
    calls++;assert.ok(req.url().endsWith('/password-reset.php'));assert.equal(req.headers()['x-admin-token'],undefined);
    const input=req.postDataJSON();assert.equal(input.identifier,identifier);assert.equal(input.username,undefined);assert.equal(input.email,undefined);
    if(mode==='request'){
     assert.equal(input.action,'request');assert.deepEqual(Object.keys(input).sort(),['action','identifier']);
     await new Promise(resolve=>{release=resolve;});
     return route.fulfill({json:{data:{message:'如账号与已验证邮箱匹配且允许找回，重置邮件将发送至该邮箱，请稍后查收。'}}});
    }
    assert.equal(input.action,'confirm');assert.equal(input.code,'ABCD-EF12-3456-7890-ABCD-EF12-3456-7890');
    assert.equal(input.new_password,fixturePassword('new-account'));assert.equal(input.new_password_confirm,input.new_password);
    if(mode==='invalid')return route.fulfill({status:422,json:{error:'重置码无效 <img src=x onerror=alert(1)>'}});
    if(mode==='limited')return route.fulfill({status:429,headers:{'Retry-After':'1'},json:{error:'找回请求过于频繁，请稍后再试。'}});
    return route.fulfill({json:{data:{reauthenticate:true}}});
   });
   await page.goto('http://127.0.0.1:8090/frontend/login.html');await page.locator('a[href="password-reset.html"]').click();
   await page.waitForFunction(()=>!!window.QSL_FEATURES);
   assert.equal(await page.locator('#siteNavigation').count(),0);
   assert.equal(await page.locator('#recoveryCodeFields').isVisible(),false);
   assert.equal(await page.locator('#recoveryEmail').count(),0);
   await page.locator('#recoveryIdentifier').fill(identifier);
   await page.locator('#recoverySubmit').click();
   await page.waitForFunction(()=>document.getElementById('recoveryForm').getAttribute('aria-busy')==='true');
   assert.equal(await page.locator('#recoverySubmit').isDisabled(),true);
   for(let i=0;i<100&&!release;i++)await new Promise(r=>setTimeout(r,10));assert.ok(release);release();
   await page.waitForFunction(()=>!document.getElementById('recoveryCodeFields').hidden);
   assert.equal(calls,1);mode='invalid';
   const fill=async(password=fixturePassword('new-account'),confirm=password)=>{
    await page.locator('#recoveryCode').fill('ABCD-EF12-3456-7890-ABCD-EF12-3456-7890');
    await page.locator('#recoveryPassword').fill(password);await page.locator('#recoveryPasswordConfirm').fill(confirm);
   };
   await fill('short');await page.locator('#recoverySubmit').click();assert.equal(calls,1);
   await fill('abcdefghijkl');await page.locator('#recoverySubmit').click();assert.equal(calls,1);
   await fill('密'.repeat(25));await page.locator('#recoverySubmit').click();assert.equal(calls,1);
   await fill(fixturePassword('reset-default'),'DifferentPassword!2026');await page.locator('#recoverySubmit').click();assert.equal(calls,1);
   await fill();await page.locator('#recoverySubmit').click();await page.waitForFunction(()=>document.getElementById('recoveryStatus').textContent.includes('重置码无效'));
   assert.equal(await page.locator('#recoveryStatus img').count(),0);
   for(const id of ['recoveryCode','recoveryPassword','recoveryPasswordConfirm'])assert.equal(await page.locator('#'+id).inputValue(),'');
   assert.equal(await page.evaluate(()=>JSON.stringify({...localStorage,...sessionStorage}).includes('ChangedPassword')),false);
   mode='limited';await fill();await page.locator('#recoverySubmit').click();
   await page.waitForFunction(()=>document.getElementById('recoveryStatus').textContent.includes('过于频繁'));
   assert.equal(await page.locator('#recoverySubmit').isDisabled(),true);
   await page.waitForFunction(()=>!document.getElementById('recoverySubmit').disabled);
   await page.locator('#recoveryMode').click();assert.equal(await page.locator('#recoverySubmit').isDisabled(),true);
   await page.locator('#recoveryMode').click();await fill();
   assert.ok(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth));
   await page.screenshot({path:path.join(os.tmpdir(),`qsl-password-recovery-${theme}-${width}.png`),fullPage:true});
   mode='success';await page.locator('#recoverySubmit').click();await page.waitForFunction(()=>document.getElementById('recoveryForm').hidden);
   assert.equal(await page.evaluate(()=>sessionStorage.getItem('qsl_admin_token')),'unrelated-session');
   assert.equal(page.url().includes('password-reset.html'),true);
   await page.locator('#recoveryLogin').click();await page.waitForURL('**/frontend/login.html');
   assert.deepEqual(errors,[]);await page.close();
  }
  console.log('PASS: password recovery light/dark 1280/390/320px, public navigation, two stages, busy/cooldowns, password byte/mismatch validation, safe errors, cleared secrets, no auth header/persistent secrets/autologin, login return. Mock API only.');
 }finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
