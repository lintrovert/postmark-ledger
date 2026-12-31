// 只启动独立的本机更新中心，向其上传 prepare 生成的包。没有外部目标，也不接入已有数据目录。
// 设置 POSTMARK_TEST_GO 为 go 程序时，再由本站程序自己完成对接、检查和下载。
const fs=require('node:fs'),net=require('node:net'),path=require('node:path'),os=require('node:os'),crypto=require('node:crypto')
const {once}=require('node:events'),{spawn,execFile}=require('node:child_process'),{promisify}=require('node:util')
const assert=require('node:assert/strict')
const delay=n=>new Promise(r=>setTimeout(r,n))
const sum=b=>crypto.createHash('sha256').update(b).digest('hex')
async function main(){
 const tool=process.env.POSTMARK_TEST_HUB,folders=process.argv.slice(2)
 if(!tool||!path.isAbsolute(tool)||!folders.length)throw Error('请设置 POSTMARK_TEST_HUB，并指定一个或多个 prepare 输出目录。')
 const server=net.createServer()
 server.listen(0,'127.0.0.1')
 await once(server,'listening')
 const port=String(server.address().port)
 server.close();await once(server,'close')
 const sandbox=fs.mkdtempSync(path.join(fs.realpathSync(os.tmpdir()),'postmark-localhub-'))
 const data=path.join(sandbox,'data')
 const child=spawn(tool,['-port',port,'-data',data,'-demo=false','-setup-link'],{cwd:sandbox,windowsHide:true,stdio:['ignore','pipe','ignore']})
 const stopped=once(child,'exit')
 let token='',output=''
 child.stdout.on('data',b=>{output+=b})
 try{
  const base='http://127.0.0.1:'+port
  const request=async(url,opts={})=>fetch(base+url,{...opts,redirect:'error',signal:AbortSignal.timeout(45000)})
  for(let n=0;n<250;n++){
   if(child.exitCode!==null)throw Error('更新中心启动失败')
   if(/#setup=[\w-]+/.test(output))break
   await delay(100)
  }
  const call=async(method,url,body,tag)=>{
   const headers={}
   if(token)headers.Authorization='Bearer '+token
   if(method!=='GET')headers['Idempotency-Key']=crypto.randomUUID()
   if(tag)headers['If-Match']=tag
   if(body&&!(body instanceof FormData)){headers['Content-Type']='application/json';body=JSON.stringify(body)}
   const res=await request('/api/hota-admin/v1'+url,{method,headers,body})
   const payload=await res.json()
   if(!res.ok)throw Error([method,url,res.status,payload?.error?.code,payload?.error?.message].join(' '))
   return {value:payload,tag:res.headers.get('etag')}
  }
  const password=crypto.randomUUID()
  const invite=output.match(/#setup=([\w-]+)/)?.[1]
  assert(invite,'缺少首次设密邀请')
  await call('POST','/auth/activate',{invite,password})
  token=(await call('POST','/session',{actor:'admin',password})).value.token
  assert(token)
  const apps=(await call('GET','/apps')).value.items
  const cfg=apps.find(x=>x.app==='postmark-ledger'||x.id==='postmark-ledger')?.configs
  if(!cfg)throw Error('当前更新中心未配置邮迹')
  for(const folder of folders){
   const meta=JSON.parse(fs.readFileSync(path.join(folder,'build.json')))
   const {app,domain,edition,version,platform,channel,notes,sha256,bytes}=meta
   assert.equal(app,'postmark-ledger')
   assert.equal(domain,'otahelp.npcteam.com')
   assert(['community','private'].includes(edition)&&['windows-amd64','linux-amd64'].includes(platform))
   assert(['beta','release'].includes(channel))
   const zip=fs.readFileSync(path.join(folder,'package.zip'))
   assert.equal(sum(zip),sha256)
   const draft=await call('POST','/releases',{app,domain,edition,version,platform,channel})
   assert(draft.value.id)
   const route='/releases/'+draft.value.id
   const form=new FormData()
   form.set('file',new Blob([zip],{type:'application/zip'}),'postmark-'+edition+'-'+platform+'.zip')
   form.set('sha256',sha256)
   const uploaded=await call('PUT',route+'/package',form,draft.tag)
   const updated=await call('PATCH',route,{notes},uploaded.tag)
   const pre=await call('POST',route+'/preview',{mode:'source_only'},updated.tag)
   assert(pre.value.id)
   const job=await call('POST',route+'/publish',{preview_id:pre.value.id,confirm:true,source_only:true},updated.tag)
   assert.equal(job.value.state,'succeeded')
   assert.equal(job.value.published,true)
   assert.equal(job.value.deliveries?.length||0,0)
   const dir='/'+app+'/v1/'+edition+'/'+channel+'/'+platform+'/'
   const headers={}
   if(edition==='private'){
    for(const file of ['latest.json',sha256+'.zip'])assert.equal((await request(dir+file)).status,404)
    const scope={app,domain,edition,channel,platform}
    const link=async name=>(await call('POST','/security/site/link',{password,name,base_url:'https://'+name+'.mock.invalid/',scope})).value.key
    const pair=(key,part={})=>request('/api/hota/pair',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({key,app,edition,platform,...part})})
    const key=await link('north')
    assert.equal((await pair(key,{edition:'community'})).status,409)
    const paired=await pair(key)
    assert.equal(paired.status,200)
    const info=await paired.json()
    assert.deepEqual([info.format,info.app,info.edition,info.channel,info.platform,info.domain],[1,app,edition,channel,platform,domain])
    assert.equal((await pair(key)).status,404)
    headers.Authorization='Bearer '+info.token
    const host=(process.platform==='win32'?'windows':'linux')+'-amd64'
    if(process.env.POSTMARK_TEST_GO&&platform===host){
     const file=path.join(sandbox,'publisher.pem')
     fs.writeFileSync(file,cfg[edition].public_key)
     const env={...process.env,POSTMARK_TEST_HUB_ORIGIN:base,POSTMARK_TEST_HUB_KEY:await link('client'),POSTMARK_TEST_HUB_PUBLIC:file}
     const run=await promisify(execFile)(process.env.POSTMARK_TEST_GO,['test','./internal/hota','-run','^TestPairLocalHub$','-count=1','-v'],{cwd:path.resolve(__dirname,'../server'),env,windowsHide:true}).catch(e=>{throw Error('本站程序对接失败\n'+e.stdout)})
     assert(run.stdout.includes('--- PASS: TestPairLocalHub'),'本站程序未执行对接')
     console.log('本站程序与真实更新中心对接、检查、下载通过')
    }
   }
   const res=await request(dir+'latest.json',{headers})
   assert.equal(res.status,200)
   const raw=Buffer.from(await res.arrayBuffer())
   const signed=JSON.parse(raw)
   assert.deepEqual(Object.keys(signed).sort(),['payload','signature'])
   const payload=Buffer.from(signed.payload,'base64')
   const key=cfg[edition].public_key
   assert(crypto.verify('sha256',payload,{key,padding:crypto.constants.RSA_PKCS1_PADDING},Buffer.from(signed.signature,'base64')))
   const manifest=JSON.parse(payload)
   assert.equal(manifest.format,1)
   for(const f of ['app','domain','edition','version','platform','channel','notes','sha256','bytes'])assert.equal(manifest[f],meta[f],f)
   const pkg=await request(dir+sha256+'.zip',{headers})
   assert.equal(pkg.status,200)
   assert.equal(sum(Buffer.from(await pkg.arrayBuffer())),sha256)
   if(process.env.POSTMARK_TEST_SIGNED){
    const dest=path.join(process.env.POSTMARK_TEST_SIGNED,edition,platform)
    fs.mkdirSync(dest,{recursive:true})
    fs.writeFileSync(path.join(dest,'latest.json'),raw,{flag:'wx'})
    fs.writeFileSync(path.join(dest,'public.pem'),key,{flag:'wx'})
   }
   console.log('更新中心自动签名、权限与下载校验通过',edition,platform,version,bytes)
  }
 } finally{
  if(child.exitCode===null){child.kill();await stopped}
  if(path.dirname(sandbox)===fs.realpathSync(os.tmpdir())&&path.basename(sandbox).startsWith('postmark-localhub-'))fs.rmSync(sandbox,{recursive:true,force:true,maxRetries:4,retryDelay:300})
 }
}
main().catch(e=>{console.error(e.message);process.exitCode=1})
