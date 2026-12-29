// 在已有发行目录生成更新中心可直接上传的两个 ZIP，构建记录不充当签名清单。
import {readFileSync,writeFileSync,existsSync,copyFileSync,constants,mkdirSync} from 'node:fs'
import path from 'node:path'
import {fileURLToPath} from 'node:url'
import {execFileSync} from 'node:child_process'
import {createHash} from 'node:crypto'
const app=path.resolve(path.dirname(fileURLToPath(import.meta.url)),'..')
const moduleText=n=>readFileSync(path.join(app,'server/internal/hota',n+'.go'),'utf8')
const wireVersion=moduleText('manifest').match(/\bVersion\s*=\s*"([0-9a-z.-]+)"/)[1]
if(!/^(?:0|[1-9]\d{0,6})(?:\.(?:0|[1-9]\d{0,6})){2}\.(?:beta|release)$/.test(wireVersion))throw Error('版本须为三段数字和 beta 或 release 通道')
const version='V.'+wireVersion
const edition=moduleText('edition').match(/const Edition = "(community|personal)"/)[1]
const tag='postmark-'+edition+'-'+version+'-'
const root=path.join(app,'release',version)
const records=[]
const filename=path.join(root,'SHA256SUMS.txt')
const hashes=readFileSync(filename,'utf8').trim().split(/\r?\n/)
if(hashes.length!==3||!hashes.every(h=>h.split('  ')[1].startsWith(tag)))throw Error('需要本发行版刚生成的完整安装包和校验文件')
const windows=process.platform==='win32'
const tool=path.join(root,tag+(windows?'windows':'linux')+'-x64','postmark-hota'+(windows?'.exe':''))
const out=path.join(root,'managed')
if(existsSync(out))throw Error('更新包目录已存在，请不要覆盖')
mkdirSync(out,{mode:0o700})
const sha=f=>createHash('sha256').update(readFileSync(f)).digest('hex')
for(const p of ['linux','windows']){
 const folder=path.join(out,p+'-amd64')
 execFileSync(tool,['prepare',folder,path.join(root,tag+p+'-x64'),p+'-amd64'],{windowsHide:true})
 const proof=JSON.parse(readFileSync(path.join(folder,'build.json')))
 const spec=JSON.parse(readFileSync(path.join(folder,'spec.json')))
 const fields=['app','domain','edition','channel','version','platform','notes']
 if(Object.keys(spec).length!==fields.length||fields.some(k=>spec[k]!==proof[k])||!wireVersion.endsWith('.'+spec.channel))throw Error('未签名规格与制包记录不同')
 const name=tag+'hota-'+p+'-amd64.zip'
 const zip=path.join(root,name)
 copyFileSync(path.join(folder,'package.zip'),zip,constants.COPYFILE_EXCL)
 if(sha(zip)!==proof.sha256||proof.version!==wireVersion||proof.release_name!==version||proof.edition!==edition||proof.platform!==p+'-amd64')throw Error('更新包核对失败')
 records.push({...proof,file:name})
 hashes.push(proof.sha256+'  '+name)
}
const stamp=tag+'builds.json'
writeFileSync(path.join(root,stamp),JSON.stringify(records,null,2)+'\n',{flag:'wx',mode:0o600})
hashes.push(sha(path.join(root,stamp))+'  '+stamp)
writeFileSync(filename,hashes.join('\n')+'\n')
console.log('已核对两个平台的更新包及独立构建记录。')
