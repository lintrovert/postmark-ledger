const assert=require('node:assert/strict');
const path=require('node:path');
const os=require('node:os');
const fs=require('node:fs');
const {chromium}=require(path.join(process.env.QSL_NODE_MODULES,'playwright'));
const out=path.join(os.tmpdir(),'postmark-ui-results');fs.mkdirSync(out,{recursive:true});
(async()=>{
 const browser=await chromium.launch({headless:true,channel:'chrome'});let checks=0;
 try{
  const page=await browser.newPage({viewport:{width:1440,height:1000}}),errors=[];
  page.on('pageerror',e=>errors.push(e.message));
  let trackingReads=0, trackingRefreshes=0;
  let rows=[{id:1,revision:1,record_kind:'postmark',outbound_carrier:'china-post',tracking_number:'RA123456789CN',letter_no:'PM-20261117-12345678',record_no:'PM-20261117-12345678',institution_name:'测试邮局',call_sign:'测试邮局',requested_postmark:'城市纪念邮戳',postcard_subject:'',sent_date:'2026-11-16',returned_date:null,delivered_date:null,status:'sent',address:'北京市测试路 100 号',public_token:'a'.repeat(32),created_at:'2026-11-17 10:00:00',notification_email:'',notification_status:'none'},
  {id:2,revision:1,record_kind:'postcard',letter_no:'PC-20261117-12345678',record_no:'PC-20261117-12345678',institution_name:'明信片收件人',call_sign:'明信片收件人',requested_postmark:'',postcard_subject:'城市明信片',sent_date:'2026-11-16',returned_date:null,delivered_date:null,status:'sent',address:'上海市测试街 10 号',public_token:'b'.repeat(32),created_at:'2026-11-17 10:00:00',notification_email:'',notification_status:'none'}];
  await page.route('**/api/**',async route=>{
   const u=new URL(route.request().url()),name=u.pathname.split('/').pop(),method=route.request().method();let data={};
   if(name==='site')data={product:'postmark',site_name:'求戳信管理系统',account_login:true,permissions:{cards:true,gallery:true,notifications:true,address:true}};
   else if(name==='letter-tracking'){
    if(method==='POST')trackingRefreshes++;else trackingReads++;
    data={carrier:'中国邮政',number:'RA123456789CN',service:'挂号件',can_refresh:true,updated_at:'2026-11-18T02:00:00Z',result:{status:'运输中',events:[{time:'2026-11-18',description:'已交寄'}]}};
   }
   else if(name==='letters'){
    if(method==='PUT'||method==='POST'){const input=route.request().postDataJSON();data={...rows[0],...input,revision:2};rows[0]=data;}
    else if(u.searchParams.has('id'))data=rows.find(r=>r.id===Number(u.searchParams.get('id')));else {const filtered=rows.filter(r=>!u.searchParams.get('kind')||r.record_kind===u.searchParams.get('kind'));data=u.searchParams.get('view')==='print'?{cards:u.searchParams.has('ids')?rows.filter(r=>u.searchParams.get('ids').split(',').map(Number).includes(r.id)):rows,mail_enabled:false,total:rows.length,page:1,pages:1,counts:{all:rows.length,pending:0,sent:rows.length,returned:0,delivered:0}}:{rows:filtered,page:1,pages:1,page_size:25,total:filtered.length};}
   }else if(name==='letter-pool'){const letter=rows.find(r=>r.id===Number(u.searchParams.get('letter_id')));data={letter,items:[],members:[],units:[],messages:[],plan:{code_date:'2026-11-17',stamp_type:'纪念',contact_enabled:false},locked:false,notice_locked:false,missing_count:0,waiting_count:0,managed_count:0,direct_count:0};}else if(name==='letter-images')data=u.searchParams.get('gallery')==='1'?{rows:[],page:1,pages:1,page_size:24,total:0}:[];
   else if(name==='letter-receive')data=rows[0];
   else if(name==='letter-public')data={...rows[1],...(method==='POST'?{delivered_date:'2026-11-17',return_address:'回邮地址'}:{})};
   else if(name==='settings'||name==='account')data={return_address:'寄件人地址'};
   else if(name==='letter-mail')data=[];
   await route.fulfill({json:{data}});
  });
  await page.emulateMedia({colorScheme:'light'});
  await page.goto('http://127.0.0.1:8090/letters');
  await page.locator('#records button').waitFor();
  assert.equal(await page.locator('#newLetter').evaluate(e=>getComputedStyle(e).backgroundColor),'rgb(0, 132, 61)');
  assert.equal(await page.locator('#newLetter').evaluate(e=>getComputedStyle(e).color),'rgb(255, 255, 255)');checks+=2;
  await page.screenshot({path:path.join(out,'postal-green-overview.png')});
  await page.locator('#records button').click();
  assert(await page.locator('#editor').evaluate(e=>e.open));checks++;
  assert((await page.locator('#qrLink').getAttribute('href')).includes('parcel'));checks++;
  await page.getByRole('button',{name:'查看寄出物流'}).click();
  await page.getByText('物流轨迹非实时更新。',{exact:false}).waitFor();
  assert.equal(trackingReads,1); assert.equal(trackingRefreshes,0); checks++;
  await Promise.all([page.waitForResponse(r=>r.url().includes('/api/letter-tracking') && r.request().method()==='POST'),page.getByRole('button',{name:'刷新物流'}).click()]);
  assert.equal(trackingRefreshes,1); checks++;
  await page.locator('[name=outbound_carrier]').selectOption('sf');
  assert.equal(await page.getByRole('button',{name:'刷新物流'}).count(),0); checks++;
  await page.locator('[name=postmark_date]').fill('20261115');await page.locator('[name=notes]').click();assert.equal(await page.locator('[name=postmark_date]').inputValue(),'2026-11-15');checks++;
  await page.locator('#saveLetter').click();await page.waitForFunction(()=>document.querySelector('#editorStatus').textContent==='已保存');checks++;
  await page.screenshot({path:path.join(out,'desktop-editor.png')});await page.locator('#closeEditor').click();
  await page.goto('http://127.0.0.1:8090/postcards');await page.locator('#records button').click();assert((await page.locator('#qrLink').getAttribute('href')).includes('confirm'));checks++;
  for(const width of [390,320]){await page.setViewportSize({width,height:844});await page.screenshot({path:path.join(out,'mobile-'+width+'.png')});const overflow=await page.evaluate(()=>({width:innerWidth,scroll:document.documentElement.scrollWidth,nodes:[...document.querySelectorAll('body *')].filter(e=>e.getBoundingClientRect().right>innerWidth+1&&getComputedStyle(e).position!=='fixed').slice(0,12).map(e=>[e.tagName,e.id,e.className,e.getBoundingClientRect().right])}));assert(overflow.scroll<=width+1,JSON.stringify(overflow));checks++;}
  await page.emulateMedia({colorScheme:'dark'});await page.screenshot({path:path.join(out,'mobile-dark.png')});
  await page.setViewportSize({width:1440,height:1000});await page.goto('http://127.0.0.1:8090/shipments?card=1');
  await page.waitForFunction(()=>document.querySelector('#labelDialog').open);
  for(const size of ['40x30','50x30','60x40','60x80']){
    await page.locator('#labelPreset').selectOption(size);
    await page.waitForFunction(()=>!document.querySelector('#labelPrint').disabled);
    assert((await page.locator('#labelPrintRoot .qsl-print-label').first().getAttribute('data-url')).includes('parcel'));
    const pdf=await page.pdf({preferCSSPageSize:true});
    const boxes=Array.from(pdf.toString('latin1').matchAll(/\/MediaBox\s*\[0 0 ([\d.]+) ([\d.]+)\]/g));
    assert.equal(boxes.length,1,'one PDF page per label');
    const [width,height]=size.split('x').map(Number);
    assert(Math.abs(Number(boxes[0][1])*25.4/72-width)<0.4 && Math.abs(Number(boxes[0][2])*25.4/72-height)<0.4,'PDF paper '+size);
    checks++;
  }
  await page.locator('#labelType').selectOption('address');await page.waitForFunction(()=>!document.querySelector('#labelPrint').disabled);checks++;
  await page.locator('[data-print-media=envelope]').click();await page.waitForFunction(()=>!document.querySelector('#labelPrint').disabled);checks++;
  await page.screenshot({path:path.join(out,'envelope.png')});
  await page.locator('#labelClose').click();
  await page.locator('#shipmentTestLabel').click();
  await page.locator('[data-print-media=envelope]').click();
  const envelopePrint=page.locator('#labelPrintRoot .qsl-envelope');
  await envelopePrint.waitFor({state:'attached'});
  assert.match(await envelopePrint.textContent(),/仅供打印校准/);
  assert.equal(await envelopePrint.getAttribute('data-url'),await page.evaluate(()=>QslQr.calibrationValue));
  const calibrationWrites=[];
  page.on('request',request=>{if(request.method()==='POST')calibrationWrites.push(request.url());});
  await page.evaluate(()=>{window.testPrints=0;window.print=()=>window.testPrints++;});
  await page.locator('#envelopePreset').selectOption('229x162');
  await page.locator('#envelopePostal').check();await page.locator('#envelopeSender').check();
  await page.locator('#envelopeOffsetX').fill('1');
  for(const mode of ['address','qr','both']){
    await page.locator('#envelopeContent').selectOption(mode);
    assert(await page.locator('#labelPrint').isEnabled(),await page.locator('#labelError').textContent());
    assert.equal(await envelopePrint.locator('[data-block=qr]').count(),Number(mode!=='address'));
    await page.locator('#labelPrint').click();
  }
  assert.equal(await page.evaluate(()=>window.testPrints),3);
  const proof=await page.pdf({preferCSSPageSize:true,printBackground:true});
  const boxes=[...proof.toString('latin1').matchAll(/\/MediaBox\s*\[0 0 ([\d.]+) ([\d.]+)\]/g)];
  assert.equal(boxes.length,1);
  const [,width,height]=boxes[0];
  assert(Math.abs(Number(width)*25.4/72-229)<1 && Math.abs(Number(height)*25.4/72-162)<1);
  assert.deepEqual(calibrationWrites,[]);
  await page.locator('[data-print-media=label]').click();await page.waitForFunction(()=>!document.querySelector('#labelPrint').disabled);
  assert.equal(await page.locator('#labelTitle').textContent(),'打印校准标签');checks+=8;
  await page.locator('#labelClose').click();await page.goto('http://127.0.0.1:8090/confirm?token='+'b'.repeat(32));await page.locator('#message').fill('谢谢');await page.locator('#confirmForm button').click();await page.waitForFunction(()=>!document.querySelector('#returnDetails').hidden);assert.equal(await page.locator('#returnAddress').textContent(),'回邮地址');checks++;
  await page.goto('http://127.0.0.1:8090/recover?token='+'a'.repeat(32));await page.waitForFunction(()=>!document.querySelector('#recoverForm').hidden);checks++;
  await page.goto('http://127.0.0.1:8090/received');await page.waitForFunction(()=>document.querySelector('#galleryStatus').textContent==='暂无已上传的图片');checks++;
  assert.deepEqual(errors,[]);console.log(JSON.stringify({checks,screenshots:out,errors}));
 }finally{await browser.close();}
})().catch(e=>{console.error(e);process.exit(1);});
