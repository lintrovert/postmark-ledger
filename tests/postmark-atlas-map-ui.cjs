const assert=require('node:assert/strict');
const {chromium}=require(require('node:path').join(process.env.QSL_NODE_MODULES,'playwright'));
const id=n=>n.toString(16).padStart(32,'0');
const officeKey=n=>n.toString(16).padStart(64,'0');
const image=Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+jF9sAAAAASUVORK5CYII=','base64');

(async()=>{
  const browser=await chromium.launch({channel:'chrome'});
  try{
    for(const width of [390,1366]){
      const page=await browser.newPage({viewport:{width,height:820},locale:'zh-CN'});
      const errors=[],images=[],queries=[];
      let coverReads=0,simulateFailure=false;
      page.on('pageerror',e=>errors.push(e.message));
      const offices=Array.from({length:14},(_,n)=>({office_key:officeKey(n+1),name:'网点 '+(n+1),address:'样例路'+n+'号',
        scope:'domestic',position:n===12?'87.6,43.8':n===13?null:'115.8800,28.6800',matched:n===12?13:1,total:n===12?14:1}));
      const stamps=Array.from({length:14},(_,n)=>({id:id(n+1),office_key:officeKey(13),revision:2,visibility:'approved',scope:'domestic',
        stamp_name:'印样 '+(n+1),stamp_no:String(n+1).padStart(2,'0'),has_photo:n===0?1:0}));
      await page.route('**/api/**',async route=>{
        const q=new URL(route.request().url()).searchParams;let data={};
        if(!route.request().url().includes('/stamp-atlas?'))return route.fulfill({json:{data}});
        assert.equal(q.get('public'),'1');
        if(q.has('basemap'))return route.fulfill({contentType:'image/png',body:image});
        if(q.has('image')){
          images.push([q.get('id'),q.get('image'),q.get('revision')]);
          return route.fulfill({contentType:'image/png',body:image});
        }
        if(q.has('areas'))data={};
        else if(q.has('offices')){
          coverReads++;assert(!q.has('page'));
          data={offices:q.get('query')==='无匹配'?[]:offices};
        }else if(q.has('office')){
          queries.push(q);assert.equal(q.get('office'),officeKey(13));
          if(simulateFailure){simulateFailure=false;return route.fulfill({status:503,json:{error:'操作未完成'}});}
          const rows=q.get('device')?stamps.slice(0,13):stamps,offset=(Number(q.get('page'))-1)*12;
          data={rows:rows.slice(offset,offset+12),more:rows.length>offset+12};
        }else data={rows:q.get('query')==='无匹配'?[]:[{...stamps[0],stamp_name:'列表第 '+q.get('page')+' 页'}],more:q.get('page')==='1',gallery:true,guest_open:true};
        return route.fulfill({json:{data}});
      });
      await page.goto('http://127.0.0.1:8090/stamp-map?device='+encodeURIComponent('回墨'));
      await page.getByText('匹配 14 个网点，已定位 13 个',{exact:true}).waitFor();
      const map=page.locator('.atlas-interactive-map');
      const detail=page.locator('.atlas-office-stamps');
      const marker=map.locator('.atlas-office-pin[title="网点 13 · 13"]');
      await marker.click();await detail.getByRole('heading',{name:'网点 13',exact:true}).waitFor();
      assert(!queries[0].has('device'),'office opens with all accessible stamps');
      await detail.getByText('印样 12',{exact:false}).waitFor();
      await detail.locator('.atlas-thumb').click();await page.locator('dialog[open] img').waitFor();
      assert(images.some(([i,size,rev])=>i===id(1)&&size==='full'&&rev==='2'));
      await page.locator('dialog[open]').getByRole('button',{name:'关闭'}).click();
      simulateFailure=true;await detail.getByRole('button',{name:'更多邮戳'}).click();
      await detail.getByRole('button',{name:'重试'}).click();await detail.getByText('印样 14',{exact:false}).waitFor();
      await detail.getByLabel('只看符合筛选的邮戳').check();
      await detail.getByRole('button',{name:'更多邮戳'}).click();await detail.getByText('印样 13',{exact:false}).waitFor();
      assert.equal(await detail.getByText('印样 14',{exact:false}).count(),0);
      assert.equal(queries.at(-1).get('device'),'回墨');
      await page.getByRole('button',{name:'下一页',exact:true}).click();await page.getByText('列表第 2 页',{exact:false}).waitFor();
      assert.equal(coverReads,1,'list pagination preserves office map');
      assert(await detail.isVisible());await page.getByText('按名称选择网点',{exact:true}).click();
      await page.locator('.atlas-office-list').getByText('未定位',{exact:true}).waitFor();
      await page.getByRole('searchbox',{name:'关键词',exact:true}).fill('无匹配');
      await page.getByText('当前范围暂无符合条件的邮戳。',{exact:true}).waitFor();
      assert.equal(await page.locator('.atlas-office-stamps').count(),0);
      assert.deepEqual(errors,[]);assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1));
      await page.close();
    }
    console.log('PASS: all filtered offices, marker click, stamp photos, detail pagination, retry, map persistence and unmapped results on desktop and mobile.');
  }finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
