const assert=require('node:assert/strict'),path=require('node:path'),os=require('node:os');
const {chromium}=require(path.join(process.env.QSL_NODE_MODULES,'playwright'));
(async()=>{const browser=await chromium.launch({headless:true,channel:'chrome'});
try{for(const width of [1440,390,320])for(const theme of ['light','dark']){
 const page=await browser.newPage({viewport:{width,height:1050},locale:'zh-CN',colorScheme:theme}),errors=[],writes=[];let allow=true,readFail=false,enabled=true,reads=0,sendingReads=0;
 const cards=Array.from({length:5},(_,i)=>({id:i+1,call_sign:'TEST'+(i+1),record_no:'QSL-20261116-'+String(i+1).padStart(8,'0'),public_token:(i+1).toString(16).padStart(32,'0'),created_at:'2026-11-16 10:00:00',sent_date:null,status:'pending',address:'Fixture address',notification_email:i===4?'':'recipient'+i+'@example.test',notification_status:['draft','failed','unknown','sending',null][i],notification_error:i===1?'连接失败 <img src=x onerror=alert(1)>':'',notification_stale:false}));
 page.on('pageerror',e=>errors.push(e.message));page.on('dialog',d=>allow?d.accept():d.dismiss());
 await page.addInitScript(()=>window.print=()=>window.printCalls=(window.printCalls||0)+1);
 await page.route('**/backend/api/**',async route=>{
  const req=route.request(),url=new URL(req.url());let data;
  if(url.pathname.endsWith('site.php'))data={site_name:'Fixture',account_login:false};
  else if(url.pathname.endsWith('shipments.php')){assert.equal(req.method(),'GET');data={cards,mail_enabled:enabled};}
  else if(url.pathname.endsWith('settings.php'))data={return_address:'Owner'};
  else if(url.pathname.endsWith('notifications.php')){
   if(req.method()==='GET'){
    assert.equal(url.searchParams.get('action'),'status');reads++;if(readFail)return route.fulfill({status:503,json:{error:'Fixture status unavailable'}});
    if(cards[0].notification_status==='sending'&&++sendingReads>=2){cards[0].notification_status='sent';cards[0].notification_sent_at='2026-11-16 02:00:00';}
    data={enabled,rows:url.searchParams.get('card_ids').split(',').map(Number).map(id=>{const c=cards.find(c=>c.id===id);return {id,status:c.notification_status||'none',last_error:c.notification_error||'',stale:c.notification_stale,attempts:1,attempted_at:'2026-11-16 01:59:59',sent_at:c.notification_sent_at||null};})};
   }else{
    const input=req.postDataJSON();writes.push(input);
    if(input.action==='print'){assert.deepEqual(input.card_ids,[1]);cards[0].notification_status='pending';data=[{id:1,status:'pending'}];}
    else{const c=cards.find(c=>c.id===input.card_id);if(input.action==='retry'){if(c.notification_status==='unknown'||c.notification_stale)assert.equal(input.confirm_unknown,true);c.notification_status='sent';c.notification_error='';c.notification_sent_at='2026-11-16 02:00:01';}else{assert.equal(input.action,'dispatch');c.notification_status='sending';}data={status:c.notification_status,last_error:c.notification_error||'',sent_at:c.notification_sent_at||null};}
   }
  }else throw Error(url.pathname);
  await route.fulfill({json:{data}});
 });
 await page.goto('http://127.0.0.1:8090/frontend/shipments.html');await page.locator('#selectFiltered').click();await page.locator('#printSelected').click();await page.waitForFunction(()=>!document.getElementById('labelPrint').disabled);
 assert.equal(writes.length,0);assert.equal(reads,0);assert.equal(await page.locator('#labelMailRows img').count(),0,'Error is plain text');
 const mailRow=id=>page.locator('#labelMailRows [data-card-id="'+id+'"]');assert.equal(await mailRow(4).locator('button').count(),0,'Fresh sending cannot retry');
 await page.locator('#labelPrint').click();await page.waitForFunction(()=>window.printCalls===1);await page.waitForFunction(()=>document.querySelector('#labelMailRows [data-card-id="1"]').textContent.includes('已提交发信服务'));
 assert.deepEqual(writes.map(x=>x.action),['print','dispatch']);assert.ok(reads>=2);assert.match(await mailRow(1).textContent(),/提交时间.*UTC/);assert.equal(await mailRow(1).locator('button').count(),0);
 allow=false;await mailRow(3).locator('button').click();assert.equal(writes.length,2,'Cancelled uncertain retry sends nothing');
 allow=true;await mailRow(3).locator('button').click();await page.waitForFunction(()=>document.querySelector('#labelMailRows [data-card-id="3"]').textContent.includes('已提交发信服务'));assert.equal(writes.at(-1).confirm_unknown,true);
 await page.locator('#labelMailRows').evaluate(el=>el.scrollTop=0);await page.locator('#labelMailTitle').scrollIntoViewIfNeeded();
 const closeBox=await page.locator('#labelClose').boundingBox();assert.ok(closeBox.y>=0&&closeBox.y+closeBox.height<=1050,'Close remains visible during status review');
 await page.screenshot({path:path.join(os.tmpdir(),`qsl-mail-status-${width}-${theme}.png`)});
 await mailRow(2).locator('button').click();await page.waitForFunction(()=>document.querySelector('#labelMailRows [data-card-id="2"]').textContent.includes('已提交发信服务'));assert.equal(writes.at(-1).confirm_unknown,false);
 const attempts=writes.length;readFail=true;await page.locator('#labelMailRefresh').click();await page.waitForFunction(()=>document.getElementById('labelMailError').textContent.includes('刷新失败'));assert.equal(writes.length,attempts);assert.equal(await page.locator('#labelMailRows button').count(),0);
 readFail=false;cards[3].notification_stale=true;await page.locator('#labelMailRefresh').click();await page.waitForFunction(()=>document.querySelector('#labelMailRows [data-card-id="4"]').textContent.includes('发送超时'));assert.match(await mailRow(4).locator('button').textContent(),/核查后重试/);
 enabled=false;await page.locator('#labelMailRefresh').click();await page.waitForFunction(()=>document.getElementById('labelMailError').textContent.includes('未启用'));assert.equal(await page.locator('#labelMailRows button').count(),0);
 enabled=true;cards[3].notification_stale=false;await page.locator('#labelMailRefresh').click();await page.waitForFunction(()=>document.getElementById('labelMailError').textContent==='');await page.locator('#labelClose').click();const closedReads=reads;
 if(width===390&&theme==='light'){await page.waitForTimeout(2500);assert.equal(reads,closedReads,'Closed window stops polling');}
 assert.equal(writes.length,attempts);assert.ok(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth));assert.deepEqual(errors,[]);await page.close();
}console.log('PASS: per-card status, readonly polling, sent timestamps, fresh-send lock, failed retry, uncertain cancel/consent, disabled service, read failure recovery, close stops polling, XSS text and responsive themes. No real mail or print.');
}finally{await browser.close();}})().catch(e=>{console.error(e);process.exitCode=1;});
