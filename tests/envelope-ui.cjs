const assert = require('node:assert/strict');
const path = require('node:path'), fs = require('node:fs'), os = require('node:os');
const {execFileSync} = require('node:child_process');
const {chromium} = require(path.join(process.env.QSL_NODE_MODULES, 'playwright'));
const base = process.env.QSL_TEST_URL || 'http://127.0.0.1:8090';
const out = path.join(os.tmpdir(), 'qsl-envelope-tests'); fs.mkdirSync(out, {recursive:true});
const cards = [
 {id:1,record_no:'QSL-20261110-00000001',call_sign:'BG5TEST',address:'张先生\n福建省福州市测试路 12 号\n中国',return_address:'',public_token:'1'.repeat(32),created_at:'2026-11-10 12:00:00',status:'sent',notification_email:'test@example.test',notification_status:'draft'},
 {id:2,record_no:'QSL-20261110-00000002',call_sign:'JA1TEST',address:'Alex Test\n21 Example Street\nLondon SW1A 1AA\nUNITED KINGDOM',return_address:'Private Sender\n10 Test Road',public_token:'2'.repeat(32),created_at:'2026-11-10 11:00:00',status:'sent'}
];
let pdfCases=0;
const compact=s=>s.replace(/\s/g,'');
(async()=>{const browser=await chromium.launch({headless:true,channel:'chrome'});try{
 for(const theme of ['light','dark']){
  const page=await browser.newPage({viewport:{width:1440,height:1100}}),errors=[],writes=[];
  let settingsStatus=200,reads=0;
  await page.addInitScript(theme=>{localStorage.setItem('qsl_theme',theme);window.printCount=0;window.print=()=>window.printCount++;},theme);
  page.on('pageerror',e=>errors.push(e.message));
  await page.route('**/backend/api/**',r=>{
   const url=r.request().url();if(r.request().method()!=='GET')writes.push(url);
   if(url.includes('site.php'))return r.fulfill({json:{data:{site_name:'Test',account_login:false}}});
   if(url.includes('settings.php')){reads++;return r.fulfill({status:settingsStatus,json:settingsStatus===200?{data:{return_address:'Station Owner\nFuzhou 350000\nCHINA'}}:{error:'读取被拒绝'}});}
   if(url.includes('notifications.php'))return r.fulfill({json:{data:[]}});
   return r.fulfill({json:{data:cards}});
  });
  async function ready(){await page.waitForFunction(()=>!document.getElementById('labelPrint').disabled||document.getElementById('labelError').textContent);assert.equal(await page.locator('#labelError').textContent(),'');assert.ok(await page.locator('#labelPrint').isEnabled());}
  async function pdf(name,w,h,expected){await ready();const file=path.join(out,`${theme}-${name}.pdf`);await page.pdf({path:file,preferCSSPageSize:true,printBackground:true,displayHeaderFooter:false});
   const result=JSON.parse(execFileSync(process.env.QSL_PYTHON,[path.join(__dirname,'label-pdf.py'),file,String(w),String(h),'150',String(expected.length)],{encoding:'utf8'}));
   result.texts.forEach((t,i)=>{assert.ok(compact(t).includes(compact(expected[i])),name+': full address');assert.ok(!t.includes('Powered By')&&!t.includes('http'));});pdfCases++;return result;
  }
  await page.goto(base+'/frontend/shipments.html');await page.locator('#shipmentRows tr').first().waitFor();await page.locator('#shipmentRows button').first().click();await ready();
  await page.locator('[data-print-media=envelope]').click();await page.locator('#envelopeContent').selectOption('address');await ready();
  assert.ok(await page.locator('#labelType').isHidden());assert.equal(await page.locator('#labelType option').count(),2);
  assert.equal(await page.locator('#labelWidth').inputValue(),'50');assert.equal(reads,0);
  for(const size of ['176x125','220x110','230x120','229x162','324x229','162x114']){
   await page.locator('#envelopePreset').selectOption(size);const [w,h]=size.split('x').map(Number);await pdf(size,w,h,[cards[0].address]);
   await page.locator('#envelopePostal').check();await page.locator('#envelopeElement').selectOption('postal');await page.locator('#envelopeText').fill('350000');
   await page.locator('#envelopeSender').check();await ready();await pdf(size+'-postal-sender',w,h,[cards[0].address]);
   await page.locator('#envelopePostal').uncheck();await page.locator('#envelopeSender').uncheck();
  }
  await page.locator('#envelopePreset').selectOption('custom');assert.ok(await page.locator('#envelopeWidth').isEnabled());
  await page.locator('#envelopeWidth').fill('240.5');await page.locator('#envelopeHeight').fill('135.5');await pdf('custom',240.5,135.5,[cards[0].address]);
  await page.locator('#envelopeOffsetX').fill('1.5');await page.locator('#envelopeOffsetY').fill('-1.5');await pdf('offset',240.5,135.5,[cards[0].address]);
  await page.locator('#envelopeOffsetX').fill('0');await page.locator('#envelopeOffsetY').fill('0');
  await page.locator('#envelopePreset').selectOption('220x110');await page.locator('#envelopeElement').selectOption('recipient');
  await page.locator('#envelopeFont').fill('16');await ready();assert.equal(await page.locator('#labelPreview [data-block=recipient]').evaluate(e=>e.style.fontSize),'16pt');
  await page.locator('#envelopeFont').fill('');await page.locator('#envelopeFont').pressSequentially('14.5');await ready();assert.equal(await page.locator('#envelopeFont').inputValue(),'14.5');
  async function drag(selector,dx,dy){const el=page.locator(selector);await el.scrollIntoViewIfNeeded();const box=await el.boundingBox();await page.mouse.move(box.x+box.width/2,box.y+box.height/2);await page.mouse.down();await page.mouse.move(box.x+box.width/2+dx,box.y+box.height/2+dy,{steps:5});await page.mouse.up();}
  const x=Number(await page.locator('#envelopeX').inputValue());const scale=await page.locator('#labelPreview .qsl-envelope').evaluate(e=>e.getBoundingClientRect().width/parseFloat(e.style.width));
  await drag('#labelPreview [data-block=recipient]',10*scale,3*scale);await ready();assert.ok(Math.abs(Number(await page.locator('#envelopeX').inputValue())-x-10)<.2);
  await pdf('drag',220,110,[cards[0].address]);
  const beforeKey=Number(await page.locator('#envelopeX').inputValue());await page.locator('#labelPreview [data-block=recipient]').focus();await page.keyboard.press('ArrowRight');await page.keyboard.press('ArrowRight');assert.ok(Math.abs(Number(await page.locator('#envelopeX').inputValue())-beforeKey-.2)<.01);
  await page.locator('#envelopePostal').check();await page.locator('#envelopeElement').selectOption('postal');
  await page.locator('#envelopePostalMode').selectOption('fixed');await page.locator('#envelopePitch').fill('8');await ready();
  const pitch=await page.locator('#labelPreview [data-char]').evaluateAll(els=>parseFloat(els[1].style.left)-parseFloat(els[0].style.left));assert.equal(pitch,8);
  await page.locator('#envelopePostalMode').selectOption('manual');await drag('#labelPreview [data-char="1"]',2*scale,2*scale);await ready();
  assert.equal(await page.locator('#labelPreview [data-char="1"]').evaluate(e=>e.style.top),'2mm');await pdf('manual-postal',220,110,[cards[0].address]);
  await page.locator('#envelopePostalMode').selectOption('text');await page.locator('#envelopeText').fill('SW1A 1AA');await ready();assert.equal(await page.locator('#labelPreview [data-char]').count(),0);await pdf('text-postal',220,110,[cards[0].address]);
  await page.locator('#envelopePostal').uncheck();assert.equal(await page.locator('#labelPrintRoot [data-block=postal]').count(),0);
  await page.locator('#envelopeElement').selectOption('recipient');await page.locator('#envelopeX').fill('219');assert.ok(await page.locator('#labelPrint').isDisabled());assert.equal(await page.locator('#labelPrintRoot').textContent(),'');assert.equal(await page.locator('#labelPreview .qsl-envelope').count(),1);
  await page.locator('#envelopeX').fill('28');await ready();
  await page.locator('#envelopeText').fill('<img src=x onerror=alert(1)>\nTest recipient');assert.equal(await page.locator('#labelPreview img').count(),0);
  await page.locator('#envelopeText').fill('测试'.repeat(1000));assert.ok(await page.locator('#labelPrint').isDisabled());
  await page.locator('#envelopeText').fill(cards[0].address);await ready();
  await page.locator('#envelopeFont').fill('49');assert.ok(await page.locator('#labelPrint').isDisabled());await page.locator('#envelopeFont').fill('14');await ready();
  await page.locator('#envelopeSender').check();await ready();settingsStatus=403;await page.locator('#labelReturnRetry').click();await page.waitForFunction(()=>document.getElementById('labelError').textContent.includes('读取被拒绝'));assert.ok(await page.locator('#labelPrint').isDisabled());settingsStatus=200;await page.locator('#labelReturnRetry').click();await ready();
  await page.locator('#envelopeElement').selectOption('sender');const senderX=await page.locator('#envelopeX').inputValue(),senderY=await page.locator('#envelopeY').inputValue();await page.locator('#envelopeX').fill('28');await page.locator('#envelopeY').fill('39');assert.match(await page.locator('#labelError').textContent(),/重叠/);assert.ok(await page.locator('#labelPrint').isDisabled());await page.locator('#envelopeX').fill(senderX);await page.locator('#envelopeY').fill(senderY);await ready();
  await page.locator('#envelopeCopies').fill('21');assert.ok(await page.locator('#labelPrint').isDisabled());await page.locator('#envelopeCopies').fill('1');await ready();
  await page.locator('#envelopeElement').selectOption('recipient');
  for(const width of [1440,390,320]){await page.setViewportSize({width,height:1100});await page.locator('#labelPreview').scrollIntoViewIfNeeded();await page.screenshot({path:path.join(out,`${theme}-${width}.png`),fullPage:true});assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth>innerWidth),false);}
  const mobileX=Number(await page.locator('#envelopeX').inputValue());const mobileScale=await page.locator('#labelPreview .qsl-envelope').evaluate(e=>e.getBoundingClientRect().width/parseFloat(e.style.width));await drag('#labelPreview [data-block=recipient]',mobileScale*5,0);await ready();assert.ok(Math.abs(Number(await page.locator('#envelopeX').inputValue())-mobileX-5)<.2);
  await page.locator('#labelPrint').click();assert.equal(await page.evaluate(()=>window.printCount),1);assert.deepEqual(writes,[]);
  const cache=await page.evaluate(()=>localStorage.getItem('qsl_envelope_layout'));assert.ok(!cache.includes('Station Owner')&&!cache.includes('350000')&&!cache.includes('Test recipient'));
  await page.locator('[data-print-media=label]').click();await ready();assert.equal(await page.locator('#labelWidth').inputValue(),'50');assert.ok(await page.locator('#envelopeControls').isHidden());
  await page.locator('#labelClose').click();await page.setViewportSize({width:1440,height:1100});await page.locator('#selectAll').check();await page.locator('#printSelected').click();await ready();await page.locator('[data-print-media=envelope]').click();await page.locator('#envelopeContent').selectOption('address');await ready();
  await page.locator('#envelopeCopies').fill('2');const batch=await pdf('batch',220,110,[cards[0].address,cards[0].address,cards[1].address,cards[1].address]);assert.ok(batch.texts[0].includes('Station Owner'));assert.ok(batch.texts[2].includes('Private Sender'));assert.ok(!batch.texts[0].includes('Private Sender'));
  await page.locator('#labelNext').click();await page.locator('#envelopeElement').selectOption('recipient');await page.locator('#envelopeText').fill('Second card edited');await page.locator('#labelPrev').click();assert.ok(!(await page.locator('#envelopeText').inputValue()).includes('Second card'));await page.locator('#labelNext').click();assert.equal(await page.locator('#envelopeText').inputValue(),'Second card edited');
  await page.locator('#labelClose').click();await page.waitForFunction(()=>document.getElementById('envelopeText').value==='');assert.equal(await page.locator('#labelPrintRoot').textContent(),'');
  assert.deepEqual(errors,[]);assert.deepEqual(writes,[]);await page.close();
 }
 console.log(JSON.stringify({ok:true,pdfCases,out,notes:'Mock APIs; no mail or printer jobs.'}));
}finally{await browser.close();}})().catch(e=>{console.error(e);process.exitCode=1;});
