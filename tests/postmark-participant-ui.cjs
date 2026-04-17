const assert=require('node:assert/strict'),path=require('node:path'),os=require('node:os');
const {chromium}=require(path.join(process.env.QSL_NODE_MODULES,'playwright'));
(async()=>{const browser=await chromium.launch({headless:true,channel:'chrome'});let checks=0;
try{for(const width of [1440,320]){
 const page=await browser.newPage({viewport:{width,height:1000}}),errors=[],reads=[],writes=[];
 let approve=true,verified=true,fail=false,detailFail=false,saveFail=false;page.on('pageerror',e=>errors.push(e.message));page.on('dialog',d=>approve?d.accept():d.dismiss());await page.addInitScript(()=>sessionStorage.setItem('qsl_admin_token','fixture'));
 const token=id=>id.toString(16).padStart(32,'0');
 let rows=Array.from({length:12},(_,i)=>{const id=i+1;return {owner:'root',letter_id:id,letter_no:'PM-PART-'+id,requested_postmark:'参与分页邮戳',revision:1,return_address:'回信地址 '+id,sent_date:id===10?'2001-01-01':null,expected_send_date:'2001-01-03',can_edit_address:id!==9,can_edit_quantity:id!==9&&id!==10,items:[{item_id:id,name:'戳卡',quantity:1}],units:[{unit_id:id,code:'UNIT-PART-'+id,state:id===9?'sent':'received'}]};});
 const summary=r=>({owner:r.owner,letter_id:r.letter_id,letter_no:r.letter_no,requested_postmark:r.requested_postmark,sent_date:r.sent_date,expected_send_date:r.expected_send_date,unit_count:r.units.length,missing_count:r.units.filter(u=>u.state==='missing').length,sent_count:r.units.filter(u=>u.state==='sent').length,delivered_count:r.units.filter(u=>u.state==='delivered').length});
 await page.route('**/api/**',async route=>{const req=route.request(),url=new URL(req.url()),name=url.pathname.split('/').pop();let data={};
  if(name==='site')data={product:'postmark',account_login:true,permissions:{cards:true}};
  else if(name==='my-pool'){
   if(req.method()==='PUT'){
    const body=req.postDataJSON();writes.push({edit:body});if(saveFail){await route.fulfill({status:409,json:{error:'参与资料已更新，请刷新。'}});return;}
    const row=rows.find(r=>r.letter_id===body.letter_id);row.return_address=body.return_address;row.revision++;data={verified:true,user_id:'P-fixture',rows:[unitPage(row,url)]};
   }else{
    reads.push(url.search);const q=url.searchParams.get('q')||'',state=url.searchParams.get('state');
    if(!verified)data={verified:false,rows:[],page:1,pages:1,total:0,unit_total:0};
    else if(url.searchParams.get('view')==='detail'){
     if(detailFail){await route.fulfill({status:503,json:{error:'明细暂不可用。'}});return;}
     data={verified:true,user_id:'P-fixture',rows:[unitPage(rows.find(r=>r.letter_id===Number(url.searchParams.get('letter_id'))),url)]};
    }else{
     if(q==='slow')await new Promise(r=>setTimeout(r,450));
     if(fail){await route.fulfill({status:503,json:{error:'参与记录查询失败。'}});return;}
     const list=rows.filter(r=>(!q||q==='slow'||r.letter_no.includes(q)||r.units.some(u=>u.code.includes(q)))&&(!state||r.units.some(u=>u.state===state))).slice().reverse(),pages=Math.max(1,Math.ceil(list.length/5)),current=Math.min(Number(url.searchParams.get('page')||1),pages);
     data={verified:true,user_id:'P-fixture',rows:list.slice((current-1)*5,current*5).map(summary),total:list.length,unit_total:list.reduce((n,r)=>n+r.units.length,0),page:current,pages};
    }
   }
  }else if(name==='participant-receive'){
   const body=req.postDataJSON();writes.push({receipt:body});await new Promise(r=>setTimeout(r,80));
   const id=body.batch?3:parseInt(body.token,16),row=rows.find(r=>r.letter_id===id);row.units[0].state='delivered';row.can_edit_address=false;row.can_edit_quantity=false;data={received:1,message:'已签收 1 件。'};
  }else if(name==='unit-events'){
   if(req.method()==='GET')data={events:[],audit:[]};else{writes.push({event:req.postDataJSON()});data={updated:true};}
  }else throw Error('Unexpected API '+name);
  try{await route.fulfill({json:{data}});}catch(e){if(!/closed|handled/.test(e.message))throw e;}
 });
 const loaded=()=>page.waitForFunction(()=>!document.querySelector('#myPoolRefresh').disabled);
 const card=id=>page.locator('[data-record-key="root:'+id+'"]');
 async function open(id){await card(id).getByRole('button',{name:'查看明细／修改资料'}).click();await card(id).locator('textarea').waitFor();}
 async function scan(id,batch=false){await page.locator('#participantScan').fill('http://127.0.0.1:8090/'+(batch?'return-parcel':'parcel')+'?token='+token(id)+(batch?'':'&unit=1'));await page.locator('#participantScanForm [type=submit]').click();await loaded();}
 await page.goto('http://127.0.0.1:8090/my-pool');await loaded();assert.equal(await page.locator('#myPoolRecords section').count(),5);assert.equal(await page.locator('#myPoolRecords textarea').count(),0);assert(!reads.some(q=>q.includes('view=detail')));assert.match(await page.locator('#myPoolCounts').textContent(),/12 封来源信件 · 12 件/);checks++;
 await open(12);await open(11);assert.equal(reads.filter(q=>q.includes('view=detail')).length,2);checks++;
 await card(12).locator('textarea').fill('保存第十二封');await card(11).locator('textarea').fill('第十一封尚未保存');await card(12).getByRole('button',{name:'保存我的地址／数量'}).click();await loaded();
 assert.equal(await card(11).locator('textarea').inputValue(),'第十一封尚未保存');assert.equal(await card(12).locator('textarea').inputValue(),'保存第十二封');assert.equal(writes[0].edit.letter_id,12);checks++;
 approve=false;await page.locator('#myPoolNext').click();assert.match(await page.locator('#myPoolPage').textContent(),/1 \/ 3/);assert.equal(await card(11).locator('textarea').inputValue(),'第十一封尚未保存');checks++;
 await scan(1);assert.match(await page.locator('#participantScanStatus').textContent(),/请先保存/);assert.equal(writes.filter(w=>w.receipt).length,0);checks++;
 await card(11).getByRole('button',{name:'状态／历史'}).click();assert.match(await card(11).textContent(),/请先保存本封/);assert.equal(await page.locator('#unitEventsDialog').count(),0);checks++;
 saveFail=true;await card(11).getByRole('button',{name:'保存我的地址／数量'}).click();await loaded();assert.equal(await card(11).locator('textarea').inputValue(),'第十一封尚未保存');assert.match(await card(11).textContent(),/资料已更新/);checks++;saveFail=false;
 approve=true;await card(11).getByRole('button',{name:'保存我的地址／数量'}).click();await loaded();await open(10);assert(await card(10).locator('input[type=number]').isDisabled());assert(await card(10).locator('textarea').isEnabled());checks++;
 await open(9);assert(await card(9).locator('textarea').isDisabled());assert(await card(9).getByRole('button',{name:'保存我的地址／数量'}).isDisabled());checks++;
 await page.locator('#myPoolNext').click();await loaded();assert.match(await page.locator('#myPoolPage').textContent(),/2 \/ 3/);assert.equal(await page.locator('#myPoolRecords textarea').count(),0);checks++;
 detailFail=true;await card(7).getByRole('button',{name:'查看明细／修改资料'}).click();await card(7).getByRole('button',{name:'重试明细'}).waitFor();detailFail=false;await card(7).getByRole('button',{name:'重试明细'}).click();await card(7).locator('textarea').waitFor();checks++;
 await scan(1);assert.equal(writes.filter(w=>w.receipt).length,1);assert.match(await page.locator('#myPoolPage').textContent(),/2 \/ 3/);assert.equal(await card(7).locator('textarea').count(),1);checks++;
 // Scanner-gun submissions may arrive while the previous request is outstanding.
 await page.evaluate(value=>{const input=document.querySelector('#participantScan'),form=document.querySelector('#participantScanForm');for(let i=0;i<2;i++){input.value=value;form.requestSubmit();}},'http://127.0.0.1:8090/parcel?token='+token(2)+'&unit=1');await loaded();
 assert.equal(writes.filter(w=>w.receipt).length,2);assert.match(await page.locator('#participantScanStatus').textContent(),/已扫描/);checks++;
 await page.evaluate(()=>{window.scannerStops=0;const old=PostmarkScanner.stop;PostmarkScanner.stop=()=>{window.scannerStops++;old();};});await scan(100,true);assert.equal(await page.evaluate(()=>window.scannerStops),1);assert.equal(writes.filter(w=>w.receipt).length,3);checks++;
 await page.locator('#myPoolState').selectOption('delivered');await loaded();assert.match(await page.locator('#myPoolCounts').textContent(),/3 封来源信件/);checks++;
 await page.locator('#myPoolState').selectOption('');await loaded();await page.locator('#myPoolSearch').fill('slow');await page.waitForRequest(r=>new URL(r.url()).searchParams.get('q')==='slow');await page.locator('#myPoolSearch').fill('UNIT-PART-12');await page.waitForRequest(r=>new URL(r.url()).searchParams.get('q')==='UNIT-PART-12');await loaded();await page.waitForTimeout(500);assert.equal(await page.locator('#myPoolRecords section').count(),1);assert.match(await page.locator('#myPoolRecords h2').textContent(),/PM-PART-12/);checks++;
 await page.locator('#myPoolSearch').fill('no-match');await page.waitForRequest(r=>new URL(r.url()).searchParams.get('q')==='no-match');await loaded();assert.match(await page.locator('#myPoolStatus').textContent(),/暂无符合条件/);checks++;
 await page.locator('#myPoolSearch').fill('');await page.waitForRequest(r=>new URL(r.url()).searchParams.get('q')==='');await loaded();fail=true;await page.locator('#myPoolRefresh').click();await loaded();assert.match(await page.locator('#myPoolStatus').textContent(),/查询失败/);assert.equal(await page.locator('#myPoolRecords section').count(),0);checks++;
 fail=false;await page.locator('#myPoolRefresh').click();await loaded();assert.equal(await page.locator('#myPoolRecords section').count(),5);checks++;
 await page.screenshot({path:path.join(os.tmpdir(),'postmark-participant-page-'+width+'.png')});assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth));checks++;
 function unitPage(row,url){
  const pages=Math.max(1,Math.ceil(row.units.length/25));
  const n=Math.min(pages,Number(url.searchParams.get('unit_page')||1));
  return {...row,...summary(row),units:row.units.slice((n-1)*25,n*25),unit_page:n,unit_pages:pages};
 }
 const large=rows.find(r=>r.letter_id===12);
 large.units=Array.from({length:51},(_,i)=>({unit_id:100+i,code:'PAGE-UNIT-'+(i+1),state:'sent'}));
 await open(12);
 assert.equal(await card(12).locator('.pm-unit').count(),25);checks++;
 await card(12).locator('textarea').fill('翻页时的回信地址');
 await card(12).locator('input[type=number]').fill('2');
 await card(12).getByRole('button',{name:'实物下一页'}).click();
 await card(12).getByText('PAGE-UNIT-26',{exact:true}).waitFor();
 assert.equal(await card(12).locator('textarea').inputValue(),'翻页时的回信地址');assert.equal(await card(12).locator('input[type=number]').inputValue(),'2');checks++;
 large.revision++;
 await card(12).getByRole('button',{name:'实物下一页'}).click();await card(12).getByText(/当前草稿已保留/).waitFor();
 assert.equal(await card(12).locator('textarea').inputValue(),'翻页时的回信地址');checks++;
 await page.locator('#myPoolRefresh').click();await loaded();await open(12);
 await card(12).getByRole('button',{name:'实物下一页'}).click();await card(12).getByText('PAGE-UNIT-26',{exact:true}).waitFor();
 await card(12).locator('textarea').fill('保存在第二页');await card(12).getByRole('button',{name:'保存我的地址／数量'}).click();await loaded();
 assert.match(await card(12).textContent(),/实物第 2 \/ 3 页/);checks++;
 verified=false;await page.locator('#myPoolRefresh').click();await loaded();assert(await page.locator('#verifyPoolEmail').isVisible());assert(await page.locator('#participantScan').isDisabled());assert.equal(await page.locator('#myPoolRecords section').count(),0);checks++;
 assert.deepEqual(errors,[]);checks++;await page.close();
}console.log('PASS: '+checks+' participant pagination UI checks; lazy details, independent drafts, locks, off-page receipts, queued duplicate scans, filters, retries and mobile. No real mail.');}
finally{await browser.close();}})().catch(e=>{console.error(e);process.exit(1);});
