const assert=require('node:assert/strict');
const path=require('node:path');
const {chromium}=require(path.join(process.env.QSL_NODE_MODULES,'playwright'));
const base='http://127.0.0.1:8090';

async function exercise(browser,width){
  const page=await browser.newPage({viewport:{width,height:820},locale:'zh-CN',colorScheme:width===320?'dark':'light'});
  const errors=[],writes=[];
  page.on('pageerror',e=>errors.push(e.message));
  page.on('dialog',dialog=>dialog.accept());
  await page.addInitScript(()=>{
    window.framesToScan=[];window.stops=0;
    window.BarcodeDetector=class {async detect(){return window.framesToScan.length?[{rawValue:window.framesToScan.shift()}]:[];}};
    Object.defineProperty(navigator,'mediaDevices',{value:{getUserMedia:async()=>({getTracks:()=>[{stop:()=>window.stops++}]})}});
    Object.defineProperty(HTMLMediaElement.prototype,'srcObject',{set(v){this.stream=v;},get(){return this.stream;}});
    HTMLMediaElement.prototype.play=async()=>{};
  });
  const rows=Array.from({length:113},(_,i)=>({id:i+1,code:'测试戳卡-'+(i+1),public_token:(i+1).toString(16).padStart(32,'0'),letter_revision:1,
    letter_id:i<5?1:2,letter_no:i<5?'PM-1':'PM-2',participant_id:i<12?'alice':'bob',display_name:i<12?'甲':'乙',name:'戳卡',stamp_name:'测试戳',
    email:i<12?'alice@example.test':'bob@example.test',return_address:i<12&&i%2?'地址乙':'地址甲',can_batch:true,state:'ready'}));
  const batches=[];
  let release,delay=false,lookupStarted,failSend=true;
  const delayedLookup=new Promise(resolve=>{lookupStarted=resolve;});
  await page.route('**/api/**',async route=>{
    const req=route.request(),url=new URL(req.url()),params=url.searchParams;
    let data;
    if(url.pathname==='/api/site')data={site_name:'测试',account_login:true};
    else if(url.pathname==='/api/dispatch'){
      const person=params.get('participant'),ready=rows.filter(r=>r.can_batch && (!person||person===r.participant_id));
      const view=params.get('view');
      if(req.method()==='POST'){
        const body=req.postDataJSON();writes.push(body);
        if(body.action==='pack_all'){
          assert.equal(body.participant,'bob');assert.equal(body.digest,'fixture-digest');
          const packed=rows.filter(r=>r.participant_id==='bob'&&r.can_batch);
          packed.forEach(r=>{r.can_batch=false;r.state='batched';});
          return route.fulfill({json:{data:{count:packed.length,batch_count:2}}});
        }
        const units=body.units.map(u=>rows.find(r=>r.id===u.id));const id=writes.length;
        for(const unit of units)Object.assign(unit,{state:'batched',can_batch:false,batch_id:id,batch_no:'RT-'+id,batch_revision:1,batch_address:body.return_address,batch_status:'draft',batch_token:(100+id).toString(16).padStart(32,'0')});
        batches.push(...units);data={id};
      }else if(req.method()==='PUT'){
        if(failSend){failSend=false;return route.fulfill({status:503,json:{error:'登记失败，请重试。'}});}
        const body=req.postDataJSON();writes.push(body);
        for(const row of batches.filter(r=>r.batch_id===Number(params.get('id'))))Object.assign(row,{batch_status:'sent',dispatch_date:body.sent_date,tracking_number:body.tracking_number});
        data={updated:true};
      }else if(view==='batch_users'){
        const people=[...new Set(batches.map(r=>r.participant_id))].map(id=>{
          const records=batches.filter(r=>r.participant_id===id);
          return {...records[0],batch_count:new Set(records.map(r=>r.batch_id)).size,draft_count:new Set(records.filter(r=>r.batch_status==='draft').map(r=>r.batch_id)).size};
        });
        data={rows:people,page:1,pages:1,total:people.length};
      }else if(view==='ready_users' || view==='users'){
        const groups=[...new Set(rows.map(r=>r.participant_id))].map(id=>{
          const group=rows.filter(r=>r.participant_id===id && r.can_batch);
          return {...rows.find(r=>r.participant_id===id),ready_count:group.length,source_letters:new Set(group.map(r=>r.letter_id)).size};
        }).filter(p=>view==='users'||p.ready_count);
        data={rows:groups,total:groups.length,page:1,pages:1};
      }else if(view==='list'){
        const n=Number(params.get('page')||1),size=Number(params.get('page_size')||25);
        if(person && params.get('state')!=='ready')throw Error('装包区必须只取待寄件');
        data={rows:ready.slice((n-1)*size,n*size),total:ready.length,page:n,pages:Math.max(1,Math.ceil(ready.length/size)),
          counts:{ready:ready.length,total:ready.length,letters:new Set(ready.map(r=>r.letter_id)).size}};
      }else if(view==='unit'){
        if(delay){delay=false;await new Promise(resolve=>{release=resolve;lookupStarted();});}
        data=rows.find(r=>r.code===params.get('code'));
      }else if(view==='ready')data=ready.length>100?{total:ready.length,batches:2,addresses:['地址甲'],digest:'fixture-digest'}:ready;
      else if(view==='batches'){
        const result=batches.filter(r=>(!person||r.participant_id===person) && (!params.has('token')||!params.get('token')||r.batch_token===params.get('token')));
        data={rows:result,page:1,pages:1,total:new Set(result.map(r=>r.batch_id)).size};
      }else throw Error('未知视图 '+view);
    }else throw Error(url.pathname);
    await route.fulfill({json:{data}});
  });
  await page.goto(base+'/dispatch');
  if(width>600)await page.getByRole('button',{name:'按参与人装包',exact:true}).click();
  const alice=page.locator('.pack-person').filter({has:page.locator('.pack-person-toggle',{hasText:'alice@example.test'})});
  const bob=page.locator('.pack-person').filter({has:page.locator('.pack-person-toggle',{hasText:'bob@example.test'})});
  await alice.locator('.pack-person-toggle').click();
  await alice.getByLabel('选择 测试戳卡-1',{exact:true}).waitFor();
  assert.match(await alice.locator('.pack-person-toggle').innerText(),/12 件待装/);
  assert.equal(await alice.locator('#dispatchRows input').count(),5);
  if(width===320){
    await alice.locator('.pack-person-toggle').evaluate(el=>el.scrollIntoView({block:'start'}));
    await page.screenshot({path:path.join(require('node:os').tmpdir(),'postmark-grouped-packing-320.png')});
  }
  await alice.locator('#dispatchCamera').click();
  await page.evaluate(()=>framesToScan.push('测试戳卡-6','测试戳卡-6','测试戳卡-13'));
  await alice.locator('#dispatchStatus').getByText(/参与人不匹配/).waitFor();
  assert.equal(await page.evaluate(()=>stops),0);
  await alice.locator('#dispatchAddress').fill('手填回信地址');
  const beforeWrites=writes.length;
  for(const [lang,expected] of [['en','Participant mismatch. Item not added.'],['ja','参加者が異なるため追加できません。'],['fr','Participant différent. Objet non ajouté.'],['ru','Другой участник. Предмет не добавлен.'],['zh','参与人不匹配，未装入。']]){
    await page.evaluate(code=>QslI18n.setLanguage(code),lang);
    await alice.locator('#dispatchStatus').getByText(expected,{exact:true}).waitFor();
    assert.equal(await alice.locator('#dispatchAddress').inputValue(),'手填回信地址');
    assert.equal(writes.length,beforeWrites);
  }
  await alice.locator('.pack-person-toggle').click();await page.evaluate(()=>framesToScan.push('测试戳卡-1'));
  await page.waitForFunction(()=>document.querySelector('#dispatchAddressHint').textContent.includes('已选 2 件'));
  await alice.locator('.pack-person-toggle').click();
  assert.equal(await alice.locator('#dispatchAddress').inputValue(),'手填回信地址');
  await alice.locator('.pack-review summary').click();assert.equal(await alice.locator('.pack-review li').count(),2);
  await alice.locator('#dispatchCreate').click();await alice.locator('#dispatchStatus').getByText(/已装入 2 件/).waitFor();
  assert.deepEqual(writes[0].units.map(r=>r.id),[6,1]);assert.equal(writes[0].return_address,'手填回信地址');
  await alice.locator('#dispatchQuickPack').click();await alice.locator('.pack-address-choices button').first().waitFor();
  assert.equal(writes.length,1);
  await alice.locator('.pack-address-choices button').first().click();await alice.locator('#dispatchQuickPack').click();
  await alice.locator('#dispatchStatus').getByText(/已装入 10 件/).waitFor();
  assert.deepEqual(writes[1].units.map(r=>r.id),[2,3,4,5,7,8,9,10,11,12]);
  assert(await alice.locator('#dispatchQuickPack').isDisabled());
  const returns=page.locator('#dispatchBatches');
  const owner=returns.getByRole('button',{name:/alice@example.test/});
  await owner.click();
  assert.equal(await returns.locator('.return-detail').count(),0);
  await returns.getByRole('button',{name:/RT-1/}).click();
  assert.deepEqual(await returns.locator('.return-units strong').allTextContents(),['测试戳卡-6','测试戳卡-1']);
  await returns.getByLabel('单号（选填）').fill('SAVED-DRAFT');
  await returns.getByRole('button',{name:/RT-2/}).click();
  assert.equal(await returns.locator('.return-units li').count(),10);
  assert.equal(await returns.getByLabel('单号（选填）').inputValue(),'');
  await owner.click();await owner.click();await returns.getByRole('button',{name:/RT-1/}).click();
  assert.equal(await returns.getByLabel('单号（选填）').inputValue(),'SAVED-DRAFT');
  await bob.locator('.pack-person-toggle').click();await bob.getByLabel('选择 测试戳卡-13',{exact:true}).waitFor();
  delay=true;await bob.locator('#dispatchScanCode').fill('测试戳卡-13');await bob.locator('#dispatchScanCode').press('Enter');
  await delayedLookup;
  await page.waitForFunction(()=>document.querySelector('#dispatchQuickPack').disabled);
  await bob.locator('#dispatchScanCode').fill('测试戳卡-14');await bob.locator('#dispatchScanCode').press('Enter');
  await alice.locator('.pack-person-toggle').click();release();
  await alice.locator('#dispatchCamera').click();await page.evaluate(batch=>framesToScan.push(batch),base+'/return-parcel?token='+batches[0].batch_token);
  await page.waitForFunction(()=>document.querySelector('#dispatchStatus')?.textContent.includes('RT-1'));
  assert.match(await alice.locator('#dispatchStatus').innerText(),/共 2 件/);
  assert.equal(await alice.locator('#dispatchAddressHint').innerText(),'');
  assert.equal(writes.length,2);
  await bob.locator('.pack-person-toggle').click();
  await bob.locator('#dispatchScanCode').fill('测试戳卡-13');await bob.locator('#dispatchScanCode').press('Enter');
  await bob.locator('#dispatchAddressHint').getByText(/已选 1 件/).waitFor();
  await bob.locator('#dispatchAddress').fill('乙的批次地址');
  await bob.locator('#dispatchScanCode').fill(base+'/return-parcel?token='+batches[0].batch_token);await bob.locator('#dispatchScanCode').press('Enter');
  await bob.locator('#dispatchStatus').getByText(/显示总包 RT-1/).waitFor();
  assert.equal(await returns.locator('.return-units li').count(),2);
  await returns.getByRole('button',{name:'返回参与人名单'}).click();
  assert.match(await bob.locator('#dispatchAddressHint').innerText(),/已选 1 件/);
  assert.equal(await bob.locator('#dispatchAddress').inputValue(),'乙的批次地址');
  await bob.getByRole('button',{name:'分 2 批装入全部 101 件'}).click();
  await bob.locator('#dispatchStatus').getByText(/已装入 101 件，已建立 2 个待寄批次/).waitFor();
  assert.equal(writes.length,3);
  await owner.click();await returns.getByRole('button',{name:/RT-1/}).click();
  await returns.getByLabel('实际寄回日期').fill('20261119');
  const send=returns.getByRole('button',{name:'登记已寄出'});
  await send.click();await returns.getByRole('alert').getByText('登记失败，请重试。').waitFor();
  assert.equal(await returns.getByLabel('单号（选填）').inputValue(),'SAVED-DRAFT');
  await returns.getByLabel('寄回物流公司').selectOption('ups');
  assert(await returns.getByLabel('寄回单号').evaluate(e=>e.required));
  await send.click();await returns.locator('.return-sent').getByText(/2026-11-19 · SAVED-DRAFT/).waitFor();
  assert.deepEqual(writes[3],{action:'send',revision:1,sent_date:'2026-11-19',tracking_number:'SAVED-DRAFT',carrier:'ups'});
  assert.equal(await returns.locator('input[name=tracking]').count(),0);
  assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1));
  assert.deepEqual(errors,[]);await page.close();
}
(async()=>{
  const browser=await chromium.launch({channel:'chrome',headless:true});
  try{for(const width of [320,1440])await exercise(browser,width);
    console.log('PASS: participant accordion, cross-page all/partial packing, mixed addresses, camera deduplication, queued scans, context switch and batch stop.');
  }finally{await browser.close();}
})().catch(error=>{console.error(error);process.exitCode=1;});
