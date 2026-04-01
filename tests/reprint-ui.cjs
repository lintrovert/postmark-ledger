const assert=require('node:assert/strict'),path=require('node:path');
const {chromium}=require(path.join(process.env.QSL_NODE_MODULES,'playwright'));
(async()=>{const browser=await chromium.launch({headless:true,channel:'chrome'});
try{for(const width of [1440,390]){
 const page=await browser.newPage({viewport:{width,height:1000},locale:'zh-CN'}),actions=[],errors=[];let reserved=false;
 const plan={id:1,revision:1,approval:'approved',replied:true,scheduled:false,origin:'request',dispatched_date:'2026-01-03',address:'Recipient\n123 Test Road\nTokyo 1000001',email:'fixture@example.test',notice_status:'none',sync_status:'ok'};
 const row=()=>({id:reserved?10:-1,record_no:reserved?'QSL-20261115-12345678':'',call_sign:'JE1TEST',public_token:'a'.repeat(32),created_at:'2026-11-15 10:00:00',sent_date:'2026-01-03',status:'sent',flow_status:'sent',address:plan.address,notification_email:plan.email,notification_status:'draft',plan:{...plan}});
 await page.addInitScript(()=>window.print=()=>window.printCalls=(window.printCalls||0)+1);page.on('pageerror',e=>errors.push(e.message));
 await page.route('**/backend/api/**',async route=>{const req=route.request(),u=new URL(req.url());let data;
 if(u.pathname.endsWith('site.php'))data={site_name:'Test',account_login:false};
 else if(u.pathname.endsWith('settings.php'))data={return_address:'Owner'};
 else if(u.pathname.endsWith('notifications.php')&&req.method()==='GET')data={enabled:true,rows:[{id:10,status:'none',stale:false}]};
 else if(u.pathname.endsWith('shipments.php')){if(req.method()==='GET')data={cards:[row()],requests_allowed:true,mail_enabled:true};else{const body=req.postDataJSON();actions.push(body);assert.ok(['prepare','print'].includes(body.action));reserved=true;data=[row()];}}
 else throw Error('Unexpected mail/state request '+u.pathname);await route.fulfill({json:{data}});});
 await page.goto('http://127.0.0.1:8090/frontend/shipments.html');await page.locator('#shipmentRows button[aria-label^="打印"]').click();await page.waitForFunction(()=>!document.getElementById('labelPrint').disabled);
 await page.locator('#labelType').selectOption('address');await page.locator('#labelPreset').selectOption('60x40');
 for(let i=1;i<=2;i++){await page.locator('#labelPrint').click();await page.waitForFunction(n=>window.printCalls===n,i);assert.equal(actions.at(-1).qr,false);}
 await page.locator('#labelType').selectOption('qr');await page.locator('#labelPrint').click();await page.waitForFunction(()=>window.printCalls===3);assert.equal(actions.at(-1).qr,true);
 assert.equal(plan.replied,true);assert.equal(plan.revision,1);assert.deepEqual(errors,[]);assert.ok(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth));await page.close();
}console.log('PASS: completed historical requests can reserve and reprint address/QR, no mail POST, stable ID; desktop/mobile. Mock only.');}finally{await browser.close();}})().catch(e=>{console.error(e);process.exitCode=1;});
