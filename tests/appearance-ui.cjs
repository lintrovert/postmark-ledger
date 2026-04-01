const assert=require('node:assert/strict'),path=require('node:path'),os=require('node:os');
const {chromium}=require(path.join(process.env.QSL_NODE_MODULES,'playwright'));
async function setTheme(page,theme){if(await page.locator('html').getAttribute('data-theme')!==theme)await page.locator('#themeToggle').click();}
(async()=>{
 const browser=await chromium.launch({headless:true,channel:'chrome'});
 try{
  for(const width of [1440,1101,1100,390,320]){
   const context=await browser.newContext({viewport:{width,height:1000},locale:'zh-CN',colorScheme:'light'}),page=await context.newPage(),errors=[];
   let footer={copyright_text:'Copyright Fixture Station',icp_number:'测试 ICP 备案号',police_number:'测试公安备案号',police_url:'https://beian.mps.gov.cn/#/query/webSearch'},saves=0;
   page.on('pageerror',e=>errors.push(e.message));
   await page.route('**/*.js',route=>{
    const name=new URL(route.request().url()).pathname.split('/').pop();
    return ['appearance.js','site.js','i18n.js','i18n-catalog.js','config.js','config.example.js','account.js','integration.js','integration-form.js'].includes(name)?route.continue():route.fulfill({contentType:'application/javascript',body:''});
   });
   await page.route('**/backend/api/**',route=>{
    const req=route.request(),name=new URL(req.url()).pathname.split('/').pop();
    if(name==='site.php')return route.fulfill({json:{data:{site_name:'QSL Station',footer,wavelog_available:true,requests_available:true,account_login:true,mail_enabled:true}}});
    if(name==='appearance.php'){
     if(req.method()==='PUT'){footer=req.postDataJSON();saves++;assert.deepEqual(Object.keys(footer).sort(),['copyright_text','icp_number','police_number','police_url']);}
     return route.fulfill({json:{data:footer}});
    }
    if(name==='account.php')return route.fulfill({json:{data:{username:'Fixture',email:'',station_grid:'OL78XP',credentials_editable:true}}});
    if(name==='request-options.php')return route.fulfill({json:{data:{eqsl_enabled:false,eqsl_notice:'测试说明'}}});
    return route.fulfill({json:{data:{mode:'own',configured:true,is_admin:true}}});
   });
   await page.goto('http://127.0.0.1:8090/frontend/integration.html');await page.waitForFunction(()=>!!window.QSL_FEATURES);
   assert.equal(await page.locator('html').getAttribute('data-theme'),'light');
   assert.equal(await page.locator('#themeToggle').getAttribute('data-current-theme'),'light');
   assert.equal(await page.locator('.theme-picker button').count(),1);
   assert.equal(await page.evaluate(()=>localStorage.getItem('qsl_theme')),null);
   await page.emulateMedia({colorScheme:'dark'});await page.waitForFunction(()=>document.documentElement.dataset.theme==='dark');
   await setTheme(page,'light');await page.emulateMedia({colorScheme:'dark'});assert.equal(await page.locator('html').getAttribute('data-theme'),'light');
   await page.locator('[name=wl_mode]').selectOption('own');await page.locator('[name=wl_site_url]').fill('https://draft.example.test');
   for(const theme of ['light','dark']){
    await setTheme(page,theme);assert.equal(await page.locator('[name=wl_site_url]').inputValue(),'https://draft.example.test');
    for(const name of ['integration','index','shipments','received','wavelog','account','notifications','platform','eqsl','qso-receipt','request','login','register','confirm','password-reset']){
     await page.goto(`http://127.0.0.1:8090/frontend/${name}.html`);await page.waitForFunction(()=>!!window.QSL_FEATURES);
     assert.equal(await page.locator('html').getAttribute('data-theme'),theme);
     assert.equal(await page.locator('.app-header [data-site-name]').textContent(),'QSL Station');
     assert.ok((await page.title()).startsWith('QSL Station · '));
     assert.equal(await page.locator('.app-header').textContent().then(text=>text.includes('QSL Manager')),false);
     assert.equal(await page.locator('.footer-credit').textContent(),'Powered By NPCTeam');
     assert.equal(await page.locator('.footer-credit a').getAttribute('href'),'https://www.npcteam.com');
     assert.equal(await page.locator('.footer-credit a').textContent(),'NPCTeam');
     assert.equal(await page.locator('.footer-credit a').getAttribute('rel'),'noopener noreferrer');
     assert.equal(await page.locator('.app-header .site-home-link').getAttribute('href'),'index.html');
     assert.equal(await page.locator('.app-header .qsl-logo').count(),1);
     assert.equal(await page.locator('.qsl-logo:visible').count(),1,`${name} must show exactly one logo at ${width}px`);
     const adminShell=await page.locator('body.admin-shell').count();
     assert.equal(await page.locator('.app-header [data-site-name]').isVisible(),!adminShell,`${name} repeated header name at ${width}px`);
     assert.equal(await page.locator('.app-header .site-home-link').isVisible(),!adminShell||width<=1100);
     if(adminShell)assert.equal(await page.locator('.app-header h1').isVisible(),true,`${name} page title at ${width}px`);
     if(adminShell&&width<=1100){
      const boxes=await Promise.all(['#navigationToggle','#navigationToggle img','.app-header .site-home-link','.app-header .qsl-logo','.app-header h1'].map(selector=>page.locator(selector).boundingBox()));
      const center=boxes[0].y+boxes[0].height/2;
      for(const box of boxes)assert.ok(Math.abs(box.y+box.height/2-center)<=1,`${name} header vertical alignment at ${width}px`);
      assert.equal(boxes[0].width,40);
      assert.equal(boxes[3].height,32);
      assert.ok(boxes[4].x>=boxes[2].x+boxes[2].width,`${name} title overlaps logo`);
     }
     assert.ok(await page.locator('.app-header .qsl-logo').evaluate(img=>img.complete&&img.naturalWidth>0));
     assert.equal(await page.locator('.app-header .qsl-logo').evaluate(img=>getComputedStyle(img).filter),'none');
     assert.equal(await page.locator('.site-footer').count(),1);
     assert.equal(await page.locator('#themeToggle').getAttribute('data-current-theme'),theme);
     assert.equal(await page.locator('.theme-picker img').count(),1);
     assert.ok((await page.locator('#themeToggle img').getAttribute('src')).endsWith(theme==='dark'?'/moon.svg':'/sun.svg'));
     assert.ok(await page.locator('.theme-choice img').evaluateAll(images=>images.every(img=>img.complete&&img.naturalWidth>0)));
     if(name!=='request') {
      const toggle=page.locator('#languageToggle'),menu=page.locator('#languageOptions');
      assert.equal(await menu.isVisible(),false);
      await page.evaluate(()=>window.scrollTo(0,0));const before=await toggle.boundingBox();
      const header=await page.locator('.app-header').boundingBox();
      assert.equal(before.y,header.y+16);assert.equal(before.x,header.x+header.width-58);
      const title=await page.locator('.app-header > div').first().boundingBox();
      assert.ok(title.x+title.width<=before.x,`${name} language control overlaps header`);
      await page.evaluate(()=>window.scrollTo(0,document.body.scrollHeight));
      const after=await toggle.boundingBox(),scrollY=await page.evaluate(()=>window.scrollY);
      assert.equal(after.y,before.y-scrollY,'Language scrolls with the header');
      await page.evaluate(()=>window.scrollTo(0,0));
      await toggle.click();assert.equal(await menu.isVisible(),true);
      await page.screenshot({path:path.join(os.tmpdir(),`qsl-language-${name}-${theme}-${width}.png`)});
      await page.keyboard.press('Escape');assert.equal(await menu.isVisible(),false);
      assert.equal(await toggle.evaluate(el=>el===document.activeElement),true);
     } else {
      assert.equal(await page.locator('#languageToggle').count(),0);
      assert.equal(await page.locator('.language-picker').evaluate(el=>el.firstChild.textContent),'Language:');
     }
     assert.ok(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth),`${name} ${width} ${theme} overflow`);
     assert.ok(await page.locator('#footerDetails').textContent());
     if(['integration','account','request','login','index','shipments'].includes(name)){
      await page.evaluate(()=>window.scrollTo(0,0));
      await page.screenshot({path:path.join(os.tmpdir(),`qsl-modern-${name}-${theme}-${width}.png`),fullPage:true});
     }
     if(name==='shipments'){
      await page.emulateMedia({media:'print'});assert.equal(await page.locator('.site-footer').isVisible(),false);assert.equal(await page.locator('#siteNavigation').isVisible(),false);await page.emulateMedia({media:'screen'});
     }
    }
    await page.goto('http://127.0.0.1:8090/frontend/integration.html');await page.waitForFunction(()=>!!window.QSL_FEATURES);
    await page.locator('[name=wl_mode]').selectOption('own');await page.locator('[name=wl_site_url]').fill('https://draft.example.test');
   }
   await page.goto('http://127.0.0.1:8090/frontend/account.html');await page.waitForFunction(()=>!document.getElementById('appearanceFields').disabled);
   await page.locator('#copyrightText').fill('<img src=x onerror=alert(1)> Custom owner');await page.locator('#icpNumber').fill('自定义备案号');await page.locator('#appearanceForm button').click();
   await page.waitForFunction(()=>document.getElementById('appearanceStatus').textContent==='页脚信息已保存');
   assert.equal(saves,1);assert.equal(await page.locator('#footerDetails img').count(),0);assert.match(await page.locator('#footerDetails').textContent(),/<img/);assert.equal(await page.locator('.footer-credit').textContent(),'Powered By NPCTeam');
   assert.equal(await page.locator('#footerDetails a').first().getAttribute('href'),'https://beian.miit.gov.cn/');
   await page.evaluate(()=>QslAppearance.render({police_number:'Unsafe link',police_url:'javascript:alert(1)',powered_by:'Wrong'}));
   assert.equal(await page.locator('#footerDetails a').count(),0);assert.equal(await page.locator('.footer-credit').textContent(),'Powered By NPCTeam');
   assert.equal(await page.locator('.footer-credit a').getAttribute('href'),'https://www.npcteam.com');
   await page.locator(width>1100?'#siteNavigation .navigation-brand':'.app-header .site-home-link').click();await page.waitForURL('**/frontend/index.html');
   await page.evaluate(()=>localStorage.removeItem('qsl_theme'));await page.reload();await page.emulateMedia({colorScheme:'light'});await page.waitForFunction(()=>document.documentElement.dataset.theme==='light');
   await page.emulateMedia({colorScheme:'dark'});await page.waitForFunction(()=>document.documentElement.dataset.theme==='dark');
   const second=await context.newPage();await second.emulateMedia({colorScheme:'dark'});await second.goto('http://127.0.0.1:8090/frontend/login.html');await setTheme(second,'light');
   await page.waitForFunction(()=>document.documentElement.dataset.theme==='light');await second.close();
   await page.goto('http://127.0.0.1:8090/install.php');await setTheme(page,'dark');
   assert.equal(await page.locator('.footer-credit').textContent(),'Powered By NPCTeam');assert.equal(await page.locator('html').getAttribute('data-theme'),'dark');
   assert.ok(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth));
   assert.deepEqual(errors,[]);await context.close();
  }
  console.log('PASS: 15 pages in light/dark at 1440/1101/1100/390/320px; single logo, no repeated admin header name, home links, system preference, manual override/persistence, footer editing, fixed credit, XSS/link safety, no overflow, print exclusions. Business scripts isolated except account/integration; mock APIs only.');
 }finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
