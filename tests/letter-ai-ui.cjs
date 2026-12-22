const assert = require('node:assert/strict');
const {spawn} = require('node:child_process');
const {once} = require('node:events');
const readline = require('node:readline');
const path = require('node:path');
const {chromium} = require(process.env.QSL_NODE_MODULES ? path.join(process.env.QSL_NODE_MODULES, 'playwright') : 'playwright');

async function settings(page,site,width) {
  const get=selector=>page.locator(selector);
  const status=pattern=>get('#aiSettingsStatus').filter({hasText:pattern}).waitFor();
  await page.goto(site.url+'/account');
  await get('.settings-submenu a[href$="=ai"]').click();
  await get('#aiKey').waitFor();
  const key=get('#aiKey'), model=get('#aiModel'), enabled=get('#aiSettings [role=switch]');
  const original=await model.inputValue();
  const formChange=width===320?'qwen3.5-flash':'qwen-plus';
  assert.equal(await key.getAttribute('type'),'password');
  assert.equal(await key.inputValue(),'');
  assert.match(await get('.ai-provider').innerText(),/本地模拟/);
  await model.selectOption(formChange);
  await key.fill('invalid-demo');
  await get('#aiTest').click();
  await status(/认证失败/);
  assert.equal(await key.inputValue(),'invalid-demo');
  await key.fill('demo-key');
  await get('#aiTest').click();
  await status(/连接成功/);
  assert.match(await get('#aiSettingsStatus').innerText(),new RegExp(formChange));
  assert(await get('#aiSettings').getByText('有未保存的更改').isVisible());
  assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1));
  if (process.env.POSTMARK_TEST_SHOTS) await page.screenshot({path:path.join(process.env.POSTMARK_TEST_SHOTS,'settings-'+width+'.png'),fullPage:true});
  await page.reload();await key.waitFor();
  assert.equal(await model.inputValue(),original);
  assert.equal(await key.inputValue(),'');
  await model.selectOption(formChange);await key.fill('demo-key');
  await enabled.uncheck();await get('#aiSave').click();await status(/已停用/);
  assert.equal(await key.inputValue(),'');
  assert.match(await key.getAttribute('placeholder'),/加密保存/);
  await page.reload();await key.waitFor();
  assert.equal(await model.inputValue(),formChange);
  assert(!(await enabled.isChecked()));
  assert.equal(await key.inputValue(),'');
  await get('#aiTest').click();await status(/连接成功/);
  assert(!await enabled.isChecked());
  await enabled.check();await get('#aiSave').click();await status(/已启用/);
  assert(!await page.evaluate(()=>JSON.stringify([localStorage,sessionStorage]).includes('demo-key')));
  await page.goto(site.url+'/letters');
  console.log('通过 '+width+'px 设置页密钥、模拟测试、模型切换及启停检查。');
}

