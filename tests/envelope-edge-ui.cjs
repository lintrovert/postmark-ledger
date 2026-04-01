const assert = require('node:assert/strict');
const path = require('node:path');
const {chromium} = require(path.join(process.env.QSL_NODE_MODULES, 'playwright'));
const base = process.env.QSL_TEST_URL || 'http://127.0.0.1:8090';
const initial = {width:220,height:110,offsetX:0,offsetY:0,postalMode:'fixed',pitch:7,sender:true,postal:false,
 blocks:{recipient:{x:28,y:36,width:155,font:14,line:1.6},sender:{x:110,y:77,width:98,font:10,line:1.5},postal:{x:22,y:10,width:170,font:18,line:1.5}},chars:[]};
const cards = Array.from({length:11},(_,i)=>({id:i+1,record_no:`TEST-${i+1}`,call_sign:`TEST${i+1}`,address:`Recipient ${i+1}\nTest Street ${i+1}\nTEST COUNTRY`,return_address:'',public_token:String(i+1).padStart(32,'0'),created_at:'2026-11-10 12:00:00',status:'sent'}));
(async()=>{const browser=await chromium.launch({headless:true,channel:'chrome'});try{
 const page=await browser.newPage({viewport:{width:1440,height:1100},hasTouch:true}), errors=[],writes=[];
 let status=403;
 page.on('pageerror',e=>errors.push(e.message));
 await page.addInitScript(()=>{window.printCount=0;window.print=()=>window.printCount++;});
 await page.route('**/backend/api/**',route=>{
  const url=route.request().url();if(route.request().method()!=='GET')writes.push(url);
  if(url.includes('site.php'))return route.fulfill({json:{data:{site_name:'Test',account_login:false}}});
  if(url.includes('settings.php'))return route.fulfill({status,json:status===200?{data:{return_address:'Default Sender\nTest City'}}:{error:'测试：默认地址读取失败'}});
  return route.fulfill({json:{data:cards}});
 });
 async function ready(){await page.waitForFunction(()=>!document.getElementById('labelPrint').disabled);assert.equal(await page.locator('#labelError').textContent(),'');}
 async function open(all=false){await page.locator('#shipmentRows tr').first().waitFor();if(all){await page.locator('#selectAll').check();await page.locator('#printSelected').click();}else await page.locator('#shipmentRows button').first().click();await ready();await page.locator('[data-print-media=envelope]').click();await page.locator('#envelopeContent').selectOption('address');}
 await page.goto(base+'/frontend/shipments.html');
 const seeded=structuredClone(initial);seeded.address='DO NOT CACHE';seeded.blocks.sender.address='DO NOT CACHE';
 await page.evaluate(value=>localStorage.setItem('qsl_envelope_layout',JSON.stringify(value)),seeded);await page.reload();
 await open(true);await page.waitForFunction(()=>document.getElementById('labelError').textContent.includes('默认地址读取失败'));
 assert.equal(await page.locator('#labelCounter').textContent(),'1 / 11');
 await page.locator('#envelopeElement').selectOption('sender');
 for(let i=0;i<11;i++){
  await page.locator('#envelopeText').fill(`Manual Sender ${i+1}\nTest City`);
  if(i<10){assert.ok(await page.locator('#labelPrint').isDisabled());await page.locator('#labelNext').click();}
 }
 await ready();
 const senders=await page.locator('#labelPrintRoot [data-block=sender]').allTextContents();assert.deepEqual(senders,cards.map((_,i)=>`Manual Sender ${i+1}\nTest City`));
 assert.ok(!(await page.evaluate(()=>localStorage.getItem('qsl_envelope_layout'))).includes('DO NOT CACHE'));
 await page.locator('#envelopeCopies').fill('20');assert.match(await page.locator('#labelError').textContent(),/200/);assert.equal(await page.locator('#labelPrintRoot').textContent(),'');
 await page.locator('#envelopeCopies').fill('18');await ready();assert.equal(await page.locator('#labelPrintRoot .qsl-envelope').count(),198);
 await page.locator('#envelopeCopies').fill('1');await page.locator('#envelopePostal').check();await page.locator('#envelopeElement').selectOption('postal');
 assert.match(await page.locator('#labelError').textContent(),/缺少邮编/);
 for(let i=10;i>=0;i--){await page.locator('#envelopeText').fill(String(350000+i));if(i>0)await page.locator('#labelPrev').click();}
 await ready();assert.deepEqual(await page.locator('#labelPrintRoot [data-block=postal]').allTextContents(),cards.map((_,i)=>String(350000+i)));
 await page.locator('#labelPrint').click();assert.equal(await page.evaluate(()=>window.printCount),1);assert.deepEqual(writes,[]);
 await page.locator('#labelClose').click();await page.waitForFunction(()=>document.getElementById('envelopeText').value==='');

 const overlap=structuredClone(initial);overlap.sender=false;overlap.postal=true;overlap.postalMode='manual';overlap.chars=[{x:0,y:0},{x:0,y:0}];
 cards[0].postal_code='350000';
 await page.evaluate(value=>localStorage.setItem('qsl_envelope_layout',JSON.stringify(value)),overlap);await page.reload();await open();
 assert.match(await page.locator('#labelError').textContent(),/重叠/);assert.ok(await page.locator('#labelPrint').isDisabled());
 await page.locator('#envelopePostalMode').selectOption('fixed');await ready();
 await page.locator('#envelopePitch').fill('2');await page.locator('#envelopeElement').selectOption('postal');await page.locator('#envelopeFont').fill('48');assert.match(await page.locator('#labelError').textContent(),/重叠/);
 await page.locator('#envelopeFont').fill('18');await page.locator('#envelopePitch').fill('7');await ready();
 await page.locator('#envelopePostal').uncheck();await page.locator('#envelopeElement').selectOption('recipient');
 await page.setViewportSize({width:390,height:1100});
 const cdp=await page.context().newCDPSession(page);
 async function touch(cancel=false,multi=false){
  const el=page.locator('#labelPreview [data-block=recipient]');await el.scrollIntoViewIfNeeded();const box=await el.boundingBox();
  const scale=await page.locator('#labelPreview .qsl-envelope').evaluate(e=>e.getBoundingClientRect().width/parseFloat(e.style.width));
  const point={x:box.x+box.width/2,y:box.y+box.height/2,id:1};
  await cdp.send('Input.dispatchTouchEvent',{type:'touchStart',touchPoints:[point]});
  const other={x:point.x+20,y:point.y+5,id:2};
  if(multi)await cdp.send('Input.dispatchTouchEvent',{type:'touchStart',touchPoints:[point,other]});
  await cdp.send('Input.dispatchTouchEvent',{type:'touchMove',touchPoints:[{...point,x:point.x+10*scale,y:point.y+2*scale},...(multi?[other]:[])]});
  await cdp.send('Input.dispatchTouchEvent',{type:cancel?'touchCancel':'touchEnd',touchPoints:[]});
  await ready();
 }
 const startX=Number(await page.locator('#envelopeX').inputValue());
 await touch(true);assert.equal(Number(await page.locator('#envelopeX').inputValue()),startX);
 await touch(false);assert.ok(Math.abs(Number(await page.locator('#envelopeX').inputValue())-startX-10)<.3);
 const beforeMulti=Number(await page.locator('#envelopeX').inputValue());await touch(false,true);assert.ok(Math.abs(Number(await page.locator('#envelopeX').inputValue())-beforeMulti-10)<.3);
 const cached=JSON.parse(await page.evaluate(()=>localStorage.getItem('qsl_envelope_layout')));
 assert.ok(!JSON.stringify(cached).includes('Manual Sender'));await page.reload();await open();await ready();
 assert.equal(Number(await page.locator('#envelopeX').inputValue()),cached.blocks.recipient.x);
 assert.equal(await page.locator('#envelopeText').inputValue(),`${cards[0].call_sign}\n${cards[0].address}`);
 cached.sender='false';await page.evaluate(value=>localStorage.setItem('qsl_envelope_layout',JSON.stringify(value)),cached);await page.reload();await open();await ready();assert.equal(await page.locator('#envelopeSender').isChecked(),false);assert.equal(await page.locator('#envelopeX').inputValue(),'55');
 await cdp.detach();assert.deepEqual(errors,[]);assert.deepEqual(writes,[]);await page.close();
 console.log(JSON.stringify({ok:true,cases:['failed-default-manual-batch','198-page-batch','220-page-rejection','per-card-postal','overlapping-postal','fixed-pitch-overlap','touch-cancel','touch-drag','multi-touch','cache-allowlist','cache-restore','invalid-cache'],notes:'Mock APIs; no mail or physical printing.'}));
}finally{await browser.close();}})().catch(e=>{console.error(e);process.exitCode=1;});
