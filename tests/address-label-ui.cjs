const assert = require('node:assert/strict');
const path = require('node:path'), fs = require('node:fs'), os = require('node:os');
const {execFileSync} = require('node:child_process');
const {chromium} = require(path.join(process.env.QSL_NODE_MODULES, 'playwright'));
const base = process.env.QSL_TEST_URL || 'http://127.0.0.1:8090';
const python = process.env.QSL_PYTHON || 'python';
const out = path.join(os.tmpdir(), 'qsl-address-label-tests'); fs.mkdirSync(out, {recursive:true});
const cards = [
 {id:1, record_no:'QSL-20261110-00000001', call_sign:'BG5TEST', address:'张先生\n福建省福州市测试路 12 号\n350000 中国', return_address:'Sender One\n10 Test Road\nHong Kong', public_token:'1'.repeat(32), created_at:'2026-11-10 12:00:00', sent_date:'2026-11-10', status:'sent', notification_email:'test@example.test', notification_status:'draft'},
 {id:2, record_no:'QSL-20261110-00000002', call_sign:'JA1TEST', address:'Alex Test\n21 Example Street\nLondon SW1A 1AA\nUNITED KINGDOM', return_address:'', public_token:'2'.repeat(32), created_at:'2026-11-10 11:00:00', sent_date:'2026-11-10', status:'sent', notification_email:'test2@example.test', notification_status:'draft'}
];
const owner='Station Owner\n88 Test Road\nFuzhou 350000\nCHINA';
const compact = text => text.replace(/\s/g,'');
let pdfCases=0;
(async()=>{const browser=await chromium.launch({headless:true,channel:'chrome'});try{
 for(const theme of ['light','dark']){
  const page=await browser.newPage({viewport:{width:1440,height:1000}}),errors=[],writes=[],external=[];
  let settingsStatus=200,settingsReads=0,delaySettings=false,releaseSettings;
  await page.addInitScript(theme=>{localStorage.setItem('qsl_theme',theme);window.printCount=0;window.print=()=>window.printCount++;},theme);
  page.on('pageerror',error=>errors.push(error.message));
  page.on('request',r=>{if(!r.url().startsWith(base)&&!r.url().startsWith('data:'))external.push(r.url());});
  await page.route('**/backend/api/**',async route=>{
   const url=route.request().url();if(route.request().method()!=='GET')writes.push({url,body:route.request().postDataJSON()});
   if(url.includes('site.php'))return route.fulfill({json:{data:{site_name:'QSL Test',account_login:false}}});
   if(url.includes('settings.php')){settingsReads++;if(delaySettings)await new Promise(resolve=>releaseSettings=resolve);return route.fulfill({status:settingsStatus,json:settingsStatus===200?{data:{return_address:owner}}:{error:'回邮地址读取被拒绝'}});}
   if(url.includes('notifications.php'))return route.fulfill({json:{data:[]}});
   return route.fulfill({json:{data:cards}});
  });
  async function ready(){await page.waitForFunction(()=>!document.getElementById('labelPrint').disabled||document.getElementById('labelError').textContent);assert.equal(await page.locator('#labelError').textContent(),'');assert.equal(await page.locator('#labelPrint').isEnabled(),true);}
  async function bounds(){
   const issues=await page.locator('#labelPreview .qsl-print-label').evaluateAll(labels=>labels.flatMap(label=>{
    const box=label.getBoundingClientRect(),range=document.createRange();range.selectNodeContents(label.querySelector('.address-label-content'));
    const bad=[...range.getClientRects()].filter(r=>r.width&&r.height&&(r.left<box.left-1||r.right>box.right+1||r.top<box.top-1||r.bottom>box.bottom+1));
    if(Number(label.dataset.fontPt)<8)bad.push('font');return bad;
   }));assert.deepEqual(issues,[]);
   assert.equal(await page.locator('#labelPrintRoot svg, #labelPrintRoot img, #labelPrintRoot [data-url]').count(),0);
  }
  async function pdf(name,w,h,dpi,expected){
   await ready();await bounds();const filename=path.join(out,`${theme}-${name}.pdf`);
   await page.pdf({path:filename,preferCSSPageSize:true,printBackground:true,displayHeaderFooter:false});
   const result=JSON.parse(execFileSync(python,[path.join(__dirname,'label-pdf.py'),filename,String(w),String(h),String(dpi),String(expected.length)],{encoding:'utf8'}));
   result.texts.forEach((text,i)=>{
    assert.ok(compact(text).includes(compact(expected[i].address)),`${name}: complete address ${i}`);
    assert.ok(compact(text).includes(compact(expected[i].record)),`${name}: matching card ID ${i}`);
    assert.ok(!text.includes('Powered By')&&!text.includes('http')&&!text.includes('收到请扫码'));
   });pdfCases++;
  }
  await page.goto(base+'/frontend/shipments.html');await page.locator('#shipmentRows tr').first().waitFor();
  await page.locator('#shipmentRows button').first().click();await ready();await page.locator('#labelType').selectOption('address');await ready();
  assert.equal(settingsReads,0);assert.equal(await page.locator('#labelNotificationStatus').isVisible(),false);
  const expected=[{address:cards[0].address,record:cards[0].record_no}];
  for(const dpi of [203,300]){
   await page.locator('#labelDpi').selectOption(String(dpi));
   for(const preset of ['40x30','50x30','60x40','60x80']){
    await page.locator('#labelPreset').selectOption(preset);const [w,h]=preset.split('x').map(Number);
    await pdf(`${preset}-${dpi}`,w,h,dpi,expected);
    for(const offset of [-1.5,1.5]){
     await page.locator('#labelOffsetX').fill(String(offset));await page.locator('#labelOffsetY').fill(String(offset));
     await pdf(`${preset}-${dpi}-${offset}`,w,h,dpi,expected);
    }
    await page.locator('#labelResetOffset').click();
   }
  }
  await page.locator('#labelPreset').selectOption('custom');
  for(const [w,h]of [[45.5,35.5],[80,40],[40,80],[150,200]]){
   await page.locator('#labelWidth').fill(String(w));await page.locator('#labelHeight').fill(String(h));await pdf(`${w}x${h}`,w,h,300,expected);
  }
  await page.locator('#labelPreset').selectOption('40x30');await page.locator('#labelIncludeReturn').check();await ready();
  assert.equal(settingsReads,0);assert.equal(await page.locator('#labelPrintRoot .qsl-print-label').count(),2);
  await page.locator('#labelNext').click();assert.match(await page.locator('#labelPreview').textContent(),/Sender One/);
  await page.locator('#labelPrint').click();assert.equal(await page.evaluate(()=>window.printCount),1);assert.deepEqual(writes,[]);
  await page.locator('#labelClose').click();assert.equal(await page.locator('#labelPrintRoot').textContent(),'');
  await page.locator('#selectAll').check();await page.locator('#printSelected').click();await ready();await page.locator('#labelType').selectOption('address');
  await page.locator('#labelPreset').selectOption('60x40');await page.locator('#labelCopies').fill('2');await page.locator('#labelIncludeReturn').check();await ready();
  assert.equal(settingsReads,1);
  const batch=cards.flatMap(card=>[{address:card.address,record:card.record_no},{address:card.return_address||owner,record:card.record_no}].flatMap(value=>[value,value]));
  await pdf('batch-addresses',60,40,300,batch);
  for(let i=0;i<3;i++)await page.locator('#labelNext').click();assert.equal(await page.locator('#labelCounter').textContent(),'4 / 4');
  await page.locator('#labelPrint').click();assert.equal(await page.evaluate(()=>window.printCount),2);assert.deepEqual(writes,[]);
  for(const width of [1440,390,320]){
   await page.setViewportSize({width,height:1000});await bounds();
   assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth>innerWidth),false);
   await page.screenshot({path:path.join(out,`${theme}-dialog-${width}.png`),fullPage:true});
  }
  settingsStatus=403;await page.locator('#labelReturnRetry').click();await page.waitForFunction(()=>document.getElementById('labelError').textContent.includes('回邮地址读取被拒绝'));
  assert.equal(await page.locator('#labelPrint').isDisabled(),true);assert.equal(await page.locator('#labelPrintRoot').textContent(),'');
  settingsStatus=200;await page.locator('#labelReturnRetry').click();await ready();
  await page.locator('#labelOffsetX').fill('20');assert.equal(await page.locator('#labelPrint').isDisabled(),true);await page.locator('#labelResetOffset').click();await ready();
  await page.locator('#labelPreset').selectOption('custom');await page.locator('#labelWidth').fill('40.55');assert.equal(await page.locator('#labelPrint').isDisabled(),true);await page.locator('#labelPreset').selectOption('60x40');await ready();
  await page.locator('#labelCopies').fill('21');assert.equal(await page.locator('#labelPrint').isDisabled(),true);await page.locator('#labelCopies').fill('1');
  delaySettings=true;await page.locator('#labelReturnRetry').click();await page.waitForFunction(()=>document.getElementById('labelWarning').textContent.includes('正在读取'));
  await page.locator('#labelClose').click();releaseSettings();delaySettings=false;
  await page.locator('#shipmentRows button').first().click();await ready();assert.equal(await page.locator('#labelType').inputValue(),'qr');
  assert.equal(await page.locator('#labelAddressOptions').isVisible(),false);
  await page.locator('#labelType').selectOption('address');await ready();
  const checks=await page.evaluate(card=>{
   const host=document.getElementById('labelMeasure'),options={width:40,height:30,dpi:300,offsetX:0,offsetY:0},result=[];
   function check(name,fn,throws){let didThrow=false;try{fn();}catch{didThrow=true;}finally{host.replaceChildren();}result.push({name,ok:didThrow===throws});}
   check('empty recipient',()=>QslAddressLabel.create({...card,address:' '},options,host),true);
   check('empty return',()=>QslAddressLabel.create(card,{...options,kind:'return',returnAddress:''},host),true);
   check('long address must not truncate',()=>QslAddressLabel.create({...card,address:'完整地址'.repeat(200)},options,host),true);
   check('long word wraps',()=>QslAddressLabel.create({...card,address:'ABCDEFGHIJKLMNOPQRSTUVWXY0123456789'},options,host),false);
   check('no QR token dependency',()=>QslAddressLabel.create({...card,public_token:'',created_at:''},options,host),false);
   check('Japanese Russian French address',()=>QslAddressLabel.create({...card,address:'山田太郎\n東京都千代田区 1-2-3\nИван Тест\nМосква 101000\nÉmile Dupont\n12 Rue Exemple, Paris 75001'},{...options,width:60,height:80},host),false);
   const original=QslAddressLabel.create({...card,address:'已收到'},options,host);QslI18n.setLanguage('en');result.push({name:'address not translated',ok:original.querySelector('.address-label-body').textContent==='已收到'});QslI18n.setLanguage('zh');host.replaceChildren();
   const label=QslAddressLabel.create({...card,address:'<img src=x onerror=alert(1)>'},{...options,width:60,height:40},host);result.push({name:'safe text',ok:!label.querySelector('img')&&label.textContent.includes('<img')});host.replaceChildren();return result;
  },cards[0]);assert.deepEqual(checks.filter(c=>!c.ok),[]);
  const cached=await page.evaluate(()=>JSON.stringify(localStorage));assert.ok(!cached.includes('Sender One')&&!cached.includes('350000'));
  assert.deepEqual(writes,[]);assert.deepEqual(external,[]);assert.deepEqual(errors,[]);
  await page.locator('#labelType').selectOption('qr');await ready();await page.locator('#labelPrint').click();await page.waitForFunction(()=>document.getElementById('labelNotificationStatus').textContent.includes('通知已提交'));
  assert.equal(writes.length,1);assert.equal(writes[0].body.action,'print');await page.close();
 }
 const bulk=await browser.newPage(),bulkErrors=[],bulkWrites=[];
 const many=Array.from({length:51},(_,i)=>({...cards[0],id:i+1,record_no:`QSL-20261110-${String(i+1).padStart(8,'0')}`,return_address:''}));
 bulk.on('pageerror',e=>bulkErrors.push(e.message));
 await bulk.route('**/backend/api/**',r=>{if(r.request().method()!=='GET')bulkWrites.push(r.request().url());return r.fulfill({json:{data:r.request().url().includes('site.php')?{site_name:'Test',account_login:false}:r.request().url().includes('settings.php')?{return_address:owner}:many}});});
 await bulk.goto(base+'/frontend/shipments.html');await bulk.locator('#shipmentRows tr').first().waitFor();
 for(let i=0;i<3;i++){await bulk.locator('#selectAll').check();if(i<2)await bulk.locator('#shipmentNext').click();}
 assert.equal(await bulk.locator('#selectedCount').textContent(),'51');await bulk.locator('#printSelected').click();await bulk.waitForFunction(()=>!document.getElementById('labelPrint').disabled);
 await bulk.locator('#labelType').selectOption('address');await bulk.locator('#labelCopies').fill('2');await bulk.locator('#labelIncludeReturn').check();
 assert.match(await bulk.locator('#labelError').textContent(),/200/);assert.equal(await bulk.locator('#labelPrint').isDisabled(),true);assert.equal(await bulk.locator('#labelPrintRoot').textContent(),'');
 assert.deepEqual(bulkWrites,[]);assert.deepEqual(bulkErrors,[]);await bulk.close();
 console.log(JSON.stringify({ok:true,pdfCases,output:out,notes:'Mock APIs; no real mail, records or printer jobs.'}));
}finally{await browser.close();}})().catch(error=>{console.error(error);process.exitCode=1;});
