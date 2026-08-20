const assert=require('node:assert/strict');
const path=require('node:path');
const {chromium}=require(path.join(process.env.QSL_NODE_MODULES,'playwright'));
(async()=>{
 const browser=await chromium.launch({headless:true,channel:'chrome'});
 try{
  for(const [locale,expected] of [['zh-TW','zh'],['en-GB','en'],['ja-JP','ja'],['fr-CA','fr'],['ru-RU','ru'],['de-DE','zh']]){
   const page=await browser.newPage({locale,viewport:{width:390,height:900}}),errors=[];
   page.on('pageerror',e=>errors.push(e.message));
   const office='取消',address='待寄出';let fail=false;
   await page.route('**/api/**',r=>{
    const u=new URL(r.request().url());
    if(u.pathname==='/api/post-offices'){
     if(fail)return r.fulfill({status:503,json:{error:'地址簿暂不可用，请检查本地名录文件权限及 PDO SQLite 扩展。'}});
     return r.fulfill({json:{data:{count:112,matched:112,rows:[{id:'fixture',name:office,address,postal_code:'010001'}],has_more:true}}});
    }
    if(u.searchParams.has('downloaded'))return r.fulfill({json:{data:{path:[{scope:'all',name:'全国'}],children:[]}}});
    return r.fulfill({json:{data:{site_name:'fixture',can_manage:false}}});
   });
   await page.goto('http://127.0.0.1:8090/address-book');
   const input=page.locator('.catalog-search input');
   await input.fill('私人地址 Paris 東京 Москва');
   await page.locator('.catalog-list strong').waitFor();
   assert.equal(await page.evaluate(()=>QslI18n.language),expected);
   for(const lang of ['en','ja','fr','ru','zh']){
    await page.locator('#languageToggle').click();
    await page.locator('[data-language="'+lang+'"]').click();
    const label=await page.evaluate(()=>QslI18n.t('找到 {0} 个网点',[112]));
    await page.locator('.catalog-feedback').getByText(label,{exact:true}).waitFor();
    assert.equal(await page.locator('.catalog-list strong').textContent(),office);
    assert.equal(await page.locator('.office-entry p').first().textContent(),address);
    assert.equal(await input.inputValue(),'私人地址 Paris 東京 Москва');
   }
   fail=true;await input.fill('error');
   await page.locator('.catalog-feedback').getByText(/PDO SQLite/).waitFor();
   await page.evaluate(()=>QslI18n.setLanguage('en'));
   await page.locator('.catalog-feedback').getByText(/Check file permissions/).waitFor();
   fail=false;await page.reload();await page.locator('.catalog-list strong').waitFor();
   assert.equal(await page.evaluate(()=>QslI18n.language),'en');
   assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1));
   assert.deepEqual(errors,[]);await page.close();
  }
  // Opening another link in the same tab must not confirm either address automatically.
  const verify=await browser.newPage({locale:'en-GB'});let release,submitted=0;
  await verify.route('**/api/**',async route=>{
   if(route.request().method()==='POST'){
    submitted++;
    assert.equal(route.request().postDataJSON().token,(submitted===1?'a':'b').repeat(64));
    if(submitted===1)await new Promise(ok=>{release=ok;});
   }
   await route.fulfill({json:{data:{verified:true}}});
  });
  const base='http://127.0.0.1:8090/verify-email';
  await verify.goto(base);
  await verify.getByText(/Incomplete link/).waitFor();
  const button=verify.locator('main button');
  await verify.goto(base+'#token='+'a'.repeat(64));await button.waitFor();
  assert.equal(submitted,0);
  const request=verify.waitForRequest(r=>r.method()==='POST');
  await button.click();await request;
  await verify.goto(base+'#token='+'b'.repeat(64));
  await verify.waitForFunction(()=>!document.querySelector('main button').disabled);
  const oldResponse=verify.waitForResponse(r=>r.request().method()==='POST');
  release();await oldResponse;
  await button.click();await verify.getByText(/Email verified/).waitFor();assert.equal(submitted,2);
  await verify.close();
  console.log('PASS: five live languages, regional locale fallback, search preservation, counts, localized errors, unmodified office data and reload persistence.');
 }finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
