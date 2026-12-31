<script setup lang="ts">
import {computed, onMounted, onBeforeUnmount, reactive, ref, watch} from 'vue'
import {NButton,NInput,NInputNumber,NSelect,NSwitch,NCheckbox,NProgress} from 'naive-ui'
import {ArrowRight,CheckCircle2,Database,LockKeyhole,RefreshCw,ShieldCheck} from '@lucide/vue'
import {api,preview} from './core'

const props=defineProps<{setup?:boolean}>()
type Engine='mysql'|'mariadb'|'postgresql'
type Address={driver:Engine|'demo';host:string;port:number;database:string;tls:boolean;managed:boolean}
type Plan={tables:number;rows:number;members:number;legacy_members:number}
type Transfer={id:string;stage:string;tables:number;rows:number;processed:number;completed:number;error?:string}
type Result={demo:boolean;current:Address;job?:Transfer;transport?:{state:'tls'|'plain'|'unknown';version?:string;cipher?:string}}
const engines={mysql:'MySQL',mariadb:'MariaDB',postgresql:'PostgreSQL',demo:'SQLite · 临时演示'}
const choices=(['mysql','mariadb','postgresql'] as Engine[]).map(value=>({value,label:engines[value]}))
const stageNames:Record<string,string>={waiting:'等待当前操作完成',schema:'建立目标表和索引',copy:'正在复制数据',source:'复核源库变更',verify:'核对目标内容',activate:'保存新连接',done:'已完成迁移',failed:'迁移未完成'}
const state=ref<Result>()
const page=ref<'overview'|'connect'|'confirm'|'job'|'installed'>(props.setup?'connect':'overview')
const target=reactive({driver:'mysql' as Engine,host:'127.0.0.1',port:3306 as number|null,database:'',username:'',password:'',tls:false})
const plain=ref(false),busy=ref(false),checked=ref(false),error=ref(''),notice=ref('')
const admin=reactive({user:'',email:'',password:'',confirm:''})
const confirmName=ref(''),ticket=ref(''),plan=ref<Plan>(),job=ref<Transfer>(),expires=ref(0)
const destination=ref('/#home')
const token=props.setup?location.hash.slice(1):''
if(props.setup&&token)history.replaceState(null,'','/setup')
const usableToken=/^[a-f0-9]{64}$/.test(token)
const local=computed(()=>['127.0.0.1','localhost','::1','[::1]'].includes(target.host.trim().toLowerCase()))
const explainPlain=computed(()=>!target.tls&&!local.value)
const canSend=computed(()=>!!target.host.trim()&&!!target.port&&!!target.database.trim()&&!!target.username.trim()&&!!target.password&&(!explainPlain.value||plain.value)&&(props.setup||!!admin.password))
const address=computed(()=>engines[target.driver]+' · '+target.host+':'+target.port+' / '+target.database)
const finished=computed(()=>['done','failed'].includes(job.value?.stage||''))
const progress=computed(()=>{
 const j=job.value
 if(!j)return 0
 if(j.stage==='done')return 100
 const index=['copy','source','verify','activate'].indexOf(j.stage)
 if(index<0)return 0
 return Math.min(99,Math.round(100*(index+j.completed/Math.max(1,j.tables))/3))
})
const retries=ref(0)
let active=true,timer:number|undefined
onBeforeUnmount(()=>{active=false;window.clearTimeout(timer);cleanSecrets()})
function cleanSecrets(){
 target.password=admin.password=admin.confirm=confirmName.value=ticket.value=''
 plain.value=false
}
function clear(){error.value=notice.value=''}
function goBack(){
 clear()
 if(page.value==='confirm'){page.value='connect';ticket.value=confirmName.value='';return}
 cleanSecrets();page.value='overview';void refresh()
}
function begin(){
 clear();cleanSecrets()
 const engine=state.value?.current.driver
 target.driver=engine&&engine!=='demo'?engine:'mysql'
 target.database=target.username='';target.host='127.0.0.1';target.tls=false;page.value='connect'
}
watch(()=>target.driver,(driver,old)=>{
 if(target.port===null||target.port===(old==='postgresql'?5432:3306))target.port=driver==='postgresql'?5432:3306
})
watch(()=>target.host,()=>{plain.value=false;if(!local.value)target.tls=true})
watch(target,()=>{checked.value=false;clear()},{flush:'sync'})
async function refresh(){
 if(preview){state.value={demo:true,current:{driver:'demo',host:'',database:'',port:0,tls:false,managed:false}};return}
 try{state.value=await api<Result>('database');if(state.value.job)job.value=state.value.job}
 catch(e){error.value=(e as Error).message}
}
onMounted(()=>{if(!props.setup)void refresh()})
async function request(action:'test'|'preview'|'migrate'|'install'){
 if(busy.value||!canSend.value||state.value?.demo)return
 clear()
 if(action==='install'&&(!admin.user.trim()||!admin.password||admin.password!==admin.confirm)){error.value='请核对管理员账号和两次填写的密码。';return}
 if(action==='migrate'&&(!ticket.value||expires.value*1000<=Date.now())){error.value='预检已过期，请返回重新预检。';return}
 busy.value=true
 try{
  const input:Record<string,unknown>={action,target:{...target,host:target.host.trim(),database:target.database.trim()},allow_plain:plain.value}
  if(props.setup){
   input.token=token
   if(action==='install')Object.assign(input,{admin_user:admin.user.trim(),admin_password:admin.password,admin_confirm:admin.confirm,admin_email:admin.email.trim()})
  }else{
   input.current_password=admin.password
   if(action==='migrate')Object.assign(input,{ticket:ticket.value,confirm_database:confirmName.value})
  }
  const result=await api(props.setup?'setup':'database',input)
  if(!active)return
  if(action==='test'){
   checked.value=result.empty
   notice.value=result.empty?'连接成功，目标库为空。':'连接成功，目标库已有内容。请选择独立空库。'
   if(props.setup&&result.empty)page.value='confirm'
  }else if(action==='preview'){
   plan.value=result.plan;ticket.value=result.ticket;expires.value=result.expires;page.value='confirm'
  }else if(action==='migrate'){
   job.value=result;retries.value=0;page.value='job';cleanSecrets();void poll()
  }else{
   const url=new URL(result.url,location.origin)
   if(!['http:','https:'].includes(url.protocol)||url.username||url.password||url.hash!=='#home')throw Error('请打开已配置的站点入口。')
   destination.value=url.href;cleanSecrets();page.value='installed'
  }
 }catch(e){error.value=(e as Error).message}
 finally{busy.value=false}
}
async function poll(){
 if(!active||!job.value||finished.value)return
 try{
  job.value=await api<Transfer>('database/progress?job='+encodeURIComponent(job.value.id))
  retries.value=0;error.value=''
  if(finished.value){await refresh();return}
 }catch{
   if(++retries.value>=20){error.value='无法读取迁移进度，请重新登录后查看当前连接。';return}
   error.value='等待重新连接。请勿重复发起迁移。'
 }
 if(active)timer=window.setTimeout(poll,1400)
}
</script>

