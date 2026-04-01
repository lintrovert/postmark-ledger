const assert=require('node:assert/strict'),path=require('node:path'),os=require('node:os');
const {chromium}=require(path.join(process.env.QSL_NODE_MODULES,'playwright'));
(async()=>{const browser=await chromium.launch({headless:true,channel:'chrome'});try{
 for(const theme of ['light','dark'])for(const width of [1280,390,320]){
  const page=await browser.newPage({viewport:{width,height:1000}});let fail=false,reads=0;const errors=[],writes=[];
  await page.addInitScript(t=>localStorage.setItem('qsl_theme',t),theme);page.on('pageerror',e=>errors.push(e.message));
  await page.route('**/backend/api/**',r=>{
   const url=r.request().url();if(r.request().method()!=='GET')writes.push(url);
   if(url.includes('site.php'))return r.fulfill({json:{data:{site_name:'Test',account_login:false}}});
   if(url.includes('account.php'))return r.fulfill({json:{data:{username:'Test',station_grid:'OL78XP',credentials_editable:true}}});
   if(url.includes('security-events.php')){reads++;if(fail)return r.fulfill({status:503,json:{error:'测试读取失败'}});
    const earlier=url.includes('before=51');return r.fulfill({json:{data:{events:[{id:earlier?'50':'52',event:earlier?'sessions_revoked':'login_success',affected_count:2,created_at:'2026-11-11T01:00:00Z'},{id:earlier?'49':'51',event:'<img src=x onerror=alert(1)>',created_at:'2026-11-11T00:00:00Z'}],next_cursor:earlier?null:'51'}}});}
   return r.fulfill({json:{data:{}}});
  });
  await page.goto('http://127.0.0.1:8090/frontend/account.html');assert.equal(reads,0);
  await page.locator('#securityEventsDetails summary').click();await page.waitForFunction(()=>document.querySelectorAll('#securityEventsList > div').length===2);
  assert.match(await page.locator('#securityEventsList').textContent(),/登录成功/);assert.equal(await page.locator('#securityEventsList img').count(),0);
  fail=true;await page.locator('#securityEventsMore').click();await page.waitForFunction(()=>document.getElementById('securityEventsStatus').textContent==='测试读取失败');assert.equal(await page.locator('#securityEventsList > div').count(),2);
  fail=false;await page.locator('#securityEventsMore').click();await page.waitForFunction(()=>document.querySelectorAll('#securityEventsList > div').length===4);assert.ok(await page.locator('#securityEventsMore').isHidden());
  await page.locator('#securityEventsRefresh').click();await page.waitForFunction(()=>document.querySelectorAll('#securityEventsList > div').length===2);
  await page.locator('#securityEventsDetails').scrollIntoViewIfNeeded();await page.screenshot({path:path.join(os.tmpdir(),`qsl-security-events-${theme}-${width}.png`),fullPage:true});
  assert.ok(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth));assert.deepEqual(errors,[]);assert.deepEqual(writes,[]);await page.close();
 }
 console.log('PASS: lazy security records, cursor pagination, failed-page retry, refresh, XSS text safety, light/dark desktop/mobile, no writes.');
}finally{await browser.close();}})().catch(e=>{console.error(e);process.exitCode=1;});
