const assert=require('node:assert/strict'),path=require('node:path'),os=require('node:os');
const {chromium}=require(path.join(process.env.QSL_NODE_MODULES,'playwright'));
const base='http://127.0.0.1:8090/frontend/';
const cards=Array.from({length:1000},(_,i)=>({id:i+1,record_no:`QSL-${i+1}`,call_sign:`TEST${i+1}`,address:i===4?'Hong Kong':'Tokyo',status:i%2?'received':'sent',public_token:(i+1).toString(16).padStart(32,'0'),created_at:'2026-11-01 12:00:00',sent_date:'2026-11-01',incoming_card_received:0}));
const deferred=()=>{let resolve;const promise=new Promise(r=>resolve=r);return {promise,resolve};};
(async()=>{
 const browser=await chromium.launch({headless:true,channel:'chrome'});
 try{
  for(const width of [1440,390]){
   const page=await browser.newPage({viewport:{width,height:950},locale:'zh-CN'}),errors=[];let cardReads=0,slowRefresh=false;
   const waiting=deferred(),release=deferred();
   await page.addInitScript(()=>sessionStorage.setItem('qsl_admin_token','fixture'));
   page.on('pageerror',e=>errors.push(e.message));
   await page.route('**/backend/api/**',async route=>{
    const url=new URL(route.request().url());assert.equal(route.request().method(),'GET');let data;
    if(url.pathname.endsWith('/site.php'))data={site_name:'Fixture',account_login:true,wavelog_available:true,requests_available:true};
    else if(url.pathname.endsWith('/settings.php'))data={return_address:'Owner address'};
    else if(url.pathname.endsWith('/card-images.php'))data=[];
    else if(url.pathname.endsWith('/cards.php')){cardReads++;assert.equal(url.search,'');if(slowRefresh){slowRefresh=false;waiting.resolve();await release.promise;data=[{...cards[0],call_sign:'STALE'}];}else data=cards;}
    else throw Error(url.pathname);
    try{await route.fulfill({json:{data}});}catch(e){if(!url.pathname.endsWith('/cards.php'))throw e;}
   });
   await page.goto(base+'index.html');await page.waitForFunction(()=>document.querySelectorAll('.record-card').length===1000);
   const result=await page.evaluate(()=>{
    const first=document.querySelector('.record-card'),start=performance.now();first.click();
    return {ms:performance.now()-start,same:first===document.querySelector('.record-card')};
   });assert.equal(result.same,true,'Selection must not rebuild the list');
   await page.locator('#address').fill('Unsaved address');
   const before=cardReads;
   await page.locator('#keywordInput').fill('hong kong');assert.equal(await page.locator('.record-card').count(),1);
   assert.equal(await page.locator('#address').inputValue(),'Unsaved address','Filtering preserves edit');
   await page.locator('#keywordInput').fill('test');await page.locator('#statusFilter').selectOption('received');assert.equal(await page.locator('.record-card').count(),500);
   await page.locator('#keywordInput').fill('%');assert.equal(await page.locator('.record-card').count(),0);
   await page.locator('#keywordInput').fill('');await page.locator('#statusFilter').selectOption('');assert.equal(cardReads,before,'Typing and status filtering make no requests');
   slowRefresh=true;await page.locator('#refreshBtn').click();await waiting.promise;assert.equal(await page.locator('.record-card').count(),1000);
   await page.locator('#refreshBtn').click();await page.waitForFunction(()=>document.getElementById('cardList').getAttribute('aria-busy')==='false');release.resolve();
   await page.waitForLoadState('networkidle');assert.equal(await page.locator('.record-card').count(),1000);assert.ok(!(await page.locator('#cardList').textContent()).includes('STALE'));
   console.log(JSON.stringify({width,rows:1000,select_ms:Math.round(result.ms),filter_requests:cardReads-before-2}));
   assert.deepEqual(errors,[]);await page.close();

   const log=await browser.newPage({viewport:{width,height:950},locale:'zh-CN'}),arrival=deferred(),finish=deferred();let phase='initial';
   log.on('pageerror',e=>errors.push(e.message));
   await log.route('**/backend/api/**',async route=>{
    const url=new URL(route.request().url());assert.equal(route.request().method(),'GET');
    if(url.pathname.endsWith('/site.php'))return route.fulfill({json:{data:{site_name:'Fixture',account_login:false,wavelog_available:true}}});
    let call='ORIGINAL';const current=phase;
    if(current==='slow'){arrival.resolve();await finish.promise;call='STALE';}
    else if(current==='new')call='LATEST';
    else if(current==='error')return route.fulfill({status:503,json:{error:'Fixture unavailable'}});
    else if(current==='forbidden')return route.fulfill({status:403,json:{error:'Fixture access denied'}});
    try{await route.fulfill({json:{data:{rows:[{id:1,call,qso_date:'2026-11-01',band:'20m',mode:'FT8'}],meta:{total:1,total_pages:1,has_more:false}}}});}catch(e){if(current!=='slow')throw e;}
   });
   await log.goto(base+'wavelog.html');await log.waitForFunction(()=>document.querySelector('#wlRows tr'));
   phase='slow';await log.locator('#wlRefresh').click();await arrival.promise;assert.match(await log.locator('#wlRows').textContent(),/ORIGINAL/);assert.equal(await log.locator('#wlRows').evaluate(el=>el.inert),true);
   phase='new';await log.locator('#wlCall').fill('LATEST');await log.locator('#wlFilter [type=submit]').click();await log.waitForFunction(()=>document.getElementById('wlRows').textContent.includes('LATEST'));finish.resolve();await log.waitForLoadState('networkidle');assert.ok(!(await log.locator('#wlRows').textContent()).includes('STALE'));
   phase='error';await log.locator('#wlRefresh').click();await log.waitForFunction(()=>document.getElementById('wlStatus').textContent==='Fixture unavailable');assert.match(await log.locator('#wlRows').textContent(),/LATEST/);assert.equal(await log.locator('#wlRows').evaluate(el=>el.inert),false);
   assert.ok(await log.evaluate(()=>document.documentElement.scrollWidth<=innerWidth));await log.screenshot({path:path.join(os.tmpdir(),`qsl-responsive-${width}.png`)});
   phase='forbidden';await log.locator('#wlRefresh').click();await log.waitForFunction(()=>document.getElementById('wlStatus').textContent==='Fixture access denied');assert.equal(await log.locator('#wlRows tr').count(),0,'Revoked access clears existing rows');
   assert.deepEqual(errors,[]);await log.close();
  }
  console.log('PASS: 1000-card instant local filtering, no selection rebuild or draft loss, refresh race cancellation, retained QSO rows, newest result only, failure recovery and permission clearing; desktop/mobile. Mock APIs only.');
 }finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