<template>
 <section class="db" :aria-busy="busy">
  <div v-if="setup&&!usableToken" class="db-stack"><h2>从本机启动安装</h2><small>请使用启动程序在控制台打印的一次性安装地址。</small></div>
  <template v-else-if="page==='overview'">
   <template v-if="state">
    <div class="db-line"><div class="db-title"><Database/><strong>{{engines[state.current.driver]}}</strong></div>
     <n-button :disabled="state.demo" @click="begin">迁移数据库</n-button>
    </div>
    <small v-if="state.demo">演示版使用临时数据。请在正式站点管理业务数据库。</small>
    <template v-else>
     <dl class="db-grid">
      <dt>数据库</dt><dd>{{state.current.database}}</dd>
      <dt>服务器</dt><dd>{{state.current.host||'本地连接'}}{{state.current.port?':'+state.current.port:''}}</dd>
      <dt>连接配置</dt><dd>{{state.current.managed?'本机加密配置':'服务环境变量'}}</dd>
      <dt>加密配置</dt><dd>{{state.current.tls?'已配置 TLS':'未配置 TLS'}}</dd>
      <dt>当前会话</dt><dd class="db-transport" :class="{danger:state.current.tls&&state.transport?.state!=='tls'}">
       {{state.transport?.state==='tls'?state.transport.version:state.transport?.state==='plain'?'未使用 TLS':'未能核实加密状态'}}
      </dd>
      <template v-if="state.transport?.state==='tls'"><dt>密码套件</dt><dd class="db-cipher" translate="no">{{state.transport.cipher}}</dd></template>
     </dl>
     <small v-if="job&&finished" :class="{danger:job.stage==='failed'}">{{job.error||'上次迁移已完成。原库仍保留。'}}</small>
    </template>
    <div class="db-help"><h3>迁移范围</h3><small>账号和权限、求戳信、明信片、合寄记录、图片、加密设置及对话历史。邮局名录继续使用原来的 SQLite 文件。</small></div>
    <small>支持 MySQL、MariaDB 和 PostgreSQL。迁移前请备份并停止其他写入。系统只向空库复制，校验成功后切换，原库保留。</small>
   </template>
   <small v-else-if="!error">正在读取数据库配置…</small>
  </template>
  <form v-else-if="page==='connect'" class="db-stack" @submit.prevent="request(setup?'test':'preview')">
   <div class="db-line"><h2>{{setup?'连接业务数据库':'选择目标库'}}</h2><small>1 / 2</small></div>
   <small>请先创建独立空库，使用具有建表、索引和读写权限的账号。</small>
   <label>数据库类型<n-select v-model:value="target.driver" :options="choices" :disabled="busy" aria-label="数据库类型"/></label>
   <div class="db-host">
    <label>主机<n-input v-model:value="target.host" :disabled="busy" placeholder="IP 或域名" :input-props="{'aria-label':'数据库主机',autocapitalize:'off'}"/></label>
    <label>端口<n-input-number v-model:value="target.port" :disabled="busy" :show-button="false" :min="1" :max="65535" :precision="0"/></label>
   </div>
   <label>数据库名<n-input v-model:value="target.database" :disabled="busy" placeholder="例如 postrace" :input-props="{'aria-label':'数据库名',autocapitalize:'off'}"/></label>
   <div class="db-pair">
    <label>数据库用户名<n-input v-model:value="target.username" :disabled="busy" autocomplete="off" :input-props="{'aria-label':'数据库用户名',autocapitalize:'off'}"/></label>
    <label>数据库密码<n-input type="password" v-model:value="target.password" :disabled="busy" autocomplete="new-password" :input-props="{'aria-label':'数据库密码'}"/></label>
   </div>
   <div class="db-line"><div class="db-title"><LockKeyhole/>使用 TLS 验证服务器</div><n-switch v-model:value="target.tls" :disabled="busy" aria-label="数据库 TLS"/></div>
   <n-checkbox v-if="explainPlain" v-model:checked="plain" :disabled="busy">我确认此连接未加密，传输数据可能被读取。</n-checkbox>
   <label v-if="!setup" class="db-help">当前站点管理员密码<n-input v-model:value="admin.password" :disabled="busy" type="password" autocomplete="current-password" :input-props="{'aria-label':'当前站点管理员密码'}"/></label>
   <small role="status" v-if="notice" :class="{verified:checked}">{{notice}}</small>
   <div class="actions">
    <n-button v-if="!setup" :disabled="busy" @click="goBack">取消</n-button>
    <span class="spacer"/>
    <n-button v-if="!setup" :disabled="!canSend||busy" @click="request('test')">测试连接</n-button>
    <n-button attr-type="submit" type="primary" :disabled="!canSend" :loading="busy">{{setup?'测试并继续':'迁移预检'}}<ArrowRight/></n-button>
   </div>
  </form>
  <form v-else-if="page==='confirm'" class="db-stack" @submit.prevent="request(setup?'install':'migrate')">
   <div class="db-line"><h2>{{setup?'创建管理员':'确认迁移'}}</h2><small>2 / 2</small></div>
   <div class="db-title destination"><ShieldCheck/><span>{{address}}</span></div>
   <template v-if="setup">
    <label>管理员账号<n-input v-model:value="admin.user" :disabled="busy" autocomplete="username" :input-props="{'aria-label':'管理员账号'}"/></label>
    <label>管理员邮箱（选填）<n-input v-model:value="admin.email" :disabled="busy" autocomplete="email" placeholder="用于验证和找回密码"/></label>
    <label>管理员密码<n-input v-model:value="admin.password" :disabled="busy" type="password" autocomplete="new-password" placeholder="至少 8 位，包含两种字符类型" :input-props="{'aria-label':'管理员密码'}"/></label>
    <label>确认密码<n-input v-model:value="admin.confirm" :disabled="busy" type="password" autocomplete="new-password" :input-props="{'aria-label':'确认密码'}"/></label>
   </template>
   <template v-else-if="plan">
    <dl class="db-grid"><dt>业务表</dt><dd>{{plan.tables}} 张</dd><dt>预计记录</dt><dd>{{plan.rows.toLocaleString()}} 行</dd><dt>独立成员</dt><dd>{{plan.members}} 个</dd></dl>
    <small v-if="plan.legacy_members">其中 {{plan.legacy_members}} 个独立成员库将转成同库隔离表，账号与权限保留。</small>
    <small>请确认已有备份并暂停其他实例和定时写入。复制时本站会临时暂停业务请求，校验失败仍使用原库。预检 10 分钟内有效。</small>
    <label>输入目标库名 {{target.database.trim()}} 确认<n-input v-model:value="confirmName" :disabled="busy" autocomplete="off" :input-props="{'aria-label':'确认目标库名'}"/></label>
   </template>
   <div class="actions"><n-button :disabled="busy" @click="goBack">上一步</n-button><span class="spacer"/><n-button type="primary" attr-type="submit" :loading="busy" :disabled="setup?!admin.user||!admin.password||!admin.confirm:confirmName!==target.database.trim()">{{setup?'完成安装':'复制并切换'}}</n-button></div>
  </form>
  <section class="db-stack" v-else-if="page==='job'&&job">
   <div class="db-title"><CheckCircle2 v-if="job.stage==='done'"/><RefreshCw v-else-if="!finished" class="rotating"/><h2>{{stageNames[job.stage]}}</h2></div>
   <n-progress v-if="job.stage!=='failed'" type="line" :percentage="progress" :show-indicator="false" :color="'var(--blue)'"/>
   <small v-if="job.error" class="danger">{{job.error}}</small>
   <small v-else>{{job.completed}} / {{job.tables}} 张表 · 已处理 {{job.processed.toLocaleString()}} 行</small>
   <small>{{finished?(job.stage==='done'?'已切换到新库。请核对记录，保留原库备份。':'原连接保持不变，请核对目标库后重试。'):'迁移在服务器执行。期间请勿重复提交或重启服务。'}}</small>
   <n-button v-if="!finished&&retries>=20" @click="retries=0;poll()">重新读取进度</n-button>
   <n-button v-if="finished" @click="goBack">查看当前连接</n-button>
  </section>
  <section class="db-stack" v-else-if="page==='installed'">
   <div class="db-title"><CheckCircle2/><h2>安装完成</h2></div>
   <small>服务正在启动。请使用刚设置的管理员账号登录。</small>
   <n-button tag="a" :href="destination" type="primary">前往登录</n-button>
  </section>
  <p v-if="error" role="alert" class="danger">{{error}}</p>
 </section>
