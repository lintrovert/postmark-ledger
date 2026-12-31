const assert=require('node:assert/strict')
const path=require('node:path')
const {spawn}=require('node:child_process')
const {once}=require('node:events')
const {chromium,webkit,devices}=require(process.env.QSL_NODE_MODULES?path.join(process.env.QSL_NODE_MODULES,'playwright'):path.resolve(__dirname,'../web/node_modules/playwright'))
const root=path.resolve(__dirname,'..')
const server=process.env.LEDGER_BIN||path.join(root,'server',process.platform==='win32'?'postmark.exe':'postmark')
const web=process.env.LEDGER_WEB||path.join(root,'web/dist')
const shots=process.env.LEDGER_SHOTS
let count=0
function check(ok,description){assert(ok,description);count++}
const delay=ms=>new Promise(resolve=>setTimeout(resolve,ms))
const button=(page,name)=>page.getByRole('button',{name,exact:true})
async function snap(page,name){
 if(shots){await delay(330);await page.screenshot({path:path.join(shots,'站点-'+name+'.png'),scale:'css'})}
}
async function widthOK(page,name){
 const ok=await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1)
 check(ok,name+' 横向溢出')
}
async function login(page,admin=true){
 await button(page,admin?'填入管理员账号':'填入成员账号').click()
 await button(page,'登录').click()
 await page.locator('.topbar').waitFor({state:'attached'})
 await button(page,'更新日志').waitFor()
}
async function run(){
 const child=spawn(server,['-addr','127.0.0.1:0','-demo','-web',web],{stdio:['ignore','pipe','pipe'],cwd:root,windowsHide:true})
 const done=once(child,'exit')
 let desktop,ios,screen
 try{
  const base=await new Promise((resolve,reject)=>{
   const timer=setTimeout(()=>reject(Error('隔离站点启动超时')),12000)
   child.stderr.on('data',chunk=>{const url=String(chunk).match(/http:\/\/127\.0\.0\.1:\d+/);if(url){clearTimeout(timer);resolve(url[0])}})
   child.on('error',reject)
   child.on('exit',()=>{clearTimeout(timer);reject(Error('测试站点未启动'))})
  })
  const manifestResponse=await fetch(base+'/manifest.webmanifest')
  const manifest=await manifestResponse.json()
  check(manifestResponse.headers.get('content-type')?.includes('application/manifest+json'),'清单类型')
  check(manifest.id==='/'&&manifest.scope==='/'&&manifest.display==='standalone'&&manifest.start_url==='/app-launch','独立启动')
  for(const [file,pixels] of [['/apple-touch-icon.png',180],['/assets/apple-touch-icon.png',180],['/assets/postmark-192.png',192],['/assets/postmark-512.png',512]]){
   const response=await fetch(base+file)
   const img=Buffer.from(await response.arrayBuffer())
   check(response.ok&&response.headers.get('content-type')==='image/png'&&img.readUInt32BE(16)===pixels&&img.readUInt32BE(20)===pixels,'图标 '+file)
  }
  const target=async()=> (await fetch(base+'/app-launch?token=synthetic',{redirect:'manual'})).headers.get('location')
  check(await target()==='/#home','空配置保留当前协议和端口')
  const errors=[],outside=[]
  async function open(browser,options,standalone=false){
   const page=screen=await browser.newPage({...options,locale:'zh-CN',colorScheme:'light',reducedMotion:'reduce'})
   page.setDefaultTimeout(20000)
   page.on('pageerror',error=>{errors.push(error.message);console.error(error.message)})
   await page.route('**/*',route=>{
    const url=new URL(route.request().url())
    if(url.origin===base)return route.continue()
    outside.push(url.origin);return route.abort()
   })
   if(standalone)await page.addInitScript(()=>Object.defineProperty(navigator,'standalone',{value:true}))
   await page.goto(base+'/app-launch')
   await page.locator('.brand-title').waitFor()
   check(page.url()===base+'/#home','未携带查询令牌或来源页')
   return page
  }
  ios=await webkit.launch({headless:true})
  const iphone=devices['iPhone 13']
  let page=await open(ios,iphone)
  check(await page.locator('meta[name=apple-mobile-web-app-capable]').getAttribute('content')==='yes','iOS Web App')
  check(await page.locator('meta[name=apple-mobile-web-app-title]').getAttribute('content')==='邮迹','桌面名称')
  check(await page.locator('link[rel=apple-touch-icon]').getAttribute('sizes')==='180x180','Apple 图标')
  await snap(page,'iPhone-登录')
  await button(page,'添加到主屏幕').click()
  await page.locator('.install-sheet li').first().waitFor()
  check(await page.locator('.install-sheet li').count()===3,'Safari 安装步骤')
  check((await page.locator('.app-icon').innerText()).includes(base),'动态读取当前来源')
  await widthOK(page,'iPhone 安装说明')
  await snap(page,'iPhone-主屏幕')
  await button(page,'知道了').click()
  await login(page)
  await button(page,'展开或收起导航').click()
  await button(page,'添加到主屏幕').click()
  await page.locator('.install-sheet li').first().waitFor()
  check(await page.locator('.mobileOpen').count()===0,'显示主屏幕说明时收起导航')
  await button(page,'知道了').click()
  await page.goto(base+'/#admin/site')
  await page.locator('.site-access').waitFor()
  await widthOK(page,'iPhone 站点设置')
  await snap(page,'iPhone-站点')
  await page.goto(base+'/#admin/updates')
  await page.locator('.updates .checked').waitFor()
  await widthOK(page,'iPhone 更新页')
  await snap(page,'iPhone-更新')
  await page.close()
  page=await open(ios,iphone,true)
  check(await button(page,'添加到主屏幕').count()===0,'独立窗口无需重复提示')
  await login(page,false)
  await page.evaluate(()=>{
   document.documentElement.style.setProperty('--safe-top','44px')
   document.documentElement.style.setProperty('--safe-bottom','24px')
  })
  check(await page.locator('.topbar').evaluate(el=>getComputedStyle(el).paddingTop==='44px'),'安全区顶部')
  await button(page,'展开或收起导航').click()
  check(await page.locator('aside button[title="添加到主屏幕"]').count()===0,'独立窗口导航不重复提示')
  check(await page.locator('aside button[title="系统管理"]').count()===0,'成员隐藏系统管理')
  await page.locator('.shade').click({position:{x:350,y:140}})
  await button(page,'更新日志').click()
  await page.locator('.release-message').waitFor()
  check(await page.locator('.release-message').getByRole('button',{name:'系统更新'}).count()===0,'成员只能看日志')
  await button(page,'知道了').click()
  await page.setViewportSize({width:844,height:390})
  await page.evaluate(()=>document.documentElement.style.setProperty('--safe-left','47px'))
  await widthOK(page,'iPhone 横屏')
  await page.close()
  console.log('WebKit iPhone',count)
  desktop=await chromium.launch({headless:true,channel:'chrome'})
  page=await open(desktop,{viewport:{width:1366,height:940}})
  check(await button(page,'添加到主屏幕').count()===0,'桌面端隐藏 iOS 说明')
  const cdp=await page.context().newCDPSession(page)
  const app=await cdp.send('Page.getAppManifest')
  check(app.data&&JSON.parse(app.data).start_url==='/app-launch'&&!app.errors?.some(x=>x.critical),'浏览器清单检查 '+JSON.stringify(app.errors))
  await login(page)
  await page.goto(base+'/#admin/site')
  const field=page.getByRole('textbox',{name:'IP 或域名'})
  const proto=page.locator('.site-url .n-select')
  const current=button(page,'使用当前地址')
  const save=async()=>{
   const saved=page.waitForResponse(r=>r.url()===base+'/api/appearance'&&r.request().method()==='PUT')
   await button(page,'保存更改').click()
   const res=await saved
   check(res.status()===200,'站点设置保存')
   await button(page,'保存更改').waitFor()
   await delay(150)
   return (await res.json()).data
  }
  await field.waitFor()
  check(await field.inputValue()==='','演示初始化不写死开发端口')
  await current.click()
  check(await field.inputValue()===new URL(base).host,'读取访问地址')
  await field.fill('letters.example.invalid:8443')
  await proto.click()
  await page.locator('.n-base-select-option').filter({hasText:'https://'}).click()
  check((await save()).site_url==='https://letters.example.invalid:8443','保存外部 HTTPS')
  check((await page.locator('.tls-state').innerText()).includes('外部管理')&&await field.isEditable(),'外部管理可修改地址')
  check(await target()==='https://letters.example.invalid:8443/#home','后台优先于访问来源')
  await snap(page,'外部HTTPS')
  const other=await ios.newPage({...iphone,locale:'zh-CN'})
  await other.route('**/*',route=>new URL(route.request().url()).origin===base?route.continue():route.abort())
  await other.goto(base)
  await button(other,'添加到主屏幕').click()
  await other.locator('.launch-link').waitFor()
  check(await other.locator('.launch-link').getAttribute('href')==='https://letters.example.invalid:8443/#home','跨域引导先打开后台地址')
  check(await other.locator('.install-sheet li').count()===0,'不能直接安装错误站点')
  await other.close()
  await field.fill('http://mail.example.org:8443')
  check((await save()).site_url==='http://mail.example.org:8443','粘贴 HTTP 地址')
  await field.fill('')
  check((await save()).site_url===''&&await target()==='/#home','清空后自动跟随')
  const template=(await (await page.request.get(base+'/api/appearance')).json()).data
  let tls={demo:false,active:false,enabled:false,busy:false,proxy:false,redirect:false}
  let origin='http://mail.example.org:8443',footerOnly=false,mode=''
  const ok=(route,data)=>route.fulfill({status:200,contentType:'application/json',json:{data}})
  await page.route('**/api/appearance',route=>{
   if(route.request().method()==='PUT')footerOnly=!Object.hasOwn(route.request().postDataJSON(),'site_url')
   return ok(route,{...template,site_url:origin,tls})
  })
  await page.route('**/api/site-tls',route=>{
   const body=route.request().postDataJSON()
   check(body.current_password==='test-fixture'&&body.origin==='https://mail.example.org:8443','SSL 需管理员密码和 HTTPS 目标')
   mode=body.action
   if(mode==='disable'){
    origin='http://mail.example.org:8443'
    tls={...tls,site_url:origin,enabled:false,active:false,redirect:false}
   }else{
    check(body.certificate==='SYNTHETIC'&&body.private_key==='TEST','上传证书表单')
    origin=body.origin
    tls={...tls,origin,mode,enabled:true,active:true,redirect:true,issuer:'测试签发机构',expires:Math.floor(Date.now()/1000)+864000}
   }
   return ok(route,tls)
  })
  await page.reload()
  await field.waitFor()
  await button(page,'启用内置 SSL').click()
  await button(page,'免费自动申请').click()
  check((await page.locator('.cert-form').innerText()).includes('自动续期'),'自动证书说明')
  await snap(page,'自动申请')
  await button(page,'上传证书').click()
  await page.getByLabel('证书链',{exact:true}).setInputFiles({name:'cert.pem',mimeType:'text/plain',buffer:Buffer.from('SYNTHETIC')})
  await page.getByLabel('私钥',{exact:true}).setInputFiles({name:'key.pem',mimeType:'text/plain',buffer:Buffer.from('TEST')})
  await page.locator('.cert-form input[type=password]').fill('test-fixture')
  await button(page,'确认启用内置 SSL').click()
  await page.locator('.lock-note').waitFor()
  check(mode==='upload'&&await field.isDisabled()&&await current.isDisabled(),'开启内置后主机、端口和一键读取全部锁定')
  check((await proto.innerText()).includes('https://')&&await proto.locator('.n-base-selection--disabled').count()===1,'强制 HTTPS 且禁止手动改动')
  await snap(page,'内置锁定')
  await page.getByPlaceholder('填写版权信息').fill('演示页脚')
  await save()
  check(footerOnly,'锁定地址时仅提交页脚')
  await button(page,'管理证书').click()
  await page.locator('.n-dropdown-option-body').filter({hasText:'关闭内置 SSL'}).click()
  await page.locator('.cert-form input[type=password]').fill('test-fixture')
  await button(page,'确认关闭').click()
  await page.locator('.lock-note').waitFor({state:'hidden'})
  check(mode==='disable'&&await field.isEditable()&&await current.isEnabled()&&(await proto.innerText()).includes('http://'),'关闭才恢复 HTTP 与编辑')
  tls={proxy:true,active:false,enabled:false,demo:false,busy:false}
  origin='https://proxy.example.org'
  await page.reload()
  await field.waitFor()
  check(await button(page,'启用内置 SSL').count()===0&&await field.isEditable(),'反向代理不提供内置签发入口')
  await snap(page,'反代')
  console.log('Chromium 地址与证书',count)
  await page.goto(base+'/#admin/updates')
  await page.locator('.updates .checked').waitFor()
  check(await button(page,'检查更新').isDisabled(),'未启用时不能检查')
  const plain=async()=>{
   const text=await page.locator('.updates').innerText()+(await page.locator('.n-modal').allInnerTexts()).join('')
   check(!/HOTA|npcteam|https?:|对接|Key|令牌|推送|公钥|指纹|签名|验签|清单|SHA|标识|社区版|通用版|公开版|发行版|community|private|amd64/i.test(text),'更新页只展示更新设置 '+text)
  }
  await plain()
  const currentRelease={version:'0.1.91.beta',notes:'当前测试版本'}
  let next={channel:'release',version:'0.1.92.release',notes:'新增站点管理功能。\n修复显示问题。',bytes:5400000,published:Math.floor(Date.now()/1000),sha256:'a'.repeat(64)}
  let update={ready:true,accept:true,policy:'manual',current:currentRelease,automatic:false,channel:'release',checking:false,installing:false,deferred:false}
  const calls=[]
  await page.route('**/api/changelog',route=>ok(route,{current:currentRelease,available:update.deferred?undefined:update.available}))
  await page.route('**/api/hota',route=>{
   if(route.request().method()==='POST'){
    const input=route.request().postDataJSON()
    calls.push(input.action)
    const automatic=input.action==='settings'&&input.policy==='auto'&&(update.policy!=='auto'||update.channel!==input.channel)
    if(automatic)check(input.current_password==='test-password'&&input.consent===true,'仅授权自动更新需要密码和同意')
    else check(!('current_password' in input)&&!('consent' in input),'普通操作不发送密码或授权')
    if(input.action==='check')update={...update,available:next,deferred:false,last_check:Math.floor(Date.now()/1000)}
    if(input.action==='defer')update.deferred=true
    if(input.action==='settings')update={...update,channel:input.channel,policy:input.policy,accept:input.accept,automatic:input.policy==='auto',available:undefined}
    if(input.action==='install'){
      check(input.version===next.version&&input.sha256===next.sha256,'更新绑定已核对的版本')
      update={...update,installing:true}
      setTimeout(()=>{update={...update,available:undefined,installing:false,result:'rolled_back'}},300)
    }
   }
   return ok(route,update)
  })
  await page.reload()
  await page.locator('.updates .checked').waitFor()
  await button(page,'检查更新').click()
  await page.locator('.updates .offer').waitFor()
  await page.locator('.release-bell.unread').waitFor()
  check((await page.locator('.updates .offer').innerText()).includes('V.0.1.92.release'),'显示版本含 V. 前缀')
  await plain()
  await snap(page,'可用更新')
  await button(page,'更新日志').click()
  await page.locator('.release-message').waitFor()
  check((await page.locator('.release-message').innerText()).includes('修复显示问题'),'显示新版更新日志')
  await button(page,'稍后').click()
  await button(page,'暂不更新').click()
  await page.getByText('此版本已暂缓',{exact:true}).waitFor()
  check(!calls.includes('install'),'暂缓时不自动安装')
  const quickSave=async()=>{
   const response=page.waitForResponse(r=>r.url()===base+'/api/hota'&&r.request().method()==='POST')
   await button(page,'保存偏好').click()
   await response
   await button(page,'保存偏好').waitFor({state:'hidden'})
   check(!await page.locator('.n-modal input[type=password]').count(),'普通设置直接保存')
  }
  const accept=page.getByRole('switch',{name:'接受更新'})
  await accept.click()
  await quickSave()
  check(!update.accept&&update.policy==='manual'&&update.channel==='release','关闭接受更新不改变其他设置')
  check(await button(page,'检查更新').isDisabled()&&await button(page,'Beta').isDisabled()&&await button(page,'自动更新').isDisabled(),'关闭后不能检查或改通道')
  await plain()
  await snap(page,'关闭接受更新')
  await accept.click()
  await quickSave()
  check(update.accept&&await button(page,'检查更新').isEnabled(),'重新开启后可检查')
  await button(page,'Beta').click()
  await quickSave()
  check(update.policy==='manual'&&update.channel==='beta','不输入密码即可切换通道')
  await button(page,'定期提醒').click()
  await quickSave()
  check(update.policy==='notify','提醒免密码')
  const settingsBefore=calls.filter(v=>v==='settings').length
  await button(page,'自动更新').click()
  await button(page,'保存偏好').click()
  await page.locator('.n-modal input[type=password]').fill('test-password')
  await button(page,'确认保存').click()
  await page.getByText('请先确认允许自动升级。').waitFor()
  check(calls.filter(v=>v==='settings').length===settingsBefore,'须明确授权自动升级')
  await page.locator('.n-modal .n-checkbox').click()
  await button(page,'确认保存').click()
  await page.locator('.n-modal').waitFor({state:'hidden'})
  check(update.channel==='beta'&&update.automatic&&update.accept&&!update.available,'独立切换通道和自动更新')
  await plain()
  await snap(page,'自动更新')
  await accept.click()
  await quickSave()
  check(update.automatic&&!update.accept,'关闭接受更新不重复验密')
  await accept.click()
  await quickSave()
  await button(page,'手动检查').click()
  await quickSave()
  check(!update.automatic&&update.policy==='manual','关闭自动更新无需密码')
  next={...next,version:'0.1.93.beta',channel:'beta'}
  await button(page,'检查更新').click()
  await button(page,'立即更新').click()
  check(!calls.includes('install'),'打开升级确认框不安装')
  check(!await page.locator('.n-modal input[type=password]').count(),'手动安装只需确认一次')
  await button(page,'确认更新').click()
  await page.getByText(/上次更新未通过检查/).waitFor()
  check(calls.filter(x=>x==='install').length===1,'一次确认只触发一次更新')
  await plain()
  await snap(page,'更新回滚')
  await page.setViewportSize({width:390,height:844})
  check(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1),'手机宽度不溢出')
  await snap(page,'更新页手机')
  check(!errors.length,'存在脚本错误 '+errors.join(','))
  check(!outside.length,'测试不连接外部地址 '+outside.join(','))
  console.log('主屏幕、站点 SSL 和在线更新',count,'项检查通过')
 }catch(error){
  if(shots&&screen&&!screen.isClosed())await snap(screen,'出错').catch(()=>{})
  throw error
 }finally{
  await desktop?.close()
  await ios?.close()
  child.kill();await done
 }
}
run().catch(err=>{console.error(err);process.exitCode=1})
