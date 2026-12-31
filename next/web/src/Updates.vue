<script setup lang="ts">
import {computed,onBeforeUnmount,onMounted,ref,watch} from 'vue'
import {NButton,NInput,NModal,NSwitch,NCheckbox} from 'naive-ui'
import {CheckCircle2,RefreshCw,ShieldCheck,Download,ChevronDown,Copy,Link2} from '@lucide/vue'
import ChoiceStrip from './ChoiceStrip.vue'
import {api,flash,preview} from './core'
import {displayVersion,displayTime,refreshNews,news,type UpdateState} from './releases'

const status=ref<UpdateState>(),channel=ref(0),strategy=ref(0),acceptPush=ref(false),consent=ref(false)
const policies=['manual','notify','auto'] as const
const policy=computed(()=>policies[strategy.value]||'manual')
const policyLabel=['手动检查','定期提醒','自动更新']
const pushURL=computed(()=>new URL(status.value?.push_url||'/api/hota/push',location.origin).href)
async function copyAddress(){
 try{await navigator.clipboard.writeText(pushURL.value);flash('推送地址已复制。')}
 catch{problem.value='无法自动复制，请选中推送地址手动复制。'}
}
const pending=ref(false),problem=ref(''),password=ref(''),formError=ref(''),dialog=ref<''|'install'|'settings'|'pair'>('')
const hub=ref(''),pairKey=ref('')
const pairedLabel=computed(()=>status.value?.paired_channel==='beta'?'Beta':'稳定版')
const choice=computed(()=>channel.value?'beta':'release')
const needsPassword=computed(()=>policy.value==='auto'&&(status.value?.policy!=='auto'||status.value.channel!==choice.value))
const changed=computed(()=>!!status.value&&(choice.value!==status.value.channel||policy.value!==status.value.policy||acceptPush.value!==status.value.accept_push))
const waiting=computed(()=>pending.value||status.value?.checking||status.value?.installing)
const disabled=computed(()=>!status.value?.ready||!!waiting.value)
let active=true,timer:number|undefined,retries=0
onBeforeUnmount(()=>{active=false;clearTimeout(timer)})
function schedule(){
 clearTimeout(timer)
 if(!active)return
 timer=window.setTimeout(()=>load(true),2300)
}
function update(data:UpdateState){
 if(!active)return
 const previous=status.value
 status.value=data
 channel.value=data.channel==='beta'?1:0
 strategy.value=Math.max(0,policies.indexOf(data.policy));acceptPush.value=data.accept_push
 problem.value=''
 if(data.checking||data.installing){schedule();return}
 if(previous?.installing&&data.current.version!==previous.current.version){
   flash('更新完成，正在载入新版。')
   timer=window.setTimeout(()=>{if(active)location.reload()},1100)
 }
 void refreshNews()
}
async function load(retry=false){
 try{
  const data=await api<UpdateState>('hota')
  retries=0;update(data)
 }catch(e){
  if(!active)return
  if(retry&&retries++<50){problem.value='正在等待服务重新连接…';schedule();return}
  problem.value=(e as Error).message
 }
}
onMounted(()=>{if(!preview)void load()})
watch(()=>news.value?.available?.sha256,hash=>{
 if(active&&hash&&status.value&&hash!==status.value.available?.sha256&&!changed.value&&!waiting.value&&!dialog.value)void load()
})
function select(next:number){
 channel.value=next
 if(status.value?.channel!==choice.value&&strategy.value===2)strategy.value=1
}
function open(mode:'install'|'settings'|'pair'){
 if(disabled.value)return
 consent.value=false;password.value=formError.value=pairKey.value=''
 if(mode==='pair')hub.value=status.value?.source||''
 if(mode==='settings'&&!needsPassword.value){void send('settings');return}
 dialog.value=mode
}
function dismiss(){if(!pending.value){dialog.value='';password.value=formError.value=pairKey.value=''}}
async function send(action:'check'|'install'|'settings'|'defer'|'pair'){
 const state=status.value
 if(!state||disabled.value)return
 const body:Record<string,unknown>={action}
 if(action==='settings'&&needsPassword.value){
  if(!password.value){formError.value='请填写当前管理员密码。';return}
  body.current_password=password.value
 }
 if(action==='settings'){
  if(needsPassword.value&&!consent.value){formError.value='请先确认允许自动升级。';return}
  body.channel=choice.value;body.policy=policy.value;body.accept_push=acceptPush.value
  if(needsPassword.value)body.consent=true
 }
 if(action==='pair'){
  if(!pairKey.value.trim()){formError.value='请填写对接 Key。';return}
  if(!password.value){formError.value='请填写当前管理员密码。';return}
  body.hub=hub.value.trim();body.key=pairKey.value.trim();body.current_password=password.value
 }
 if(action==='install'||action==='defer'){body.version=state.available?.version}
 if(action==='install'||action==='defer')body.sha256=state.available?.sha256
 pending.value=true;problem.value=formError.value=''
 try{
  const data=await api<UpdateState>('hota',body)
  if(!active)return
  dialog.value=''
  update(data)
  if(action==='settings')flash('更新偏好已保存。')
  if(action==='pair')flash('对接完成，已开启接收更新推送。')
  if(action==='defer')flash('已暂缓此版本。')
 }catch(e){
  const message=(e as Error).message
  if(dialog.value)formError.value=message
  else{await load();problem.value=message}
 }finally{pending.value=false;password.value=pairKey.value=''}
}
</script>
<template>
 <section class="updates">
  <small v-if="preview">离线预览不连接更新服务。</small>
  <template v-else-if="status">
   <div class="version-line">
    <div><small>当前版本</small><h2>邮迹 {{displayVersion(status.current.version)}}</h2></div>
    <n-button :loading="!!status.checking||pending&&!dialog" :disabled="disabled||changed" @click="send('check')"><template #icon><RefreshCw/></template>检查更新</n-button>
   </div>
   <div v-if="status.installing||status.checking" class="activity" role="status"><RefreshCw class="turn"/>{{status.installing?'正在校验更新包并切换服务…':'正在检查更新…'}}</div>
   <small v-else-if="status.problem&&!problem" role="status">{{status.problem}}</small>
   <div v-else-if="status.ready&&status.last_check&&!status.available&&!problem" class="activity"><CheckCircle2/>当前通道已是最新版本</div>
   <small v-if="status.result&&!status.installing" :class="{danger:status.result==='rolled_back'}">{{status.result==='rolled_back'?'上次更新未通过检查，已回到可用版本。':'新版已通过启动检查。'}} {{displayTime(status.changed)}}</small>
   <section v-if="status.available" class="offer">
    <h3>{{displayVersion(status.available.version)}} · {{status.available.channel==='beta'?'Beta':'稳定版'}}</h3>
    <small><ShieldCheck/> 安装清单已验证 · {{((status.available.bytes||0)/1048576).toFixed(1)}} MB · {{displayTime(status.available.published)}}</small>
    <p data-i18n-skip>{{status.available.notes}}</p>
    <div class="actions">
     <small v-if="status.deferred">此版本已暂缓</small>
     <n-button v-else :disabled="disabled||changed" @click="send('defer')">暂不更新</n-button>
     <n-button type="primary" :disabled="disabled||changed" @click="open('install')"><template #icon><Download/></template>立即更新</n-button>
    </div>
   </section>
   <details class="notes"><summary>当前版本更新日志<ChevronDown/></summary><p data-i18n-skip>{{status.current.notes}}</p></details>
   <div class="split">
    <div class="method pairing">
     <div class="version-line">
      <div><strong>更新中心对接</strong><small class="pair-state" :class="{on:status.paired}">{{status.paired?'已对接':'未对接'}}</small></div>
      <n-button :disabled="disabled||changed" @click="open('pair')"><template #icon><Link2/></template>{{status.paired?'重新对接':'对接'}}</n-button>
     </div>
     <small v-if="status.pair_problem" class="danger" role="alert">{{status.pair_problem}}</small>
     <small v-if="status.paired"><span data-i18n-skip>{{status.paired_site}}</span> · {{pairedLabel}} · {{displayTime(status.paired_at)}}</small>
     <small v-else>检查和下载更新无需对接，仅接收主动推送时需要。</small>
     <small v-if="status.paired&&choice!==status.paired_channel" class="danger">当前对接只接收{{pairedLabel}}通道的推送。</small>
    </div>
    <ChoiceStrip label="更新通道" :value="channel" :disabled="disabled" :options="['稳定版','Beta']" @update:value="select"/>
    <small v-if="channel">Beta 提供尚在测试的功能。回到稳定版后，仅接收版本号更高的稳定版本。</small>
    <div class="method">
     <ChoiceStrip label="更新方式" v-model:value="strategy" :disabled="!status.ready||!!waiting" :options="policyLabel"/>
     <small>{{strategy===2?'每 6 小时检查。安装前自动验签，升级时会短暂重启。':strategy===1?'每 6 小时检查，发现新版本时由管理员决定是否安装。':'仅在点击「检查更新」后连接安装包源。'}}</small>
    </div>
    <div class="method">
     <div class="version-line">
      <div><strong>接收更新推送</strong><small>{{status.ready?'验证发布方签名后，在顶部铃铛中提醒。':'需先在服务器设置更新目录。'}}</small></div>
      <n-switch v-model:value="acceptPush" :disabled="!status.ready||!!waiting" aria-label="接收更新推送"/>
     </div>
     <div v-if="status.ready&&acceptPush" class="push-address"><code>{{pushURL}}</code><n-button quaternary circle aria-label="复制推送地址" @click="copyAddress"><template #icon><Copy/></template></n-button></div>
    </div>
    <div v-if="changed" class="actions"><n-button :disabled="disabled" @click="update(status)">取消</n-button><n-button :disabled="disabled" type="primary" @click="open('settings')">保存偏好</n-button></div>
   </div>
   <div class="details">
    <small>HOTA 更新源</small><span>{{status.source}}</span>
    <small>程序标识</small><span>{{status.app}} · {{status.edition==='private'?'私人版':status.edition==='community'?'社区版':'未知发行版'}}（{{status.edition}}） · {{status.platform}}</span>
    <small>上次检查</small><span>{{displayTime(status.last_check)}}</span>
   </div>
  </template>
  <small v-else-if="!problem">正在读取更新设置…</small>
  <div v-if="problem" class="activity" role="alert"><small :class="{danger:!status?.installing}">{{problem}}</small><n-button v-if="!status?.installing" size="small" @click="load()">刷新</n-button></div>
 </section>
 <n-modal :show="!!dialog" preset="card" :title="dialog==='install'?'更新到 '+displayVersion(status?.available?.version):dialog==='pair'?'对接更新中心':'开启自动更新'" style="width:min(440px,calc(100vw - 32px));border-radius:14px" :mask-closable="!pending" :closable="!pending" @update:show="show=>{if(!show)dismiss()}">
  <form class="stack" @submit.prevent="dialog&&send(dialog)">
   <small v-if="dialog==='install'">更新前请保存正在编辑的内容。程序会重新校验签名和安装包，重启后若检查失败，将自动恢复上一版本。</small>
   <template v-else-if="dialog==='pair'">
    <small>在更新中心的「订阅站点」中生成对接 Key。Key 只能使用一次。对接后会使用更新中心指定的通道并开启接收推送，更新方式保持「{{policyLabel[strategy]}}」。</small>
    <label>更新中心地址<n-input v-model:value="hub" :input-props="{type:'url',autocomplete:'off',spellcheck:false}" :disabled="pending"/></label>
    <label>对接 Key<n-input v-model:value="pairKey" type="password" :input-props="{autocomplete:'off',spellcheck:false}" :disabled="pending"/></label>
   </template>
   <template v-else>
    <small>{{channel?'Beta':'稳定版'}} · {{policyLabel[strategy]}} · {{acceptPush?'接收推送':'不接收推送'}}</small>
    <n-checkbox v-if="needsPassword" v-model:checked="consent">同意自动安装此通道的更新并重启服务</n-checkbox>
   </template>
   <label v-if="dialog==='pair'||dialog==='settings'&&needsPassword">管理员密码<n-input v-model:value="password" type="password" autocomplete="current-password" :disabled="pending"/></label>
   <small v-if="formError" role="alert" class="danger">{{formError}}</small>
   <div class="actions"><span class="spacer"/><n-button @click="dismiss" :disabled="pending">取消</n-button><n-button type="primary" attr-type="submit" :loading="pending">{{dialog==='install'?'确认更新':dialog==='pair'?'对接':'确认保存'}}</n-button></div>
  </form>
 </n-modal>
