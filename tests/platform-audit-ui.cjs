const assert=require('node:assert/strict'),path=require('node:path'),os=require('node:os');
const {chromium}=require(path.join(process.env.QSL_NODE_MODULES,'playwright'));
(async()=>{const browser=await chromium.launch({headless:true,channel:'chrome'});try{
 for(const theme of ['light','dark'])for(const width of [1440,390,320]){
  const page=await browser.newPage({viewport:{width,height:1000}}),errors=[],reads=[];
  page.on('pageerror',e=>errors.push(e.message));
  await page.addInitScript(theme=>{localStorage.setItem('qsl_theme',theme);localStorage.setItem('qsl_language','zh');},theme);
  const user={id:'a'.repeat(32),username:'member_a',callsign:'BG5TEST',status:'active',permissions:{cards:true},can_invite:0};
  const platform={is_admin:true,can_invite:true,registration_open:0,invites_enabled:1,invite_days:7,features:{cards:'寄送记录'},users:[user],invites:[]};
  let failRead=false;
  await page.route('**/backend/api/**',async route=>{
   const request=route.request(),url=new URL(request.url());
   if(url.pathname.endsWith('/site.php'))return route.fulfill({json:{data:{site_name:'QSL',account_login:false}}});
   if(url.pathname.endsWith('/platform-audit.php')){
    reads.push(url);if(failRead)return route.fulfill({status:503,json:{error:'无法读取操作记录，请检查本站数据库连接和审计表读取权限。'}});
    const before=url.searchParams.get('before');
    const items=url.searchParams.get('action')==='ban'?[]:[{id:before?'1':'51',actor:'root',target:user.id,target_name:'<img src=x onerror=alert(1)>',target_callsign:'BG5TEST',action:'permissions',details:{permissions:{cards:true}},created_at:'2026-11-08 12:00:00'}];
    return route.fulfill({json:{data:{items,next_before:before?null:'2',actions:{permissions:'修改功能权限',ban:'封禁账号'}}}});
   }
   if(request.method()==='POST')return route.fulfill({status:422,json:{error:'模拟保存失败'}});
   return route.fulfill({json:{data:platform}});
  });
  await page.goto('http://127.0.0.1:8090/frontend/platform.html');await page.locator('#platformAudit:not([hidden])').waitFor();
  assert.equal(reads.length,0);
  await page.locator('#platformAudit summary').click();await page.locator('#auditRows li').waitFor();
  assert.equal(await page.locator('#auditRows img').count(),0);assert.match(await page.locator('#auditRows').innerText(),/<img src=x/);
  await page.locator('#auditNext').click();await page.waitForFunction(()=>document.getElementById('auditPage').textContent==='第 2 页');assert.equal(reads.at(-1).searchParams.get('before'),'2');assert.equal(await page.locator('#auditNext').isDisabled(),true);
  await page.locator('#auditPrevious').click();await page.waitForFunction(()=>document.getElementById('auditPage').textContent==='第 1 页');
  await page.locator('#auditUser').selectOption(user.id);await page.waitForFunction(()=>!document.getElementById('platformAudit').hasAttribute('aria-busy'));assert.equal(reads.at(-1).searchParams.get('user'),user.id);
  await page.locator('#auditAction').selectOption('ban');await page.getByText('暂无操作记录',{exact:true}).waitFor();
  failRead=true;await page.locator('#platformAudit button[type=submit]').click();await page.getByText('无法读取操作记录，请检查本站数据库连接和审计表读取权限。',{exact:true}).waitFor();assert.equal(await page.locator('#auditRows li').count(),0);
  failRead=false;await page.locator('#auditAction').selectOption('permissions');await page.locator('#auditRows li').waitFor();
  await page.locator('#platformUsers fieldset input').uncheck();await page.getByText('模拟保存失败',{exact:true}).waitFor();assert.equal(await page.locator('#platformUsers fieldset input').isChecked(),true);
  await page.locator('#auditRows li').waitFor();
  await page.locator('#platformAudit').scrollIntoViewIfNeeded();
  assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth>innerWidth),false);
  await page.screenshot({path:path.join(os.tmpdir(),`qsl-audit-${theme}-${width}.png`)});
  platform.is_admin=false;platform.users=[];await page.reload();await page.getByText('尚未获得邀请权限。').waitFor({state:'hidden'});
  await page.waitForFunction(()=>document.getElementById('platformAdmin').hidden);assert.equal(await page.locator('#platformAudit').isVisible(),false);
  assert.deepEqual(errors,[]);await page.close();
 }
 console.log('PASS: audit role visibility, lazy loading, filtering, pagination, errors/retry, XSS-safe text, failed permission rollback; light/dark at 1440/390/320. Mock APIs only.');
}finally{await browser.close();}})().catch(error=>{console.error(error);process.exitCode=1;});
