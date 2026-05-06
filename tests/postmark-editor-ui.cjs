const assert = require('node:assert/strict');
const path = require('node:path');
const {chromium} = require(path.join(process.env.QSL_NODE_MODULES, 'playwright'));
const base = 'http://127.0.0.1:8090';

async function checkEditor(browser, kind, mobile) {
  const postcard = kind === 'postcard';
  const width = mobile ? 320 : 1440;
  const page = await browser.newPage({viewport:{width,height:844}, locale:'zh-CN',
    colorScheme:mobile?'dark':'light', reducedMotion:'reduce'});
  const errors = [], writes = [];
  page.on('pageerror', error => errors.push(error.message));
  let row, fail = false;
  await page.route('**/api/**', async route => {
    const req = route.request(), url = new URL(req.url());
    let data;
    switch (url.pathname) {
      case '/api/site': data = {site_name:'测试站点',account_login:true}; break;
      case '/api/post-offices': data = {}; break;
      case '/api/letter-images': data = []; break;
      case '/api/letter-pool':
        data = {letter:row,items:[],members:[],units:[],messages:[],notices:[],plan:{},managed_count:0,waiting_count:0};
        break;
      case '/api/letters':
        if (req.method()==='GET') {data = {rows:row?[row]:[],total:row?1:0,page:1,pages:1}; break;}
        writes.push(req.method());
        if (fail) return route.fulfill({status:409,json:{error:'记录已变更，请核对后重试。'}});
        const input = req.postDataJSON();
        if (req.method()==='PUT') assert.equal(input.revision,row.revision);
        row = {...input,id:1,letter_no:(postcard?'PC':'PM')+'-1',revision:(row?.revision || 0)+1,
          status:'sent',public_token:'a'.repeat(32)};
        data = row; break;
      default: throw Error('未模拟的接口 '+url.pathname);
    }
    await route.fulfill({json:{data}});
  });
  await page.goto(base+(postcard?'/postcards':'/letters'));
  const dialog = page.locator('#editor'), field = name => dialog.locator('#letterForm [name="'+name+'"]');
  const save = dialog.locator('#saveLetter');
  const newRecord = page.locator('#newLetter');
  const receipt = postcard?'delivered_date':'returned_date';
  await newRecord.click();
  assert(await page.getByRole('dialog',{name:postcard?'新增明信片':'新增求戳信'}).isVisible());
  await save.click();
  await page.waitForFunction(()=>document.activeElement.name==='institution_name');
  assert.equal(await field('institution_name').getAttribute('aria-describedby'),'institution_name-error');
  await field('institution_name').fill(postcard?'收件人甲':'示例邮局');
  await field('sent_date').fill('20250230');
  await field('sent_date').press('Tab');
  assert(await page.locator('#sent_date-error').isVisible());
  await field('sent_date').fill('20250105');
  await save.click();
  await page.waitForFunction(()=>document.activeElement.name==='address');
  assert.equal(await field('sent_date').inputValue(),'2025-01-05');
  await field('address').fill('示例路 1 号');
  await field(receipt).fill('20250101');
  await save.click(); assert.equal(await field(receipt).getAttribute('aria-invalid'),'true');
  await field(receipt).fill('');
  if (postcard) {
    await field('notification_email').fill('bad-email');
    await save.click(); assert.equal(await field('notification_email').getAttribute('aria-invalid'),'true');
    await field('notification_email').fill('fixture@example.test');
  }
  assert.deepEqual(writes,[]);
  if (mobile) {
    await page.setViewportSize({width,height:420});
    await page.evaluate(()=>new Promise(resolve=>requestAnimationFrame(()=>requestAnimationFrame(resolve))));
  }
  await field('notes').fill('保留我的草稿');
  const geometry = () => page.evaluate(() => {
    const scroll = document.querySelector('.editor-scroll');
    const bounds = id => document.getElementById(id).getBoundingClientRect();
    return {overflow:scroll.scrollWidth-scroll.clientWidth, closeTop:bounds('closeEditor').top,
      saveBottom:bounds('saveLetter').bottom, viewport:visualViewport.height,
      visibleButton:document.elementFromPoint(bounds('saveLetter').x+8,bounds('saveLetter').y+8)?.id};
  });
  async function checkLayout() {
    const box = await geometry();
    assert(box.overflow<=1 && box.closeTop>=0 && box.saveBottom<=box.viewport+1, JSON.stringify(box));
    assert.equal(box.visibleButton,'saveLetter');
  }
  await checkLayout(); await save.click();
  await page.waitForFunction(()=>document.querySelector('#editorStatus').textContent==='已保存' && !document.querySelector('#saveLetter').disabled);
  assert.deepEqual(writes,['POST']);
  await dialog.locator('#closeEditor').click();
  assert(await newRecord.evaluate(el=>el===document.activeElement));
  const edit = page.locator('#records [data-edit-record="1"]');
  await edit.click();
  assert.equal(await field('notes').inputValue(),'保留我的草稿');
  await field('notes').fill('修改草稿');
  fail=true; await save.click();
  await page.getByRole('status').filter({hasText:'记录已变更，请核对后重试。'}).waitFor();
  assert.equal(await field('notes').inputValue(),'修改草稿'); await checkLayout();
  page.once('dialog',message=>message.dismiss()); await dialog.locator('#closeEditor').click();
  assert(await dialog.isVisible());
  page.once('dialog',message=>message.accept()); await page.keyboard.press('Escape');
  assert(await dialog.isHidden()); assert(await edit.evaluate(el=>el===document.activeElement));
  await edit.click(); assert.equal(await field('notes').inputValue(),'保留我的草稿');
  fail=false; await field('notes').fill('正式修改'); await save.click();
  await page.waitForFunction(()=>document.querySelector('#editorStatus').textContent==='已保存' && !document.querySelector('#saveLetter').disabled);
  assert.equal(row.notes,'正式修改');assert.deepEqual(writes,['POST','PUT','PUT']);
  await dialog.locator('#closeEditor').click();
  assert(await edit.evaluate(el=>el===document.activeElement));
  assert.deepEqual(errors,[]); await page.close();
}

(async()=>{
  const browser = await chromium.launch({channel:'chrome',headless:true});
  try {
    for (const mobile of [false,true]) for (const kind of ['postmark','postcard']) await checkEditor(browser,kind,mobile);
    console.log('PASS: create/edit for both record types, validation focus, dates, conflicts, discard, keyboard focus and small-screen actions.');
  } finally {await browser.close();}
})().catch(error=>{console.error(error);process.exitCode=1;});
