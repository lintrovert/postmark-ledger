const assert=require('node:assert/strict');
const {chromium}=require(require('node:path').join(process.env.QSL_NODE_MODULES,'playwright'));
const base='http://127.0.0.1:8090';

(async()=>{
  const browser=await chromium.launch({channel:'chrome'});
  try {
    const page=await browser.newPage({locale:'zh-CN',viewport:{width:390,height:844}});
    await page.addInitScript(()=>{
      Object.defineProperty(navigator,'clipboard',{value:{async writeText(text){
        if(window.denyCopy)throw Error('Clipboard unavailable');
        window.copied=text;
      }}});
    });
    const reads=[],errors=[];
    let guestOpen=true;
    page.on('pageerror',error=>errors.push(error.message));
    await page.route('**/api/**',async route=>{
      const u=new URL(route.request().url()),q=u.searchParams;
      let data={site_name:'Fixture',account_login:false};
      if(u.pathname.endsWith('/stamp-atlas')){
        assert.equal(route.request().method(),'GET','filter links must only read data');
        if(q.has('public')&&!guestOpen)return route.fulfill({status:403,json:{error:'管理员尚未开放访客邮戳地图。'}});
        if(q.has('offices'))data={offices:[]};
        else if(q.has('areas'))data={'360000':{name:'江西省',cities:{'360100':{name:'南昌市',districts:{'360111':'青山湖区'}}}}};
        else {
          reads.push(q);
          const n=Number(q.get('page')),title=(q.get('query')||'全部')+' #'+n;
          data={rows:n<=2?[{id:'a'.repeat(32),stamp_name:title,visibility:'approved',scope:'domestic'}]:[],
            more:n===1,admin:false,editable:false,guest_open:guestOpen};
        }
      }
      await route.fulfill({json:{data}});
    });
    const title=text=>page.locator('.atlas-cards h3').getByText(text,{exact:true}).waitFor();
    const query=page.getByRole('searchbox');
    const params=new URLSearchParams({province:'360000',city:'360100',district:'360111',device:'钢戳',query:'日戳 & 01',page:'2'});
    await page.goto(base+'/stamp-atlas?'+params+'&token=fixture-not-a-filter');
    await title('日戳 & 01 #2');
    assert.equal(await page.getByLabel('区县').inputValue(),'360111');
    assert.equal(await query.inputValue(),'日戳 & 01');
    assert(!page.url().includes('token'));
    await page.getByRole('button',{name:'复制访客筛选链接'}).click();
    const copy=new URL(await page.evaluate(()=>window.copied));
    assert.equal(copy.pathname,'/stamp-map');assert.equal(copy.search,('?'+params));
    await page.reload();await title('日戳 & 01 #2');
    await query.fill('甲');await query.fill('上海路');await title('上海路 #1');
    assert.equal(new URL(page.url()).searchParams.get('page'),null);
    await page.getByRole('button',{name:'下一页'}).click();await title('上海路 #2');
    await page.goBack();await title('上海路 #1');
    await page.goBack();await title('日戳 & 01 #2');
    await page.goForward();await title('上海路 #1');
    await page.getByRole('button',{name:'清空筛选'}).click();await title('全部 #1');
    assert.equal(new URL(page.url()).search,'');
    await page.getByRole('button',{name:'我的邮戳',exact:true}).click();
    await page.waitForURL('**/stamp-atlas?view=mine');
    assert.equal(await page.getByRole('button',{name:/复制.*筛选链接/}).count(),0);
    const count=reads.length;
    await page.goto(copy.href+'&view=review&id=secret&action=approve&office=123');
    await title('日戳 & 01 #2');
    const request=reads.slice(count).at(-1);
    assert.equal(request.get('view'),'shared');assert.equal(request.get('public'),'1');
    for(const k of ['id','office','action'])assert(!request.has(k));
    await page.goto(base+'/stamp-atlas?page=1000000&city=invalid&district=invalid');
    await title('全部 #1');
    assert.equal(new URL(page.url()).search,'');
    assert.deepEqual(reads.slice(-2).map(q=>q.get('page')),['1000000','1'],'expired page needs only one fallback');
    guestOpen=false;
    await page.goto(copy.href);await page.getByRole('alert').getByText(/管理员尚未开放/).waitFor();
    await page.goto(base+'/stamp-atlas?scope=international&country=日本');
    await title('全部 #1');
    await page.evaluate(()=>{window.denyCopy=true;});
    await page.getByRole('button',{name:'复制登录用户筛选链接'}).click();
    const manual=new URL(await page.getByLabel('请复制此链接').inputValue());
    assert.equal(manual.pathname,'/stamp-atlas');assert.equal(manual.searchParams.get('country'),'日本');
    assert.deepEqual(errors,[]);
    console.log('PASS: shareable atlas filters, guest access, reload, history, clipboard fallback and bounded stale-page recovery.');
  }finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
