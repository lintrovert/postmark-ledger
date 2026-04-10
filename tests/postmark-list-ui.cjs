const assert=require('node:assert/strict'),path=require('node:path');
const {chromium}=require(path.join(process.env.QSL_NODE_MODULES,'playwright'));
(async()=>{const browser=await chromium.launch({headless:true,channel:'chrome'});let checks=0;
try{for(const width of [1440,320]){
 const page=await browser.newPage({viewport:{width,height:900}}),errors=[],requests=[];
 page.on('pageerror',e=>errors.push(e.message));page.on('dialog',d=>d.accept());await page.addInitScript(()=>sessionStorage.setItem('qsl_admin_token','fixture'));
 let rows=Array.from({length:61},(_,i)=>({id:i+1,revision:1,record_kind:'postmark',letter_no:'PM-'+(i+1),institution_name:'公用邮局 '+(i+1),requested_postmark:'纪念戳',sent_date:'2026-11-17',returned_date:null,status:'sent',address:'测试地址',notes:'',public_token:(i+1).toString(16).padStart(32,'0'),created_at:'2026-11-17 10:00:00'})).reverse(),fail=false;
 const pool=letter=>({letter,items:[],members:[],units:[],messages:[],plan:{code_date:'2026-11-17',stamp_type:'纪念',contact_enabled:false},locked:true,notice_locked:false,missing_count:0,waiting_count:0,managed_count:0,direct_count:0});
 await page.route('**/api/**',async route=>{const req=route.request(),u=new URL(req.url()),name=u.pathname.split('/').pop();let data={};
  if(name==='site')data={product:'postmark',account_login:true,site_name:'Test',permissions:{cards:true,gallery:true,notifications:true}};
  else if(name==='letter-images')data=[];
  else if(name==='letter-pool')data=pool(rows.find(r=>r.id===Number(u.searchParams.get('letter_id'))));
  else if(name==='unit-receive'){const input=req.postDataJSON(),row=rows.find(r=>r.public_token===input.token);row.returned_date='2026-11-17';data=pool(row);}
  else if(name==='letters'){
   if(req.method()==='PUT'){const row=rows.find(r=>r.id===Number(u.searchParams.get('id')));Object.assign(row,req.postDataJSON(),{revision:row.revision+1});data=row;}
   else if(req.method()==='DELETE'){rows=rows.filter(r=>r.id!==Number(u.searchParams.get('id')));data={deleted:true};}
   else if(u.searchParams.has('id'))data=rows.find(r=>r.id===Number(u.searchParams.get('id')));
   else if(u.searchParams.has('token')){requests.push({token:u.searchParams.get('token')});data=rows.find(r=>r.public_token===u.searchParams.get('token'));}
   else{
    assert.equal(u.searchParams.get('view'),'list');assert.equal(u.searchParams.get('page_size'),'25');assert.equal(u.searchParams.get('kind'),'postmark');
    const q=u.searchParams.get('q'),status=u.searchParams.get('status');requests.push({q,status,page:Number(u.searchParams.get('page'))});
    if(fail){await route.fulfill({status:503,json:{error:'测试读取失败'}});return;}
    const filtered=rows.filter(r=>(!status||r.status===status)&&(!q||q==='slow'||q==='fast'||r.institution_name.includes(q)));
    const matching=q==='fast'?filtered.slice(0,1):q==='slow'?filtered.slice(-1):filtered,pages=Math.max(1,Math.ceil(matching.length/25)),current=Math.min(Number(u.searchParams.get('page')),pages);
    data={rows:matching.slice((current-1)*25,current*25),page:current,page_size:25,pages,total:matching.length};
    if(q==='slow')await new Promise(resolve=>setTimeout(resolve,800));
   }
  }else throw Error('Unexpected '+name);
  try{await route.fulfill({json:{data}});}catch(e){if(!req.url().includes('q=slow'))throw e;}
 });
 const next=()=>page.locator('#pagination button').last(),prev=()=>page.locator('#pagination button').first();
 await page.goto('http://127.0.0.1:8090/letters');await page.locator('#records button').first().waitFor();assert.equal(await page.locator('#records button').count(),25);assert.match(await page.locator('#pagination').textContent(),/1 \/ 3 · 61/);checks+=2;
 await next().click();await page.waitForFunction(()=>document.querySelector('#pagination').textContent.includes('2 / 3')&&!document.querySelector('#refresh').disabled);assert.equal(requests.at(-1).page,2);checks++;
 await page.locator('#search').fill('公用');await page.waitForFunction(()=>document.querySelector('#pagination').textContent.includes('1 / 3')&&!document.querySelector('#refresh').disabled);assert.equal(requests.at(-1).q,'公用');checks++;
 await next().click();await page.waitForFunction(()=>document.querySelector('#pagination').textContent.includes('2 / 3')&&!document.querySelector('#refresh').disabled);await page.locator('#records button').first().click();await page.locator('[name=notes]').fill('编辑后保留筛选');await page.locator('#saveLetter').click();await page.waitForFunction(()=>document.querySelector('#editorStatus').textContent==='已保存'&&!document.querySelector('#refresh').disabled);assert.equal(await page.locator('#search').inputValue(),'公用');assert.equal(requests.at(-1).page,2);checks+=2;await page.locator('#closeEditor').click();
 await page.locator('#statusFilter').selectOption('pending');await page.waitForFunction(()=>document.querySelector('#records').textContent.includes('没有符合条件'));assert.equal(requests.at(-1).status,'pending');assert.equal(requests.at(-1).page,1);checks+=2;
 await page.locator('#statusFilter').selectOption('');await page.locator('#records button').first().waitFor();
 await page.locator('#search').fill('slow');await page.waitForTimeout(350);assert(requests.some(r=>r.q==='slow'));await page.locator('#search').fill('fast');await page.waitForFunction(()=>document.querySelector('#pagination').textContent.includes('· 1 封')&&!document.querySelector('#refresh').disabled);await page.waitForTimeout(900);assert.match(await page.locator('#records').textContent(),/PM-61/);assert.doesNotMatch(await page.locator('#records').textContent(),/PM-1\b/);checks+=2;
 fail=true;await page.locator('#refresh').click();await page.locator('#pageStatus').filter({hasText:'测试读取失败'}).waitFor();assert.equal(await page.locator('#records button').count(),0);assert(await next().isDisabled());checks+=2;
 fail=false;await page.locator('#search').fill('');await page.locator('#records button').first().waitFor();await next().click();await page.waitForFunction(()=>document.querySelector('#pagination').textContent.includes('2 / 3')&&!document.querySelector('#refresh').disabled);await next().click();await page.waitForFunction(()=>document.querySelector('#pagination').textContent.includes('3 / 3')&&!document.querySelector('#refresh').disabled);assert.equal(await page.locator('#records button').count(),11);checks++;
 // ID lookup and package lookup must work even when the record is outside page one.
 await page.goto('http://127.0.0.1:8090/letters?letter=1');await page.waitForFunction(()=>document.querySelector('#editor').open);assert.equal(await page.locator('#editorTitle').textContent(),'PM-1');checks++;
 await page.locator('#closeEditor').click();const token=rows.find(r=>r.id===2).public_token;await page.evaluate(value=>document.dispatchEvent(new CustomEvent('pool-package-scan',{detail:value})),token);await page.locator('#editorTitle').filter({hasText:'PM-2'}).waitFor();assert(requests.some(r=>r.token===token));checks++;await page.locator('#closeEditor').click();
 // Remove all but one third-page record in the simulated server, then delete that record via UI.
 rows=rows.filter(r=>r.id>10);await page.locator('#refresh').click();await page.waitForFunction(()=>document.querySelector('#pagination').textContent.includes('· 51 封')&&!document.querySelector('#refresh').disabled);await next().click();await page.waitForFunction(()=>document.querySelector('#pagination').textContent.includes('2 / 3')&&!document.querySelector('#refresh').disabled);await next().click();await page.waitForFunction(()=>document.querySelector('#pagination').textContent.includes('3 / 3')&&!document.querySelector('#refresh').disabled);await page.locator('#records button').click();await page.locator('#deleteLetter').click();await page.waitForFunction(()=>!document.querySelector('#editor').open&&document.querySelector('#pagination').textContent.includes('2 / 2 · 50'));assert.equal(await page.locator('#records button').count(),25);checks++;
 assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1));assert.deepEqual(errors,[]);checks+=2;await page.close();
}}finally{await browser.close();}
console.log('PASS: '+checks+' list UI checks; pagination, filters, editing, stale searches, retry, off-page links and package scans.');
})().catch(e=>{console.error(e);process.exit(1);});
