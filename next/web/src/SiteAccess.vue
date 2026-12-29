<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { NButton, NCheckbox, NInput, NInputGroup, NModal, NSelect, NDropdown } from 'naive-ui'
import { ChevronDown, ArrowDownToLine, FileKey2, FileUp, LockKeyhole, ShieldCheck, ShieldOff } from '@lucide/vue'
import ChoiceStrip from './ChoiceStrip.vue'
import { api, flash, preview } from './core'

type TLSState={
 site_url?:string;proxy:boolean;demo:boolean;enabled:boolean;active:boolean;busy:boolean;mode?:'auto'|'upload'
 origin?:string;issuer?:string;expires?:number;next?:number;problem?:string;redirect:boolean
}
type Snapshot={tls:TLSState;site_url:string}
type Action='upload'|'auto'|'disable'|'renew'|'resume'
const props=defineProps<{tls:TLSState;saved:string;saving:boolean}>()
const value=defineModel<string>('value',{required:true})
const emit=defineEmits<{sync:[Snapshot]}>()
const current=location.origin==='null'?'':location.origin
const schemes=['https://','http://'].map(value=>({value,label:value}))
const scheme=ref(location.protocol==='http:'?'http://':'https://')
const host=computed(()=>value.value.replace(/^https?:\/\//i,''))
const action=ref<Action>('upload'),panel=ref(false),working=ref(false)
const password=ref(''),agree=ref(false),error=ref(''),pollError=ref('')
const cert=ref<File>(),key=ref<File>(),mode=ref(0)
const locked=computed(()=>props.tls.enabled||props.tls.busy||working.value||props.saving)
const unsaved=computed(()=>props.saved!==value.value)
const entry=computed(()=>value.value||current)
const isHTTPS=computed(()=>entry.value.startsWith('https://'))
const target=computed(()=>{
 try{
   const u=new URL(entry.value)
   if(u.origin===current&&u.protocol==='http:')u.port=''
   u.protocol='https:';return u.origin
 }catch{return ''}
})
const source=computed(()=>{
 if(props.tls.busy)return '正在申请证书'
 if(props.tls.enabled){
   if(!props.tls.active)return '内置 HTTPS 未就绪'
   if(props.tls.expires&&props.tls.expires*1000<Date.now())return '证书已过期'
   return props.tls.mode==='auto'?'内置 · 自动续期':'内置 · 已上传证书'
 }
 return isHTTPS.value?'HTTPS · 外部管理':'HTTP · 未启用 SSL'
})
watch(()=>[value.value,props.tls.enabled] as const,()=>{
 if(props.tls.enabled)scheme.value='https://'
 else if(value.value)scheme.value=value.value.startsWith('http://')?'http://':'https://'
 else scheme.value=location.protocol==='http:'?'http://':'https://'
},{immediate:true})
function protocol(next:string){
 if(locked.value)return
 scheme.value=next
 if(host.value)value.value=next+host.value
}
function address(raw:string){
 if(locked.value)return
 let clean=raw.trim()
 const match=clean.match(/^https?:\/\//i)
 if(match){scheme.value=match[0].toLowerCase();clean=clean.slice(match[0].length)}
 value.value=clean?scheme.value+clean:''
}
function useCurrent(){
 if(locked.value||!current)return
 value.value=current
 scheme.value=location.protocol+'//'
}
const certOptions=computed(()=>{
 const options:Array<{label:string;key:Action}>=[]
 if(!props.tls.enabled)options.push({label:'使用已保存的证书',key:'resume'})
 else if(props.tls.mode==='auto')options.push({label:'立即续期',key:'renew'})
 options.push({label:props.tls.enabled?'更换证书':'选择新证书',key:'upload'})
 if(props.tls.enabled)options.push({label:'关闭内置 SSL',key:'disable'})
 return options
})
function start(a:Action){
 action.value=a;panel.value=true;mode.value=a==='auto'?1:0
 error.value='';password.value='';agree.value=false;cert.value=key.value=undefined
}
function dismiss(){
 if(working.value)return
 password.value='';cert.value=key.value=undefined;agree.value=false
 panel.value=false;error.value=''
}
const date=(v:number)=>new Date(v*1000).toLocaleDateString(document.documentElement.lang,{year:'numeric',month:'short',day:'numeric'})
const choose=(e:Event)=>(e.currentTarget as HTMLInputElement).files?.[0]
const title=computed(()=>action.value==='disable'?'关闭内置 SSL':action.value==='renew'?'续期证书':action.value==='resume'?'重新启用内置 SSL':props.tls.enabled?'更换证书':'启用内置 SSL')
let active=true,timer:number|undefined
onBeforeUnmount(()=>{active=false;clearTimeout(timer)})
async function sync(){
 const info=await api<Snapshot>('appearance')
 if(active){pollError.value='';emit('sync',info)}
}
function poll(){
 clearTimeout(timer)
 if(!active)return
 timer=window.setTimeout(async()=>{
   try{
     const state=await api<TLSState>('site-tls')
     if(!state.busy)await sync()
     else poll()
   }catch{
     if(active)pollError.value='无法更新签发状态，请刷新页面。'
   }
 },3000)
}
watch(()=>props.tls.busy,busy=>{if(busy)poll();else clearTimeout(timer)},{immediate:true})
async function apply(){
 if(working.value||props.saving||unsaved.value||props.tls.busy||props.tls.demo||props.tls.proxy)return
 error.value=''
 if(!password.value){error.value='请填写当前管理员密码。';return}
 working.value=true
 let success=false
 try{
   const operation=action.value==='upload'&&mode.value===1?'auto':action.value
   const input:Record<string,string|boolean>={action:operation,current_password:password.value,origin:target.value}
   if(operation==='upload'){
     if(!cert.value||!key.value)throw Error('请同时选择证书链和私钥。')
     if(cert.value.size>256*1024||key.value.size>64*1024)throw Error('证书链最多 256 KB，私钥最多 64 KB。')
     input.certificate=await cert.value.text();input.private_key=await key.value.text()
   }else if(operation==='auto'){
     if(!agree.value)throw Error('请阅读并同意证书服务条款。')
     input.agree=true
   }
   const result=await api<TLSState>('site-tls',input,'POST')
   success=true
   emit('sync',{tls:result,site_url:result.site_url??(result.enabled&&result.origin?result.origin:props.saved)})
   if(active)flash(result.busy?'申请已提交，签发成功后自动生效。':result.enabled?'内置 SSL 已启用。':'内置 SSL 已关闭。')
 }catch(e){
   if(success)pollError.value='设置已更新，请刷新页面读取当前状态。'
   else error.value=(e as Error).message
 }finally{working.value=false;password.value='';if(success)dismiss()}
}
</script>
<template>
 <section class="site-access" aria-label="站点访问">
  <div class="field-title">
   <strong>站点地址</strong>
   <button type="button" class="linky" :disabled="locked||!current" @click="useCurrent"><ArrowDownToLine/>使用当前地址</button>
  </div>
  <n-input-group class="site-url">
   <n-select aria-label="访问协议" :options="schemes" :value="scheme" :disabled="locked" @update:value="protocol"/>
   <n-input :value="host" :disabled="locked" clearable maxlength="255" :input-props="{'aria-label':'IP 或域名',autocapitalize:'off',spellcheck:false}" placeholder="IP 或域名，可带端口" @update:value="address"/>
  </n-input-group>
  <small v-if="tls.enabled||tls.busy" class="lock-note"><LockKeyhole/>{{tls.busy?'正在处理证书，暂时锁定地址。':'已锁定地址。请先关闭内置 SSL 再修改。'}}</small>
  <small v-else>主屏幕入口和找回密码链接优先使用此地址。留空时跟随当前访问地址。</small>
  <small v-if="current" class="current-origin">当前访问 <bdi>{{current}}</bdi></small>
  <div class="tls-row">
   <div class="tls-state"><ShieldCheck v-if="isHTTPS||tls.enabled"/><ShieldOff v-else/><strong>{{source}}</strong></div>
   <template v-if="!tls.proxy&&!tls.busy">
    <n-dropdown v-if="tls.enabled||tls.origin===target&&tls.mode" trigger="click" placement="bottom-end" :options="certOptions" @select="start">
     <n-button size="small" :disabled="unsaved||saving||working">{{tls.enabled?'管理证书':'启用内置 SSL'}}<ChevronDown class="cert-chevron"/></n-button>
    </n-dropdown>
    <n-button v-else size="small" :disabled="unsaved||saving||working" @click="start('upload')">启用内置 SSL</n-button>
   </template>
  </div>
  <small v-if="tls.proxy">HTTPS 由反向代理提供。证书请在 Nginx 或面板中管理。<template v-if="!isHTTPS">公网 HTTP 不发送密码重置链接。</template></small>
  <small v-else-if="!tls.enabled&&!tls.busy">{{isHTTPS?'使用外部证书时无需开启内置 SSL。':'公网 HTTP 不发送密码重置链接。'}}{{unsaved?'请先保存地址。':''}}</small>
  <small v-if="tls.enabled&&tls.expires" class="validity">{{tls.issuer||'站点证书'}} · 到期 {{date(tls.expires)}}<template v-if="tls.next"> · 下次续期 {{date(tls.next)}}</template></small>
  <small v-if="tls.enabled&&tls.active&&!tls.redirect">80 端口不可用，请直接使用 HTTPS 地址。</small>
  <p v-if="tls.problem||pollError" role="alert" class="danger">{{pollError||tls.problem}}</p>
 </section>
 <n-modal :show="panel" preset="card" :title="title" :closable="!working" :close-on-esc="!working" :mask-closable="!working" @update:show="v=>{if(!v)dismiss()}" style="width:min(480px,calc(100vw - 28px));max-height:88dvh;overflow-y:auto;border-radius:14px">
  <form class="stack cert-form" @submit.prevent.stop="apply">
    <div class="cert-target"><ShieldCheck/><strong>{{target}}</strong></div>
    <small v-if="tls.demo||preview">演示环境仅预览，请勿上传真实证书或私钥。</small>
    <template v-if="action==='upload'">
      <ChoiceStrip label="证书来源" v-model:value="mode" :options="['上传证书','免费自动申请']" :disabled="working"/>
      <template v-if="mode===0">
        <label class="upload"><FileUp/><span>{{cert?.name||'选择证书链（PEM）'}}</span><input type="file" aria-label="证书链" accept=".crt,.pem,.cer" :disabled="working||tls.demo" @change="e=>cert=choose(e)"></label>
        <label class="upload"><FileKey2/><span>{{key?.name||'选择未加密的私钥（PEM）'}}</span><input type="file" aria-label="私钥" accept=".key,.pem" :disabled="working||tls.demo" @change="e=>key=choose(e)"></label>
        <small>证书链请将站点证书放在最前。手动上传的证书需要自行更换。</small>
      </template>
      <template v-else>
        <small>使用 Let’s Encrypt 免费签发并自动续期。域名需指向本机，或使用公网 IP。公网 80 端口须可访问。</small>
        <div class="terms"><n-checkbox v-model:checked="agree" :disabled="working||tls.demo">我已阅读并同意</n-checkbox><a href="https://letsencrypt.org/repository/" target="_blank" rel="noopener noreferrer">Let’s Encrypt 服务条款</a></div>
      </template>
      <small>成功后邮迹会监听 HTTPS 端口并锁定站点地址。已有反向代理时请保持外部管理。</small>
    </template>
    <small v-else-if="action==='disable'">关闭后会停止内置监听和自动续期，恢复原地址设置。请先确认仍能从本机访问管理页面。已保存的证书会保留。</small>
    <small v-else-if="action==='renew'">将向 Let’s Encrypt 申请新证书。成功前继续使用当前证书。</small>
    <small v-else>重新读取已保存的证书，验证通过后启用内置 HTTPS。</small>
    <label>管理员密码<n-input v-model:value="password" type="password" autocomplete="current-password" :disabled="working||tls.demo"/></label>
    <p v-if="error" class="danger" role="alert">{{error}}</p>
    <div class="actions"><span class="spacer"/><n-button @click="dismiss" :disabled="working">取消</n-button><n-button :type="action==='disable'?'error':'primary'" attr-type="submit" :loading="working" :disabled="tls.demo||preview">{{action==='disable'?'确认关闭':action==='upload'&&mode===1?'申请并启用':'确认'+title}}</n-button></div>
  </form>
 </n-modal>
</template>
<style scoped>
.site-access{display:grid;gap:8px;min-width:0;overflow-wrap:anywhere}.field-title,.tls-row,.tls-state,.cert-target,.terms,.lock-note{display:flex;align-items:center;gap:8px}
.field-title,.tls-row{justify-content:space-between;flex-wrap:wrap}.field-title strong{font-size:13px;color:var(--sub)}
.site-access button:disabled{opacity:.55}.site-access .field-title :is(strong,button){max-width:100%;white-space:normal}.site-access .tls-state{min-width:0}
.site-url{max-width:100%}.site-url :deep(.n-select){width:113px;flex:none}.site-url :deep(.n-input){flex:1;min-width:0}
.current-origin bdi{color:var(--sub);margin-left:5px}.tls-row{margin-top:10px;padding-top:17px;border-top:1px solid var(--line)}
.tls-state svg,.cert-target svg{color:var(--blue)}.lock-note svg{width:15px;height:15px}
.cert-chevron{margin-left:5px;width:14px;height:14px}
.site-url :deep(.n-input--disabled input),.site-url :deep(.n-base-selection--disabled .n-base-selection-label){-webkit-text-fill-color:var(--sub);color:var(--sub)}.validity{overflow-wrap:anywhere}
.cert-form{font-size:14px;line-height:1.7;gap:15px}.cert-target{min-width:0;overflow-wrap:anywhere}.cert-target strong{min-width:0}
.upload{border:1px solid var(--line);border-radius:8px;position:relative;display:flex;align-items:center;gap:10px;padding:11px 14px;color:var(--sub);background:var(--soft);overflow-wrap:anywhere}
.upload input{cursor:pointer;position:absolute;inset:0;width:100%;height:100%;opacity:0}
.upload:focus-within{outline:2px solid var(--blue)}.upload:has(:disabled){opacity:.6}.terms{flex-wrap:wrap;font-size:13px}
@media(max-width:540px){.site-url :deep(.n-select){width:104px}.tls-row .n-button{height:34px}}
</style>
