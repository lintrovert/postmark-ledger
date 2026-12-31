import {readFileSync,writeFileSync,existsSync,mkdirSync,readdirSync,copyFileSync,statSync} from 'node:fs'
import {createHash} from 'node:crypto'
import {execFileSync} from 'node:child_process'
import path from 'node:path'
import {fileURLToPath} from 'node:url'
import {gunzipSync} from 'node:zlib'
const base=path.resolve(path.dirname(fileURLToPath(import.meta.url)),'..')
const root=path.dirname(base)
const meta=name=>readFileSync(path.join(base,'server/internal/hota',name+'.go'),'utf8')
const wireVersion=meta('manifest').match(/\bVersion\s*=\s*"([0-9a-z.-]+)"/)?.[1]
if(!/^(?:0|[1-9]\d{0,6})(?:\.(?:0|[1-9]\d{0,6})){2}\.(?:beta|release)$/.test(wireVersion))throw Error('版本须为三段数字和 beta 或 release 通道')
const version='V.'+wireVersion
const edition=meta('edition').match(/\bEdition\s*=\s*"(community|private)"/)?.[1]
if(!version||!wireVersion||!edition)throw Error('缺少发行版本或程序标识')
const release=path.join(base,'release',version)
const bin=process.env.LEDGER_BIN_DIR
if(!bin)throw Error('请设置 LEDGER_BIN_DIR，指向包含 windows 和 linux 两个二进制目录的路径。')
if(existsSync(release))throw Error('交付目录已存在，为防止覆盖，请先另存现有版本。')
const make=p=>mkdirSync(p,{recursive:true})
function copy(src,dst){
 make(path.dirname(dst))
 if(!statSync(src).isFile())throw Error('缺少文件 '+path.basename(src))
 copyFileSync(src,dst)
}
function pick(dir,inside,pattern){
 for(const f of readdirSync(dir,{withFileTypes:true})){
  if(f.isSymbolicLink())throw Error('发布路径中不允许符号链接')
  if(f.isFile()&&pattern.test(f.name))copy(path.join(dir,f.name),path.join(inside,f.name))
 }
}
function sha(file){return createHash('sha256').update(readFileSync(file)).digest('hex')}
const seedPath=path.join(root,'database/postal-offices.ndjson.gz')
const seed=existsSync(seedPath)?readFileSync(seedPath):execFileSync('git',['show','main:database/postal-offices.ndjson.gz'],{cwd:root,maxBuffer:8000000})
if(gunzipSync(seed).toString().trim().split('\n').length!==54653)throw Error('网点名录源不完整')
const notices=[]
function license(name,dir){
 if(!existsSync(dir))return
 const f=readdirSync(dir).find(f=>/^(license|licence|copying|ofl)(\.txt|\.md)?$/i.test(f))
 if(!f||!statSync(path.join(dir,f)).isFile())return
 const content=readFileSync(path.join(dir,f),'utf8').trim()
 if(content.length>10)notices.push([name,content].join('\n\n'))
}
const lock=JSON.parse(readFileSync(path.join(base,'web/package-lock.json')))
for(const [key,info] of Object.entries(lock.packages)){
 if(!key||info.dev)continue
 license(key.replace(/^node_modules\//,'')+' '+info.version,path.join(base,'web',key))
}
const go=(args)=>execFileSync('go',args,{cwd:path.join(base,'server'),encoding:'utf8'})
license('Go',go(['env','GOROOT']).trim())
for(const line of new Set(go(['list','-deps','-f','{{if .Module}}{{.Module.Path}}|{{.Module.Dir}}{{end}}','.']).trim().split('\n'))){
 const [name,dir]=line.trim().split('|')
 if(dir)license(name,dir)
}
const hashes=[]
for(const platform of ['windows','linux','source']){
 const tag='postmark-'+edition+'-'+version+'-'+platform+(platform==='source'?'':'-x64')
 const dir=path.join(release,tag)
 const app=platform==='source'?path.join(dir,'next'):dir
 make(app)
 const dbDir=path.join(dir,'database')
 pick(path.join(root,'database'),dbDir,/^[a-z-]+\.sql$/)
 writeFileSync(path.join(dbDir,'postal-offices.ndjson.gz'),seed)
 copy(path.join(base,'README.md'),path.join(app,'README.md'))
 copy(path.join(base,'TESTS.md'),path.join(app,'TESTS.md'))
 copy(path.join(base,'HOTA.md'),path.join(app,'HOTA.md'))
 copy(path.join(base,'DATABASE.md'),path.join(app,'DATABASE.md'))
 copy(path.join(base,'TODO.md'),path.join(app,'TODO.md'))
 for(const name of ['server','ops'])copy(path.join(base,name,'README.md'),path.join(app,name,'README.md'))
 writeFileSync(path.join(dir,'THIRD-PARTY-NOTICES.txt'),notices.join('\n\n---------------\n\n')+'\n')
 if(platform==='source'){
  for(const [sub,pattern] of [
   ['server',/^(?:[\w-]+\.go|go\.(mod|sum)|model_catalog\.json|visit_places\.json|(?:settings|postgres)\.sql|nginx\.conf\.example)$/],
   ['ops',/^(?:migrate(?:_test)?\.go|\.gitignore)$/],
   ['web',/^(?:package(?:-lock)?\.json|tsconfig\.json|index\.html|vite\.config\.ts|\.gitignore)$/],
   ['web/src',/^[A-Za-z0-9_-]+\.(?:ts|css|vue)$/],
   ['tests',/^[\w-]+\.cjs$/],['scripts',/^(?:start-demo\.cmd|(?:package|prepare-updates)\.mjs)$/]
  ])pick(path.join(base,sub),path.join(app,sub),pattern)
  pick(path.join(base,'server/cmd/hota'),path.join(app,'server/cmd/hota'),/^[\w-]+\.go$/)
  pick(path.join(base,'server/internal/hota'),path.join(app,'server/internal/hota'),/^[\w-]+\.go$/)
  pick(path.join(base,'web/public/assets'),path.join(app,'web/public/assets'),/^(?:apple-touch-icon|postmark-(?:192|512))\.png$/)
  const art=path.join(base,'web/src/landmarks')
  if(existsSync(art))pick(art,path.join(app,'web/src/landmarks'),/^\d{6}_[^/]+\.(?:jpg|jpeg|webp|png)$/i)
  copy(path.join(base,'.gitignore'),path.join(app,'.gitignore'))
  writeFileSync(path.join(dir,'README.md'),'# 求戳信独立版源码\n\n[项目说明](next/README.md) · [配置与安装](next/server/README.md) · [迁移](next/ops/README.md) · [测试](next/TESTS.md) · [在线更新](next/HOTA.md)\n')
 }else{
  const ext=platform==='windows'?'.exe':''
  const service=path.join(bin,platform,'postmark'+ext)
  if(!readFileSync(service).includes('postmark-ledger-hota-v1/'+edition+'/'+wireVersion+'/'+platform+'-amd64/end'))throw Error('发行版与程序不匹配 '+platform)
  for(const name of ['postmark','postmark-migrate','postmark-hota'])copy(path.join(bin,platform,name+ext),path.join(dir,name+ext))
  if(platform==='windows')writeFileSync(path.join(dir,'start-demo.cmd'),readFileSync(path.join(base,'scripts/start-demo.cmd'),'utf8').replace(/\r?\n/g,'\r\n'))
  for(const n of ['settings.sql','nginx.conf.example'])copy(path.join(base,'server',n),path.join(dir,n))
  copy(path.join(base,'web/dist/index.html'),path.join(dir,'web/index.html'))
  pick(path.join(base,'web/dist/assets'),path.join(dir,'web/assets'),/^[\p{L}\p{N}_.-]+\.(js|css|woff2|jpg|jpeg|webp|png)$/iu)
 }
 const zip=path.join(release,tag+(platform==='linux'?'.tar.gz':'.zip'))
 // 使用相对路径，避免 tar 无法识别盘符或中文目录。
 execFileSync('tar',['-a','-cf',path.basename(zip),tag],{cwd:release})
 const files=execFileSync('tar',['-tf',path.basename(zip)],{cwd:release,encoding:'utf8'}).trim().split('\n').map(x=>x.trim())
 if(files.some(f=>!f.startsWith(tag+'/')||f.includes('..')||/(?:node_modules|\.env|\.key|\.pem|\.ppk|config\.php|\.sqlite|\.log$|\.git\/)/i.test(f)))throw Error('发布清单不符合预期')
 console.log(tag,files.length,'entries,',statSync(zip).size,'bytes')
 hashes.push(sha(zip)+'  '+path.basename(zip))
}
writeFileSync(path.join(release,'SHA256SUMS.txt'),hashes.join('\n')+'\n')
console.log('第三方声明',notices.length)
