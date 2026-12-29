// 对已打包文件做脱机验收。只使用临时签名密钥，不向网站或更新服务发送请求。
const assert=require('node:assert/strict')
const fs=require('node:fs'), path=require('node:path'), os=require('node:os')
const crypto=require('node:crypto')
const {execFileSync}=require('node:child_process')
const base=path.resolve(__dirname,'..')
const root=path.resolve(process.argv[2]||path.join(base,'release','V.0.1.88.beta'))
const version=path.basename(root)
const sourceText=fs.readFileSync(path.join(base,'server/internal/hota/manifest.go'),'utf8')
const wireVersion=sourceText.match(/\bVersion\s*=\s*"([0-9a-z.-]+)"/)[1]
assert.equal(version,'V.'+wireVersion)
const edition=fs.readFileSync(path.join(base,'server/internal/hota/edition.go'),'utf8').match(/const Edition = "(community|personal)"/)?.[1]
assert(edition&&/^(0|[1-9]\d{0,6})(?:\.(0|[1-9]\d{0,6})){2}\.(beta|release)$/.test(wireVersion),'发行版与版本号')
const tag='postmark-'+edition+'-'+version+'-'
const channel=wireVersion.endsWith('.beta')?'beta':'release'
const sha=data=>crypto.createHash('sha256').update(data).digest('hex')
const run=(exe,args,options={})=>execFileSync(exe,args,{windowsHide:true,encoding:'utf8',maxBuffer:8<<20,...options})
const scratch=fs.mkdtempSync(path.join(fs.realpathSync(os.tmpdir()),'postmark-verify-'))
const keyDir=path.join(scratch,'keys')
const output=path.join(scratch,'sign')
const archives=fs.readFileSync(path.join(root,'SHA256SUMS.txt'),'utf8').trim().split(/\r?\n/)
const expected=new Set([tag+'source.zip',tag+'windows-x64.zip',tag+'linux-x64.tar.gz'])
try{
 const managedRelease=archives.length===6
 if(managedRelease)for(const file of ['hota-linux-amd64.zip','hota-windows-amd64.zip','builds.json'])expected.add(tag+file)
 assert.equal(archives.length,expected.size)
 for(const line of archives){
  const [hash,name]=line.split('  ')
  assert(expected.delete(name),'未知文件或重复文件 '+name)
  const full=path.join(root,name)
  assert.equal(sha(fs.readFileSync(full)),hash,'发行包摘要')
  if(name.includes('-hota-')||name===tag+'builds.json')continue
  const members=run('tar',['-tf',full]).trim().split(/\r?\n/)
  const prefix=name.replace(/\.(?:zip|tar\.gz)$/,'')+'/'
  assert(members.every(f=>f.startsWith(prefix)&&!f.includes('..')&&!f.includes('\\')&&!/(?:\.pem|\.key|\.pub|\.ppk|\.pfx|\.env|\.sqlite|\.log|\/node_modules\/|\/\.git\/|\/uploads\/)/i.test(f)),'归档白名单')
  run('tar',['-xf',full,'-C',scratch])
  const src=path.join(scratch,prefix)
  const app=prefix.endsWith('source/')?path.join(src,'next'):src
  assert(fs.existsSync(path.join(app,'HOTA.md'))&&fs.existsSync(path.join(app,'DATABASE.md')),'发行说明')
  if(src!==app){
   for(const rel of ['server/postgres.sql','server/db_control.go','tests/database.cjs','web/src/DatabasePanel.vue','server/internal/hota/edition.go','server/internal/hota/publisher.go','server/internal/hota/manifest.go','server/cmd/hota/main.go','web/public/assets/apple-touch-icon.png','web/src/Updates.vue','tests/home-screen.cjs']){
    assert.deepEqual(fs.readFileSync(path.join(app,rel)),fs.readFileSync(path.join(base,rel)),rel)
   }
  }else{
   const ext=name.endsWith('.zip')?'.exe':''
   for(const exe of ['postmark','postmark-hota','postmark-migrate'])assert(fs.statSync(path.join(app,exe+ext)).size>1000000)
   const html=fs.readFileSync(path.join(app,'web/index.html'),'utf8')
   for(const match of html.matchAll(/(?:src|href)="\/(assets\/[^"]+)"/g))assert(fs.statSync(path.join(app,'web',match[1])).size>0,match[1])
   assert(html.includes('/manifest.webmanifest'))
   const osName=ext?'windows':'linux'
   const exe=fs.readFileSync(path.join(app,'postmark'+ext))
   assert(exe.includes('postmark-ledger-hota-v1/'+edition+'/'+wireVersion+'/'+osName+'-amd64/end'))
   const publisher=fs.readFileSync(path.join(base,'server/internal/hota/publisher.go'),'utf8').replaceAll('\r','').match(/-----BEGIN PUBLIC KEY-----[\s\S]+?-----END PUBLIC KEY-----/)[0]
   assert.equal(sha(crypto.createPublicKey(publisher).export({type:'spki',format:'der'})),'09effbdba82153041f5e333d0b80aadb478579b94cb8ec6e7bc561afcfa119a7')
   assert(exe.includes(publisher),'程序应包含本产品的社区版公钥')
   assert.equal(exe.subarray(0,ext?2:4).toString('hex'),ext?'4d5a':'7f454c46')
   if(!ext)for(const file of ['postmark','postmark-hota','postmark-migrate'])fs.chmodSync(path.join(app,file),0o700)
  }
  console.log('归档完整',name,members.length)
 }
 const current=process.platform==='win32'?'windows':'linux'
 const pub=path.join(scratch,tag+current+'-x64','postmark-hota'+(current==='windows'?'.exe':''))
 run(pub,['keys',keyDir])
 const key=path.join(keyDir,'publisher.pem'),publicKey=fs.readFileSync(path.join(keyDir,'hota-publisher.pub'))
 assert.throws(()=>run(pub,['keys',keyDir],{stdio:'pipe'}),'不能覆盖签名密钥')
 for(const platform of ['linux','windows']){
  const target=platform+'-amd64',source=path.join(scratch,tag+platform+'-x64')
  const managed=path.join(scratch,'manage-'+platform)
  run(pub,['prepare',managed,source,target])
  const expected=JSON.parse(fs.readFileSync(path.join(managed,'build.json')))
  assert.equal(expected.release_name,version)
  assert.equal(expected.sha256,sha(fs.readFileSync(path.join(managed,'package.zip'))))
  if(managedRelease){
   const index=JSON.parse(fs.readFileSync(path.join(root,tag+'builds.json')))
   assert.equal(index.length,2)
   const stored=index.find(entry=>entry.platform===target)
   assert.equal(stored.file,tag+'hota-'+target+'.zip')
   for(const k of ['sha256','program_sha256','app','domain','edition','version','platform','channel','bytes','notes'])assert.equal(stored[k],expected[k],'发行包与更新中心记录一致 '+k)
   assert.equal(sha(fs.readFileSync(path.join(root,stored.file))),expected.sha256)
  }
  assert.equal(expected.program_sha256,sha(fs.readFileSync(path.join(source,platform==='windows'?'postmark.exe':'postmark'))))
  const spec=JSON.parse(fs.readFileSync(path.join(managed,'spec.json')))
  assert.deepEqual(Object.keys(spec).sort(),['app','channel','domain','edition','notes','platform','version'])
  for(const field of Object.keys(spec))assert.equal(spec[field],expected[field])
  assert(!fs.existsSync(path.join(managed,'latest.json')))
  assert.throws(()=>run(pub,['prepare',managed,source,target],{stdio:'pipe'}))
  const args=['pack',channel,wireVersion,'-',key,output,source,target]
  run(pub,args)
  const feed=path.join(output,'postmark-ledger','v1',edition,channel,target)
  assert.equal(fs.readdirSync(feed).length,2)
  const wire=fs.readFileSync(path.join(feed,'latest.json'))
  assert(wire.length<=65536)
  const signed=JSON.parse(wire)
  assert.deepEqual(Object.keys(signed).sort(),['payload','signature'])
  const payload=Buffer.from(signed.payload,'base64')
  const signature=Buffer.from(signed.signature,'base64')
  assert.equal(payload.toString('base64'),signed.payload)
  assert.equal(signature.toString('base64'),signed.signature)
  assert(crypto.verify('sha256',payload,{key:publicKey,padding:crypto.constants.RSA_PKCS1_PADDING},signature))
  const m=JSON.parse(payload)
  assert.deepEqual([m.format,m.app,m.domain,m.edition,m.platform,m.channel,m.version],[1,'postmark-ledger','otahelp.npcteam.com',edition,target,channel,wireVersion])
  assert(m.expires>m.published&&m.notes.length>0&&!('build' in m)&&!('minimum_build' in m))
  const archive=path.join(feed,m.sha256+'.zip')
  const body=fs.readFileSync(archive)
  assert.equal(body.length,m.bytes)
  assert.equal(sha(body),m.sha256)
  const list=run('tar',['-tf',archive]).trim().split(/\r?\n/)
  assert(list.length>5&&list.every(f=>/^postmark(?:\.exe)?$|^web\/(?:index\.html|assets\/[^/]+)$/.test(f)))
  const wrong=args.slice();wrong[7]=platform==='windows'?'linux-amd64':'windows-amd64';wrong[5]=path.join(scratch,'wrong')
  assert.throws(()=>run(pub,wrong,{stdio:'pipe'}),'拒绝错误平台')
  console.log('HOTA 单清单、平台及签名通过',edition,target,m.version,m.bytes,'bytes')
 }
}finally{
 const safe=fs.realpathSync(scratch)
 assert.equal(path.dirname(safe),fs.realpathSync(os.tmpdir()))
 assert(path.basename(safe).startsWith('postmark-verify-'))
 fs.rmSync(safe,{recursive:true,force:true,maxRetries:4,retryDelay:200})
}