</template>
<style scoped>
.method{display:grid;gap:7px}.push-address{display:flex;justify-content:space-between;gap:6px;align-items:center;min-width:0;background:var(--soft);border-radius:8px;padding:3px 7px 3px 12px}
.push-address code{font-size:13px;overflow-wrap:anywhere;user-select:all}.method :deep(.choice-strip button:disabled){cursor:default}
.updates .pairing .pair-state{display:inline;margin:0 0 0 10px}.pair-state.on{color:var(--blue)}
.updates,.split,.offer{display:grid;gap:16px;font-size:14px;line-height:1.65;min-width:0}
.version-line,.actions,.activity,.notes summary{display:flex;align-items:center;gap:12px;justify-content:space-between}
.updates .version-line{flex-wrap:wrap}.updates .version-line>div{flex:1;min-width:115px}.updates .version-line>.n-button,.updates .version-line>.n-switch{flex:none}.updates :deep(.choice-strip button){overflow-wrap:anywhere;min-width:0;padding:3px}.version-line h2{font-size:22px;margin-top:3px}.version-line small{display:block}.version-line strong+small{margin-top:5px;max-width:500px}
.split,.details{border-top:1px solid var(--line);padding-top:21px}.split{gap:20px}
.details{display:grid;grid-template-columns:100px minmax(0,1fr);font-size:13px;color:var(--sub);gap:9px;overflow-wrap:anywhere}
.activity{justify-content:flex-start;color:var(--blue);font-size:13px}.activity .turn{animation:turn 1s linear infinite}
@keyframes turn{to{transform:rotate(360deg)}}
.offer,.notes{border-radius:10px;padding:15px 18px;background:var(--soft);min-width:0}.offer{gap:10px}
.offer h3{font-size:16px}.offer p,.notes p{white-space:pre-wrap;overflow-wrap:anywhere;line-height:1.85;color:var(--sub)}
.notes summary{cursor:pointer;list-style:none;font-weight:500}.notes summary::-webkit-details-marker{display:none}
.notes[open] svg{transform:rotate(180deg)}.notes p{padding-top:12px}
@media(max-width:520px){.version-line h2{font-size:17px}.version-line{gap:8px}.details{grid-template-columns:75px minmax(0,1fr)}.version-line .n-button{padding:0 10px}.offer{padding:13px}.offer .actions{flex-wrap:wrap}}
</style>
