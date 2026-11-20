const assert=require('node:assert/strict');
const {chromium}=require(require('node:path').join(process.env.QSL_NODE_MODULES,'playwright'));
(async()=>{
 const browser=await chromium.launch({channel:'chrome'});
 try{
  for(const width of [320,390,1366]){
   const page=await browser.newPage({viewport:{width,height:850},locale:'zh-CN'}),errors=[],lookups=[];
   page.on('pageerror',e=>errors.push(e.message));
   const sample={id:'a'.repeat(32),revision:1,scope:'international',country:'日本',stamp_name:'京都風景印',stamp_no:'01',office_name:'京都郵便局',address:'Kyoto',postal_code:'',visibility:'approved'};
   let body,moderator=false,reviewed=false,again=false;
   const searches=[];
   await page.route('**/api/**',async r=>{
    const req=r.request(),url=new URL(req.url()),api=url.pathname.split('/').pop();let data={};
    if(api==='site')data={site_name:'示例',account_login:false};
    if(api==='stamp-atlas'){
      if(req.method()==='GET'&&url.searchParams.has('view'))searches.push(url.searchParams);
      if(url.searchParams.has('offices'))data={offices:[]};
      else if(url.searchParams.has('areas'))data={'360000':{name:'江西省',cities:{'360100':{name:'南昌市',districts:{'360111':'青山湖区'}}}}};
      else if(url.searchParams.has('history')) data={events:[{id:1,stamp_id:sample.id,revision:1,created_at:'2026-12-01 00:00:00',decision:'validated'}],more:false};
      else if(req.method()==='POST'){body=req.postData();data={id:sample.id};if(req.headers()['content-type']?.includes('application/json')){const input=req.postDataJSON();assert.equal(input.reason_code,'office');reviewed=true;}else if(reviewed)again=true;}
      else if(moderator || reviewed){
        const v=url.searchParams.get('view');
        const stub={id:sample.id,revision:2,visibility:again?'pending':'rejected',reason_code:again?undefined:'office'};
        data={rows:v==='review'&&!reviewed?[sample]:v==='mine'?[stub]:[],admin:moderator,editable:true,removable:true,gallery:true};
      }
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
   await form.getByLabel('戳名').fill(sample.stamp_name);await form.getByLabel('国家／地区').fill('日本');await form.getByLabel('戳号／标号').fill('01');
   await form.getByLabel('上环戳文').fill('审核通过');await form.getByLabel('下环戳文').fill('退回投稿');
   await form.getByLabel('邮戳类别').fill('风景日戳');await form.getByLabel('戳具类型').fill('回墨、京都製');
   await form.locator('input[type=file]').setInputFiles({name:'sample.png',mimeType:'image/png',buffer:Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+jF9sAAAAASUVORK5CYII=','base64')});
   for(const [lang,title,kind,device] of [['en','Add a postmark','Scenic datestamp','Self-inking'],['ja','郵便印を登録','風景印','自動反転式'],['fr','Ajouter une oblitération','Timbre à date illustré','À encrage automatique'],['ru','Добавить штемпель','Видовой календарный штемпель','Самоокрашивающийся']]){
     await form.locator('.atlas-heading select').selectOption(lang);
     await form.getByRole('heading',{name:title,exact:true}).waitFor();
     assert.equal(await form.locator('input[type=file]').evaluate(e=>e.files[0].name),'sample.png');
     assert(await form.evaluate(el=>el.scrollWidth<=el.clientWidth+1),'form overflow at '+width+'px in '+lang);
     assert.equal(await form.locator('input[list="options-stamp_kind"]').inputValue(),kind);
     assert.equal(await form.locator('input[list="options-device"]').inputValue(),device+'、京都製');
     for(const text of ['京都風景印','01','审核通过','退回投稿','日本'])assert(await form.locator('input').evaluateAll((nodes,t)=>nodes.some(n=>n.value===t),text));
   }
   await form.locator('.atlas-heading select').selectOption('en');
   await form.locator('input[list="options-device"]').fill('Steel stamp,京都製');
   await form.getByRole('button',{name:'Submit for review'}).click();
   await page.getByRole('link',{name:'Use in a postmark request'}).waitFor();
   assert(body.includes('钢戳,京都製'));assert(body.includes('风景日戳'));assert(!body.includes('Steel stamp'));
   await page.evaluate(()=>QslI18n.setLanguage('zh'));
   await page.getByRole('link',{name:'用于求戳信'}).waitFor();assert(body.includes('international'));assert(body.includes('京都風景印'));
   await page.getByRole('link',{name:'用于求戳信'}).click();await page.locator('#editor[open]').waitFor();
   assert.equal(await page.locator('[name=destination_country]').inputValue(),'日本');
   assert.equal(await page.locator('[name=institution_name]').inputValue(),sample.office_name);assert.equal(await page.locator('[name=requested_postmark]').inputValue(),'京都風景印（01）');
   assert.equal(await page.locator('#officeSearch').count(),0);moderator=true;
   await page.goto('http://127.0.0.1:8090/stamp-atlas');
   await page.getByRole('button',{name:'投稿审核'}).click();
   await page.getByRole('button',{name:'全部审核记录'}).click();await page.locator('dialog[open]').getByText(/系统校验通过/).waitFor();
   await page.locator('dialog[open]').getByRole('button',{name:'关闭'}).click();
   await page.getByRole('button',{name:'退回',exact:true}).click();
   const decision=page.locator('dialog[open]');
   assert(await decision.getByRole('button',{name:'确认提交'}).isDisabled());
   await decision.getByLabel('反馈给投稿人的原因').selectOption('office');
   await decision.locator('select').first().selectOption('fr');await decision.getByRole('heading',{name:'Renvoyer pour correction'}).waitFor();
   assert.equal(await decision.locator('option:checked').last().textContent(),'Bureau ou emplacement à vérifier');
   await decision.locator('select').first().selectOption('zh');await decision.getByRole('button',{name:'确认提交'}).click();
   await page.getByText('已退回投稿。',{exact:true}).waitFor();moderator=false;
   await page.reload();await page.getByRole('button',{name:'我的邮戳'}).click();
   await page.getByText(/审核反馈 · 网点或位置需要核对/).waitFor();
   assert.equal(await page.getByText(sample.stamp_name,{exact:true}).count(),0);
   await page.getByRole('button',{name:'重新投稿'}).click();assert.equal(await form.getByLabel('戳名').inputValue(),'');
   await form.getByLabel('戳名').fill('补交资料');await form.getByRole('button',{name:'提交审核'}).click();
   await page.getByRole('heading',{name:'审核中'}).waitFor();assert(body.includes('resubmit'));assert(body.includes(sample.id));
   await page.evaluate(()=>QslI18n.setLanguage('en'));
   await page.locator('main input[list="options-office_kind"]').first().fill('Branch post office');
   await page.waitForRequest(r=>new URL(r.url()).searchParams.get('office_kind')==='邮政支局');
   assert.equal(await page.locator('main input[list="options-office_kind"]').first().inputValue(),'Branch post office');
   assert.deepEqual(errors,[]);await page.close();
  }
  console.log('PASS: atlas mainland area picker and directory autofill, global free entry, stamp to request at mobile and desktop widths.');
 }finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});

