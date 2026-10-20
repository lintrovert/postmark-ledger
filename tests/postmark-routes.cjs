const assert=require('node:assert/strict'),http=require('node:http'),path=require('node:path');
const {chromium}=require(path.join(process.env.QSL_NODE_MODULES,'playwright'));
const base='http://127.0.0.1:8090';let checks=0;
function request(url,method='GET'){return new Promise((resolve,reject)=>{const r=http.request(base,{path:url,method},res=>{let body='';res.setEncoding('utf8');res.on('data',c=>body+=c);res.on('end',()=>resolve({status:res.statusCode,headers:res.headers,body}));});r.on('error',reject);r.end();});}
(async()=>{
 const home=await request('/');assert.equal(home.status,302);assert.equal(home.headers.location,'/letters');checks++;
 const pages=['letters','postcards','shipments','received','address-book','workdesk','account','notifications','platform','dispatch','my-pool','parcel','return-parcel','confirm','recover','verify-email','login','register','password-reset'];
 const assets=new Set();
 for(const name of pages){const res=await request('/'+name);assert.equal(res.status,200,name);assert.match(res.headers['content-type'],/text\/html/);assert(!/\/(?:backend|frontend)\//.test(res.body),name+' must not expose implementation URL');checks++;
  for(const [,url] of res.body.matchAll(/(?:src|href)="(\/assets\/[^"#]+)"/g))assets.add(url);
 }
 for(const url of assets){const res=await request(url,'HEAD');assert.equal(res.status,200,url);assert.equal(res.headers['x-content-type-options'],'nosniff');checks++;}
 for(const url of ['/backend/config.php','/backend/api/site.php','/backend/tenant-config/.vault-runtime.php','/frontend/index.html','/frontend/config.js','/database/pooling.sql','/tests/backup-smoke.php','/docs/TODO.md','/.git/config','/assets/index.html','/assets/../backend/config.php','/assets/%2e%2e/backend/config.php','/assets/%252e%252e/backend/config.php','/assets/%5c..%5cbackend%5cconfig.php','/assets/config.js/extra','/api/site.php','/api/site/extra','/api/../config','/public/index.php','/index.php','/unknown']){assert.equal((await request(url)).status,404,url);checks++;}
 assert.equal((await request('/api/site')).status,200);assert.equal((await request('/api/letters')).status,401);checks+=2;
 assert.equal((await request('/letters','POST')).status,405);assert.equal((await request('/assets/qr.js','POST')).status,405);checks+=2;
 const browser=await chromium.launch({headless:true,channel:'chrome'});
 try{
  const page=await browser.newPage(),errors=[];page.on('pageerror',e=>errors.push(e.message));
  page.on('response',r=>{if(new URL(r.url()).pathname.startsWith('/assets/')&&r.status()>=400)errors.push('Asset '+r.status()+' '+r.url());});
  await page.route('**/api/**',async route=>{const name=new URL(route.request().url()).pathname;await route.fulfill({json:{data:name==='/api/auth'?{browser_session:'browser-'+'e'.repeat(32),idle:true,ttl:3600}:name==='/api/site'?{product:'postmark',account_login:true,site_name:'Test',permissions:{cards:true}}:[]}});});
  for(const next of ['my-pool','my-pool?token='+'a'.repeat(32)+'&tenant='+'b'.repeat(32),'dispatch','stamp-atlas?scope=international&country=Japan','shipments?batch=1','notifications?kind=pool_return','https://example.invalid/redirect','//example.invalid']){
   await page.goto(base+'/login?return='+encodeURIComponent(next));await page.locator('#username').fill('fixture');await page.locator('#password').fill('Fixture123!');await page.locator('#loginForm button[type=submit]').click();
   const expected=next.includes('example.invalid')?'letters':next;await page.waitForURL(base+'/'+expected);checks++;
  }
  await page.goto(base+'/letters');await page.addScriptTag({url:base+'/assets/qr.js'});await page.addScriptTag({url:base+'/assets/unit-scanner.js'});
  const tokens=await page.evaluate(()=>{
   const piece={record_kind:'postmark',public_token:'a'.repeat(32),unit:true},batch={...piece,unit:false,return_batch:true};
   const unitUrl=QslQr.url(piece),batchUrl=QslQr.url(batch),cardUrl=QslQr.url({record_kind:'postcard',public_token:'b'.repeat(32)});
   const rejects=[];for(const url of [location.origin+'/letters?token='+'a'.repeat(32),'https://example.invalid/parcel?token='+'a'.repeat(32)])try{PostmarkScanner.parse(url);rejects.push(false);}catch{rejects.push(true);}
   return {unitUrl,batchUrl,cardUrl,unit:PostmarkScanner.parse(unitUrl),batch:PostmarkScanner.parse(batchUrl),rejects};
  });
  assert.equal(new URL(tokens.unitUrl).pathname,'/parcel');assert.equal(tokens.unit.package,false);assert.equal(new URL(tokens.batchUrl).pathname,'/return-parcel');assert(tokens.batch.batch&&tokens.batch.package);assert.equal(new URL(tokens.cardUrl).pathname,'/confirm');assert(tokens.rejects.every(Boolean));checks+=6;
  assert.deepEqual(errors,[]);checks++;
 }finally{await browser.close();}
 console.log('PASS: '+checks+' clean URL / private path / asset / login return / QR routing checks; local only.');
})().catch(e=>{console.error(e);process.exit(1);});
