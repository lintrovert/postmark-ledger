// 系统更新页对接流程。浏览器操作真实页面与接口，更新中心由 Go 测试在本机模拟，不访问外部地址。
const assert=require('node:assert/strict')
const path=require('node:path')
const {spawn}=require('node:child_process')
const {once}=require('node:events')
const {chromium}=require(process.env.QSL_NODE_MODULES?path.join(process.env.QSL_NODE_MODULES,'playwright'):path.resolve(__dirname,'../web/node_modules/playwright'))
const root=path.resolve(__dirname,'..')
const shots=process.env.LEDGER_SHOTS
let count=0
const check=(ok,text)=>{assert(ok,text);count++}
async function main(){
 // 先编译再直接运行，结束时才能准确关闭。
 const exe=process.env.LEDGER_PAIR_FIXTURE
 if(!exe)throw Error('请先运行 go test -c -o <文件> . ，并用 LEDGER_PAIR_FIXTURE 指向该文件。')
 const child=spawn(exe,['-test.run','^TestPairBrowserFixture$','-test.v'],{cwd:path.join(root,'server'),windowsHide:true,stdio:['pipe','pipe','inherit'],env:{...process.env,LEDGER_PAIR_WEB:process.env.LEDGER_WEB||path.join(root,'web/dist')}})
 const stopped=once(child,'exit')
 let output='',browser
 child.stdout.on('data',b=>{output+=b})
 try{
  for(let n=0;n<150&&!/READY (\S+)/.test(output);n++)await new Promise(r=>setTimeout(r,100))
  const base=output.match(/READY (\S+)/)?.[1]
  if(!base)throw Error('本机测试站未启动')
  browser=await chromium.launch({channel:process.env.LEDGER_CHANNEL||'chrome',headless:true})
  const page=await browser.newPage({viewport:{width:1280,height:900},locale:'zh-CN',reducedMotion:'reduce'})
  page.setDefaultTimeout(8000)
  const errors=[],bodies=[]
  page.on('pageerror',e=>errors.push(e.message))
  page.on('response',async r=>{if(r.url().includes('/api/'))bodies.push(await r.text().catch(()=>''))})
  await page.route('**/*',r=>new URL(r.request().url()).origin===base?r.continue():r.abort())
  const button=(name,box=page)=>box.getByRole('button',{name,exact:true})
  const snap=async name=>{if(shots)await page.screenshot({path:path.join(shots,'对接-'+name+'.png'),scale:'css',animations:'disabled'})}
  const login=await page.request.post(base+'/api/auth',{data:{username:'admin',password:'Local1234!'}})
  check(login.ok(),'登录')
  await page.goto(base+'/#admin/updates')
  const panel=page.locator('.updates .pairing')
  await panel.waitFor()
  const state=panel.locator('.pair-state')
  check(await state.textContent()==='未对接','初始未对接')
  check(!await page.locator('.push-address').count(),'未接收推送')
  await snap('未对接')
  await button('对接',panel).click()
  const modal=page.locator('.n-modal')
  const hub=modal.getByLabel('更新中心地址'),key=modal.getByLabel('对接 Key'),password=modal.getByLabel('管理员密码')
  check(await hub.inputValue()==='https://otahelp.npcteam.com','默认地址')
  check(await key.getAttribute('type')==='password','Key 使用密码框')
  await snap('填写')
  const submit=async(k,h)=>{
   if(h)await hub.fill(h)
   await key.fill(k);await password.fill('Local1234!')
   const done=page.waitForResponse(r=>r.url()===base+'/api/hota'&&r.request().method()==='POST')
   await button('对接',modal).click()
   return (await done).status()
  }
  const good='npcpair_isolated-fixture-key-111111111111111111111'
  check(await submit(good,'https://other.example.invalid')===422,'拒绝其他地址')
  await modal.getByText(/更新中心地址须为/).waitFor()
  check(await key.inputValue()===''&&await password.inputValue()==='','提交后清空 Key 和密码')
  check(await submit('npcpair_unknown-0000000000000000','https://otahelp.npcteam.com')===409,'无效 Key')
  await modal.getByText(/无效、已使用或已过期/).waitFor()
  check(await submit('npcpair_-mismatch-000000000000000')===409,'范围不符')
  await modal.getByText(/Key 未消耗/).waitFor()
  await snap('失败')
  check(await state.textContent()==='未对接','失败保持未对接')
  check(await submit(good)===200,'对接成功')
  await modal.waitFor({state:'hidden'})
  await panel.getByText('已对接',{exact:true}).waitFor()
  check((await panel.innerText()).includes('https://letter.example.invalid/'),'显示站点')
  check(await page.getByRole('switch',{name:'接收更新推送'}).getAttribute('aria-checked')==='true','已开启推送')
  const saved=await (await page.request.get(base+'/api/hota')).json()
  check(saved.data.channel==='beta'&&saved.data.policy==='manual','采用返回通道，更新方式不变')
  await snap('已对接')
  await page.setViewportSize({width:390,height:844})
  check(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1),'手机宽度不溢出')
  await snap('手机')
  await button('重新对接',panel).click()
  check(await key.inputValue()==='','重新打开时 Key 为空')
  check(await submit(good)===409,'Key 只能用一次')
  check(await state.textContent()==='已对接','重复失败保留对接')
  const text=bodies.join('\n')+await page.content()+output
  check(!/npcsite_|npcpair_/.test(text),'页面、接口和日志不含凭据')
  check(!errors.length,errors.join('\n'))
  console.log('更新中心对接',count,'项检查通过')
 }finally{
  await browser?.close()
  child.stdin.end()
  await stopped
 }
}
main().catch(e=>{console.error(e);process.exitCode=1})
