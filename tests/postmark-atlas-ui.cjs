const assert=require('node:assert/strict');
const {chromium}=require(require('node:path').join(process.env.QSL_NODE_MODULES,'playwright'));
(async()=>{
 const browser=await chromium.launch({channel:'chrome'});
 try{
  for(const width of [390,1366]){
   const page=await browser.newPage({viewport:{width,height:850},locale:'zh-CN'}),errors=[],lookups=[];
   page.on('pageerror',e=>errors.push(e.message));
   const sample={id:'a'.repeat(32),revision:1,scope:'international',country:'日本',stamp_name:'京都風景印',stamp_no:'01',office_name:'京都郵便局',address:'Kyoto',postal_code:'',visibility:'approved'};
   let body;
   await page.route('**/api/**',async r=>{
    const req=r.request(),url=new URL(req.url()),api=url.pathname.split('/').pop();let data={};
    if(api==='site')data={site_name:'示例',account_login:false};
    if(api==='stamp-atlas'){
      if(url.searchParams.has('areas'))data={'360000':{name:'江西省',cities:{'360100':{name:'南昌市',districts:{'360111':'青山湖区'}}}}};
      else if(req.method()==='POST'){body=req.postData();data={id:sample.id};}
      else data={rows:url.searchParams.get('view')==='mine'?[sample]:[],more:false,admin:false,editable:true,gallery:true,removable:true};
    }
    if(api==='post-offices'){lookups.push(req.postDataJSON());data={rows:[{name:'上海路邮政支局',region:'江西省南昌市青山湖区',address:'江西省南昌市青山湖区上海路',postal_code:'330029'}]};}
    if(api==='letters')data={rows:[],total:0,page:1,pages:1};
    await r.fulfill({json:{data}});
   });
   await page.goto('http://127.0.0.1:8090/stamp-atlas');await page.getByRole('button',{name:/录入邮戳/}).click();
   const form=page.locator('dialog[open] form');
   await form.getByLabel('省份').selectOption('360000');await form.getByLabel('城市').selectOption('360100');await form.getByLabel('区县').selectOption('360111');
   await form.getByRole('button',{name:'查邮局地址簿'}).click();await form.getByRole('button',{name:/上海路邮政支局/}).click();
   assert.equal(lookups[0].scope,'d:360100:360111');assert.equal(await form.getByLabel('邮编（选填）').inputValue(),'330029');
   await form.getByLabel('所在范围',{exact:true}).selectOption('international');assert.equal(await form.getByLabel('省份').count(),0);
   await form.getByLabel('戳名').fill(sample.stamp_name);await form.getByLabel('国家／地区').fill('日本');await form.getByRole('button',{name:'提交审核'}).click();
   await page.getByRole('link',{name:'用于求戳信'}).waitFor();assert(body.includes('international'));assert(body.includes('京都風景印'));
   await page.getByRole('link',{name:'用于求戳信'}).click();await page.locator('#editor[open]').waitFor();
   assert.equal(await page.locator('[name=destination_country]').inputValue(),'日本');
   assert.equal(await page.locator('[name=institution_name]').inputValue(),sample.office_name);assert.equal(await page.locator('[name=requested_postmark]').inputValue(),'京都風景印（01）');
   assert.equal(await page.locator('#officeSearch').count(),0);assert.deepEqual(errors,[]);await page.close();
  }
  console.log('PASS: atlas mainland area picker and directory autofill, global free entry, stamp to request at mobile and desktop widths.');
 }finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
