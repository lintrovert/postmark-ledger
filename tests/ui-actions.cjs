const assert=require('node:assert/strict'),path=require('node:path'),os=require('node:os');
const {chromium}=require(path.join(process.env.QSL_NODE_MODULES,'playwright'));
(async()=>{
 const browser=await chromium.launch({headless:true,channel:'chrome'});
 try{
  for(const width of [1440,390])for(const theme of ['light','dark']){
   const page=await browser.newPage({viewport:{width,height:1000},locale:'zh-CN'}),errors=[];
   let mails=0,accept=false,mailReady=true,mailStatus=200;
   await page.addInitScript(theme=>localStorage.setItem('qsl_theme',theme),theme);
   page.on('pageerror',e=>errors.push(e.message));page.on('dialog',d=>accept?d.accept():d.dismiss());
   await page.route('**/backend/api/**',async route=>{
    const name=new URL(route.request().url()).pathname.split('/').pop();
    if(name==='site.php')return route.fulfill({json:{data:{site_name:'QSL Test',account_login:true,mail_enabled:true}}});
    if(name==='wavelog.php')return route.fulfill({json:{data:{rows:[{id:1,call:'TEST1'},{id:2,call:'TEST2',card_id:123456789}].map(r=>({...r,qso_date:'2026-11-13 10:20:00',band:'20m',mode:'FT8',receipt_indicators:{paper_image:false,eqsl_image:false,paper_received:false,eqsl_received:false}})),meta:{total:2,total_pages:1}}}});
    if(name==='notification-settings.php'){
     const settings={enabled:true};for(const lang of ['zh','en','ja','fr','ru']){settings['subject_'+lang]='QSL';settings['body_'+lang]='QSL {callsign}';}
     return route.fulfill({json:{data:{settings,defaults:settings,mail_ready:mailReady,from_address:'test@example.test'}}});
    }
    if(name==='mail-test.php'){mails++;return route.fulfill({status:mailStatus,json:mailStatus===200?{data:{message:'邮件已提交给发信服务，请检查管理员邮箱。'}}:{error:'请等待一分钟后再测试。'}});}
    throw new Error('Unexpected API '+name);
   });
   await page.goto('http://127.0.0.1:8090/frontend/wavelog.html');await page.waitForFunction(()=>document.querySelectorAll('.wl-row-actions').length===2);
   assert.equal(await page.getByRole('button',{name:'发送测试邮件',exact:true}).count(),0,'No global test mail button');
   for(const language of ['zh','en','ja','fr','ru','zh']){
    await page.evaluate(language=>QslI18n.setLanguage(language),language);
    for(const row of await page.locator('.wl-row-actions').all()){
     const boxes=await row.locator(':scope > *').evaluateAll(nodes=>nodes.map(n=>{const b=n.getBoundingClientRect(),s=getComputedStyle(n);return {x:b.x,width:b.width,height:b.height,align:s.textAlign,underline:s.textDecorationLine,fit:n.scrollWidth<=n.clientWidth+1};}));
     assert.equal(boxes.length,2);assert.ok(Math.abs(boxes[0].width-boxes[1].width)<1);assert.ok(Math.abs(boxes[0].height-boxes[1].height)<1);assert.ok(Math.abs(boxes[0].x-boxes[1].x)<1);
     for(const box of boxes){assert.equal(box.align,'center');assert.equal(box.underline,'none');assert.ok(box.fit);}
    }
   }
   await page.locator('.wl-row-actions').first().scrollIntoViewIfNeeded();
   await page.screenshot({path:path.join(os.tmpdir(),`qsl-actions-${width}-${theme}.png`),fullPage:true});
   await page.goto('http://127.0.0.1:8090/frontend/notifications.html');await page.waitForFunction(()=>!document.getElementById('notificationMailTest').disabled);
   assert.equal(await page.locator('header').getByRole('button',{name:'发送测试邮件',exact:true}).count(),0);
   assert.equal(await page.getByRole('button',{name:'发送测试邮件',exact:true}).count(),1);assert.equal(mails,0);
   await page.locator('#notificationMailTest').click();assert.equal(mails,0,'Cancel sends nothing');accept=true;
   await page.locator('#notificationMailTest').click();await page.waitForFunction(()=>document.getElementById('notificationMailTestStatus').textContent.includes('已提交'));assert.equal(mails,1);
   mailStatus=429;await page.locator('#notificationMailTest').click();await page.waitForFunction(()=>document.getElementById('notificationMailTestStatus').textContent.includes('一分钟'));
   assert.ok(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth));assert.deepEqual(errors,[]);
   await page.screenshot({path:path.join(os.tmpdir(),`qsl-mail-test-${width}-${theme}.png`)});
   mailReady=false;await page.reload();await page.waitForFunction(()=>!document.getElementById('notificationSettingsFields').disabled);assert.equal(await page.locator('#notificationMailTest').isDisabled(),true);
   await page.close();
  }
  console.log('PASS: equal aligned linked/unlinked actions in five languages, desktop/mobile/light/dark, mail test only in mail page, cancel/success/rate-limit/disabled states. Mock mail only.');
 }finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
