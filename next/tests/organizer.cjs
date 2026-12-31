// 新工作流使用合成信件、模拟来源和临时回环服务。测试不读个人账号。
const path=require('node:path')
const fs=require('node:fs')
const {spawn}=require('node:child_process')
const {once}=require('node:events')
const assert=require('node:assert/strict')
const root=path.resolve(__dirname,'..'),modules=process.env.QSL_NODE_MODULES||path.join(root,'web/node_modules')
const {chromium}=require(path.join(modules,'playwright'))
const decode=require(path.join(modules,'jsqr'))
const bin=process.env.LEDGER_BIN||path.join(root,'server',process.platform==='win32'?'postrace.exe':'postrace')
const capture=process.env.LEDGER_SHOTS
const wait=ms=>new Promise(r=>setTimeout(r,ms))
let checks=0
const check=(v,label)=>{assert(v,label);checks++}
async function run(){
 const child=spawn(bin,['-demo','-addr','127.0.0.1:0','-web',process.env.LEDGER_WEB||path.join(root,'web/dist')],{windowsHide:true,cwd:root,stdio:['ignore','pipe','pipe']})
 let browser,screen
 try{
  const base=await new Promise((resolve,reject)=>{
    const timer=setTimeout(()=>reject(Error('未启动')),12000)
    child.stderr.on('data',buf=>{const m=buf.toString().match(/http:\/\/127\.0\.0\.1:\d+/);if(m){clearTimeout(timer);resolve(m[0])}})
    child.on('error',reject);child.on('exit',()=>reject(Error('进程退出')))
  })
  browser=await chromium.launch({channel:'chrome',headless:true})
  for(const width of [1440,390,320]){
   const page=screen=await browser.newPage({viewport:{width,height:970},locale:'zh-CN',reducedMotion:'reduce'})
   page.setDefaultTimeout(6500)
   const errors=[],writes=[]
   page.on('pageerror',e=>errors.push(e.message))
   page.on('request',r=>{if(r.method()!=='GET')writes.push(new URL(r.url()).pathname)})
   page.on('response',r=>{if(r.status()>=400&&r.status()!==401)errors.push(r.status()+' '+new URL(r.url()).pathname)})
   await page.route('**/*',r=>new URL(r.request().url()).origin===base?r.continue():r.abort())
   const get=s=>page.locator(s)
   const btn=name=>page.getByRole('button',{name,exact:true})
   const txt=t=>page.getByText(t,{exact:true}).first()
   const snap=async title=>{
    await wait(380)
    const overflow=await page.evaluate(()=>[...document.querySelectorAll('body,main,.stamp-book,.book-filter,.agenda-stack,.stamp-month,.n-drawer-body-content-wrapper,.print-studio,.group-options,.by-hint,.mail-plan,.notebook,.check-pack,.n-card__content')].filter(n=>n.offsetWidth&&n.scrollWidth>n.clientWidth+2).map(n=>n.className))
    check(!overflow.length,title+' 溢出 '+overflow)
    if(capture)await page.screenshot({path:path.join(capture,'新流程-'+title+'-'+width+'.png'),fullPage:true})
   }
   const to=async hash=>{await page.goto(base+'/#'+hash);await wait(240)}
   const leave=async()=>{await page.keyboard.press('Escape');await wait(330)}
   const login=width===1440?'填入管理员账号':'填入成员账号'
   await page.goto(base)
   await btn(login).click();await btn('登录').click()
   await get('.ledger tbody tr').first().waitFor()
   await btn('我的集戳').first().click()
   await btn('导入攻略').click()
   await get('.stamp-book textarea').fill('杭州市，湖滨邮政所启用“'+(width===320?'夏日清荷':'江湾春晓')+'”风景日戳，受理函寄。')
   await btn('本地整理').click()
   await btn('保存到我的集戳').waitFor()
   check((await get('.stamp-book').locator('input').evaluateAll(a=>a.map(x=>x.value))).includes(width===320?'夏日清荷':'江湾春晓'),'导入公开攻略')
   await snap('导入')
   await btn('保存到我的集戳').click()
   await get('.book-row').first().waitFor()
   await btn('新增订阅').click()
   await get('.stamp-book input').first().fill('模拟'+(width===320?'县':'市'))
   await btn('保存到我的集戳').click()
   await get('.book-row').nth(1).waitFor()
   await btn('订阅提醒').click();await btn('刷新提醒').click()
   await btn('回信统计').click();await get('.matrix').first().waitFor()
   check((await get('.stamp-book').innerText()).includes('中位'),'统计与回信率')
   await snap('回信统计')
   await leave()
   await get('.ledger tbody tr').filter({hasText:'湖滨'}).first().click()
   await get('details.notebook summary').click()
   await btn('保存分摊').waitFor({state:'visible'})
   await get('.amounts input').first().fill('3.01')
   await get('.amounts input').first().blur()
   await btn('按件数').click()
   await snap('分摊')
   const store=page.waitForResponse(r=>r.request().method()==='PUT'&&r.url().includes('letter-notes'))
   await btn('保存分摊').click()
   const shares=(await (await store).json()).data.shares
   check(shares.reduce((n,v)=>n+v.amount,0)===301,'余数按分核对')
   await leave()
   await to('dispatch/scan')
   await get('.by-hint summary').click()
   await get('.by-hint input').first().fill('北湖')
   await btn('查找未收信件').click();await get('.hint-match').first().waitFor()
   check(await get('.hint-match').count()===1,'回收线索匹配')
   await snap('无码核收')
   await get('.hint-match').first().click();await btn('核对信息').waitFor()
   await leave();check(!writes.includes('/api/unit-receive'),'未执行核收')
   await to('home')
   const inventory={query:{office:'江湾邮政支局'},office:{institution_name:'江湾邮政支局',region:'样例市',id:'demo',postal_code:'000001',address:'样例市模拟路'},search_status:'local',stamps:[
     {stamp_name:'江湾春晓',stamp_kind:'风景日戳',source:'模拟公告',mail:{status:'accepted',arrive_by:'2099-05-09'}},
     {stamp_name:'灯影桥',stamp_kind:'文化日戳',source:'模拟公告',mail:{status:'accepted',send_by:'2099-05-15'}},
     {stamp_name:'水岸书市',stamp_kind:'文化日戳',source:'模拟公告',mail:{status:'onsite'}},
     {stamp_name:'听潮台',stamp_kind:'风景日戳',source:'模拟公告',mail:{status:'suspended'}}]}
   await page.route('**/api/agent',r=>r.fulfill({json:{data:{intent:'office_stamps',reply:'模拟公告',office_stamps:inventory}}}),{times:1})
   await get('.agent textarea').fill('江湾邮政支局有什么戳')
   await btn('发送指令').click();await btn('同局多选').click()
   const boxes=get('.office-mark .n-checkbox')
   await boxes.nth(0).click();await boxes.nth(1).click()
   check(await boxes.nth(2).getAttribute('aria-disabled')==='true'||(await boxes.nth(2).getAttribute('class')).includes('disabled'),'仅现场不能选')
   await btn('同张加盖').click()
   check(await get('.office-mark').first().evaluate(o=>o.querySelector('.mark-title').getBoundingClientRect().x-o.getBoundingClientRect().x<60),'复选框紧邻戳名')
   check((await get('.group-options').innerText()).includes('共 1 张'),'同一实物不重复计算')
   await snap('同局多选')
   await btn('合成一封').click()
   await get('.mail-plan').waitFor()
   check((await get('.mail-plan').innerText()).includes('2099-05-05'),'按寄达期限预留一天')
   await snap('函寄计划')
   await btn('核对信息').click()
   await btn('确认新建求戳信').waitFor()
   await btn('返回核对').click();await btn('取消').last().click();await wait(290)
   check(!writes.includes('/api/letters'),'新流程不自动下单')
   await to('print/2')
   await get('.paper-address').first().waitFor()
   await btn('导出').click()
   await btn('按条件筛选').click()
   await btn('确认导出').waitFor()
   await snap('导出')
   const download=page.waitForEvent('download')
   await btn('确认导出').click()
   const content=fs.readFileSync(await (await download).path(),'utf8')
   check(content.split(/\r?\n/)[0].split(',').length===17&&!content.includes('public_token'),'17 列导出')
   await get('.print-types button').filter({hasText:'求戳信'}).click()
   await get('.check-pack summary').click()
   check(await get('.pack-body .n-checkbox').count()>=4,'清单按实物显示')
   await snap('装封')
   const desired='https://public.example.invalid:8443'
   await page.route('**/api/home-screen',r=>r.fulfill({json:{data:{url:desired+'/#home'}}}))
   await get('.print-types button').filter({hasText:'二维码'}).click()
   const im=get('.paper-qr img').first();await im.waitFor()
   const pixels=await im.evaluate(async m=>{
    await m.decode();const a=document.createElement('canvas');a.width=m.naturalWidth;a.height=m.naturalHeight
    const c=a.getContext('2d');c.drawImage(m,0,0)
    return [a.width,a.height,Array.from(c.getImageData(0,0,a.width,a.height).data)]
   })
   const value=decode(new Uint8ClampedArray(pixels[2]),pixels[0],pixels[1]).data
   check(new URL(value).origin===desired,'二维码优先配置地址')
   await to('dispatch/scan')
   await page.getByPlaceholder('扫描二维码或输入完整编码').fill(value.replace(desired,'https://other.invalid'))
   await btn('查找').click();await txt('请使用本站求戳信二维码。').waitFor()
   await page.getByPlaceholder('扫描二维码或输入完整编码').fill(value);await btn('查找').click()
   await txt('已打开总包，请勾选实际收到的物品。').waitFor()
   check(!writes.includes('/api/unit-receive'),'总包查询不核收')
   if(width===1440){
    await to('admin/tracking')
    await get('.row').filter({hasText:/^自动查询已寄出的邮件/}).locator('.n-switch').last().click()
    await txt('当前由外部程序调度。未配置外部任务时不会定时查件。').waitFor()
    await get('[aria-label="由邮迹定时查询"]').click()
    await snap('内置查件')
   }
   if(width===1440){
    for(const [lang,book,stats] of [['en','My postmarks','Return stats'],['ja','私の郵便印','返信統計'],['fr','Mes oblitérations','Statistiques'],['ru','Мои штемпели','Статистика'],['zh-CN','我的集戳','回信统计']]){
     await page.evaluate(async code=>{
      const res=await fetch('/api/account',{method:'PUT',credentials:'same-origin',headers:{'Content-Type':'application/json','X-Admin-Token':sessionStorage.getItem('postrace-browser')||''},body:JSON.stringify({language:code,theme:'light'})})
      if(!res.ok)throw Error('语言保存失败 '+res.status)
     },lang)
     await to('home');await page.reload();await get('.ledger tbody tr').first().waitFor()
     const calendars={en:'Postmark calendar',ja:'郵便印カレンダー',fr:'Calendrier des oblitérations',ru:'Календарь штемпелей','zh-CN':'邮戳日历'}
     await btn(calendars[lang]).first().click()
     await get('.stamp-month').waitFor()
     check((await get('.stamp-month>span').count())>=7,'星期行 '+lang)
     const name=lang==='zh-CN'?'邮迹':'Postrace'
     check((await get('.sidebar .brand b').textContent())===name&&(await page.title()).endsWith(' · '+name),'产品名随语言显示 '+lang)
     const manifest=await page.evaluate(()=>fetch(document.querySelector('link[rel=manifest]').href).then(r=>r.json()))
     check(manifest.name===name,'桌面名称随语言显示 '+lang)
     await snap('日历-'+lang)
     await leave()
     await btn(book).first().click();await btn(stats).waitFor()
     check((await get('.stamp-book').innerText()).includes('江湾春晓'),'切换语言保留个人原文 '+lang)
     await snap('语言-'+lang)
     await leave()
    }
   }
   check(errors.length===0,'页面错误 '+errors.join(','))
   await page.close();screen=null
   console.log('通过新流程',width)
  }
  console.log('新增工作流浏览器断言',checks)
 }catch(e){
  if(screen&&!screen.isClosed()){console.log((await screen.locator('body').innerText()).slice(-420));if(capture)await screen.screenshot({path:path.join(capture,'问题定位.png')})}
  throw e
 }finally{
  await browser?.close()
  if(child.exitCode===null){child.kill();await once(child,'exit')}
 }
}
run().catch(e=>{console.error(e.message);process.exitCode=1})
