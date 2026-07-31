const assert=require('node:assert/strict'),path=require('node:path');
const {chromium}=require(path.join(process.env.QSL_NODE_MODULES,'playwright'));
(async()=>{const browser=await chromium.launch({headless:true,channel:'chrome'});
try{for(const width of [1440,390]){
 const page=await browser.newPage({viewport:{width,height:1000},locale:'zh-CN'}),actions=[],errors=[];
 const record={id:10,revision:1,record_kind:'postmark',letter_no:'PM-TEST-10',record_no:'PM-TEST-10',call_sign:'测试邮局',address:'测试路1号',public_token:'a'.repeat(32),sent_date:'2026-01-03',returned_date:'2026-01-10',created_at:'2026-01-01 10:00:00',status:'returned',notification_status:'none',notification_email:''};
 await page.addInitScript(()=>window.print=()=>window.printCalls=(window.printCalls||0)+1);page.on('pageerror',e=>errors.push(e.message));
 await page.route('**/api/**',async route=>{
   const req=route.request(),key=new URL(req.url()).pathname.slice(5);
   let data={};
   if(key==='letters'){assert.equal(req.method(),'GET');data={cards:[record],page:1,pages:1,total:1,counts:{},mail_enabled:false};}
   else if(key==='settings')data={return_address:'示例回邮地址'};
   else if(key==='letter-print-mark'){assert.equal(req.method(),'POST');assert.deepEqual(req.postDataJSON().letter_ids,[10]);actions.push('freeze');}
   else assert.equal(req.method(),'GET','Reprinting must not send email or change record state');
   await route.fulfill({json:{data}});
 });
 await page.goto('http://127.0.0.1:8090/shipments?card=10');await page.waitForFunction(()=>!document.getElementById('labelPrint').disabled);
 await page.locator('#labelType').selectOption('address');await page.locator('#labelPreset').selectOption('60x40');
 for(let i=1;i<=2;i++){await page.locator('#labelPrint').click();await page.waitForFunction(n=>window.printCalls===n,i);assert.deepEqual(actions,[]);}
 await page.locator('#labelType').selectOption('qr');await page.locator('#labelPrint').click();await page.waitForFunction(()=>window.printCalls===3);assert.deepEqual(actions,['freeze']);
 assert.equal(record.revision,1);assert.deepEqual(errors,[]);assert.ok(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth));await page.close();
}console.log('PASS: returned postmark letters can reprint address/QR, no mail POST, stable ID; desktop/mobile. Mock only.');}finally{await browser.close();}})().catch(e=>{console.error(e);process.exitCode=1;});
