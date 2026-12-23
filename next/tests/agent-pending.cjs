// 将请求停在网络和解析两个阶段，分别验证浏览器中断及晚到的回复。
module.exports=async function checkAgentPending({page,checked,snap}){
 const input=page.getByRole('textbox',{name:'输入寄信指令'})
 const button=name=>page.getByRole('button',{name,exact:true})
 const send=button('发送指令'),stop=button('停止处理'),reset=button('新对话')
 const progress=page.locator('.agent .processing [role=status]')
 const bubbles=page.locator('.chat .bubble')
 const path='**/api/agent'
 const response=reply=>({json:{data:{intent:'unknown',reply}}})
 async function hold(message,keyboard=false){
   let accept
   const held=new Promise(resolve=>{accept=resolve})
   await page.route(path,route=>accept(route),{times:1})
   await input.fill(message)
   if(keyboard==='hold'){await input.focus();await page.keyboard.down('Enter')}
   else if(keyboard)await input.press('Enter')
   else await send.click()
   await stop.waitFor()
   return held
 }
 const original='帮我查一下，哪些邮局可以盖风景日戳？'
 await page.emulateMedia({reducedMotion:'no-preference'})
 const first=await hold(original)
 checked(await progress.isVisible()&&await bubbles.last().innerText()===original,'收到响应前先显示指令和处理中状态')
 checked(await progress.locator('svg').evaluate(icon=>icon.getAnimations().some(a=>a.playState==='running')),'等待时转圈动画正在运行')
 await page.emulateMedia({reducedMotion:'reduce'})
 checked(await progress.locator('svg').evaluate(icon=>getComputedStyle(icon).animationName==='none'),'减少动态效果时保留静态提示')
 checked(!await send.count()&&await stop.isEnabled()&&await stop.locator('span').isVisible(),'等待中发送箭头变为停止方块')
 checked(await stop.evaluate(el=>el.getBoundingClientRect().right<=innerWidth&&el.getBoundingClientRect().bottom<=innerHeight),'停止按钮在屏内')
 await snap('首页处理指令')
 const interrupted=page.waitForEvent('requestfailed',r=>r===first.request())
 await stop.click()
 await first.fulfill(response('已中止的旧响应'))
 const failed=await interrupted
 checked(!!failed.failure()&&await input.inputValue()===original&&await send.isEnabled(),'中断网络请求并恢复原文')
 checked(!await bubbles.count()&&!await progress.count(),'停止不产生已完成对话')

 // 模拟已收到响应头而正文迟迟未完成的请求，即使解析最终成功也不能替换新响应。
 await page.evaluate(()=>{
   const fetch=window.fetch
   window.fetch=async(...args)=>{
     if(args[0]!=='/api/agent')return fetch(...args)
     window.fetch=fetch
     const res=await fetch(...args)
     const result=await res.json()
     res.json=()=>new Promise(resolve=>{window.finishAgentBody=()=>resolve(result)})
     return res
   }
 })
 await page.route(path,route=>route.fulfill(response('不应出现的迟到回复')),{times:1})
 await input.press('Enter')
 await page.waitForFunction(()=>!!window.finishAgentBody)
 await page.keyboard.press('Escape')
 checked(await input.inputValue()===original&&await input.evaluate(el=>el===document.activeElement),'Esc 停止并回到输入框')
 const second=await hold('检查还没有寄出的信件',true)
 await page.evaluate(()=>{window.finishAgentBody();delete window.finishAgentBody})
 checked(await stop.isVisible()&&await bubbles.count()===1&&!(await page.locator('.chat').innerText()).includes('迟到回复'),'旧响应不能覆盖正在等待的新指令')
 await second.fulfill(response('没有待寄信件'))
 await page.getByText('没有待寄信件',{exact:true}).waitFor()
 checked(await bubbles.count()===1&&await input.inputValue()===''&&!await stop.count()&&await send.isDisabled(),'成功后只保留一次指令，恢复发送箭头')
 const extra=await hold('追加一条待停止的指令')
 await reset.click()
 await extra.fulfill(response('旧对话的回复'))
 checked(await input.inputValue()===''&&!await bubbles.count()&&!await stop.count(),'新对话不会收到旧回复')
 const retry=await hold('检查待回收的信件')
 await retry.abort('failed')
 await input.waitFor()
 checked(await input.inputValue()==='检查待回收的信件'&&await send.isEnabled()&&!await progress.count(),'网络失败保留可重发的内容')
 await input.fill('')
 const long=await hold('这是用于验证滚动位置的合成留言。\n'.repeat(75),'hold')
 checked(await page.locator('.chat').evaluate(el=>el.scrollHeight-el.scrollTop<=el.clientHeight+2),'长消息自动滚动至末尾')
 checked(await stop.evaluate(el=>el.getBoundingClientRect().bottom<=innerHeight),'长留言时停止按钮在屏内')
 await page.keyboard.down('Enter')
 await page.keyboard.up('Enter')
 checked(await stop.isVisible(),'长按回车不会误触停止')
 const leave=page.waitForEvent('requestfailed',r=>r===long.request())
 await page.evaluate(()=>{location.hash='letters'})
 await stop.waitFor({state:'detached'})
 await long.fulfill(response('已经离开的对话'))
 await leave
 await page.evaluate(()=>{location.hash='home'})
 await input.waitFor()
 checked(!await bubbles.count()&&!await progress.count()&&await input.inputValue()==='','离开工作台时中止请求，返回后没有旧回复')
}
