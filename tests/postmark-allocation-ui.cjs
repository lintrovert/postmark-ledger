const assert = require('node:assert/strict');
const path = require('node:path');
const {chromium} = require(path.join(process.env.QSL_NODE_MODULES,'playwright'));
const base = 'http://127.0.0.1:8090';

async function exercise(browser,width) {
  const page=await browser.newPage({viewport:{width,height:760},locale:'zh-CN',
    colorScheme:width===320?'dark':'light',reducedMotion:'reduce'});
  const errors=[],writes=[];
  page.on('pageerror',e=>errors.push(e.message));
  page.on('dialog',dialog=>dialog.accept());
  const letter={id:1,record_kind:'postmark',letter_no:'PM-1',status:'pending',revision:1,requested_postmark:'测试戳',
    institution_name:'测试邮局',created_at:'2025-01-01',public_token:'a'.repeat(32)};
  const pool={letter,items:[],members:[],units:[],notices:[],messages:[],plan:{code_date:'2025-01-01'},
    locked:false,notice_locked:false,waiting_count:0,managed_count:0,direct_count:0,missing_count:0};
  let fail=true;
  await page.route('**/api/**',async route=>{
    const req=route.request(),name=new URL(req.url()).pathname;
    let data;
    if(name==='/api/site')data={site_name:'测试',account_login:true};
    else if(name==='/api/letters')data={rows:[letter],total:1,pages:1,page:1};
    else if(name==='/api/letter-images')data=[];
    else if(name==='/api/letter-pool'){
      if(req.method()==='PUT'){
        const input=req.postDataJSON(); writes.push(input);
        if(fail)return route.fulfill({status:409,json:{error:'明细已变化'}});
        pool.items=input.items.map((item,i)=>({...item,id:i+1}));
        pool.members=input.members.map(member=>({...member,allocations:member.quantities.map((quantity,i)=>({item_id:i+1,quantity}))}));
        letter.revision++;
      }
      data=pool;
    } else throw Error(name);
    await route.fulfill({json:{data}});
  });
  await page.goto(base+'/letters');
  await page.locator('#records button').click();
  assert.equal(await page.locator('#letterAi .ai-toggle').count(),0);
  await page.waitForFunction(()=>document.querySelector('#poolBody:not([hidden]):not([inert])'));
  const jump=section=>page.locator('#poolShortcuts [data-section="'+section+'"]').click();
  if(width===320){
    assert(await page.locator('#poolItemSection').evaluate(node=>node.open));
    assert(!await page.locator('#poolMemberSection').evaluate(node=>node.open));
  }
  await jump('poolItemSection');
  const item=page.locator('#poolItems article');
  await page.locator('#poolAddItem').click();await item.first().getByLabel('总件数').fill('5');
  await page.locator('.pool-add-row select').selectOption('明信片');await page.locator('#poolAddItem').click();
  await item.nth(1).getByLabel('寄送方式').selectOption('direct');
  await item.nth(1).getByLabel('总件数').fill('3');
  await jump('poolMemberSection');
  const member=page.locator('#poolMembers article');
  for(const [i,name] of ['甲','乙'].entries()){
    await page.locator('#poolAddMember').click();
    await member.nth(i).getByLabel('参与人姓名').fill(name);
    await member.nth(i).getByLabel('邮箱').fill('user'+i+'@example.test');
    await member.nth(i).getByLabel('回信地址').fill('测试路'+i+'号');
  }
  const quantity=(m,i)=>member.nth(m).locator('.pool-quantity').nth(i);
  await quantity(0,0).getByRole('button',{name:/增加/}).click();
  await quantity(0,0).getByRole('button',{name:/增加/}).click();
  await quantity(0,1).getByRole('button',{name:'分配余量'}).click();
  await quantity(1,0).getByRole('button',{name:'分配余量'}).click();
  assert.equal(await quantity(1,0).locator('input').inputValue(),'3');
  assert(await quantity(0,0).getByRole('button',{name:/增加/}).isDisabled());
  await quantity(1,0).locator('input').fill('4');
  assert.match(await quantity(1,0).innerText(),/超出总量 1 件/);
  await page.locator('#poolMemberSection summary').click();
  await page.locator('#poolDraftSave').click();assert.equal(writes.length,0);
  assert(await page.locator('#poolMemberSection').evaluate(node=>node.open));
  await quantity(1,0).getByRole('button',{name:/减少/}).click();
  await page.locator('#poolDraftSave').click();
  await page.locator('#editorStatus').getByText('明细已变化').waitFor();
  assert.deepEqual(writes[0].members.map(m=>m.quantities),[[2,3],[3,0]]);
  assert.equal(writes[0].items[1].mailing_mode,'direct');
  await jump('poolItemSection');
  await item.first().getByRole('button',{name:/删除明细/}).click();
  await jump('poolMemberSection');
  assert.equal(await quantity(0,0).locator('input').inputValue(),'3');
  await member.nth(1).getByRole('button',{name:/移除参与人/}).click();
  await page.locator('#poolMemberSection summary').click();
  await jump('poolScanSection');
  assert.equal(await page.locator('#poolScanCode').inputValue(),'');
  await jump('poolMemberSection');assert.equal(await quantity(0,0).locator('input').inputValue(),'3');
  assert(await page.locator('.editor-scroll').evaluate(el=>el.scrollWidth<=el.clientWidth+1));
  fail=false;await page.locator('#poolDraftSave').click();
  await page.locator('#editorStatus').getByText('明细与设置已保存。').waitFor();
  assert.deepEqual(writes[1].members.map(m=>m.quantities),[[3]]);assert.equal(writes[1].items[0].name,'明信片');
  assert(await page.locator('#saveLetter').isVisible());
  pool.locked=true;await page.locator('#poolReload').click();
  await page.waitForFunction(()=>document.querySelector('#poolContents fieldset').disabled);
  assert(await quantity(0,0).locator('input').isDisabled());assert(await page.locator('#poolAddItem').isDisabled());
  assert.deepEqual(errors,[]);await page.close();
}
(async()=>{
  const browser=await chromium.launch({channel:'chrome',headless:true});
  try {for(const width of [320,1440])await exercise(browser,width);
    console.log('PASS: responsive sections, carrier presets, allocation steps and remainder, invalid quantities, draft recovery, row removal, payload and lock.');
  } finally {await browser.close();}
})().catch(error=>{console.error(error);process.exitCode=1;});
