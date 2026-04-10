const assert=require('node:assert/strict'),path=require('node:path'),os=require('node:os');
const {chromium}=require(path.join(process.env.QSL_NODE_MODULES,'playwright'));
const png=Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+jN1sAAAAASUVORK5CYII=','base64');
(async()=>{const browser=await chromium.launch({headless:true,channel:'chrome'});let checks=0;
try{for(const width of [1440,320]){
 const page=await browser.newPage({viewport:{width,height:900}}),errors=[],metadata=[],images=[];let active=0,maxActive=0,failImage=true,failList=false;
 page.on('pageerror',e=>errors.push(e.message));
 await page.addInitScript(()=>{sessionStorage.setItem('qsl_admin_token','fixture');window.liveImageUrls=new Set();window.revokedImageUrls=0;const create=URL.createObjectURL.bind(URL),revoke=URL.revokeObjectURL.bind(URL);URL.createObjectURL=blob=>{const url=create(blob);liveImageUrls.add(url);return url;};URL.revokeObjectURL=url=>{liveImageUrls.delete(url);revokedImageUrls++;revoke(url);};});
 let rows=Array.from({length:49},(_,i)=>({id:i+1,image_id:i+1,image_count:2,record_kind:i%2?'postcard':'postmark',letter_no:'PM-'+(i+1),institution_name:'图库邮局 '+(i+1),requested_postmark:'纪念戳',postcard_subject:'城市',returned_date:'2026-11-17',created_at:'2026-11-17 00:00:00'})).reverse();
 await page.route('**/api/**',async route=>{const req=route.request(),u=new URL(req.url());let data={};
  if(u.pathname==='/api/site')data={product:'postmark',site_name:'Test',account_login:true,permissions:{cards:true,gallery:true}};
  else if(u.searchParams.has('id')){
   assert.equal(req.headers()['x-admin-token'],'fixture');assert.equal(u.searchParams.get('size'),'thumb');const id=Number(u.searchParams.get('id'));images.push(id);active++;maxActive=Math.max(maxActive,active);await new Promise(r=>setTimeout(r,100));
   try{if(id===49&&failImage){failImage=false;await route.fulfill({status:503,json:{error:'fixture'}});}else await route.fulfill({status:200,contentType:'image/png',body:png});}catch{}finally{active--;}return;
  }else{
   assert.equal(u.searchParams.get('gallery'),'1');assert.equal(u.searchParams.get('page_size'),'24');const q=u.searchParams.get('q'),kind=u.searchParams.get('kind'),asked=Number(u.searchParams.get('page'));metadata.push({q,kind,page:asked});
   if(failList){await route.fulfill({status:503,json:{error:'图库暂不可用'}});return;}
   let matching=rows.filter(r=>(!kind||r.record_kind===kind)&&(!q||q==='slow'||q==='fast'||r.institution_name.includes(q)));if(q==='fast')matching=matching.slice(0,1);if(q==='slow')matching=matching.slice(-1);
   const pages=Math.max(1,Math.ceil(matching.length/24)),current=Math.min(asked,pages);data={rows:matching.slice((current-1)*24,current*24),page:current,page_size:24,pages,total:matching.length};if(q==='slow')await new Promise(r=>setTimeout(r,800));
  }
  try{await route.fulfill({json:{data}});}catch(e){if(u.searchParams.get('q')!=='slow')throw e;}
 });
 const next=()=>page.locator('#galleryPagination button').last();
 await page.goto('http://127.0.0.1:8090/received');await page.locator('.pm-gallery-item').first().waitFor();assert.equal(await page.locator('.pm-gallery-item').count(),24);assert.match(await page.locator('#galleryPagination').textContent(),/1 \/ 3 · 49/);checks+=2;
 const retry=page.locator('.pm-gallery-preview button').first();await retry.waitFor({state:'visible'});assert(images.length<24,'offscreen thumbnails are not all downloaded');assert(maxActive<=4,'at most four thumbnail requests concurrently');checks+=2;
 await retry.click();await page.waitForFunction(()=>!!document.querySelector('.pm-gallery-preview img').getAttribute('src'));assert(await retry.isHidden());assert.equal(images.filter(id=>id===49).length,2);checks+=2;
 assert.equal(await page.locator('.pm-gallery-item a').first().getAttribute('href'),'letters?letter=49');assert((await page.locator('.pm-gallery-item').first().textContent()).includes('2 张'));checks+=2;
 await page.screenshot({path:path.join(os.tmpdir(),'postmark-gallery-'+width+'.png')});
 await next().click();await page.waitForFunction(()=>document.querySelector('#galleryPagination').textContent.includes('2 / 3')&&!document.querySelector('#galleryReload').disabled);assert.equal(metadata.at(-1).page,2);assert((await page.evaluate(()=>revokedImageUrls))>0);checks+=2;
 await next().click();await page.waitForFunction(()=>document.querySelector('#galleryPagination').textContent.includes('3 / 3')&&!document.querySelector('#galleryReload').disabled);assert.equal(await page.locator('.pm-gallery-item').count(),1);checks++;
 // If the last gallery record disappears, the API clamps the requested page.
 rows=rows.filter(r=>r.id!==1);await page.locator('#galleryReload').click();await page.waitForFunction(()=>document.querySelector('#galleryPagination').textContent.includes('2 / 2 · 48')&&!document.querySelector('#galleryReload').disabled);assert.equal(await page.locator('.pm-gallery-item').count(),24);checks++;
 await page.locator('#galleryKind').selectOption('postcard');await page.waitForFunction(()=>document.querySelector('#galleryPagination').textContent.includes('1 / 1 · 24')&&!document.querySelector('#galleryReload').disabled);assert.equal(metadata.at(-1).kind,'postcard');assert.equal(metadata.at(-1).page,1);checks+=2;
 await page.locator('#galleryKind').selectOption('');await page.waitForFunction(()=>!document.querySelector('#galleryReload').disabled);
 await page.locator('#gallerySearch').fill('slow');await page.waitForTimeout(350);assert(metadata.some(r=>r.q==='slow'));await page.locator('#gallerySearch').fill('fast');await page.waitForFunction(()=>document.querySelector('#galleryPagination').textContent.includes('· 1 封')&&!document.querySelector('#galleryReload').disabled);await page.waitForTimeout(900);assert.match(await page.locator('#gallery').textContent(),/PM-49/);checks++;
 failList=true;await page.locator('#galleryReload').click();await page.locator('#galleryStatus').filter({hasText:'图库暂不可用'}).waitFor();assert.equal(await page.locator('.pm-gallery-item').count(),0);assert(await next().isDisabled());checks+=2;
 failList=false;await page.locator('#galleryReload').click();await page.locator('.pm-gallery-item').waitFor();assert.equal(metadata.at(-1).q,'fast');checks++;
 await page.locator('#gallerySearch').fill('不存在');await page.locator('#galleryStatus').filter({hasText:'没有符合条件'}).waitFor();assert.equal(await page.locator('.pm-gallery-item').count(),0);assert.equal(await page.evaluate(()=>liveImageUrls.size),0);checks+=2;
 rows=[];await page.locator('#gallerySearch').fill('');await page.locator('#galleryStatus').filter({hasText:'暂无已上传'}).waitFor();assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1));assert.deepEqual(errors,[]);checks+=2;await page.close();
}}finally{await browser.close();}
console.log('PASS: '+checks+' gallery UI checks; paging, filters, lazy thumbnails, retry, cancellation, URL cleanup and mobile layout.');
})().catch(e=>{console.error(e);process.exit(1);});
