<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { NButton, NInput, NInputNumber, NPopconfirm, NSwitch } from 'naive-ui'
import { ChevronDown, ChevronRight, Copy, Plus, Search } from '@lucide/vue'
import { api, preview } from './core'

interface Member {
  id:string; username:string; display_name:string; email:string; status:string
  can_invite:boolean; permissions:Record<string,boolean>; ban_until?:string
}
interface Invitation {
  token_hash:string; issuer:string; expires_at:string; revoked:boolean; banned:boolean; used_by:string
}
const props=defineProps<{personal?:boolean}>()
const loading=ref(true), busy=ref(false), notice=ref(''), problem=ref(''), code=ref('')
const creating=ref(false), query=ref(''), selected=ref(''), permissions=ref<Record<string,boolean>>({})
const policy=reactive({registration_open:false,invites_enabled:false,invite_days:7})
const features=ref<Record<string,string>>({cards:'求戳信与明信片',gallery:'图片图库',notifications:'邮件通知',address:'回邮地址',manage_records:'录入及编辑',remove_records:'删除记录',receive_units:'逐件核收',send_parcels:'登记寄出',print_labels:'寄送打印',export_records:'导出记录'})
const users=ref<Member[]>([]), invites=ref<Invitation[]>([])
const draft=reactive({username:'',email:'',display_name:'',password:''})
const labels:Record<string,string>={active:'已启用',pending:'待审批',provisioning:'开通中',banned:'已停用',deleted:'已删除'}
const filtered=computed(()=>users.value.filter(u=>[u.username,u.display_name,u.email].join(' ').toLowerCase().includes(query.value.trim().toLowerCase())))
const format=(v:string)=>new Date(v).toLocaleDateString('zh-CN')
const issuer=(id:string)=>id==='root'?'管理员':users.value.find(u=>u.id===id)?.username||'成员'
const state=(i:Invitation)=>i.used_by?'已使用':i.revoked?'已废弃':i.banned?'已停用':Date.parse(i.expires_at)<=Date.now()?'已过期':'可使用'

