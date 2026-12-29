<script setup lang="ts">
import {computed,ref,reactive,watch,defineAsyncComponent} from 'vue'
const DatabasePanel=defineAsyncComponent(()=>import('./DatabasePanel.vue'))
const Updates=defineAsyncComponent(()=>import('./Updates.vue'))
const Models=defineAsyncComponent(()=>import('./Models.vue'))
import { NButton,NInput,NSelect,NSwitch,NPopconfirm,NInputNumber } from 'naive-ui'
import { MapPin,ChevronRight } from '@lucide/vue'
import { activeSettings as active } from './navigation'
import { api,user,go,preview,can } from './core'
import SiteAccess from './SiteAccess.vue'
const savedURL=ref('')
import { applyLocale } from './locale'
const Users=defineAsyncComponent(()=>import('./Users.vue'))
const Atlas=defineAsyncComponent(()=>import('./Atlas.vue'))
const props=defineProps<{isSystem:boolean}>()
const emit=defineEmits<{theme:[dark:boolean]}>()
const matchMedia=window.matchMedia.bind(window)
const tab=computed(()=>active.value[0])
const s=reactive<any>({display_name:user.value?.display_name,username:user.value?.username,email:preview?'lin@example.test':'',return_address:'',
  theme:'light',language:'zh-CN',site_url:'',tls:{demo:preview,enabled:false,busy:false,proxy:false},copyright_text:'',icp_number:'',police_number:'',police_url:'',
  current_password:'',new_password:'',confirmation:'',code:'',interval_minutes:360,auto_enabled:false,internal_scheduler:false,scheduler:null,participant_refresh:false,plain_prefixes:'',provider:''})
const loading=ref(false),busy=ref(false),failure=ref(''),message=ref(''),problem=ref('')
const sessions=ref<any[]>([]),events=ref<any[]>([]),audit=ref<any[]>([]),auditNames=ref<Record<string,string>>({})
const cursor=ref(''),filter=ref(''),kind=ref('pool_return'),lang=ref('zh')
const templates=reactive<Record<string,any>>({})
const template=computed(()=>templates[kind.value]?.settings)
const languages=['zh','en','ja','fr','ru'].map((value,i)=>({value,label:['简体中文','English','日本語','Français','Русский'][i]}))
const securityNames:Record<string,string>={login_success:'登录成功',login_failed:'登录失败',login_limited:'登录暂时锁定',password_changed:'修改密码',email_changed:'修改邮箱',session_revoked:'退出设备',sessions_revoked:'退出其他设备',email_verification_requested:'申请邮箱验证',email_verified:'邮箱验证完成',password_reset_requested:'申请重置密码',password_reset_completed:'密码重置完成',password_check_failed:'当前密码验证失败',password_check_limited:'密码验证暂时锁定'}
const stamp=(v:string)=>v?new Date(v).toLocaleString('zh-CN',{hour12:false}):'—'
const device=(v:string)=>[v?.match(/Edg|Chrome|Firefox|Safari|MicroMessenger/)?.[0],v?.match(/Android|iPhone|iPad|Windows|Mac OS|Linux/)?.[0]].filter(Boolean).join(' · ')||v||'未知设备'
let generation=0
async function logs(append=false){
  if(preview)return
  const adminLog=tab.value==='audit',version=generation
  const q=new URLSearchParams()
  if(append&&cursor.value)q.set('before',cursor.value)
  if(adminLog&&filter.value)q.set('action',filter.value)
  const result=await api((adminLog?'platform-audit':'security-events')+'?'+q)
  if(version!==generation)return
  if(adminLog){auditNames.value=result.actions;audit.value=append?audit.value.concat(result.items):result.items}
  else events.value=append?events.value.concat(result.events):result.events
  cursor.value=result.next_before||result.next_cursor||''
}
async function load(){
  const version=++generation
  const current=tab.value
  s.current_password=s.new_password=s.confirmation=s.code=''
  failure.value=message.value=problem.value=filter.value=cursor.value=''
  sessions.value=[];events.value=[];audit.value=[];loading.value=false
  if(['ai','review','users','updates','database'].includes(current))return
  if(preview){
    sessions.value=[{id:'1',current:true,user_agent:'Chrome · Windows',last_seen_at:new Date().toISOString()}]
    audit.value=[{action:'示例 · 审核通过',target_name:'胜利路邮政所',created_at:new Date().toISOString()}]
    s.email_verification={email:s.email,verified:true}
    for(const key of ['postcard','pool_return']){
      if(templates[key])continue
      const sample=key==='postcard'?'明信片寄送安排':'合寄求戳信已回收'
      const defaults={subject_zh:sample+' · {letter_no}',body_zh:sample+'，请核对明细。\n\n{site_name}'}
      templates[key]={defaults,settings:{...defaults,enabled:true,bilingual:false}}
    }
    return
  }
  loading.value=true
  try{
    if(current==='audit'){await logs();return}
    const info=await api(props.isSystem?current==='site'?'appearance':'tracking-settings':'account')
    if(version!==generation)return
    Object.assign(s,info)
    if(current==='site')savedURL.value=s.site_url
    if(current==='security'){
      const [devices]=await Promise.all([api('account-sessions'),logs()])
      if(version===generation)sessions.value=devices.sessions
    }
    if(current==='templates'){
      const responses=await Promise.all(['postcard','pool_return'].map(k=>api('letter-mail-settings?kind='+k)))
      if(version===generation)for(const res of responses)templates[res.kind]=res
    }
  }catch(e){if(version===generation)failure.value=(e as Error).message}
  finally{if(version===generation)loading.value=false}
}
watch(tab,load,{immediate:true})