async function session(browser,site,width) {
  const page=await browser.newPage({viewport:{width,height:850},locale:'zh-CN',colorScheme:width<500?'dark':'light'});
  page.setDefaultTimeout(6500);
  const errors=[], requests=[], writes=[];
  page.on('pageerror',e=>{errors.push(e.message); console.error(e.message);});
  page.on('request',req=>{
    if (req.method()!=='POST') return;
    const endpoint=new URL(req.url()).pathname;
    if (endpoint==='/api/letter-ai') requests.push(req.postDataJSON());
    if (endpoint==='/api/letters') writes.push(req.postDataJSON());
  });
  await page.route('**/*',route=>new URL(route.request().url()).origin===site.url ? route.continue() : route.abort());
  await page.goto(site.url+'/login');
  await page.locator('#username').fill(site.username);
  await page.locator('#password').fill(site.password);
  await page.locator('#loginForm button[type=submit]').click();
  await page.waitForURL(site.url+'/letters');
  await settings(page,site,width);
  const get=selector=>page.locator(selector);
  const button=name=>page.getByRole('button',{name,exact:true});
  const form=name=>get('#letterForm [name="'+name+'"]');
  const editorStatus=pattern=>get('#editorStatus').filter({hasText:pattern}).waitFor();
  const checkLayout=async()=>{
    const box=await get('.editor-scroll').evaluate(node=>({
      overflow:node.scrollWidth-node.clientWidth, bottom:document.querySelector('#saveLetter').getBoundingClientRect().bottom
    }));
    assert(box.overflow<=1 && box.bottom<=851,JSON.stringify(box));
  };
  await get('#newLetter').click();
  await get('.ai-toggle').click();
  await button('填入示例').click();
  await get('#aiExtract').click();
  await get('.ai-offices button').waitFor();
  assert.equal(await get('.ai-item').count(),2);
  assert.equal(await form('institution_name').inputValue(),'');
  assert.match(await get('.ai-review').innerText(),/核对/);
  if (width===320) assert.match(await get('.ai-review').innerText(),/未回收信件/);
  assert.equal(await get('#aiTotal').inputValue(),'2');
  await get('.ai-offices button').click();
  assert.equal(await form('institution_name').inputValue(),'滕王阁模拟邮局');
  const region=get('#letterAi .pm-fields input').first();
  await region.fill('模拟乙市');
  await button('重查名录与历史').click();
  await get('.ai-review').filter({hasText:'未找到匹配'}).waitFor();
  assert.match(await get('.ai-review').innerText(),/确认沿用/);
  await region.fill('南昌');
  await button('重查名录与历史').click();
  await get('.ai-offices button').waitFor();
  assert(await get('.ai-nearby input').isChecked());
  assert.equal(requests.filter(req=>req.action==='map').length,0);
  page.once('dialog',d=>d.dismiss());
  await get('#aiMap').click();
  assert.equal(requests.filter(req=>req.action==='map').length,0);
  page.once('dialog',d=>d.accept());
  await get('#aiMap').click();
  await get('.ai-review').filter({hasText:'高德补查暂不可用'}).waitFor();
  assert.equal(await get('.ai-offices button').count(),1);
  const simulateMap=async route=>{
    const {action,landmark_id}=route.request().postDataJSON();
    if (action!=='map') return route.fallback();
    const result={warnings:[],candidates:[],landmarks:[]};
    if (!landmark_id) {
      result.landmarks=[{name:'模拟阁',id:'L1',address:'模拟甲街'},{name:'模拟阁',id:'L2',address:'模拟乙街'}];
    } else if (landmark_id==='L2') {
      result.center='模拟阁';
      result.candidates=[{institution_name:'乙街邮政所',source:'高德地图',detail:'距模拟阁直线约 300 米',distance_m:300,address:'模拟乙街2号',postal_code:'330001'}];
    }
    await route.fulfill({json:{data:result}});
  };
  await page.route('**/api/letter-ai',simulateMap);
  page.once('dialog',d=>d.accept());
  await get('#aiMap').click();
  await get('.ai-offices button').filter({hasText:'模拟乙街'}).click();
  await get('.ai-offices button').filter({hasText:'300 米'}).waitFor();
  assert.equal(await form('institution_name').inputValue(),'滕王阁模拟邮局');
  await page.unroute('**/api/letter-ai',simulateMap);
  const mapCount=requests.filter(req=>req.action==='map').length;
  assert.equal(mapCount,3);
  await button('未填参与人的归本人').click();
  const first=get('.ai-item').first().locator('input');
  await first.nth(0).fill('小甲');
  const contacts=get('.ai-person input');
  await contacts.nth(0).fill('模拟测试甲');
  await contacts.nth(1).fill('test@example.test');
  await contacts.nth(2).fill('仅限本地的测试地址');
  await get('#aiMessage').fill('风景戳再加两张');
  await get('#aiExtract').click();
  await get('.ai-changes').filter({hasText:'1 → 3'}).waitFor();
  assert.equal(await get('#aiTotal').inputValue(),'4');
  assert.match(await get('.ai-offices').innerText(),/300 米/);
  assert.equal(requests.filter(req=>req.action==='map').length,mapCount);
  assert.equal(await first.nth(3).inputValue(),'3');
  assert.equal(await contacts.nth(2).inputValue(),'仅限本地的测试地址');
  const followUp=requests.at(-1);
  assert(!/模拟测试甲|test@|测试地址|模拟街|邮编|PM-|模拟乙街|乙街邮政所/.test(JSON.stringify(followUp)));
  assert.equal(followUp.previous.items[0].participant,'小甲');
  assert.deepEqual(followUp.previous.warnings,[]);
  await checkLayout();
  if (process.env.POSTMARK_TEST_SHOTS) await page.screenshot({path:path.join(process.env.POSTMARK_TEST_SHOTS,'preview-'+width+'.png')});
  await get('#aiMessage').fill('风景戳再加两张');
  page.once('dialog',d=>d.dismiss());
  await get('#aiExtract').click();
  assert.equal(requests.filter(r=>r.action==='extract').length,2);
  await get('#aiMessage').fill('模拟邮箱 fake@example.test');
  await get('#aiExtract').click();
  await get('#letterAi p.field-error').waitFor();
  assert.equal(await get('#aiTotal').inputValue(),'4');
  await get('#aiMessage').fill('');
  await button('添加明细').click();
  const added=get('.ai-item').last().locator('input');
  await added.nth(0).fill('小甲');
  await added.nth(2).fill('风景戳');
  assert.match(await get('.ai-review').innerText(),/需求重复/);
  assert.match(await get('.ai-review').innerText(),/相同代称/);
  await added.nth(0).fill('本人');
  await get('#aiApply').click();
  assert.equal(await form('requested_postmark').inputValue(),'风景戳、普通日戳');
  assert.match(await form('notes').inputValue(),/一起寄回来/);
  const manual='请先联系，'+await form('notes').inputValue();
  await form('notes').fill(manual);
  await get('#aiApply').click();
  assert.equal(await form('notes').inputValue(),manual);
  await get('#saveLetter').click();
  await editorStatus(/总数.*不符/);
  assert.deepEqual(writes,[]);
  await get('#aiTotal').fill('5');
  await form('notes').fill('人工核过 · 一起寄回来');
  let confirmation='';
  page.once('dialog',d=>{confirmation=d.message();return d.dismiss();});
  await get('#saveLetter').click();
  await get('#saveLetter:enabled').waitFor();
  assert.deepEqual(writes,[]);
  if (width>500) {
    const failure=async route=>route.fulfill({status:503,json:{error:'模拟暂时失败'}});
    await page.route('**/api/letters',failure,{times:1});
    page.once('dialog',d=>d.accept());
    await get('#saveLetter').click();
    await editorStatus(/模拟暂时失败/);
    await page.unroute('**/api/letters',failure);
    assert.equal(await get('#aiTotal').inputValue(),'5');
    page.once('dialog',d=>d.accept());
    await get('#saveLetter').click();
    await editorStatus('已保存');
    assert.equal(writes.length,2);
    const input=writes[1];
    assert.equal(input.ai_draft.id,writes[0].ai_draft.id);
    assert.deepEqual(input.ai_draft.items.map(row=>row.quantity),[4,1]);
    assert.deepEqual(input.ai_draft.members[0].quantities,[3,0]);
    assert.equal(input.notes,'人工核过 · 一起寄回来');
    assert(!JSON.stringify(input).includes('帮我寄'));
    await get('#poolItems article').first().waitFor();
    assert.equal(await get('#poolItems article').count(),2);
    assert.equal(await get('#poolMembers article').count(),1);
    assert.equal(await get('.ai-toggle').count(),0);
    await get('#closeEditor').click();
  } else {
    assert.match(confirmation,/可能重复.*未回收信件/);
    page.once('dialog',d=>d.accept());
    await get('#closeEditor').click();
    await get('#newLetter').click();
    assert.equal(await get('.ai-item').count(),0);
    await get('#closeEditor').click();
  }
  assert.deepEqual(errors,[]);
  await page.close();
  console.log('通过 '+width+'px 留言解析、隐私边界、补充、手改、数量冲突和确认检查。');
}

(async()=>{
  const fixture=spawn(process.env.POSTMARK_TEST_PHP || 'D:/xampp/php/php.exe',
    ['-d','extension=gd','-d','extension=sodium',path.join(__dirname,'letter-ai-storage.php'),'--preview'],
    {stdio:['pipe','pipe','inherit'],windowsHide:true});
  const finished=once(fixture,'exit');
  let browser;
  try {
    const lines=readline.createInterface({input:fixture.stdout});
    const first=await Promise.race([once(lines,'line'),finished.then(()=>{throw new Error('隔离站点启动失败');})]);
    const site=JSON.parse(first[0]);
    assert.match(site.url,/^http:\/\/127\.0\.0\.1:\d+$/);
    browser=await chromium.launch({headless:true,channel:'chrome'});
    for (const width of [1366,320]) await session(browser,site,width);
  } finally {
    fixture.stdin.end('\n');
    await browser?.close();
    assert.equal((await finished)[0],0);
  }
})().catch(err=>{console.error(err);process.exitCode=1;});
