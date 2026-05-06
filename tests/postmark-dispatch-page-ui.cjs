const assert=require('node:assert/strict'),path=require('node:path'),os=require('node:os');
const {chromium}=require(path.join(process.env.QSL_NODE_MODULES,'playwright'));
(async()=>{const browser=await chromium.launch({headless:true,channel:'chrome'});let checks=0;
try{for(const width of [1440,320]){
 const page=await browser.newPage({viewport:{width,height:1000}}),errors=[],writes=[],reads=[];
 page.on('pageerror',e=>errors.push(e.message));page.on('dialog',d=>d.accept());await page.addInitScript(()=>sessionStorage.setItem('qsl_admin_token','fixture'));
 const token=id=>id.toString(16).padStart(32,'0');
 let rows=Array.from({length:63},(_,i)=>({id:i+1,code:'20261118-纪念-戳卡-'+(i+1),public_token:token(i+1),letter_id:i<32?1:2,letter_no:'PM-'+(i<32?1:2),letter_revision:1,participant_id:i===62?'bob':'alice',display_name:i===62?'Bob':'Alice',email:i===62?'bob@example.test':'alice@example.test',return_address:'回信地址',name:'戳卡',stamp_name:'测试戳',stamp_number:'',mailing_mode:'enclosed',state:'ready',can_batch:true,owner:'root'}));
 let batches=Array.from({length:7},(_,i)=>Array.from({length:i===0?30:1},(_,j)=>({...rows[0],id:1000+i*100+j,code:'批次件-'+i+'-'+j,batch_id:i+1,batch_no:'RT-'+(i+1),batch_token:token(100+i),batch_status:'draft',batch_revision:1,batch_address:'批次回信地址',state:'batched',can_batch:false})));
 let fail=false;
 const paginate=(list,n,size)=>{const pages=Math.max(1,Math.ceil(list.length/size)),current=Math.min(n,pages);return {rows:list.slice((current-1)*size,current*size),page:current,pages,total:list.length};};
 await page.route('**/api/**',async route=>{const req=route.request(),url=new URL(req.url()),name=url.pathname.split('/').pop();let data={};
  if(name==='site')data={product:'postmark',site_name:'Test',account_login:true,permissions:{cards:true}};
  else if(name==='dispatch'){
   if(req.method()==='POST'){
    const body=req.postDataJSON();writes.push(body);const id=batches.length+1,units=body.units.map(u=>rows.find(r=>r.id===u.id));
    for(const r of units)Object.assign(r,{batch_id:id,batch_no:'RT-'+id,batch_token:token(100+id-1),batch_status:'draft',batch_revision:1,batch_address:body.return_address,state:'batched',can_batch:false});
    batches.push(units);data={id};
   }else{
    const view=url.searchParams.get('view'),person=url.searchParams.get('participant'),q=url.searchParams.get('q')||'',state=url.searchParams.get('state'),n=Number(url.searchParams.get('page')||1);reads.push(url.search);
    if(view==='users'||view==='ready_users'){const people=[rows[0],rows.at(-1)];const q=url.searchParams.get('q')||'';const matches=people.filter(person=>(person.email+' '+person.display_name).toLowerCase().includes(q.toLowerCase()));data={rows:matches,total:matches.length,page:1,pages:1};}
    else if(view==='unit')data=rows.find(r=>r.public_token===url.searchParams.get('token')||r.code===url.searchParams.get('code'));
    else if(view==='ready')data=rows.filter(r=>r.participant_id===person&&r.can_batch);
    else if(view==='batches'){
     const groups=batches.filter(b=>(!person||b[0].participant_id===person)&&(!url.searchParams.get('token')||b[0].batch_token===url.searchParams.get('token'))).slice().reverse(),meta=paginate(groups,n,5);data={...meta,rows:meta.rows.flat()};
    }else{
     if(q==='slow')await new Promise(r=>setTimeout(r,450));
     if(fail){await route.fulfill({status:503,json:{error:'分页查询失败，请刷新重试。'}});return;}
     const list=rows.filter(r=>(!person||r.participant_id===person)&&(!state||r.state===state)&&(!q||q==='slow'||r.code.includes(q))),meta=paginate(list,n,25);
     data={...meta,counts:{total:list.length,letters:new Set(list.map(r=>r.letter_id)).size,batches:new Set(list.filter(r=>r.state==='batched').map(r=>r.batch_id)).size,missing:0,ready:list.filter(r=>r.can_batch).length,sent:0}};
    }
   }
  }else throw Error('Unexpected API '+name);
  try{await route.fulfill({json:{data}});}catch(e){if(!/closed|handled/.test(e.message))throw e;}
 });
 const loaded=()=>page.waitForFunction(()=>!document.querySelector('#dispatchRefresh').disabled);
 async function scan(value){await page.evaluate(()=>document.querySelector('#dispatchStatus').textContent='');await page.locator('#dispatchScanCode').fill(value);await page.locator('#dispatchScanForm button[type=submit]').click();await page.waitForFunction(()=>document.querySelector('#dispatchStatus').textContent!=='');}
 const scanUnit=id=>scan('http://127.0.0.1:8090/parcel?token='+token(id)+'&unit=1');
 await page.goto('http://127.0.0.1:8090/dispatch');if(width===320)await page.getByRole('button',{name:'全部实物',exact:true}).click();await loaded();
 assert.equal(await page.locator('#dispatchRows input').count(),25);assert.match(await page.locator('#dispatchCounts').textContent(),/63 件/);checks++;
 await page.locator('#dispatchUser').selectOption('alice');await loaded();assert.match(await page.locator('#dispatchCounts').textContent(),/2 封来源信件 · 62 件/);checks++;
 await page.locator('#dispatchRows input').first().check();await page.locator('#dispatchAddress').fill('明确填写的地址');
 await page.locator('#directorySearch').fill('bob');
 await page.locator('#directoryForm button[type=submit]').click();
 await page.waitForFunction(()=>document.querySelector('#directoryStatus').textContent.includes('共 1 人'));
 assert.equal(await page.locator('#dispatchUser').inputValue(),'alice');
 assert.equal(await page.locator('#dispatchRows input:checked').count(),1);
 assert.equal(await page.locator('#dispatchAddress').inputValue(),'明确填写的地址');checks++;
 await page.locator('#dispatchPagination').getByRole('button',{name:'下一页'}).click();await loaded();
 assert.match(await page.locator('#dispatchAddressHint').textContent(),/已选 1 件/);assert.equal(await page.locator('#dispatchAddress').inputValue(),'明确填写的地址');checks++;
 await page.locator('#dispatchRows input').first().check();assert.match(await page.locator('#dispatchAddressHint').textContent(),/已选 2 件/);checks++;
 await scanUnit(62);assert.match(await page.locator('#dispatchAddressHint').textContent(),/已选 3 件，来自 2 封信/);assert(reads.some(r=>r.includes('view=unit')));checks++;
 await scanUnit(62);assert.match(await page.locator('#dispatchStatus').textContent(),/已扫描/);assert.match(await page.locator('#dispatchAddressHint').textContent(),/已选 3 件/);checks++;
 await scanUnit(63);assert.match(await page.locator('#dispatchStatus').textContent(),/参与人不匹配/);assert.match(await page.locator('#dispatchAddressHint').textContent(),/已选 3 件/);checks++;
 await page.locator('#dispatchAddress').fill('跨页合并地址');await page.locator('#dispatchCreate').click();await loaded();
 assert.deepEqual(writes[0].units.map(u=>u.id),[1,26,62]);assert.equal(writes[0].return_address,'跨页合并地址');checks++;
 await page.locator('#dispatchQuickPack').click();await loaded();assert.equal(writes[1].units.length,59);assert(!writes[1].units.some(u=>[1,26,62,63].includes(u.id)));checks++;
 // A batch with 30 pieces remains complete even when it is outside the batch page.
 await scan('http://127.0.0.1:8090/return-parcel?token='+token(100));await loaded();
 assert.match(await page.locator('#dispatchStatus').textContent(),/RT-1，共 30 件/);assert.equal(await page.locator('#dispatchBatches h3').count(),1);assert.match(await page.locator('#dispatchBatches h3').textContent(),/30 件/);checks++;
 await page.locator('#dispatchState').selectOption('ready');await loaded();assert.equal(await page.locator('#dispatchRows input').count(),0);assert.equal(await page.locator('#dispatchBatches h3').count(),5);checks++;
 await page.locator('#dispatchBatchPagination').getByRole('button',{name:'下一页'}).click();await loaded();assert.equal(await page.locator('#dispatchBatches h3').count(),4);assert.match(await page.locator('#dispatchBatches h3').last().textContent(),/30 件/);checks++;
 await page.locator('#dispatchState').selectOption('');await loaded();
 await page.locator('#dispatchSearch').fill('slow');await page.waitForRequest(r=>r.url().includes('q=slow'));
 await page.locator('#dispatchSearch').fill('戳卡-62');await page.waitForRequest(r=>new URL(r.url()).searchParams.get('q')==='戳卡-62');await loaded();await page.waitForTimeout(500);
 assert.equal(await page.locator('#dispatchRows input').count(),1);assert.match(await page.locator('#dispatchRows').textContent(),/戳卡-62/);checks++;
 await page.locator('#dispatchSearch').fill('no-results');await page.waitForRequest(r=>r.url().includes('q=no-results'));await loaded();assert.match(await page.locator('#dispatchRows').textContent(),/暂无匹配/);assert.match(await page.locator('#dispatchPagination').textContent(),/1 \/ 1 页 · 共 0 件/);checks++;
 await page.locator('#dispatchSearch').fill('');await page.waitForRequest(r=>new URL(r.url()).searchParams.get('view')==='list'&&new URL(r.url()).searchParams.get('q')==='');await loaded();
 fail=true;await page.locator('#dispatchRefresh').click();await loaded();assert.match(await page.locator('#dispatchStatus').textContent(),/查询失败/);assert.equal(await page.locator('#dispatchRows input').count(),0);checks++;
 fail=false;await page.locator('#dispatchRefresh').click();await loaded();assert.equal(await page.locator('#dispatchRows input').count(),25);checks++;
 await page.locator('#dispatchUser').selectOption('');await loaded();
 rows.push({...rows[0],id:64,code:'20261118-纪念-戳卡-64',public_token:token(64),participant_id:'charlie',display_name:'Charlie',email:'charlie@example.test',state:'ready',can_batch:true,batch_id:null});
 await scanUnit(64);await loaded();assert.equal(await page.locator('#dispatchUser').inputValue(),'charlie');assert.match(await page.locator('#dispatchAddressHint').textContent(),/已选 1 件/);checks++;
 await page.screenshot({path:path.join(os.tmpdir(),'postmark-dispatch-page-'+width+'.png')});assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth));checks++;
 assert.deepEqual(errors,[]);checks++;await page.close();
}console.log('PASS: '+checks+' dispatch pagination UI checks; off-page scans, deduplication, selection, full batches, quick packing, race cancellation, error recovery. No real mail.');}
finally{await browser.close();}})().catch(e=>{console.error(e);process.exit(1);});