async function run(task:()=>Promise<string>){
  if(busy.value)return
  const version=generation
  busy.value=true;message.value=problem.value=''
  try{const result=await task();if(version===generation)message.value=result}
  catch(e){if(version===generation)problem.value=(e as Error).message}
  finally{busy.value=false}
}
const save=()=>run(async()=>{
  const current=tab.value
  if(!preview){
    if(current==='site'){
      const {site_url,copyright_text,icp_number,police_number,police_url}=s
      const fields={copyright_text,icp_number,police_number,police_url}
      const updated=await api('appearance',s.tls.enabled||s.tls.busy?fields:{...fields,site_url},'PUT').catch(async err=>{
        // 其他管理窗口可能已经启用证书。保留未保存的页脚，重新读取地址锁。
        const latest=await api('appearance').catch(()=>null)
        if(tab.value===current&&(latest?.tls?.enabled||latest?.tls?.busy)){
          s.tls=latest.tls;s.site_url=savedURL.value=latest.site_url
        }
        throw err
      })
      if(tab.value===current){Object.assign(s,updated);savedURL.value=s.site_url}
    }else if(current==='templates'){
      const selected=kind.value
      const result=await api('letter-mail-settings?kind='+selected,template.value,'PUT')
      templates[selected]=result
      for(const k of Object.keys(templates))Object.assign(templates[k].settings,{enabled:result.settings.enabled,bilingual:result.settings.bilingual})
    }else if(current==='tracking'){
      const {provider,auto_enabled,participant_refresh,interval_minutes,plain_prefixes,internal_scheduler}=s
      const result=await api('tracking-settings',{provider,auto_enabled,participant_refresh,interval_minutes,plain_prefixes,internal_scheduler:auto_enabled&&internal_scheduler},'PUT')
      if(tab.value===current)Object.assign(s,result)
    }else if(current==='email'){
      const updated=await api('account-security',{action:'email',email:s.email,current_password:s.current_password})
      s.current_password=''
      if(user.value)user.value.email=updated.email
      s.email_verification=await api('email-verification')
      return '邮箱已保存。新邮箱需通过验证后才能用于找回密码。'
    }else if(current==='security'){
      if(!s.new_password||s.new_password!==s.confirmation)throw Error('请核对新密码和确认密码。')
      await api('account-security',{action:'password',current_password:s.current_password,new_password:s.new_password,new_password_confirm:s.confirmation})
      sessionStorage.removeItem('postmark-browser')
      user.value=null;go('home')
      return ''
    }else{
      const input=current==='profile'?{display_name:s.display_name}:current==='address'?{return_address:s.return_address}:{theme:s.theme,language:s.language}
      const info=await api('account',input,'PUT')
      if(current==='profile')s.display_name=info.display_name
    }
  }
  if(current==='profile'&&user.value)user.value.display_name=s.display_name
  if(current==='theme'){
    applyLocale(s.language)
    if(user.value)user.value.theme=s.theme
    emit('theme',s.theme==='dark'||s.theme==='system'&&matchMedia('(prefers-color-scheme:dark)').matches)
  }
  s.current_password=s.new_password=s.confirmation=''
  return preview?'离线预览，未提交更改。':'更改已保存。'
})
function verify(confirm=false){
  void run(async()=>{
    if(preview)return '离线预览，未发送邮件。'
    const result=await api('email-verification',confirm?{action:'confirm',token:s.code.trim()}:{action:'send'})
    s.email_verification=result.demo_token?await api('email-verification',{action:'confirm',token:result.demo_token}):result
    s.code=''
    return result.demo_token?'已完成模拟验证，未发送邮件。':confirm?'邮箱已验证。':'验证码已发送，请在 10 分钟内完成验证。'
  })
}
function revoke(id=''){
  void run(async()=>{
    if(preview)return '离线预览，未退出设备。'
    if(!s.current_password)throw Error('请先在上方填写当前密码。')
    await api('account-security',{action:id?'revoke_session':'revoke_others',session_id:id,current_password:s.current_password})
    s.current_password=''
    sessions.value=(await api('account-sessions')).sessions
    await logs()
    return '所选设备已退出。'
  })
}
function testMail(){
  void run(async()=>preview?'离线预览，未发送邮件。':(await api('mail-test',{confirm:true})).message)
}
function restore(){
  for(const field of ['subject_','body_'])template.value[field+lang.value]=templates[kind.value].defaults[field+lang.value]||''
}
function readMore(append:boolean){void run(async()=>{await logs(append);return ''})}
</script>
<template>
<div class="settings-grid">
  <div class="setting-head"><h1>{{active[1]}}</h1>
    <p class="muted">{{isSystem?'仅系统管理员可修改，配置对整个站点生效。':'仅用于当前账号，不影响其他成员。'}}</p>
  </div>
  <Atlas v-if="tab==='review'" :review="true"/>
  <section v-else class="panel form-panel">
    <Models v-if="tab==='ai'"/>
    <Users v-else-if="tab==='users'"/>
    <Updates v-else-if="tab==='updates'"/>
    <DatabasePanel v-else-if="tab==='database'"/>
    <small v-else-if="loading">正在读取设置…</small>
    <div v-else-if="failure" class="row"><p class="danger">{{failure}}</p><n-button size="small" @click="load">重试</n-button></div>
    <form v-else class="stack" @submit.prevent="save()">
      <template v-if="tab==='profile'">
        <div class="identity"><i class="avatar">{{(s.display_name||s.username||'我').slice(0,1)}}</i><span><strong>{{s.display_name||s.username}}</strong><small>{{s.email||'尚未绑定邮箱'}}</small></span></div>
        <label>显示名称<n-input v-model:value="s.display_name" maxlength="32"/></label>
        <label>登录账号<n-input :value="s.username" disabled/></label>
        <button v-if="can('address')" class="search-result" type="button" @click="go('account/address')"><MapPin/>默认回邮地址<span class="spacer"/><small>{{s.return_address?'已填写':'未设置'}}</small><ChevronRight/></button>
      </template>
      <template v-else-if="tab==='address'">
        <label>默认回邮地址<n-input type="textarea" v-model:value="s.return_address" :rows="4" placeholder="填写收件人、电话、邮编和完整地址" maxlength="2000"/></label>
        <small>新建信件时使用，可在单封信件中另行填写。此地址不会发送给模型。</small>
      </template>
      <template v-else-if="tab==='email'">
        <div class="row">
          <strong>{{s.email_verification?.email||'尚未绑定邮箱'}}</strong>
          <span class="badge" :class="s.email_verification?.verified?'returned':'pending'">{{s.email_verification?.verified?'已验证':'未验证'}}</span>
        </div>
        <label>邮箱地址<n-input v-model:value="s.email" autocomplete="email" placeholder="name@example.com"/></label>
        <template v-if="s.email!==s.email_verification?.email">
          <label>当前密码<n-input v-model:value="s.current_password" type="password" autocomplete="current-password" show-password-on="click"/></label>
          <div class="actions"><n-button attr-type="submit" type="primary" :loading="busy">保存邮箱</n-button></div>
        </template>
        <template v-else-if="!s.email_verification?.verified">
          <small>{{s.email_verification?.reason||'将向当前邮箱发送一次性验证码。'}}</small>
          <div class="actions"><n-button :disabled="!preview&&!s.email_verification?.can_send" :loading="busy" @click="verify()">发送验证邮件</n-button></div>
          <template v-if="s.email_verification?.pending">
            <label>邮箱验证码<n-input v-model:value="s.code" autocomplete="one-time-code" placeholder="粘贴邮件中的验证码"/></label>
            <div class="actions"><n-button type="primary" :loading="busy" @click="verify(true)">确认验证</n-button></div>
          </template>
        </template>
        <small v-else>可使用此邮箱登录、找回密码和查看本人参与的合寄记录。</small>
      </template>
      <template v-else-if="tab==='security'">
        <label>当前密码<n-input type="password" v-model:value="s.current_password" autocomplete="current-password" placeholder="修改密码或退出其他设备时填写"/></label>
        <label>新密码<n-input type="password" v-model:value="s.new_password" autocomplete="new-password" placeholder="至少 8 位，包含两类字符"/></label>
        <label>确认新密码<n-input type="password" v-model:value="s.confirmation" autocomplete="new-password"/></label>
        <div class="actions"><small>修改后所有设备需重新登录。</small><span class="spacer"/><n-button attr-type="submit" type="primary" :loading="busy">修改密码</n-button></div>
        <div class="actions split"><h3>登录设备</h3><span class="spacer"/>
          <n-popconfirm v-if="sessions.length>1" @positive-click="revoke()">
            <template #trigger><n-button size="small" :disabled="busy">退出其他设备</n-button></template>将退出其他所有会话，确认继续？
          </n-popconfirm>
        </div>
        <div v-for="deviceRow in sessions" :key="deviceRow.id" class="row">
          <span :title="deviceRow.user_agent"><strong>{{device(deviceRow.user_agent)}}</strong><small>最近活动 {{stamp(deviceRow.last_seen_at)}}</small></span>
          <span class="spacer"/><span v-if="deviceRow.current" class="badge returned">当前设备</span>
          <n-button v-else size="small" :disabled="busy" @click="revoke(deviceRow.id)">退出设备</n-button>
        </div>
        <h3 class="split">账号安全记录</h3>
        <div v-for="e in events" :key="e.id" class="row">{{securityNames[e.event]||e.event}}<span class="spacer"/><small>{{stamp(e.created_at)}}</small></div>
        <n-button v-if="cursor" :loading="busy" @click="readMore(true)">加载更多</n-button>
      </template>
      <template v-else-if="tab==='theme'">
        <label>显示模式<n-select v-model:value="s.theme" :options="[{label:'浅色',value:'light'},{label:'深色',value:'dark'},{label:'跟随系统',value:'system'}]"/></label>
        <label>语言偏好<n-select v-model:value="s.language" :options="['zh-CN','en','ja','fr','ru'].map((value,i)=>({value,label:['简体中文','English','日本語','Français','Русский'][i]}))"/></label>
      </template>
      <template v-else-if="tab==='site'">
        <SiteAccess v-model:value="s.site_url" :saved="savedURL" :tls="s.tls" :saving="busy"
          @sync="info=>{s.tls=info.tls;s.site_url=savedURL=info.site_url;message=problem=''}"/>
        <h3 class="split">页脚</h3>
        <label>页脚文字<n-input v-model:value="s.copyright_text" placeholder="填写版权信息"/></label>
        <div class="grid2"><label>ICP备案号<n-input v-model:value="s.icp_number"/></label><label>公安备案号<n-input v-model:value="s.police_number"/></label></div>
        <label>公安备案链接<n-input v-model:value="s.police_url" placeholder="https://"/></label>
      </template>
      <template v-else-if="tab==='tracking'">
        <label>物流服务<n-select v-model:value="s.provider" :options="['','17track','51tracking','kuaidi100'].map((value,i)=>({value,label:['关闭','17TRACK','51Tracking','快递100'][i]}))"/></label>
        <label>自动查询间隔（分钟）<n-input-number v-model:value="s.interval_minutes" :min="30" :max="10080" :precision="0"/></label>
        <label>平信前缀<n-input v-model:value="s.plain_prefixes"/></label>
        <div class="row">自动查询已寄出的邮件<span class="spacer"/><n-switch v-model:value="s.auto_enabled"/></div>
        <template v-if="s.auto_enabled">
         <div class="row">由邮迹定时查询<span class="spacer"/><n-switch aria-label="由邮迹定时查询" v-model:value="s.internal_scheduler"/></div>
         <small v-if="!s.internal_scheduler">当前由外部程序调度。未配置外部任务时不会定时查件。</small>
         <small v-else-if="s.demo||preview">本机演示不会发起真实查询。</small>
         <template v-else>
          <small>保存后每分钟检查到期运单，查询去程、回程和寄回批次。会向所选服务商发送运单号，可能产生费用。请停止重复的外部任务。</small>
          <small v-if="s.scheduler?.last">上次检查 {{new Date(s.scheduler.last*1000).toLocaleString()}} · 成功 {{s.scheduler.success}}，失败 {{s.scheduler.failed}} · {{s.scheduler.note}}<template v-if="s.scheduler.resume">，{{new Date(s.scheduler.resume*1000).toLocaleString()}} 后恢复</template></small>
          <small v-else>尚无本轮启动后的检查记录</small>
         </template>
        </template>
        <div class="row">参与人可以手动刷新<span class="spacer"/><n-switch v-model:value="s.participant_refresh"/></div>
      </template>
      <template v-else-if="tab==='templates'&&template">
        <div class="row">启用邮件通知<span class="spacer"/><n-switch v-model:value="template.enabled" aria-label="启用邮件通知"/></div>
        <div class="row">双语正文<span class="spacer"/><n-switch v-model:value="template.bilingual" aria-label="双语正文"/></div>
        <small>{{preview||templates[kind].simulated?'仅模拟发送，不会连接邮件服务器。':templates[kind].mail_ready?'邮件服务已配置，发送前请核对预览。':'尚未配置 SMTP，可先保存模板。'}}</small>
        <div class="grid2">
          <label>通知类型<n-select v-model:value="kind" :options="[{label:'合寄回收通知',value:'pool_return'},{label:'明信片寄送安排',value:'postcard'}]"/></label>
          <label>模板语言<n-select v-model:value="lang" :options="languages"/></label>
        </div>
        <label>邮件主题<n-input v-model:value="template['subject_'+lang]" maxlength="200"/></label>
        <label>邮件正文<n-input v-model:value="template['body_'+lang]" type="textarea" :rows="10" maxlength="16000"/></label>
        <small>可用变量 {{kind==='pool_return'?'{participant} {items} {returned_date} {expected_send_date} {return_address}':'{institution} {postmark}'}} {letter_no} {site_name}</small>
        <div class="actions">
          <n-button size="small" @click="restore">恢复当前语言默认值</n-button>
          <n-popconfirm @positive-click="testMail">
            <template #trigger><n-button size="small" :disabled="busy">测试发信</n-button></template>
            {{preview||templates[kind].simulated?'模拟发送一封测试邮件？':'确认向本人已验证邮箱发送测试邮件？'}}
          </n-popconfirm>
        </div>
      </template>
      <template v-else-if="tab==='audit'">
        <label>操作类型<n-select v-model:value="filter" :disabled="busy" :options="[{value:'',label:'全部操作'},...Object.entries(auditNames).map(([value,label])=>({value,label}))]" @update:value="v=>{filter=v;readMore(false)}"/></label>
        <div v-for="r in audit" :key="r.id" class="row log">
          <span><strong>{{auditNames[r.action]||r.action}}</strong><small>{{r.actor_name|| (r.actor==='system'?'系统':'管理员')}} · {{r.target_name|| (r.target==='platform'?'站点设置':r.target?.slice(0,8))}}</small></span>
          <span class="spacer"/><small>{{stamp(r.created_at)}}</small>
        </div>
        <small v-if="!audit.length">暂无操作记录。</small>
        <n-button v-if="cursor" :loading="busy" @click="readMore(true)">加载更多</n-button>
      </template>
      <div v-if="!['email','security','audit'].includes(tab)" class="actions save-row">
        <n-button attr-type="submit" type="primary" :loading="busy">{{tab==='templates'?'保存当前类型模板及开关':'保存更改'}}</n-button>
      </div>
    </form>
    <p v-if="problem||message" role="status" :class="['feedback',problem?'danger':'muted']">{{problem||message}}</p>
    <Users v-if="tab==='profile'&&!loading&&!failure&&s.can_invite&&!user?.is_admin" personal/>
  </section>
</div>
</template>
<style scoped>
.row{flex-wrap:wrap;overflow-wrap:anywhere}.row span small{display:block}
.split{padding-top:18px;border-top:1px solid var(--line)}
.feedback{margin-top:14px;font-size:13px;line-height:1.65}
.log+.log{border-top:1px solid var(--line);padding-top:12px}
@media(max-width:520px){.grid2{grid-template-columns:1fr}}
.settings-grid{max-width:770px;margin:12px auto;display:grid;gap:23px}
.setting-head p{margin-top:8px}.form-panel{padding:28px 32px}.form-panel .search-result{border-bottom:0;padding:6px 0}
.identity{display:flex;align-items:center;gap:16px;margin-bottom:6px}.identity span{display:grid;gap:3px}.identity strong{font-size:17px}.avatar{width:54px;height:54px;font-size:21px}
.save-row{padding-top:20px;border-top:1px solid var(--line);justify-content:flex-end;margin-top:9px}
@media(max-width:900px){.settings-grid{gap:15px;margin:0 auto;grid-template-columns:minmax(0,1fr)}.form-panel{padding:20px}}
</style>
