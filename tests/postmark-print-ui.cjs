const assert=require('node:assert/strict'),path=require('node:path'),os=require('node:os');
const {chromium}=require(path.join(process.env.QSL_NODE_MODULES,'playwright'));
(async()=>{const browser=await chromium.launch({headless:true,channel:'chrome'});let checks=0;
try{for(const width of [1440,320]){
 const page=await browser.newPage({viewport:{width,height:1000}}),errors=[],reads=[],writes=[];
 page.on('pageerror',e=>errors.push(e.message));page.on('dialog',d=>d.accept());await page.addInitScript(()=>{sessionStorage.setItem('qsl_admin_token','fixture');window.printCalls=0;window.print=()=>window.printCalls++;});
 let rows=Array.from({length:105},(_,i)=>{const id=i+1;return {id,revision:1,record_kind:id===105?'postcard':'postmark',letter_no:'PRINT-'+id,record_no:'PRINT-'+id,institution_name:'打印收件人 '+id,call_sign:'打印收件人 '+id,requested_postmark:'测试戳',postcard_subject:'测试主题',sent_date:id<=40?null:'2001-03-01',returned_date:id>80&&id<105?'2001-03-02':null,delivered_date:null,status:id<=40?'pending':id>80&&id<105?'returned':'sent',incoming_card_received:id>80&&id<105?1:0,address:'测试地址 '+id,return_address:'回邮地址',public_token:id.toString(16).padStart(32,'0'),created_at:'2001-01-01 00:00:00',notification_email:id===105?'fixture@example.test':'',notification_status:id===105?'draft':'none'};});
 let fail=false,missing=false;
 await page.route('**/api/**',async route=>{const req=route.request(),url=new URL(req.url()),name=url.pathname.split('/').pop();let data={};
  if(name==='site')data={product:'postmark',account_login:true,permissions:{cards:true,notifications:true,address:true}};
  else if(name==='return-print'){
   assert.equal(req.method(),'GET');assert.equal(url.searchParams.get('batch_id'),'73');
   data={cards:[{...rows[0],id:73,record_kind:'return',return_batch:true,record_no:'RT-20261119-82AB07D1',address:'测试路 73 号',call_sign:'甲',public_token:'c'.repeat(32)}],mail_enabled:false};
  }else if(name==='letters'){
   assert.equal(req.method(),'GET','printing must not update sent dates');reads.push(url.search);
   const ids=url.searchParams.get('ids')?.split(',').map(Number),q=url.searchParams.get('q')||'',status=url.searchParams.get('status'),from=url.searchParams.get('from'),to=url.searchParams.get('to'),incoming=url.searchParams.get('incoming');
   if(fail||(ids&&missing)){await route.fulfill({status:ids?409:503,json:{error:ids?'部分记录已删除，请刷新。':'打印列表读取失败。'}});return;}
   if(q==='slow')await new Promise(r=>setTimeout(r,450));
   let list=rows.filter(r=>(!ids||ids.includes(r.id))&&(!q||q==='slow'||(r.letter_no+' '+r.institution_name).includes(q))&&(!from||r.sent_date&&r.sent_date>=from)&&(!to||r.sent_date&&r.sent_date<=to)&&(!incoming||r.incoming_card_received===Number(incoming)));
   const counts={all:list.length,...Object.fromEntries(['pending','sent','returned','delivered'].map(s=>[s,list.filter(r=>r.status===s).length]))};
   list=list.filter(r=>!status||r.status===status);list.sort((a,b)=>ids?ids.indexOf(a.id)-ids.indexOf(b.id):url.searchParams.get('sort')==='sent_asc'?a.id-b.id:b.id-a.id);
   if(url.searchParams.get('view')==='export'){
    await route.fulfill({headers:{'Content-Type':'text/csv; charset=utf-8','X-Export-Count':String(list.length)},body:'\uFEFF编号\r\n'+list.map(r=>r.letter_no).join('\r\n')});return;
   }
   const size=ids?100:Number(url.searchParams.get('page_size')||25),pages=Math.max(1,Math.ceil(list.length/size)),current=Math.min(Number(url.searchParams.get('page')||1),pages);
   data={cards:list.slice((current-1)*size,current*size),total:list.length,page:current,pages,page_size:size,counts,mail_enabled:true};
  }else if(name==='letter-print-mark'){writes.push({freeze:req.postDataJSON()});data={updated:true};}
  else if(name==='letter-mail'){
   if(req.method()==='GET')data={enabled:true,rows:[{id:105,status:rows.find(r=>r.id===105).notification_status}]};
   else{const body=req.postDataJSON();writes.push({mail:body});if(body.action==='print')data=body.letter_ids.map(id=>({id,status:'pending'}));else{rows.find(r=>r.id===body.letter_id).notification_status='sent';data={status:'sent'};}}
  }else if(name==='account'||name==='settings')data={return_address:'默认回邮地址'};
  else throw Error('Unexpected API '+name);
  try{await route.fulfill({json:{data}});}catch(e){if(!/closed|handled/.test(e.message))throw e;}
 });
 const loaded=()=>page.waitForFunction(()=>document.querySelector('#shipmentRows').closest('table').getAttribute('aria-busy')==='false');
 const labelsReady=()=>page.waitForFunction(()=>document.querySelector('#labelDialog').open&&!document.querySelector('#labelPrint').disabled);
 await page.goto('http://127.0.0.1:8090/shipments');await loaded();
 assert.equal(await page.locator('#shipmentRows tr').count(),25);assert.match(await page.locator('#shipmentPage').textContent(),/1 \/ 5 · 105/);assert.equal(await page.locator('#countAll').textContent(),'105');checks++;
 await page.locator('#selectFiltered').click();assert.match(await page.locator('#shipmentStatus').textContent(),/超过 100/);assert.equal(await page.locator('#selectedCount').textContent(),'0');checks++;
 await page.locator('#shipmentRows input[type=checkbox]').first().check();await page.locator('#shipmentNext').click();await loaded();
 assert.equal(await page.locator('#selectedCount').textContent(),'1');assert.match(await page.locator('#shipmentSelection').textContent(),/其他页 1/);checks++;
 await page.locator('#shipmentRows input[type=checkbox]').first().check();assert.equal(await page.locator('#selectedCount').textContent(),'2');checks++;
 await page.locator('#shipmentExportScope').selectOption('selected');let download=page.waitForEvent('download');await page.locator('#shipmentExport').click();assert.match((await download).suggestedFilename(),/-2\.csv$/);await page.waitForFunction(()=>!document.querySelector('#shipmentExport').disabled);assert(reads.some(q=>q.includes('view=export')&&new URLSearchParams(q).get('ids')==='105,80'));checks++;
 rows.find(r=>r.id===80).address='预览前更新的地址';await page.locator('#printSelected').click();await labelsReady();
 assert.equal(await page.locator('#labelPrintRoot .qsl-print-label').count(),2);assert(reads.some(q=>new URLSearchParams(q).get('ids')==='105,80'));assert.equal(writes.length,0);checks++;
 await page.locator('#labelType').selectOption('address');await labelsReady();assert.match(await page.locator('#labelPrintRoot').textContent(),/预览前更新的地址/);await page.locator('#labelPrint').click();await page.waitForFunction(()=>window.printCalls===1);assert.equal(writes.length,0);checks++;
 await page.locator('#labelType').selectOption('qr');await labelsReady();await page.locator('#labelPrint').click();await page.waitForFunction(()=>window.printCalls===2&&document.querySelector('#labelNotificationStatus').textContent.includes('已提交'));
 assert.deepEqual(writes.find(w=>w.freeze).freeze.letter_ids,[80]);assert.deepEqual(writes.find(w=>w.mail?.action==='print').mail.letter_ids,[105]);assert.equal(writes.filter(w=>w.mail?.action==='dispatch').length,1);checks++;
 await labelsReady();await page.locator('#labelPrint').click();await page.waitForFunction(()=>window.printCalls===3);await page.waitForTimeout(100);assert.equal(writes.filter(w=>w.mail?.action==='dispatch').length,1);checks++;
 await page.locator('#labelClose').click();await loaded();missing=true;await page.locator('#printSelected').click();await page.waitForFunction(()=>document.querySelector('#shipmentStatus').textContent.includes('部分记录已删除'));assert(!await page.locator('#labelDialog').evaluate(e=>e.open));checks++;missing=false;
 await page.locator('[data-status=sent]').click();await loaded();assert.equal(await page.locator('#selectedCount').textContent(),'0');assert.equal(await page.locator('#countAll').textContent(),'105');assert.match(await page.locator('#shipmentPage').textContent(),/41/);checks++;
 await page.locator('#selectFiltered').click();await page.waitForFunction(()=>document.querySelector('#selectedCount').textContent==='41');assert(reads.some(q=>new URLSearchParams(q).get('page_size')==='100'));checks++;
 await page.locator('#shipmentExportScope').selectOption('filtered');download=page.waitForEvent('download');await page.locator('#shipmentExport').click();assert.match((await download).suggestedFilename(),/-41\.csv$/);checks++;
 await page.locator('#shipmentSearch').fill('slow');await page.waitForRequest(r=>new URL(r.url()).searchParams.get('q')==='slow');
 await page.locator('#shipmentSearch').fill('PRINT-105');await page.waitForRequest(r=>new URL(r.url()).searchParams.get('q')==='PRINT-105');await loaded();await page.waitForTimeout(500);assert.equal(await page.locator('#shipmentRows tr').count(),1);assert.match(await page.locator('#shipmentRows').textContent(),/PRINT-105/);checks++;
 await page.locator('#shipmentSearch').fill('missing-result');await page.waitForRequest(r=>new URL(r.url()).searchParams.get('q')==='missing-result');await loaded();assert.equal(await page.locator('#shipmentRows tr').count(),0);assert(await page.locator('#shipmentExport').isDisabled());checks++;
 await page.locator('#shipmentFilterPanel summary').click();await page.locator('#shipmentReset').click();await loaded();await page.locator('#shipmentFromYear').fill('2001');await page.locator('#shipmentFromMonth').fill('03');await page.locator('#shipmentFromDay').fill('01');await page.waitForRequest(r=>new URL(r.url()).searchParams.get('from')==='2001-03-01');await loaded();assert.match(await page.locator('#shipmentPage').textContent(),/65/);checks++;
 await page.locator('#shipmentFromDay').fill('');await page.waitForFunction(()=>document.querySelector('#shipmentStatus').textContent.includes('完整有效'));assert.equal(await page.locator('#shipmentRows tr').count(),0);assert(await page.locator('#printSelected').isDisabled());checks++;
 await page.locator('#shipmentReset').click();await loaded();await page.locator('#shipmentPageSize').selectOption('50');await loaded();assert.equal(await page.locator('#shipmentRows tr').count(),50);checks++;
 fail=true;await page.locator('#shipmentRefresh').click();await loaded();assert.match(await page.locator('#shipmentStatus').textContent(),/读取失败/);assert.equal(await page.locator('#shipmentRows tr').count(),0);checks++;
 fail=false;await page.locator('#shipmentRefresh').click();await loaded();assert.equal(await page.locator('#shipmentRows tr').count(),50);checks++;
 // A deep link targets an old record outside the default first page.
 await page.goto('http://127.0.0.1:8090/shipments?card=1');await labelsReady();assert.equal(await page.locator('#labelPrintRoot .qsl-print-label').count(),1);assert.match(await page.locator('#labelPrintRoot').textContent(),/PRINT-1\b/);checks++;
 await page.locator('#labelClose').click();await page.evaluate(()=>scrollTo(0,0));await page.screenshot({path:path.join(os.tmpdir(),'postmark-print-page-'+width+'.png')});assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth));checks++;
 const beforeParcel=writes.length;
 await page.goto('http://127.0.0.1:8090/shipments?batch=73');await labelsReady();
 assert.equal(await page.locator('#labelType').inputValue(),'parcel');
 assert.equal(await page.locator('#labelPrintRoot .qsl-print-label').count(),2);
 assert.match(await page.locator('#labelPrintRoot [data-url]').getAttribute('data-url'),/return-parcel\?token=c{32}/);
 await page.locator('#labelNext').click();assert.match(await page.locator('#labelPreview').innerText(),/测试路 73 号/);
 await page.locator('#labelRotation').selectOption('90');await labelsReady();
 const rasterPages=page.locator('#labelPrintRoot .label-print-bitmap');
 assert.equal(await rasterPages.count(),2);
 assert.match(await rasterPages.nth(1).getAttribute('alt'),/测试路 73 号/);
 assert(await rasterPages.evaluateAll(images=>images.every(image=>image.complete && image.naturalWidth>0)));
 await page.locator('#labelPrint').click();await page.waitForFunction(()=>window.printCalls===1);
 assert.equal(writes.length,beforeParcel);checks+=5;
 assert.deepEqual(errors,[]);checks++;await page.close();
}console.log('PASS: '+checks+' print pagination UI checks; cross-page selection, fresh previews, full CSV, freeze/mail boundaries, deep links, stale searches, failures and mobile. No real mail or printing.');}
finally{await browser.close();}})().catch(e=>{console.error(e);process.exit(1);});
