const {chromium}=require(process.env.QSL_NODE_MODULES?require('node:path').join(process.env.QSL_NODE_MODULES,'playwright'):require('node:path').resolve(__dirname,'../web/node_modules/playwright'))
const fs=require('node:fs'),path=require('node:path'),assert=require('node:assert/strict')
const fixture=JSON.parse(fs.readFileSync(0,'utf8'))
const base=new URL(fixture.url).origin
const shots=process.env.LEDGER_SHOTS
const button=(p,text)=>p.getByRole('button',{name:text,exact:true})
async function run(){
 const b=await chromium.launch({headless:true,channel:'chrome'})
 const page=await b.newPage({viewport:{width:1360,height:970},locale:'zh-CN',colorScheme:'light'})
 page.setDefaultTimeout(14000)
 const faults=[]
 page.on('pageerror',err=>faults.push(err.message))
 await page.route('**/*',r=>new URL(r.request().url()).origin===base?r.continue():r.abort())
 const click=text=>button(page,text).click()
 const fill=(field,value)=>page.getByLabel(field,{exact:true}).fill(value)
 async function snap(name){
   assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1),'页面横向溢出')
   if(shots)await page.screenshot({path:path.join(shots,'数据库-'+name+'.png'),fullPage:true})
 }
 async function target(i){
   const data=fixture.targets[i]
   await page.locator('.db .n-select').click()
   await page.locator('.n-base-select-option').filter({hasText:['PostgreSQL','MySQL','MariaDB'][i]}).click()
   await fill('数据库主机',data.host)
   await page.locator('.db-host .n-input-number input').fill(String(data.port))
   await fill('数据库名',data.database)
   await fill('数据库用户名',data.username)
   await fill('数据库密码',data.password)
 }
 async function status(){
  const r=await page.request.get(base+'/api/database')
  assert.equal(r.status(),200)
  const info=await r.json()
  for(const t of fixture.targets)assert(!JSON.stringify(info).includes(t.password))
  return info.data
 }
 try{
  await page.goto(fixture.url)
  if(fixture.install){
   await page.locator('.db-host').waitFor()
   assert(!page.url().includes('#'),'地址栏应移除一次性凭据')
   await snap('安装')
   await target(0)
   await click('测试并继续')
   await page.getByText('创建管理员',{exact:true}).waitFor()
   await fill('管理员账号','owner')
   await fill('管理员密码',fixture.admin)
   await fill('确认密码',fixture.admin)
   await click('完成安装')
   await page.getByText('安装完成',{exact:true}).waitFor()
   await page.getByRole('link',{name:'前往登录'}).click()
  }
  await page.getByPlaceholder('输入用户名或邮箱').fill('owner')
  await page.getByPlaceholder('输入密码',{exact:true}).fill(fixture.admin)
  // 重启后强制让首页统计晚于首个导航返回，防止登录流程夺回已打开的设置页。
  let release
  const gate=new Promise(resolve=>{release=resolve})
  if(!fixture.install)await page.route('**/api/workspace',async route=>{await gate;await route.continue()},{times:1})
  const pending=!fixture.install?page.waitForRequest('**/api/workspace'):undefined
  await click('登录')
  if(pending)await pending
  await page.locator('.topbar').waitFor()
  await page.goto(base+'/#admin/database')
  const done=!fixture.install?page.waitForResponse('**/api/workspace'):undefined
  release()
  if(done)await (await done).finished()
  await button(page,'迁移数据库').waitFor()
  assert.equal(new URL(page.url()).hash,'#admin/database')
  const original=await status()
  assert.equal(original.current.driver,fixture.install?'postgresql':'mariadb')
  assert.equal(original.transport.state,'plain')
  assert.equal((await page.locator('.db-transport').innerText()).trim(),'未使用 TLS')
  await snap(fixture.install?'当前连接':'重启')
  if(fixture.install){
   const response=await page.request.post(base+'/api/letters',{data:{institution_name:'隔离测试邮局',address:'测试路',requested_postmark:'风景日戳'}})
   assert.equal(response.status(),201,'安装的新站应能创建合成信件')
   for(const i of [1,2]){
    if(i===2)await page.setViewportSize({width:390,height:844})
    await click('迁移数据库')
    await page.locator('.db-host').waitFor()
    await snap('连接-'+i)
    await target(i)
    await fill('当前站点管理员密码',fixture.admin)
    await click('测试连接')
    await page.getByText('连接成功，目标库为空。',{exact:true}).waitFor()
    await click('迁移预检')
    await page.getByText('确认迁移',{exact:true}).waitFor()
    assert(await button(page,'复制并切换').isDisabled())
    await snap('预检-'+i)
    await fill('确认目标库名',fixture.targets[i].database)
    await click('复制并切换')
    await button(page,'查看当前连接').waitFor({timeout:90000})
    assert((await page.locator('.db').innerText()).includes('已完成迁移'),'迁移失败')
    await snap('成功-'+i)
    await click('查看当前连接')
    const info=await status()
    assert.equal(info.transport.state,'plain')
    const current=info.current
    assert.equal(current.driver,fixture.targets[i].driver)
    assert.equal(current.database,fixture.targets[i].database)
    assert(current.managed)
   }
  }
  const list=await (await page.request.get(base+'/api/letters?view=list')).json()
  assert.equal(list.data.total,1)
  assert(!faults.length)
  console.log(fixture.install?'浏览器安装 PostgreSQL → 迁移 MySQL 8 → 迁移 MariaDB，桌面与手机通过':'重启后使用 MariaDB 登录并核实合成记录')
 }catch(err){
   const error=await page.locator('.db .danger,.auth-card .danger').allTextContents()
   if(error.length)console.error('表单错误',error)
   throw err
 }finally{await b.close()}
}
run().catch(e=>{console.error(e);process.exitCode=1})
