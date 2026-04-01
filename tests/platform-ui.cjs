const assert=require('node:assert/strict'),path=require('node:path'),os=require('node:os');
const {chromium}=require(path.join(process.env.QSL_NODE_MODULES,'playwright'));
(async()=>{const browser=await chromium.launch({headless:true,channel:'chrome'});try{
 for(const width of [1280,390,320]){
  const page=await browser.newPage({viewport:{width,height:1000}}),errors=[],writes=[];
  page.on('pageerror',e=>errors.push(e.message));page.on('dialog',d=>d.accept(d.type()==='prompt'?'member_a':undefined));
  const data={is_admin:true,can_invite:true,registration_open:0,invites_enabled:1,invite_days:7,features:{cards:'寄送记录',gallery:'图片'},users:[{id:'a'.repeat(32),username:'member_a',callsign:'VR2ABC',status:'active',permissions:{cards:true,gallery:true},can_invite:1}],invites:[{token_hash:'b'.repeat(64),code:'c'.repeat(48),issuer_name:'member_a',issuer_callsign:'VR2ABC',recipient_callsign:'JA1ABC',used_by:'d'.repeat(32),expires_at:'2030-01-01 12:00:00',revoked:0,banned:0,deleted:0}]};
  await page.route('**/backend/api/**',async route=>{let result=data;if(route.request().url().includes('site.php'))result={site_name:'QSL',account_login:false};else if(route.request().method()==='POST'){writes.push(route.request().postDataJSON());result={ok:true,code:'e'.repeat(48)};}await route.fulfill({json:{data:result}});});
  await page.goto('http://127.0.0.1:8090/frontend/platform.html');await page.getByText('VR2ABC',{exact:true}).waitFor();
  assert.match(await page.locator('#inviteList').textContent(),/JA1ABC/);
  await page.locator('#inviteDays').fill('14');await page.getByRole('button',{name:'保存策略'}).click();await page.waitForFunction(()=>document.getElementById('platformStatus').textContent==='');assert.equal(writes.at(-1).days,14);
  await page.getByRole('button',{name:'长期封禁',exact:true}).click();await page.waitForFunction(()=>document.getElementById('platformStatus').textContent==='');assert.equal(writes.at(-1).action,'ban');
  await page.getByRole('button',{name:'删除账号',exact:true}).click();await page.waitForFunction(()=>document.getElementById('platformStatus').textContent==='');assert.equal(writes.at(-1).confirm_username,'member_a');
  await page.getByRole('button',{name:'删除邀请码',exact:true}).click();await page.waitForFunction(()=>document.getElementById('platformStatus').textContent==='');assert.equal(writes.at(-1).action,'delete_invite');
  await page.screenshot({path:path.join(os.tmpdir(),`qsl-platform-${width}.png`),fullPage:true});assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth>innerWidth),false);
  data.is_admin=false;data.users=[];await page.reload();await page.waitForFunction(()=>document.getElementById('platformStatus').textContent==='');assert.equal(await page.locator('#platformAdmin').isVisible(),false);assert.equal(await page.getByRole('button',{name:'封禁邀请码',exact:true}).count(),0);
  await page.goto('http://127.0.0.1:8090/frontend/register.html');assert.equal(await page.locator('[name=callsign]').isVisible(),true);
  assert.deepEqual(errors,[]);await page.close();
 }console.log('PASS: platform desktop/mobile forms, invite attribution, policy, ban/delete confirmations, role visibility, registration callsign. Mock API only.');
}finally{await browser.close();}})().catch(e=>{console.error(e);process.exitCode=1;});
