const fixturePassword = require('./fixture-password.cjs');
const assert=require('node:assert/strict'),path=require('node:path'),os=require('node:os');
const {chromium}=require(path.join(process.env.QSL_NODE_MODULES,'playwright'));
(async()=>{
 const browser=await chromium.launch({headless:true,channel:'chrome'});
 try {
  for(const theme of ['light','dark'])for(const width of [1280,390,320]){
   const page=await browser.newPage({viewport:{width,height:1000}}),errors=[];
   let email='verified@example.test',state={email,verified:false,verified_at:null,pending:false,can_send:true,retry_after:0,reason:''};
   let sent=0,confirmed=0,failRead=false,failConfirm=false,failSend=false,editable=true,holdRead=false,releaseRead,startRead;
   page.on('pageerror',error=>errors.push(error.message));
   await page.addInitScript(theme=>{localStorage.setItem('qsl_theme',theme);sessionStorage.setItem('qsl_admin_token','fixture-session');},theme);
   await page.route('**/backend/api/**',async route=>{
    const req=route.request(),name=new URL(req.url()).pathname.split('/').pop();
    if(name==='site.php')return route.fulfill({json:{data:{site_name:'Test',account_login:true}}});
    if(name==='account.php')return route.fulfill({json:{data:{username:'Fixture',email,station_grid:'OL78XP',credentials_editable:editable,email_verification:editable?state:null}}});
    if(name==='account-security.php'){
     const input=req.postDataJSON();assert.equal(input.current_password,fixturePassword('initial-account'));
     email=input.email;state={...state,email,verified:false,verified_at:null,pending:false,retry_after:0};
     return route.fulfill({json:{data:{email,reauthenticate:false}}});
    }
    if(name==='email-verification.php'){
     assert.equal(req.headers()['x-admin-token'],'fixture-session');
     if(req.method()==='GET'){
      const snapshot={...state};
      if(holdRead){holdRead=false;await new Promise(resolve=>{releaseRead=resolve;startRead();});}
      return route.fulfill(failRead?{status:503,json:{error:'读取失败 <img src=x onerror=alert(1)>'}}:{json:{data:snapshot}});
     }
     const input=req.postDataJSON();
     if(input.action==='send'){
      sent++;assert.deepEqual(Object.keys(input),['action']);
      if(failSend)return route.fulfill({status:502,json:{error:'验证邮件发送失败。'}});
      state={...state,pending:true,retry_after:60};
     }else{
      confirmed++;assert.equal(input.action,'confirm');assert.equal(input.code,'ABCD-EF12-3456-7890');
      if(failConfirm){state={...state,pending:false};return route.fulfill({status:422,json:{error:'验证码无效、已过期或已使用。'}});}
      state={...state,verified:true,verified_at:'2026-11-12T06:00:00Z',pending:false,can_send:false};
     }
     return route.fulfill({json:{data:state}});
    }
    if(name==='appearance.php')return route.fulfill({json:{data:{}}});
    return route.fulfill({json:{data:{eqsl_enabled:false,eqsl_notice:'Fixture'}}});
   });
   await page.goto('http://127.0.0.1:8090/frontend/account.html');
   await page.waitForFunction(()=>!document.getElementById('emailVerificationFields').disabled&&!document.getElementById('emailVerificationSend').disabled);
   assert.equal(await page.locator('#emailVerificationCode').isDisabled(),true);
   await page.locator('#adminEmailInput').fill('unsaved@example.test');
   await page.locator('#emailVerificationSend').click();
   await page.waitForFunction(()=>document.getElementById('emailVerificationStatus').textContent.includes('验证邮件已提交'));
   assert.equal(sent,1);assert.equal(await page.locator('#emailVerificationSend').isDisabled(),true);
   assert.match(await page.locator('#emailVerificationSend').textContent(),/秒/);
   assert.equal(email,'verified@example.test');
   await page.locator('#emailVerificationCode').fill('ABCD-EF12-3456-7890');
   await page.locator('#emailVerificationConfirm').click();
   await page.waitForFunction(()=>document.getElementById('emailVerificationState').textContent==='邮箱已验证');
   assert.equal(confirmed,1);assert.equal(await page.locator('#emailVerificationCode').inputValue(),'');
   assert.equal(await page.locator('#emailVerificationForm').isVisible(),false);
   assert.equal(await page.locator('#emailVerificationSend').isDisabled(),true);
   assert.equal(await page.evaluate(()=>JSON.stringify({...localStorage,...sessionStorage}).includes('ABCD-EF12')),false);
   await page.locator('.email-verification').screenshot({path:path.join(os.tmpdir(),`qsl-email-verified-${theme}-${width}.png`)});
   const readStarted=new Promise(resolve=>{startRead=resolve;});holdRead=true;
   await page.locator('#emailVerificationRefresh').click();await readStarted;
   await page.locator('#adminEmailInput').fill('changed@example.test');await page.locator('#emailCurrentPassword').fill(fixturePassword('initial-account'));
   await page.locator('#accountEmailForm button').click();
   await page.waitForFunction(()=>document.getElementById('emailVerificationState').textContent==='邮箱未验证');
   const staleResponse=page.waitForResponse(response=>response.url().endsWith('/email-verification.php')&&response.request().method()==='GET');
   releaseRead();await (await staleResponse).finished();
   await page.waitForTimeout(50);
   assert.equal(await page.locator('#emailVerificationState').textContent(),'邮箱未验证');
   state={...state,can_send:true,retry_after:0};await page.locator('#emailVerificationRefresh').click();
   await page.waitForFunction(()=>!document.getElementById('emailVerificationSend').disabled);
   failSend=true;await page.locator('#emailVerificationSend').click();
   await page.waitForFunction(()=>document.getElementById('emailVerificationStatus').textContent==='验证邮件发送失败。');
   assert.equal(await page.locator('#emailVerificationCode').isDisabled(),true);
   failSend=false;await page.locator('#emailVerificationSend').click();
   await page.waitForFunction(()=>!document.getElementById('emailVerificationCode').disabled);
   failConfirm=true;await page.locator('#emailVerificationCode').fill('ABCD-EF12-3456-7890');await page.locator('#emailVerificationConfirm').click();
   await page.waitForFunction(()=>document.getElementById('emailVerificationStatus').textContent.includes('验证码无效'));
   assert.equal(await page.locator('#emailVerificationCode').inputValue(),'');
   assert.equal(await page.locator('#emailVerificationConfirm').isDisabled(),true);
   failRead=true;await page.locator('#emailVerificationRefresh').click();
   await page.waitForFunction(()=>document.getElementById('emailVerificationState').textContent==='验证状态无法读取');
   assert.equal(await page.locator('#emailVerificationStatus img').count(),0);
   assert.equal(await page.locator('#emailVerificationFields').evaluate(el=>el.disabled),true);
   failRead=false;state={...state,can_send:false,reason:'本站未启用邮件发送，请联系系统管理员。'};
   await page.locator('#emailVerificationRefresh').click();await page.waitForFunction(()=>document.getElementById('emailVerificationReason').textContent.includes('未启用'));
   assert.equal(await page.locator('#emailVerificationSend').isDisabled(),true);
   await page.locator('.email-verification').scrollIntoViewIfNeeded();
   await page.screenshot({path:path.join(os.tmpdir(),`qsl-email-verification-${theme}-${width}.png`),fullPage:true});
   assert.ok(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth));
   editable=false;await page.reload();await page.waitForFunction(()=>document.getElementById('emailVerificationReason').textContent.includes('暂不支持'));
   assert.equal(await page.locator('#emailVerificationFields').evaluate(el=>el.disabled),true);
   assert.deepEqual(errors,[]);await page.close();
  }
  console.log('PASS: email verification in light/dark at 1280/390/320px; send/cooldown/confirm, saved address, changed email, SMTP/code/read errors, refresh, XSS safety, no stored codes, legacy mode. Mock APIs only.');
 }finally{await browser.close();}
})().catch(error=>{console.error(error);process.exitCode=1;});
