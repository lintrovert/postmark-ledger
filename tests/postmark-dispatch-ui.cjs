const assert=require('node:assert/strict'),path=require('node:path'),os=require('node:os');
const {chromium}=require(path.join(process.env.QSL_NODE_MODULES,'playwright'));
(async()=>{const browser=await chromium.launch({headless:true,channel:'chrome'});let checks=0;
try{for(const width of [1440,320]){
 const page=await browser.newPage({viewport:{width,height:1000}}),errors=[],writes=[];page.on('pageerror',e=>errors.push(e.message));page.on('dialog',d=>d.accept());await page.addInitScript(()=>sessionStorage.setItem('qsl_admin_token','fixture'));
 let rows=[1,2,3].map(id=>({id,code:'20261117-纪念-戳卡-'+id,public_token:String(id).repeat(32),letter_id:id,letter_no:'PM-'+id,letter_revision:1,participant_id:id===3?'bob':'alice',user_id:id===3?'P-bob':'P-alice',display_name:id===3?'Bob':'Alice',email:id===3?'bob@example.test':'alice@example.test',return_address:'回信地址',name:'戳卡',stamp_name:'纪念戳',stamp_number:'',mailing_mode:'enclosed',state:'ready',can_batch:true,owner:'root'}));
 let own={owner:'root',letter_id:1,letter_no:'PM-1',requested_postmark:'纪念戳',revision:1,display_name:'Alice',return_address:'回信地址',sent_date:'2026-11-17',expected_send_date:'2026-11-20',can_edit_address:true,can_edit_quantity:false,items:[{item_id:1,name:'纪念戳 / 戳卡',quantity:2}],units:[{unit_id:1,code:rows[0].code,state:'sent'},{unit_id:2,code:rows[1].code,state:'sent'}]};
 let delivered=false;
 await page.route('**/api/**',async route=>{const req=route.request(),url=new URL(req.url()),name=url.pathname.split('/').pop();let data={};
  if(name==='site')data={product:'postmark',site_name:'Test',account_login:true,permissions:{cards:true,notifications:true}};
  else if(name==='dispatch'){
   if(req.method()==='POST'){const body=req.postDataJSON();writes.push(body);for(const unit of body.units){const row=rows.find(r=>r.id===unit.id);Object.assign(row,{batch_id:1,batch_no:'RT-1',batch_status:'draft',batch_revision:1,batch_address:body.return_address,batch_token:'d'.repeat(32),state:'batched',can_batch:false});}data={id:1};}
   else if(req.method()==='PUT'){writes.push(req.postDataJSON());for(const row of rows.filter(r=>r.batch_id===1))Object.assign(row,{batch_status:'sent',state:'sent',dispatch_date:'2026-11-17'});data={updated:true};}
   else {
    const view=url.searchParams.get('view'),participant=url.searchParams.get('participant');
    if(view==='users'||view==='ready_users'){const people=[...new Map(rows.map(r=>[r.participant_id,r])).values()];const q=url.searchParams.get('q')||'';const matches=people.filter(person=>(person.email+' '+person.display_name).toLowerCase().includes(q.toLowerCase()));data={rows:matches,total:matches.length,page:1,pages:1};}
    else if(view==='unit')data=rows.find(r=>r.public_token===url.searchParams.get('token')||r.code===url.searchParams.get('code'));
    else if(view==='ready')data=rows.filter(r=>r.participant_id===participant&&r.can_batch);
    else {const list=rows.filter(r=>(!participant||r.participant_id===participant)&&(view!=='batches'||r.batch_id));data={rows:list,page:1,pages:1,total:view==='batches'?new Set(list.map(r=>r.batch_id)).size:list.length,counts:{letters:new Set(list.map(r=>r.letter_id)).size,total:list.length,batches:new Set(list.filter(r=>r.state==='batched').map(r=>r.batch_id)).size,missing:0,ready:list.filter(r=>r.can_batch).length,sent:list.filter(r=>r.state==='sent').length}};}
   }
  }else if(name==='my-pool'){if(req.method()==='PUT'){const body=req.postDataJSON();assert(!('quantities' in body),'quantity locked after original mailing');writes.push(body);own.return_address=body.return_address;own.revision++;}data={verified:true,user_id:'P-alice',rows:[own],page:1,pages:1,total:1,unit_total:own.units.length};}
  else if(name==='participant-receive'){writes.push(req.postDataJSON());delivered=true;own.can_edit_address=false;own.units.forEach(u=>u.state='delivered');data={received:2,message:'已签收 2 件。'};}
  else if(name==='unit-events'){
   if(req.method()==='GET')data={events:[{id:1,stage:'recipient',status:'received',event_date:'2026-11-17',actor:'alice',can_edit:true,deleted:0}],audit:[]};
   else {writes.push(req.postDataJSON());data={updated:true};}
  }else throw Error('Unexpected API '+name);
  await route.fulfill({json:{data}});
 });
 await page.goto('http://127.0.0.1:8090/dispatch');if(width===320)await page.getByRole('button',{name:'全部实物',exact:true}).click();await page.locator('#dispatchRows input').first().waitFor();
 await page.locator('#dispatchUser').selectOption('alice');await page.waitForFunction(()=>!document.querySelector('#dispatchRefresh').disabled);assert.match(await page.locator('#dispatchCounts').textContent(),/2 封来源信件 · 2 件/);checks++;
 async function scan(id){await page.evaluate(()=>document.querySelector('#dispatchStatus').textContent='');await page.locator('#dispatchScanCode').fill('http://127.0.0.1:8090/parcel?token='+String(id).repeat(32)+'&unit=1');const response=page.waitForResponse(r=>r.url().includes('view=unit'));await page.locator('#dispatchScanForm button[type=submit]').click();await response;await page.waitForFunction(()=>document.querySelector('#dispatchStatus').textContent!=='');}
 await scan(1);await scan(1);assert.match(await page.locator('#dispatchStatus').textContent(),/已扫描/);assert.equal(await page.locator('#dispatchRows input:checked').count(),1);checks++;
 await scan(3);assert.match(await page.locator('#dispatchStatus').textContent(),/参与人不匹配/);assert.equal(await page.locator('#dispatchRows input:checked').count(),1);checks++;
 await page.locator('#dispatchSelect').click();assert.equal(await page.locator('#dispatchRows input:checked').count(),2);await page.locator('#dispatchQuickPack').click();await page.locator('#dispatchBatches h3').filter({hasText:'RT-1'}).waitFor();assert.deepEqual(writes[0].units.map(u=>u.id),[1,2]);checks++;
 assert((await page.locator('#dispatchBatches a').first().getAttribute('href')).includes('return-parcel'));assert((await page.locator('#dispatchBatches a').last().getAttribute('href')).includes('batch=1'));checks+=2;
 await page.screenshot({path:path.join(os.tmpdir(),`postmark-dispatch-${width}.png`)});assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth));checks++;
 const batchForm=page.locator('#dispatchBatches form').first();
 await batchForm.locator('[name=date]').fill('20261119');await batchForm.locator('[name=tracking]').fill('LOCAL-TRACK');
 await page.locator('#dispatchScanCode').fill('http://127.0.0.1:8090/letters');await page.locator('#dispatchScanForm button[type=submit]').click();
 assert.equal(await batchForm.locator('[name=date]').inputValue(),'2026-11-19');
 await page.getByRole('button',{name:'登记已寄出'}).click();await page.locator('#dispatchBatches p').filter({hasText:'已寄出：'}).waitFor();assert.equal(writes.at(-1).action,'send');assert.equal(writes.at(-1).sent_date,'2026-11-19');assert.equal(writes.at(-1).tracking_number,'LOCAL-TRACK');checks+=3;
 await page.goto('http://127.0.0.1:8090/my-pool');await page.getByRole('button',{name:'查看明细／修改资料'}).click();await page.locator('#myPoolRecords textarea').waitFor();assert(await page.locator('#myPoolRecords input[type=number]').isDisabled());assert(await page.locator('#myPoolRecords textarea').isEnabled());checks++;
 await page.locator('#myPoolRecords textarea').fill('新的回信地址');await page.getByRole('button',{name:'保存我的地址／数量'}).click();await page.waitForFunction(()=>document.querySelector('#myPoolStatus').textContent==='已保存自己的资料。');assert.equal(writes.at(-1).return_address,'新的回信地址');checks++;
 await page.locator('#participantScan').fill('http://127.0.0.1:8090/return-parcel?token='+'d'.repeat(32));await page.locator('#participantScanForm button[type=submit]').click();await page.waitForFunction(()=>document.querySelector('#participantScanStatus').textContent==='已签收 2 件。');assert(delivered);await page.waitForFunction(()=>document.querySelector('#myPoolRecords textarea')?.disabled);assert(await page.locator('#myPoolRecords textarea').isDisabled());checks++;
 const writesBefore=writes.length;await page.locator('#participantScan').fill('http://127.0.0.1:8090/return-parcel?token='+'d'.repeat(32));await page.locator('#participantScanForm button[type=submit]').click();assert.match(await page.locator('#participantScanStatus').textContent(),/已扫描/);assert.equal(writes.length,writesBefore);checks++;
 await page.getByRole('button',{name:'状态／历史'}).first().click();await page.locator('#unitEventsDialog').waitFor();await page.locator('#unitEventsDialog').getByRole('button',{name:'撤销登记'}).click();await page.waitForFunction(()=>document.querySelector('#unitEventsDialog').textContent.includes('状态已更新'));assert.equal(writes.at(-1).event_id,1);checks++;
 assert.deepEqual(errors,[]);await page.close();
}console.log('PASS: '+checks+' dispatch/participant UI checks; user counts, bulk/scan packing, return QR, receipt, edit locks, state history. No real mail.');}
finally{await browser.close();}})().catch(e=>{console.error(e);process.exit(1);});