</template>
<style scoped>
.db,.db-stack,.db-help,.db label{min-width:0;display:grid;gap:17px}
.db{line-height:1.65;overflow-wrap:anywhere}.db label,.db-help{gap:8px}.db label{font-size:13px;color:var(--sub);font-weight:550}
.db-line,.db-title,.actions{display:flex;align-items:center;gap:10px;flex-wrap:wrap}.db-line{justify-content:space-between}
.db-title strong{font-size:18px}.db-title svg,.verified{color:var(--blue)}.destination{background:var(--soft);padding:12px 14px;border-radius:9px;flex-wrap:nowrap}
.db-help{padding-top:16px;border-top:1px solid var(--line)}.db-help small{display:block}.db-grid{display:grid;grid-template-columns:minmax(5em,auto) minmax(0,1fr);gap:10px 24px;margin:0}
.db-grid dt{font-size:13px;color:var(--muted)}.db-grid dd{margin:0;overflow-wrap:anywhere}
.db-host,.db-pair{display:grid;grid-template-columns:minmax(0,1fr) 110px;gap:14px}
.db-pair{grid-template-columns:repeat(2,minmax(0,1fr))}
.actions :deep(.lucide){width:15px;height:15px;margin-left:6px}.rotating{animation:db-spin 1s linear infinite}
@keyframes db-spin{to{transform:rotate(360deg)}}
@media(max-width:520px){.db-pair{grid-template-columns:1fr}.db-host{grid-template-columns:minmax(0,1fr) 86px}.db .actions{gap:7px}.db .actions :deep(.n-button){padding:0 11px}.db .actions .spacer{display:none}.actions{justify-content:flex-end}}
@media(prefers-reduced-motion:reduce){.rotating{animation:none}}
</style>