async function load(){
  if(preview){
    users.value=[{id:'demo',username:'member',display_name:'陈禾',email:'he@example.invalid',status:'active',can_invite:false,permissions:Object.fromEntries(Object.keys(features.value).map(k=>[k,true]))}]
    policy.invites_enabled=true
    return
  }
  if(!props.personal){
    const result=await api('platform')
    users.value=result.users;features.value=result.features
    policy.registration_open=result.registration_open;policy.invites_enabled=result.invites_enabled;policy.invite_days=result.invite_days
  }
  invites.value=(await api('invites')).invites
}
async function run(work:()=>Promise<void>,msg:string){
  if(busy.value)return
  busy.value=true;notice.value=problem.value=''
  try{
    if(!preview){await work();await load()}
    notice.value=preview?'离线预览，不会提交更改。':msg
  }catch(e){problem.value=(e as Error).message}
  finally{busy.value=false}
}
function edit(u:Member){
  selected.value=selected.value===u.id?'':u.id
  permissions.value={...u.permissions}
  notice.value=problem.value=''
}
function update(u:Member,action:string,params:Record<string,unknown>={}){
  void run(async()=>{await api('platform',{id:u.id,action,...params});selected.value=''},'成员设置已更新。')
}
function create(){
  void run(async()=>{
    await api('platform',{action:'create',...draft})
    Object.assign(draft,{username:'',email:'',display_name:'',password:''});creating.value=false
  },'成员已开通。')
}
function savePolicy(){
  void run(async()=>{
    await api('platform',{action:'invite_policy',enabled:policy.invites_enabled,days:policy.invite_days})
    await api('platform',{action:'registration',enabled:policy.registration_open})
  },'注册和邀请设置已保存。')
}
function issue(){void run(async()=>{code.value=(await api('invites',{action:'invite'})).code},'邀请码已生成，请立即复制。')}
function changeInvite(i:Invitation,action:string){
  void run(async()=>{await api('invites',{action,token_hash:i.token_hash});code.value=''},'邀请码已更新。')
}
async function copy(){
  try{await navigator.clipboard.writeText(code.value);notice.value='邀请码已复制。'}catch{problem.value='请选中邀请码手动复制。'}
}
onMounted(async()=>{
  try{await load()}catch(e){problem.value=(e as Error).message}
  finally{loading.value=false}
})
</script>
<template>
<div class="stack members">
  <p v-if="loading" class="muted">正在读取设置…</p>
  <p v-if="problem||notice" role="status" :class="problem?'danger':'muted'">{{problem||notice}}</p>
  <template v-if="!loading&&!personal">
    <h3>注册与邀请</h3>
    <div class="line"><div><strong>开放注册申请</strong><small>普通申请需管理员审核后才能登录。</small></div><n-switch v-model:value="policy.registration_open" aria-label="开放注册申请"/></div>
    <div class="line"><div><strong>允许邀请码注册</strong><small>持有效邀请码的成员可以直接开通。</small></div><n-switch v-model:value="policy.invites_enabled" aria-label="允许邀请码注册"/></div>
    <div class="line">
      <label class="duration">有效期（天）<n-input-number v-model:value="policy.invite_days" :min="1" :max="3650" :precision="0"/></label>
      <n-button :loading="busy" @click="savePolicy">保存注册设置</n-button>
    </div>
    <div class="line split"><h3>成员管理 · {{users.length}}</h3>
      <n-button size="small" @click="creating=!creating;draft.password=''"><template #icon><Plus/></template>{{creating?'取消新增':'新增成员'}}</n-button>
    </div>
    <form v-if="creating" class="stack box" @submit.prevent="create">
      <div class="grid2">
        <label>登录账号<n-input v-model:value="draft.username" maxlength="64" autocomplete="off"/></label>
        <label>显示名称<n-input v-model:value="draft.display_name" maxlength="32" placeholder="默认使用账号名"/></label>
      </div>
      <label>邮箱（选填）<n-input v-model:value="draft.email" placeholder="name@example.com"/></label>
      <label>初始密码<n-input v-model:value="draft.password" type="password" show-password-on="click" autocomplete="new-password" placeholder="至少 8 位，包含两类字符"/></label>
      <n-button type="primary" attr-type="submit" :loading="busy">创建并开通</n-button>
    </form>
    <n-input v-model:value="query" placeholder="搜索用户名、显示名称或邮箱" clearable><template #prefix><Search/></template></n-input>
    <div>
      <small v-if="!filtered.length">暂无匹配成员。</small>
      <div v-for="u in filtered" :key="u.id" class="member">
        <button type="button" class="line summary" :aria-expanded="selected===u.id" @click="edit(u)">
          <span><strong>{{u.display_name||u.username}}</strong><small>{{u.username}}{{u.email?' · '+u.email:''}}</small></span>
          <span class="spacer"/><small>{{labels[u.status]||u.status}}</small><component :is="selected===u.id?ChevronDown:ChevronRight"/>
        </button>
        <div v-if="selected===u.id" class="stack box">
          <n-button v-if="u.status==='pending'||u.status==='provisioning'" type="primary" :loading="busy" @click="update(u,'approve')">审核并开通</n-button>
          <template v-else-if="u.status!=='deleted'">
            <h3>功能权限</h3>
            <div class="permissions">
              <div v-for="(label,key) in features" :key="key" class="line">{{label}}<n-switch v-model:value="permissions[key]" size="small" :aria-label="label"/></div>
            </div>
            <div class="actions"><n-button type="primary" size="small" :loading="busy" @click="update(u,'permissions',{permissions})">保存权限</n-button></div>
            <div class="line split">
              <span>成员邀请权限</span>
              <n-popconfirm @positive-click="update(u,'grant_invite',{enabled:!u.can_invite})">
                <template #trigger><n-button size="small" :disabled="busy">{{u.can_invite?'撤销邀请权限':'授予邀请权限'}}</n-button></template>
                {{u.can_invite?'撤销后，此成员签发的未使用邀请码也会失效。':'允许此成员签发邀请码？'}}
              </n-popconfirm>
            </div>
            <div class="line">
              <small>停用会注销该成员的所有登录设备。</small>
              <n-popconfirm @positive-click="update(u,u.status==='active'?'disable':'enable')">
                <template #trigger><n-button size="small" :type="u.status==='active'?'error':'default'" :disabled="busy">{{u.status==='active'?'停用账号':'重新启用'}}</n-button></template>
                确认{{u.status==='active'?'停用':'启用'}} {{u.username}}？
              </n-popconfirm>
            </div>
          </template>
          <small v-else>此账号已删除。</small>
        </div>
      </div>
    </div>
  </template>
  <template v-if="!loading">
    <div class="line split"><h3>{{personal?'我的邀请码':'邀请码管理'}}</h3><n-button :loading="busy" :disabled="!personal&&!policy.invites_enabled" @click="issue">生成邀请码</n-button></div>
    <div v-if="code" class="box"><div class="line"><code>{{code}}</code><n-button size="small" @click="copy"><template #icon><Copy/></template>复制</n-button></div><small>邀请码仅显示一次。请妥善保管。</small></div>
    <small v-if="!invites.length">还没有邀请码。</small>
    <div v-for="i in invites" :key="i.token_hash" class="line">
      <div><strong>{{state(i)}} · {{i.token_hash.slice(0,8)}}</strong><small>{{personal?'本人':issuer(i.issuer)}}签发 · {{format(i.expires_at)}} 到期</small></div>
      <div class="actions">
        <n-button v-if="!personal&&!i.revoked&&!i.used_by" size="small" @click="changeInvite(i,i.banned?'unban_invite':'ban_invite')">{{i.banned?'恢复':'暂停'}}</n-button>
        <n-popconfirm @positive-click="changeInvite(i,i.revoked||i.used_by?'delete_invite':'revoke_invite')">
          <template #trigger><n-button size="small">{{i.revoked||i.used_by?'移除':'废弃'}}</n-button></template>
          确认处理此邀请码？
        </n-popconfirm>
      </div>
    </div>
  </template>
</div>
</template>
<style scoped>
.line{display:flex;align-items:center;justify-content:space-between;gap:12px;flex-wrap:wrap}
.line small{display:block}.line :is(strong,small,code){overflow-wrap:anywhere}
.duration{display:flex;align-items:center;gap:10px}.duration .n-input-number{max-width:128px}
.split{border-top:1px solid var(--line);padding-top:20px;margin-top:5px}
.summary{width:100%;text-align:left;padding:13px 2px;flex-wrap:nowrap}.summary>span{min-width:0}.summary>small{white-space:nowrap}
.member+.member{border-top:1px solid var(--line)}
.box{padding:16px;background:var(--soft);border-radius:10px;margin-bottom:12px}
.permissions{display:grid;grid-template-columns:repeat(auto-fit,minmax(210px,1fr));gap:15px 28px;font-size:13px}
@media(max-width:540px){.grid2{grid-template-columns:1fr}.box{padding:12px}}
</style>
