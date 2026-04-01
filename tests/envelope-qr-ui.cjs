const assert=require('node:assert/strict'), path=require('node:path'),fs=require('node:fs'),os=require('node:os');
const {execFileSync}=require('node:child_process');
const {chromium}=require(path.join(process.env.QSL_NODE_MODULES,'playwright'));
const base=process.env.QSL_TEST_URL||'http://127.0.0.1:8090', out=path.join(os.tmpdir(),'qsl-envelope-qr-tests');fs.mkdirSync(out,{recursive:true});
let pdfCases=0;
const source=[{id:1,record_no:'QSL-20261110-00000001',call_sign:'BG5TEST',address:'张先生\n福建省福州市测试路 12 号\n中国',public_token:'1'.repeat(32),created_at:'2026-11-10 12:00:00',status:'sent',notification_email:'test@example.test',notification_status:'draft'},
{id:2,record_no:'QSL-20261110-00000002',call_sign:'JA1TEST',address:'Test Recipient\n21 Example Street\nLondon\nUNITED KINGDOM',public_token:'2'.repeat(32),created_at:'2026-11-10 11:00:00',status:'sent'}];
(async()=>{const browser=await chromium.launch({headless:true,channel:'chrome'});try{
 for(const theme of ['light','dark']){
  let cards=structuredClone(source),reads=0;const writes=[],errors=[];
  const page=await browser.newPage({viewport:{width:1440,height:1100}});
  await page.addInitScript(theme=>{localStorage.setItem('qsl_theme',theme);window.printCount=0;window.print=()=>window.printCount++;},theme);
  page.on('pageerror',e=>errors.push(e.message));
  await page.route('**/backend/api/**',r=>{
   const url=r.request().url();
   if(url.includes('site.php'))return r.fulfill({json:{data:{site_name:'Test',account_login:false}}});
   if(url.includes('settings.php')){reads++;return r.fulfill({json:{data:{return_address:'Station Owner\nTest City'}}});}
   if(url.includes('notifications.php')){if(r.request().method()==='GET')return r.fulfill({json:{data:{enabled:true,rows:[{id:1,status:'sent',stale:false}]}}});const body=r.request().postDataJSON();writes.push(body);return r.fulfill({json:{data:body.action==='print'?[{id:1,status:'pending'}]:{status:'sent'}}});}
   return r.fulfill({json:{data:cards}});
  });
  async function ready(){await page.waitForFunction(()=>!document.getElementById('labelPrint').disabled||document.getElementById('labelError').textContent);assert.equal(await page.locator('#labelError').textContent(),'');assert.ok(await page.locator('#labelPrint').isEnabled());}
  async function open(index=0){await page.locator('#shipmentRows button:has(img[src$="printer.svg"])').nth(index).click();await ready();await page.locator('[data-print-media=envelope]').click();}
  await page.goto(base+'/frontend/shipments.html');await page.locator('#shipmentRows tr').first().waitFor();await open();await ready();
  assert.equal(await page.locator('#envelopeContent').inputValue(),'both');assert.equal(await page.locator('#labelPreview .envelope-qr svg').count(),1);
  assert.equal(await page.locator('#labelType option').count(),2);assert.deepEqual(writes,[]);
  await page.addScriptTag({path:path.join(__dirname,'vendor/jsQR.js')});
  async function pdf(name,w,h,mode,expected){await ready();const file=path.join(out,`${theme}-${name}.pdf`);
   const urls=await page.locator('#labelPrintRoot .qsl-envelope').evaluateAll(nodes=>nodes.map(n=>n.dataset.url));
   await page.pdf({path:file,preferCSSPageSize:true,printBackground:true,displayHeaderFooter:false});
   const result=JSON.parse(execFileSync(process.env.QSL_PYTHON,[path.join(__dirname,'label-pdf.py'),file,String(w),String(h),'203',String(expected.length)],{encoding:'utf8'}));
   for(let i=0;i<expected.length;i++){
    const text=result.texts[i];assert.ok(text.replace(/\s/g,'').includes(expected[i].record_no));assert.ok(text.includes(expected[i].created_at.slice(0,10)));
    if(mode==='both')assert.ok(text.replace(/\s/g,'').includes(expected[i].address.replace(/\s/g,'')));else assert.ok(!text.includes('Test Recipient')&&!text.includes('张先生'));
    const data='data:image/png;base64,'+fs.readFileSync(result.images[i]).toString('base64');
    const decoded=await page.evaluate(async data=>{const img=new Image();img.src=data;await img.decode();const c=document.createElement('canvas');c.width=img.width;c.height=img.height;const ctx=c.getContext('2d');ctx.drawImage(img,0,0);return jsQR(ctx.getImageData(0,0,c.width,c.height).data,c.width,c.height)?.data;},data);
    assert.equal(decoded,urls[i]);assert.equal(new URL(decoded).searchParams.get('token'),expected[i].public_token);
   }pdfCases++;
  }
  for(const size of ['176x125','220x110','230x120','229x162','324x229','162x114']){
   await page.locator('#envelopePreset').selectOption(size);const[w,h]=size.split('x').map(Number);
   for(const mode of ['both','qr']){await page.locator('#envelopeContent').selectOption(mode);await pdf(`${size}-${mode}`,w,h,mode,[cards[0]]);}
  }
  await page.locator('#envelopePreset').selectOption('220x110');await page.locator('#envelopeContent').selectOption('both');await page.locator('#envelopeElement').selectOption('qr');
  await page.locator('#envelopeBlockWidth').fill('5');assert.match(await page.locator('#labelError').textContent(),/二维码过小/);assert.ok(await page.locator('#labelPrint').isDisabled());await page.locator('#envelopeBlockWidth').fill('32');await ready();
  await page.locator('#envelopeX').fill('55');await page.locator('#envelopeY').fill('36');assert.match(await page.locator('#labelError').textContent(),/重叠/);await page.locator('#envelopeX').fill('8');await page.locator('#envelopeY').fill('60');await ready();
  const block=page.locator('#labelPreview [data-block=qr]');await block.scrollIntoViewIfNeeded();const b=await block.boundingBox();const scale=await page.locator('#labelPreview .qsl-envelope').evaluate(e=>e.getBoundingClientRect().width/parseFloat(e.style.width));
  await page.mouse.move(b.x+5,b.y+5);await page.mouse.down();await page.mouse.move(b.x+5+scale*2,b.y+5,{steps:3});await page.mouse.up();await ready();assert.ok(Math.abs(Number(await page.locator('#envelopeX').inputValue())-10)<.2);
  for(const width of [1440,390,320]){await page.setViewportSize({width,height:1100});await page.locator('#labelPreview').scrollIntoViewIfNeeded();await page.screenshot({path:path.join(out,`${theme}-final-${width}.png`),fullPage:true});assert.ok(!await page.evaluate(()=>document.documentElement.scrollWidth>innerWidth));if(width<540){const sizes=await page.locator('#envelopeContent').evaluate(el=>({select:el.getBoundingClientRect().width,parent:el.closest('#envelopeControls').getBoundingClientRect().width}));assert.ok(Math.abs(sizes.select-sizes.parent)<2,JSON.stringify(sizes));}}
  assert.deepEqual(writes,[]);await page.locator('#envelopeContent').selectOption('address');await ready();assert.equal(await page.locator('#labelPrintRoot svg').count(),0);await page.locator('#labelPrint').click();assert.deepEqual(writes,[]);
  await page.locator('#envelopeContent').selectOption('both');await ready();await page.locator('#labelPrint').click();await page.waitForFunction(()=>document.getElementById('labelNotificationStatus').textContent.includes('已提交发信服务'));
  assert.deepEqual(writes.map(w=>w.action),['print','dispatch']);await page.locator('#labelPrint').click();assert.equal(writes.length,2);
  await page.locator('#labelClose').click();await page.setViewportSize({width:1440,height:1100});await page.locator('#selectAll').check();await page.locator('#printSelected').click();await ready();await page.locator('[data-print-media=envelope]').click();assert.equal(await page.locator('#envelopeContent').inputValue(),'both');await ready();await page.locator('#envelopeCopies').fill('2');await pdf('batch',220,110,'both',cards.flatMap(c=>[c,c]));await page.locator('#labelClose').click();
  cards[1].address='';await page.reload();await page.locator('#shipmentRows tr').first().waitFor();await open(1);assert.match(await page.locator('#labelError').textContent(),/缺少收件地址/);await page.locator('#envelopeContent').selectOption('qr');await ready();assert.equal(reads,0);assert.equal(await page.locator('#labelPrintRoot [data-block=recipient]').count(),0);
  await page.locator('[data-print-media=label]').click();await ready();assert.equal(await page.locator('#labelType').inputValue(),'qr');await page.locator('#labelType').selectOption('address');assert.match(await page.locator('#labelError').textContent(),/缺少收件地址/);await page.locator('#labelClose').click();
  cards[0].public_token='invalid';await page.reload();await page.locator('#shipmentRows tr').first().waitFor();await page.locator('#shipmentRows button').first().click();await page.locator('[data-print-media=envelope]').click();assert.match(await page.locator('#labelError').textContent(),/签收凭据/);await page.locator('#envelopeContent').selectOption('address');await ready();
  cards[0].public_token=source[0].public_token;cards[0].address='';await page.reload();await page.locator('#shipmentRows tr').first().waitFor();await open();await page.locator('#envelopeContent').selectOption('qr');await ready();await page.locator('#labelPrint').click();await page.waitForFunction(()=>document.getElementById('labelNotificationStatus').textContent.includes('已提交发信服务'));assert.deepEqual(writes.map(w=>w.action),['print','dispatch','print','dispatch']);assert.equal(reads,0);
  assert.deepEqual(errors,[]);await page.close();
 }
 console.log(JSON.stringify({ok:true,pdfCases,out,notes:'Decoded every QR from rendered PDF; mocked mail and print only.'}));
}finally{await browser.close();}})().catch(e=>{console.error(e);process.exitCode=1;});
