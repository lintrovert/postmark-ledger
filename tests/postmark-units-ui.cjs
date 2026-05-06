const assert=require('node:assert/strict'),path=require('node:path'),os=require('node:os');
const {chromium}=require(path.join(process.env.QSL_NODE_MODULES,'playwright'));
(async()=>{const browser=await chromium.launch({headless:true,channel:'chrome'});let checks=0;
try{for(const width of [1440,320])for(const theme of ['light','dark']){
 const page=await browser.newPage({viewport:{width,height:1000},colorScheme:theme}),errors=[],writes=[];page.on('pageerror',e=>errors.push(e.message));page.on('dialog',d=>d.accept());
 await page.addInitScript(()=>{sessionStorage.setItem('qsl_admin_token','fixture');window.print=()=>window.printCalls=(window.printCalls||0)+1;window.scanQueue=[];window.cameraStops=0;window.BarcodeDetector=class{async detect(){return window.scanQueue.length?[{rawValue:window.scanQueue.shift()}]:[];}};Object.defineProperty(navigator,'mediaDevices',{value:{getUserMedia:async()=>({getTracks:()=>[{stop:()=>window.cameraStops++}]})}});HTMLMediaElement.prototype.play=async()=>{};Object.defineProperty(HTMLMediaElement.prototype,'srcObject',{set(v){this.mockStream=v;},get(){return this.mockStream;}});});
 const letter={id:1,revision:1,record_kind:'postmark',letter_no:'PM-UI',institution_name:'测试邮局',requested_postmark:'城市纪念',postmark_date:'2026-11-17',sent_date:'2026-11-17',returned_date:null,status:'sent',address:'公开求戳地址',public_token:'a'.repeat(32),created_at:'2026-11-17 08:00:00',notification_email:'',notification_status:'none'};
 const units=[1,2,3].map(id=>({id,item_id:id===3?2:1,member_id:1,code:'20261117-纪念-'+(id===3?'明信片':'戳卡')+'-'+id,public_token:String(id).repeat(32),state:id===3?'direct':'waiting',origin_status:'pending',recipient_status:'pending',mailing_mode:id===3?'direct':'enclosed',received_date:null,dispatch_status:null}));
 let pool={letter,items:[{id:1,name:'戳卡',stamp_name:'城市纪念',stamp_number:'',mailing_mode:'enclosed',quantity:2,allocated:2,retained:0},{id:2,name:'明信片',stamp_name:'城市纪念',stamp_number:'',mailing_mode:'direct',quantity:1,allocated:1,retained:0}],members:[{id:1,email:'alice@example.test',display_name:'Alice',return_address:'私密回信地址',user_id:'P-fixture',allocations:[{item_id:1,quantity:2},{item_id:2,quantity:1}]}],units,messages:[],plan:{code_date:'2026-11-17',stamp_type:'纪念',expected_send_date:'2026-11-20',contact_enabled:false,inventory_closed:false,codes_printed:false},locked:true,notice_locked:false,missing_count:0,waiting_count:2,managed_count:2,direct_count:1,mail_enabled:false};
 const templateDefaults=kind=>Object.assign({enabled:false,bilingual:false},...['zh','en','ja','fr','ru'].map(lang=>({['subject_'+lang]:kind+' {letter_no}',['body_'+lang]:kind==='pool_return'?'参与人 {participant} 已回收，预计 {expected_send_date} 寄回。':'明信片收到后签收。'})));
 const templates={pool_return:templateDefaults('pool_return'),postcard:templateDefaults('postcard')};
 await page.route('**/api/**',async route=>{const req=route.request(),url=new URL(req.url()),name=url.pathname.split('/').pop();let data={};
  if(name==='site')data={product:'postmark',site_name:'求戳信管理系统',account_login:true,permissions:{cards:true,gallery:true,notifications:true,address:true}};
  else if(name==='letters')data=url.searchParams.get('view')==='print'?{cards:[{...letter,record_no:letter.letter_no,call_sign:letter.institution_name}],mail_enabled:false}:url.searchParams.has('token')?letter:{rows:[letter],page:1,pages:1,page_size:25,total:1};
  else if(name==='letter-pool')data=pool;
  else if(name==='letter-images')data=[];
  else if(name==='unit-receive'){
   assert.equal(req.method(),'POST');const input=req.postDataJSON();writes.push(input);letter.returned_date='2026-11-17';
   const chosen=input.package?(input.unit_ids||[]):units.filter(u=>input.token?u.public_token===input.token:u.code===input.code).map(u=>u.id);
   for(const unit of units)if(chosen.includes(unit.id)){unit.origin_status='received';unit.state='received';unit.received_date='2026-11-17';}
   letter.revision++;pool.waiting_count=units.filter(u=>u.mailing_mode==='enclosed'&&!u.received_date).length;data=pool;
  }else if(name==='letter-receive'){writes.push(req.postDataJSON());pool.plan.inventory_closed=true;pool.missing_count=pool.waiting_count;for(const u of units)if(u.state==='waiting')u.state='missing';data=letter;}
  else if(name==='letter-mail-settings'){const kind=url.searchParams.get('kind');assert(['pool_return','postcard'].includes(kind));if(req.method()==='PUT'){writes.push({template:kind});templates[kind]=req.postDataJSON();}data={settings:templates[kind],defaults:templateDefaults(kind),mail_ready:true,from_address:'fixture@example.test'};}
  else if(name==='letter-units-print')data={cards:units.map(u=>({...letter,id:u.id,letter_id:1,public_token:u.public_token,unit:true,record_no:u.code,call_sign:'城市纪念',notification_email:''})),mail_enabled:false};
  else if(name==='letter-print-mark'){writes.push({freeze:req.postDataJSON()});data={frozen:true};}
  else if(name==='settings'||name==='account')data={return_address:'Owner'};
  else if(name==='letter-mail'){assert.equal(req.method(),'GET','postmark printing never mails');data={rows:[],enabled:false};}
  else if(name==='postmark-public')data={letter:{letter_no:'PM-UI',requested_postmark:'城市纪念',sent_date:'2026-11-17',returned_date:'2026-11-17',participant_mode:true,sender_id:'root'},items:units.map(u=>({code:u.code,display_code:u.code.replace(/^\d+-/,''),carrier:u.mailing_mode==='direct'?'明信片':'戳卡',stamp_name:'城市纪念',stamp_number:'',mailing_mode:u.mailing_mode})),package:true,contact:{}};
  else if(name==='return-public')data={batch:{batch_no:'RT-UI',sent_date:'2026-11-17'},items:[{display_code:'纪念-戳卡-1',stamp_name:'城市纪念',carrier:'戳卡'}],count:1,sender_id:'root'};
  else throw Error('Unexpected API '+name);
  await route.fulfill({json:{data}});
 });
 const url=u=>'http://127.0.0.1:8090/parcel?token='+u.public_token+'&unit=1';
 await page.goto('http://127.0.0.1:8090/letters');await page.locator('#records button').click();await page.waitForFunction(()=>!document.querySelector('#poolBody').inert);checks++;
 assert.equal(await page.locator('[name=notification_email]').count(),0,'postmark has no recipient mail');checks++;
 assert.match(await page.locator('#poolReceiptStatus').textContent(),/套寄 2 件，实寄 1 件/);checks++;
 await page.locator('#poolOpenPackage').click();await page.waitForFunction(()=>document.querySelector('#poolSelectionCount').textContent.includes('总包选择模式'));
 assert.equal(await page.locator('#poolUnits input:checked').count(),0,'package defaults unselected');assert.equal(writes.at(-1).package,true);checks+=2;
 async function scan(value){await page.locator('#poolScanCode').fill(value);await page.locator('#poolScanForm button[type=submit]').click();}
 await scan(url(units[0]));assert.equal(await page.locator('#poolUnits input:checked').count(),1);assert.equal(writes.length,1,'selection does not mutate receipt');checks+=2;
 await scan(url(units[0]));assert.match(await page.locator('#poolStatus').textContent(),/已扫描/);assert.equal(await page.locator('#poolUnits input:checked').count(),1);checks++;
 await scan('http://127.0.0.1:8090/parcel?token='+'f'.repeat(32)+'&unit=1');assert.match(await page.locator('#poolStatus').textContent(),/总包不匹配/);assert.equal(writes.length,1);checks++;
 await scan(url(units[2]));assert.match(await page.locator('#poolStatus').textContent(),/实寄件/);assert.equal(await page.locator('#poolUnits input:checked').count(),1);checks++;
 await page.locator('#poolCamera').click();
 await page.locator('#poolScanSection > summary').click();
 await page.locator('.pool-camera-state').waitFor();
 await page.evaluate(values=>scanQueue.push(...values),[url(units[1]),url(units[1]),'http://127.0.0.1:8090/parcel?token='+'f'.repeat(32)+'&unit=1']);await page.waitForFunction(()=>document.querySelector('#poolStatus').textContent.includes('总包不匹配'));
 assert.equal(await page.locator('#poolUnits input:checked').count(),2);assert.equal(await page.evaluate(()=>cameraStops),0,'repeat/mismatch do not stop continuous camera');checks+=2;
 assert.equal(await page.locator('#poolScanSection').evaluate(el=>el.open),false,'single scans leave the section folded');checks++;
 await page.locator('#poolScanSection > summary').click();
 await page.locator('#poolStopScan').click();assert.equal(await page.evaluate(()=>cameraStops),1);checks++;
 await page.locator('#poolConfirmSelection').click();await page.waitForFunction(()=>document.querySelector('#poolStatus').textContent.includes('统一签收'));assert.deepEqual(writes.at(-1).unit_ids,[1,2]);checks++;
 await page.locator('#poolCamera').click();await page.locator('#poolScanSection > summary').click();await page.evaluate(value=>scanQueue.push(value),'http://127.0.0.1:8090/parcel?token='+letter.public_token);await page.waitForFunction(()=>window.cameraStops===2 && document.querySelector('#poolScanSection').open);assert.equal(await page.locator('#poolUnits input:checked').count(),0,'package stops scanner and resets selection');checks++;
 await page.screenshot({path:path.join(os.tmpdir(),`postmark-units-${width}-${theme}.png`)});assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth));checks++;
 await page.locator('#closeEditor').click();await page.goto('http://127.0.0.1:8090/notifications?kind=pool_return');await page.waitForFunction(()=>!document.querySelector('#notificationSettingsFields').disabled);assert.match(await page.locator('#notificationTemplateTitle').textContent(),/参与人/);assert.equal(await page.locator('#notificationEnabled').isChecked(),false);assert.equal(await page.locator('#notificationMailTest').isEnabled(),true);checks+=2;
 await page.locator('#body_zh').fill('回收通知 {participant}');await page.locator('#notificationSave').click();await page.waitForFunction(()=>document.querySelector('#notificationSettingsStatus').textContent==='模板已保存');await page.locator('#postcardTemplateTab').click();await page.waitForFunction(()=>!document.querySelector('#notificationSettingsFields').disabled);assert.equal(await page.locator('#body_zh').inputValue(),'明信片收到后签收。');checks++;
 await page.goto('http://127.0.0.1:8090/shipments?units=1');await page.waitForFunction(()=>document.querySelector('#labelDialog').open&&!document.querySelector('#labelPrint').disabled);assert.equal(writes.filter(w=>w.freeze).length,0);checks++;
 assert((await page.locator('#labelPrintRoot .qsl-print-label').first().getAttribute('data-url')).includes('unit=1'));await page.locator('#labelPrint').click();await page.waitForFunction(()=>window.printCalls===1);assert.deepEqual(writes.find(w=>w.freeze).freeze.letter_ids,[1]);checks+=2;
 await page.goto('http://127.0.0.1:8090/parcel?token='+letter.public_token);await page.locator('#parcelCount').filter({hasText:'共 3 件'}).waitFor();assert(!(await page.locator('#parcelInfo').textContent()).includes('求戳地址'));assert((await page.locator('#parcelItems').textContent()).includes('纪念-戳卡-1'));checks++;
 await page.goto('http://127.0.0.1:8090/return-parcel?token='+'b'.repeat(32));await page.locator('#returnParcelInfo').filter({hasText:'RT-UI'}).waitFor();assert((await page.locator('#returnParcelItems').textContent()).includes('纪念-戳卡-1'));checks++;
 await page.goto('http://127.0.0.1:8090/letters');await page.locator('#records button').click();await page.waitForFunction(()=>!document.querySelector('#poolBody').inert);
 const attempts=[];
 await page.route('**/api/unit-receive',async route=>{
  const body=route.request().postDataJSON();attempts.push(body);
  await new Promise(resolve=>setTimeout(resolve,80));
  if(attempts.length===1){await route.fulfill({status:503,json:{error:'暂时无法核收'}});return;}
  await route.fulfill({json:{data:pool}});
 });
 async function burst(values){
  await page.evaluate(codes=>{
   const input=document.querySelector('#poolScanCode'),form=document.querySelector('#poolScanForm');
   for(const code of codes){input.value=code;form.requestSubmit();}
  },values);
  await page.waitForFunction(()=>!window.PostmarkPool.busy);
 }
 units[0].origin_status='pending';
 await burst([url(units[0]),url(units[1])]);
 assert.match(await page.locator('#poolFailedReceipts').textContent(),new RegExp(units[0].code));checks++;
 units[0].origin_status='received';
 await burst([url(units[0]),url(units[1])]);
 assert(await page.locator('#poolFailedReceipts').isHidden());checks++;
 assert.deepEqual(attempts.map(body=>body.token),[units[0].public_token,units[1].public_token,units[0].public_token]);
 assert.match(await page.locator('#poolStatus').textContent(),/已扫描/);checks+=2;
 // A detector that already holds a frame can resolve after the operator scans a package.
 await page.evaluate(()=>{window.BarcodeDetector=class{detect(){return new Promise(resolve=>{window.releaseOldFrame=resolve;});}};});
 await page.locator('#poolCamera').click();await page.waitForFunction(()=>typeof window.releaseOldFrame==='function');
 const packageUrl='http://127.0.0.1:8090/parcel?token='+letter.public_token;
 await burst([packageUrl,url(units[0])]);
 await page.evaluate(value=>window.releaseOldFrame([{rawValue:value}]),url(units[1]));
 await page.waitForTimeout(100);
 assert.equal(attempts.length,4);assert.equal(attempts.at(-1).package,true);
 assert.equal(await page.locator('#poolUnits input:checked').count(),0);
 assert.match(await page.locator('#poolStatus').textContent(),/默认全不选/);checks+=3;
 assert.deepEqual(errors,[]);await page.close();
}console.log('PASS: '+checks+' unit UI checks; continuous scanning, duplicate/mismatch guards, package stop, direct exclusions, templates, print freeze, public modes; no real mail or print.');}
finally{await browser.close();}})().catch(e=>{console.error(e);process.exit(1);});
