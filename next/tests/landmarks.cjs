const assert=require('node:assert/strict')
const path=require('node:path')
const fs=require('node:fs')
const {pathToFileURL}=require('node:url')
const web=path.resolve(__dirname,'../web')
const {chromium}=require(process.env.QSL_NODE_MODULES?path.join(process.env.QSL_NODE_MODULES,'playwright'):path.join(web,'node_modules/playwright'))
const out=process.env.LEDGER_SHOTS

async function loadDesigns(){
  const {createServer}=await import(pathToFileURL(path.join(web,'node_modules/vite/dist/node/index.js')).href)
  const server=await createServer({configFile:false,root:web,logLevel:'error',appType:'custom',server:{middlewareMode:true,hmr:false,watch:null}})
  try{return {...await server.ssrLoadModule('/src/landmarks.ts'),...await server.ssrLoadModule('/src/printText.ts')}}finally{await server.close()}
}
async function check(){
 const {places,stampFor,requestFacts,qrType}=await loadDesigns()
 assert.deepEqual([{}, {unit:true}, {return_batch:true}, {record_kind:'postcard'}].map(qrType),['求戳总包','单件','寄回总包','明信片'])
 const together=requestFacts({items:[{name:'明信片',stamp_name:'滕王阁（普通日戳＋风景日戳）',quantity:2}]})
 assert(together.total===2&&together.lines[0].together)
 const split=requestFacts({items:[{name:'明信片',stamp_name:'普通日戳',quantity:1},{name:'明信片',stamp_name:'风景日戳',quantity:1}]})
 assert(split.total===2&&split.lines.length===2&&split.lines.every(l=>!l.together))
 assert.equal(requestFacts({requested_postmark:'未列明数量'}).total,0)
 const kind=(address,stamp='风景戳',office='')=>stampFor({address,requested_postmark:stamp,institution_name:office})
 const name=(...args)=>kind(...args)?.place.name
 for(const p of places){
   const address=p.province+p.city.replace(p.province,'')+p.county+'样例街88号'
   for(const [type,stamp] of [['scenic','风景日戳'],['daily','普通日戳'],['culture','文化日戳']]){
     const actual=kind(address,p.name+stamp)
     assert.equal(actual?.place.name,p.name,address)
     assert.equal(actual?.kind,type,p.name+stamp)
   }
   assert.equal(stampFor({city:p.code,stamp_kind:'风景日戳',stamp_name:p.name})?.place.name,p.name)
 }
 assert.equal(name('江西省南昌市西湖区上海路'), '滕王阁')
 assert.equal(name('江西省南昌市东湖区胜利路144号','风景日戳'), '滕王阁')
 assert.equal(name('浙江省杭州市湖滨路','三潭印月风景戳'), '西湖')
 assert.equal(name('浙江省杭州市演示路3号','湖滨风景戳'), '西湖')
 assert.equal(name('江西省南昌市南昌县莲塘镇'), '凤凰沟')
 assert.equal(name('江西省南昌县'), '凤凰沟')
 assert.equal(name('南昌市东湖区','日戳'), '滕王阁')
 assert.equal(name('浙江省杭州市淳安县千岛湖镇'), '千岛湖')
 assert.equal(name('浙江省杭州市建德市'), '新安江水电站')
 assert.equal(name('浙江省杭州市西湖区南昌街'), '西湖')
 assert.equal(name('东湖区测试路','普通日戳','南昌胜利路邮政所'), '滕王阁')
 assert.equal(stampFor({province:'330000',city:'330100',district:'330127',stamp_kind:'风景日戳',stamp_name:'千岛湖'})?.place.name,'千岛湖')
 assert.equal(stampFor({province:'360000',city:'360100',district:'360103',stamp_kind:'普通日戳'})?.place.name,'滕王阁')
 assert.equal(stampFor({province:'330000',city:'330100',district:'360103',stamp_kind:'日戳'}),undefined)
 assert.equal(stampFor({address:'杭州市淳安县',region:'杭州市',stamp_kind:'日戳'})?.place.name,'千岛湖')
 assert.equal(stampFor({region:'杭州市淳安县',address:'杭州市',stamp_kind:'日戳'})?.place.name,'千岛湖')
 assert.equal(stampFor({region:'北京市',address:'北京市东城区',stamp_name:'故宫',stamp_kind:'景戳'})?.place.name,'故宫')
 assert.equal(stampFor({address:'浙江省杭州市',stamp_name:'未知景物',stamp_kind:'风景日戳'}),undefined)
 for (const stamp of ['','待定','首日戳','纪念戳','某处风景日戳','西湖风景日戳'])assert.equal(kind('江西省南昌市东湖区',stamp),undefined,stamp)
 for(const mark of ['风景日戳、普通日戳','普通+风景','普通日戳＋风景日戳','滕王阁（普通日戳＋风景日戳）'])assert.equal(kind('江西省南昌市东湖区',mark)?.kind,'combined',mark)
 assert.equal(kind('南昌市','滕王阁文化日戳')?.kind,'culture')
 assert.equal(kind('南昌市','普通＋文化')?.kind,'culture')
 for (const address of ['','未知地点','上海路','南昌路','北京市密云县','陕西省西安市蓝田县','广东省杭州市','广东省某市杭州路','浙江省杭州市未知县'])assert.equal(kind(address),undefined,address)
 assert.equal(stampFor({address:'上海市',record_kind:'postcard',requested_postmark:'日戳'}),undefined)
 assert.equal(stampFor({region:'南昌市',address:'杭州市',stamp_kind:'普通日戳'}),undefined)
 assert.equal(stampFor({region:'南昌',address:'江西省南昌市东湖区',destination_scope:'international',requested_postmark:'风景戳'}),undefined)
 console.log('通过地标、行政区归属、普通日戳、风景日戳、文化日戳、组合和不匹配隐藏检查，共 '+places.length+' 处地标。')
 const browser=await chromium.launch({headless:true,channel:'chrome'})
 try{
  const page=await browser.newPage({viewport:{width:1300,height:1024},locale:'zh-CN'})
  page.setDefaultTimeout(7000)
  const errors=[]
  page.on('pageerror',e=>errors.push(e.message))
  page.on('console',m=>{if(m.type()==='error')errors.push(m.text().slice(0,140))})
  let rows=[]
  const distribution=process.env.LEDGER_WEB||path.resolve(web,'dist')
  await page.route('**/*',async route=>{
    const url=new URL(route.request().url())
    if(url.origin!=='http://127.0.0.1:48012')return route.abort()
    const name=url.pathname
    if(name.startsWith('/api/')){
      const data=name==='/api/site'?{username:'example',display_name:'演示',is_admin:true,authenticated:true}:{rows,counts:{total:rows.length},total:rows.length,page:1,pages:1}
      return route.fulfill({json:{data}})
    }
    const src=path.join(distribution,name==='/'?'index.html':name)
    if(!src.startsWith(distribution+path.sep)||!fs.existsSync(src))return route.fulfill({status:204})
    return route.fulfill({path:src})
  })
  function item(id,office,address,stamp){
    return {id,record_kind:'postmark',letter_no:'PM-TEST-'+id,institution_name:office,address,requested_postmark:stamp,unit_count:1,status:'pending'}
  }
  rows=[item(8,'胜利路邮政所','江西省南昌市东湖区','滕王阁（普通日戳＋风景日戳）'),item(50,'北湖邮政所','江西省南昌市东湖区','普通日戳'),item(2,'湖滨邮政所','浙江省杭州市','三潭印月风景戳'),item(3,'西湖邮政所','浙江省杭州市西湖区','日戳'),item(7,'千岛湖邮政支局','浙江省杭州市淳安县','风景日戳'),item(5,'篁岭邮政所','江西省上饶市婺源县','普通日戳'),item(9,'滕王阁邮局','江西省南昌市东湖区','滕王阁文化日戳'),item(45,'其他网点','未提供','风景戳')]
  await page.goto('http://127.0.0.1:48012/#letters')
  const icons=page.locator('.office-cell .stamp')
  await icons.first().waitFor()
  assert.equal(await icons.count(),7)
  const read=()=>icons.evaluateAll(nodes=>nodes.map(n=>n.getAttribute('aria-label')))
  const expected=await read()
  assert.match(expected[0],/南昌 · 滕王阁 · 风景日戳/)
  assert.match(expected[1],/南昌 · 普通日戳/)
  assert.match(expected[2],/杭州 · 西湖 · 风景日戳/)
  assert.match(expected[3],/杭州 · 普通日戳/)
  assert.match(expected[6],/南昌 · 滕王阁 · 文化日戳/)
  assert.equal(await icons.nth(1).locator('image').count(),0)
  assert.deepEqual(await page.locator('.ledger tr').nth(1).locator('.stamp-tag').allTextContents(),['普通','风景'])
  if(out)await page.locator('.ledger').screenshot({path:path.join(out,'地标图标-信件列表.png')})
  rows=rows.reverse().map((r,i)=>({...r,id:220+i}))
  await page.reload();await icons.first().waitFor()
  assert.deepEqual(await read(),expected.reverse())
  await page.setViewportSize({width:360,height:840})
  assert.equal(await page.locator('tbody tr').first().locator('.stamp').count(),0)
  assert.equal(await page.locator('tbody tr').first().locator('td:nth-child(2)').evaluate(e=>getComputedStyle(e).paddingLeft),'0px')
  assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth))
  if(out)await page.locator('.ledger').screenshot({path:path.join(out,'地标图标-手机列表.png')})
  rows=places.flatMap((p,i)=>['风景日戳','普通日戳','文化日戳','风景日戳＋普通日戳'].map((k,j)=>item(i*4+j+1,p.name,p.province+p.city.replace(p.province,'')+p.county,p.name+k)))
  await page.setViewportSize({width:1240,height:920})
  await page.reload();await icons.first().waitFor()
  assert.equal(await icons.count(),places.length*4)
  const drawings=await icons.evaluateAll(nodes=>nodes.map(node=>node.innerHTML.replace(/<title[^>]*>.*?<\/title>/,'').replace(/(landmark|stampsheet)-[^")]+/g,'$1')))
  for(let i=0;i<places.length;i++){
    assert.equal(drawings[i*4],drawings[i*4+2],'风景和文化日戳应共用同一张图 '+places[i].name)
    assert.notEqual(drawings[i*4],drawings[i*4+3])
  }
  // 用同一背景和整数坐标渲染，隔离表格悬停底色与亚像素偏移。
  async function pixels(index){
    const icon=icons.nth(index)
    await icon.evaluate(el=>{el.style.cssText='position:fixed;left:325px;top:90px;z-index:9999;background:white;width:108px;height:88px'})
    const bytes=await page.screenshot({clip:{x:325,y:90,width:108,height:88}})
    await icon.evaluate(el=>el.removeAttribute('style'))
    return bytes
  }
  for(const i of [0,1,2,3]){
    const reference=await pixels(i*4)
    assert(reference.equals(await pixels(i*4+2)),'同地标像素一致 '+places[i].name)
    assert(!reference.equals(await pixels(i*4+3)),'风景加普通叠印 '+places[i].name)
  }
  assert.deepEqual(errors,[])
  if(out){
    await page.evaluate(()=>{
      const top=document.querySelectorAll('.office-cell .stamp')
      const examples=['滕王阁','西湖']
      const group=document.createElement('div')
      group.style.cssText='position:relative;z-index:2000;display:grid;grid-template-columns:repeat(2,1fr);background:#f7f8fb;gap:14px;padding:18px;width:810px'
      group.id='examples'
      for(const name of examples){
        const start=Array.from(top).findIndex(el=>el.dataset.landmark===name)
        const icons=[top[start+1],top[start],top[start+3]]
        const card=document.createElement('div')
        card.style.cssText='display:grid;grid-template-columns:repeat(3,1fr);justify-items:center;padding:19px 12px 16px;gap:12px 0;background:white;border:1px solid #e0e5ec;border-radius:14px'
        const heading=document.createElement('b')
        heading.style.cssText='grid-column:1/-1;font-size:17px'
        heading.textContent=icons[1].getAttribute('aria-label').split(' · ').slice(0,2).join(' · ')
        card.append(heading)
        for(const icon of icons){const copy=icon.cloneNode(true);copy.style.width='99px';card.append(copy)}
        for(const caption of ['普通日戳','风景 / 文化','风景＋普通']){const hint=document.createElement('small');hint.textContent=caption;card.append(hint)}
        group.append(card)
      }
      document.body.prepend(group)
    })
    await page.locator('#examples').screenshot({path:path.join(out,'地标图标-南昌与杭州.png')})
    await page.evaluate(()=>document.getElementById('examples').remove())
    await page.evaluate(()=>{
      const items=Array.from(document.querySelectorAll('.office-cell .stamp'))
      const sheet=document.createElement('main');sheet.className='stamp-sheet'
      const style=document.createElement('style')
      style.textContent='body{background:#f6f7fa!important}.stamp-sheet{width:100%;padding:30px;max-width:none;display:grid;grid-template-columns:repeat(3,1fr);gap:16px}.pair{background:white;border:1px solid #e1e5ed;border-radius:16px;display:grid;grid-template-columns:repeat(3,1fr);padding:20px 18px 14px;justify-items:center;row-gap:12px}.pair b{font-size:17px;grid-column:1/-1}.pair .stamp{width:102px}.pair span{font-size:13px;color:#607088}'
      document.head.append(style)
      for(let i=0;i<items.length;i+=4){
        const tile=document.createElement('article');tile.className='pair'
        const name=document.createElement('b');name.textContent=items[i].getAttribute('aria-label').split(' · ').slice(0,2).join(' · ')
        tile.append(name,items[i+1],items[i],items[i+3])
        for(const k of ['普通日戳','风景 / 文化','风景＋普通']){const s=document.createElement('span');s.textContent=k;tile.append(s)}
        sheet.append(tile)
      }
      document.body.replaceChildren(sheet)
    })
    await page.evaluate(()=>document.fonts.ready)
    await page.screenshot({path:path.join(out,'地标图标-全览.png'),fullPage:true})
    await page.screenshot({path:path.join(out,'地标图标-样张.png'),clip:{x:0,y:0,width:1240,height:470}})
  }
  console.log('通过桌面、窄屏、排序、换号及三类实际组件渲染检查。')
 }finally{await browser.close()}
}
check().catch(e=>{console.error(e);process.exitCode=1})
