// 新工作流使用合成信件、模拟来源和临时回环服务。测试不读个人账号。
const path=require('node:path')
const fs=require('node:fs')
const {spawn}=require('node:child_process')
const {once}=require('node:events')
const assert=require('node:assert/strict')
const root=path.resolve(__dirname,'..'),modules=process.env.QSL_NODE_MODULES||path.join(root,'web/node_modules')
const {chromium}=require(path.join(modules,'playwright'))
const bin=process.env.LEDGER_BIN||path.join(root,'server',process.platform==='win32'?'postmark.exe':'postmark')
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
    const overflow=await page.evaluate(()=>[...document.querySelectorAll('body,main,.stamp-book,.book-filter,.agenda-stack,.stamp-month,.saved-plan,.n-drawer-body-content-wrapper,.print-studio,.group-options,.by-hint,.mail-plan,.notebook,.check-pack,.n-card__content')].filter(n=>n.offsetWidth&&n.scrollWidth>n.clientWidth+2).map(n=>n.className))
    check(!overflow.length,title+' 溢出 '+overflow)
    if(capture)await page.screenshot({path:path.join(capture,'计划-'+title+'-'+width+'.png'),fullPage:true})
   }
   const to=async hash=>{await page.goto(base+'/#'+hash);await wait(240)}
   const leave=async()=>{
    const close=get('.n-drawer .n-drawer-header__close').last()
    await close.waitFor({state:'visible'})
    await close.click()
    await get('.n-drawer').last().waitFor({state:'hidden'})
   }
   const login=width===1440?'填入管理员账号':'填入成员账号'
   await page.goto(base)
   await btn(login).click();await btn('登录').click()
   await get('.ledger tbody tr').first().waitFor()
   check(await page.locator('meta[name=application-version]').getAttribute('content')==='V.0.1.83.beta','应用版本标识')
   const query=async url=>page.evaluate(async route=>{
    const r=await fetch('/api/'+route,{headers:{'X-Admin-Token':sessionStorage.getItem('postmark-browser')||''}})
    return (await r.json()).data
   },url)
   check((await query('changelog')).current.version==='V.0.1.83.beta','产品版本')
   const stamp=width===1440?'春晓':width===390?'白鹭':'兰亭'
   const today=new Date(Date.now()+8*3600000).toISOString().slice(0,10)
   const day=n=>new Date(Date.parse(today)+n*86400000).toISOString().slice(0,10)
   await btn('我的集戳').first().click()
   await btn('导入攻略').click()
   await get('.stamp-book textarea').fill('杭州市，东风邮政支局启用“'+stamp+'”“山海”风景日戳。西林邮政所启用“水岸”文化日戳。')
   await btn('本地整理').click()
   await btn('保存选中 3 枚').waitFor()
   await snap('批量')
   check(await get('.edit-batch').count()===3,'三条线索可分别编辑')
   await btn('保存选中 3 枚').click()
   await get('.book-row').nth(2).waitFor()
   await leave()
   const inv={query:{office:'东风邮政支局'},office:{institution_name:'东风邮政支局',region:'杭州市',id:'s',postal_code:'310999',address:'杭州市样例路 1 号'},stamps:[
    {stamp_name:stamp,stamp_kind:'风景日戳',source:'公开公告',valid_until:day(1),mail:{status:'accepted',address:'杭州市滨河路 2 号',address_review:true,postal_code:'310008'}},
    {stamp_name:'烟雨',stamp_kind:'文化日戳',source:'现场记录',mail:{status:'onsite'}}
   ],search_status:'local'}
   const ask=async message=>{
    await get('.agent textarea').fill(message)
    await btn('发送指令').click()
   }
   await page.route('**/api/agent',r=>r.fulfill({json:{data:{intent:'office_stamps',reply:'模拟邮局',office_stamps:inv}}}),{times:1})
   await ask('东风邮政支局有哪些戳？')
   await btn('一键求戳').first().click()
   await get('.mail-plan summary').waitFor()
   check((await get('.mail-plan').innerText()).includes('戳期已过'),'在途停用提示')
   await txt('采用此地址').click()
   check((await get('.destination input').last().inputValue())==='310008','函寄地址和邮编采用')
   await get('.mail-plan input[type=date]').fill(day(3))
   await btn('核对信息').click()
   await get('.detail .n-alert').first().waitFor()
   check(!await btn('确认新建求戳信').count(),'已过期计划不能提交')
   await get('.mail-plan input[type=date]').fill(today)
   await get('.mail-plan .n-input-number input').first().fill('1')
   await get('.mail-plan .n-input-number input').first().blur()
   await snap('地址复核')
   await btn('核对信息').click()
   const sent=page.waitForResponse(r=>r.request().method()==='POST'&&r.url().endsWith('/api/letters'))
   await btn('确认新建求戳信').click()
   const response=await (await sent).json()
   check(!!response.data?.id,'仅本机创建合成测试单')
   const id=response.data.id
   await get('.detail').waitFor({state:'hidden'})
   const info=await query('mail-plan?id='+id)
   check(info.plan.transit_days===1&&info.plan.office_postal==='310999'&&info.plan.mail_postal==='310008','保存交寄计划与两组地址')
   await page.reload()
   await get('.ledger').waitFor()
   await ask('查看邮戳日历')
   await get('.stamp-month').waitFor()
   await snap('邮戳日历')
   check((await query('agenda')).due>=1,'计划聚合')
   await get('.agenda-line').filter({hasText:'计划交寄'}).first().click()
   await get('.saved-plan').waitFor()
   check((await get('.saved-plan').innerText()).includes('在途 1 天'),'刷新恢复计划')
   await btn('调整计划').click()
   await get('.saved-plan .mail-plan .n-input-number input').last().fill('2')
   await get('.saved-plan .mail-plan .n-input-number input').last().blur()
   await btn('保存计划').click()
   await btn('调整计划').waitFor()
   check((await query('mail-plan?id='+id)).plan.margin_days===2,'更新成功')
   await leave()
   await ask('查看合寄建议')
   await get('.agenda-stack').waitFor()
   await snap('寄信管家')
   check(!await get('.stamp-month').count(),'直达合寄建议')
   await leave()
   await ask('查看回信统计')
   await get('.reputation').first().locator('summary').click()
   await snap('网点记录')
   await leave()
   await btn('我的集戳').first().click()
   await btn('我的收藏').click()
   await get('.book-row').filter({hasText:stamp}).first().waitFor()
   check((await get('.book-row').filter({hasText:stamp}).first().innerText()).includes('随信件更新'),'收藏与待寄信件联动')
   await leave()
   if(width===1440){
    await to('admin/ai')
    await get('details.schedule summary').click()
    await get('.schedule .n-switch').waitFor()
    check(await get('.schedule .n-switch').getAttribute('aria-checked')==='false','默认关闭定期搜索')
    await get('.schedule .n-switch').click()
    await get('.schedule .n-checkbox').click()
    await get('.schedule input[type=password]').fill('Local1234!')
    const save=page.waitForResponse(r=>r.url().endsWith('/api/search-schedule')&&r.request().method()==='PUT')
    await btn('保存定期检索').click()
    check((await (await save).json()).data?.policy.enabled,'隔离站设置允许联网')
    await snap('订阅额度')
   }
   check(writes.filter(x=>x==='/api/letters').length===1,'未重复下单')
   check(errors.length===0,'页面错误 '+errors.join(','))
   await page.close();screen=null
   console.log('通过计划日历',width)
  }
  console.log('新增工作流浏览器断言',checks)
 }catch(e){
  if(screen&&!screen.isClosed()){console.log((await screen.locator('body').innerText()).slice(-420));if(capture)await screen.screenshot({path:path.join(capture,'计划问题.png')})}
  throw e
 }finally{
  await browser?.close()
  if(child.exitCode===null){child.kill();await once(child,'exit')}
 }
}
run().catch(e=>{console.error(e.message);process.exitCode=1})
