<script setup lang="ts">
import StampFields from './StampFields.vue'
import { computed, ref, watch } from 'vue'
import { NAlert,NButton,NCheckbox,NCollapse,NCollapseItem,NDatePicker,NInput,NInputNumber,NPopconfirm,NSelect } from 'naive-ui'
import { Check,Link,Plus,Trash2 } from '@lucide/vue'
import { api, can, dateISO, flash, preview } from './core'

type Item={id?:number,name:string,stamp_name:string,stamp_number:string,mailing_mode:string,quantity:number}
type Member={id?:number,email:string,display_name:string,return_address:string,mail_language:string,quantities:number[],allocations?:{item_id:number,quantity:number}[]}
type Plan={code_date:string|null,stamp_type:string,expected_send_date:string|null,contact_enabled:boolean,
  contact_wechat:string,contact_phone:string,contact_address:string,codes_printed?:boolean,inventory_closed?:boolean}
type Unit={id:number,member_id?:number,code:string,state:string,mailing_mode:string,origin_status:string,recipient_status:string,dispatch_status?:string,dispatch_date?:string}
type Pool={
  letter:{id:number,revision:number,requested_postmark:string,sent_date?:string,returned_date?:string},
  plan:Plan,items:Item[],members:Member[],units:Unit[],locked:boolean,notice_locked:boolean,
  messages?:{message:string,code?:string,created_at:string}[]
}
type UnitEvent={id:number,stage:string,status:string,event_date:string,can_edit:boolean,deleted:number}
const props=defineProps<{pool:Pool}>()
const emit=defineEmits<{saved:[]}>()
const clone=<T,>(v:T):T=>JSON.parse(JSON.stringify(v))
const items=ref<Item[]>([]),members=ref<Member[]>([]),units=ref<Unit[]>([]),plan=ref<Plan>(clone(props.pool.plan))
const memberIndex=ref(0),unitId=ref<number|null>(null),busy=ref(false),reading=ref(false)
const editId=ref(0),stage=ref('origin'),state=ref('received'),date=ref<string|null>(dateISO()),replacement=ref('')
const error=ref(''),history=ref<UnitEvent[]>([]),baseline=ref('')
const modes=[{label:'套寄',value:'enclosed'},{label:'实寄',value:'direct'}]
const languages=[['zh','中文'],['en','英语'],['ja','日语'],['fr','法语'],['ru','俄语']].map(([value,label])=>({value,label}))
const labels:Record<string,string>={received:'已核收',lost:'遗失',damaged:'损坏',resend:'需补寄',waiting:'待核收',missing:'缺件',batched:'已装包',sent:'已寄回',direct:'实寄',delivered:'已签收'}
const editable=computed(()=>can('manage_records')&&!busy.value)
const contents=computed(()=>editable.value&&!props.pool.locked)
const total=computed(()=>items.value.reduce((sum,i)=>sum+(i.quantity||0),0))
const retained=computed(()=>items.value.map((item,j)=>item.quantity-members.value.reduce((sum,m)=>sum+(m.quantities[j]||0),0)))
const self=computed(()=>retained.value.reduce((n,v)=>n+v,0))
const person=computed(()=>members.value[memberIndex.value])
const people=computed(()=>members.value.map((m,value)=>({value,label:m.display_name||m.email||'参与人 '+(value+1)})))
const unit=computed(()=>units.value.find(u=>u.id===unitId.value))
const unitOptions=computed(()=>units.value.map(u=>({value:u.id,label:u.code+' · '+(labels[u.state]||u.state)})))
const owner=computed(()=>members.value.find(m=>m.id===unit.value?.member_id)?.display_name||'自留')
const stages=computed(()=>{
  const u=unit.value
  if(!u||!props.pool.letter.sent_date)return []
  if(u.mailing_mode==='direct')return [{value:'recipient',label:'参与人签收'}]
  const options=[{value:'origin',label:'寄出者核收'}]
  if(u.dispatch_status==='sent')options.push({value:'recipient',label:'参与人签收'})
  return options
})
const statusOptions=computed(()=>['received','lost','damaged','resend'].map(value=>({value,label:value==='received'&&stage.value==='recipient'?'已签收':labels[value]})))
const canLink=computed(()=>unit.value&&[unit.value.state,unit.value.origin_status,unit.value.recipient_status].some(v=>['missing','lost','damaged','resend'].includes(v)))
const snapshot=()=>JSON.stringify([items.value,members.value,plan.value])
const dirty=computed(()=>baseline.value!==snapshot())
const changeCount=computed(()=>props.pool.units.length>0&&props.pool.items.some(o=>(items.value.find(i=>i.id===o.id)?.quantity||0)<o.quantity))
function reset(){
 const source=props.pool
 items.value=clone(source.items)
 members.value=clone(source.members).map(m=>({...m,quantities:items.value.map((i,k)=>m.quantities?.[k]??m.allocations?.find(a=>a.item_id===i.id)?.quantity??0)}))
 plan.value=clone(source.plan);units.value=clone(source.units);memberIndex.value=0
 baseline.value=snapshot();unitId.value=null;history.value=[];error.value=''
}
watch(()=>props.pool,reset,{immediate:true})
function addItem(){
 items.value.push({name:'明信片',stamp_name:props.pool.letter.requested_postmark||'',stamp_number:'',mailing_mode:'enclosed',quantity:1})
 members.value.forEach(m=>m.quantities.push(0))
}
function dropItem(index:number){
 items.value.splice(index,1);members.value.forEach(m=>m.quantities.splice(index,1))
}
function addMember(){
 members.value.push({display_name:'',email:'',return_address:'',mail_language:'zh',quantities:items.value.map(()=>0)})
 memberIndex.value=members.value.length-1
}
function dropMember(){
 members.value.splice(memberIndex.value,1)
 memberIndex.value=Math.max(0,memberIndex.value-1)
}
function validate(){
 if(!plan.value.code_date||!plan.value.stamp_type.trim())return '请核对编码日期和邮戳类型。'
 if(props.pool.locked)return ''
 if(items.value.some(i=>!i.name.trim()||!i.stamp_name.trim()||!Number.isInteger(i.quantity)||i.quantity<1)||total.value>1000)return '请核对载体、戳名和数量，每封最多 1000 件。'
 if(items.value.some(i=>i.mailing_mode==='direct'&&!/明信片|信封/.test(i.name)))return '只有明信片或信封可以设为实寄。'
 const stamps=new Map<string,string>(),numbers=new Set<string>()
 for(const i of items.value){
   const name=i.stamp_name.trim(),number=i.stamp_number.trim().toLowerCase()
   if(stamps.has(name)&&stamps.get(name)!==number)return '同一戳名请使用相同戳号。'
   stamps.set(name,number);numbers.add(number)
 }
 if(stamps.size>1&&(numbers.size!==stamps.size||numbers.has('')))return '请给不同的邮戳填写不同的戳号。'
 if(retained.value.some(v=>v<0))return '分配数量超出物品总数，请减少分配或增加总数。'
 const emails=new Set<string>()
 for(const [index,m] of members.value.entries()){
   const email=m.email.trim().toLowerCase()
   const invalid=!m.display_name.trim()||!m.return_address.trim()||!email.includes('@')||emails.has(email)||!m.quantities.some(n=>n>0)||m.quantities.some(n=>!Number.isInteger(n)||n<0)
   if(invalid){memberIndex.value=index;return '请检查第 '+(index+1)+' 位参与人的姓名、回邮地址和唯一邮箱，并至少分配一件物品。'}
   emails.add(email)
 }
 return ''
}
async function save(){
 if(!editable.value||!dirty.value)return
 error.value=validate()
 if(error.value)return
 const p=props.pool
 const form={revision:p.letter.revision,plan:plan.value,...(p.locked?{}:{
  items:items.value.map(({id,name,stamp_name,stamp_number,mailing_mode,quantity})=>({id,name,stamp_name,stamp_number,mailing_mode,quantity})),
  members:members.value.map(({display_name,email,return_address,mail_language,quantities})=>({display_name,email,return_address,mail_language,quantities}))
 })}
 await mutate('分配与寄回设置已保存',async()=>{
   if(!preview)await api('letter-pool?letter_id='+p.letter.id,form,'PUT')
   baseline.value=snapshot()
 })
}
let sequence=0
function clearEvent(){
 editId.value=0;state.value='received';stage.value=stages.value[0]?.value||'origin'
 date.value=dateISO();replacement.value=''
}
watch(unitId,async id=>{
 const seq=++sequence
 clearEvent();history.value=[];error.value='';reading.value=false
 if(!id||preview)return
 reading.value=true
 try{
   const r=await api('unit-events?unit_id='+id)
   if(seq===sequence)history.value=r.events
 }catch(e){if(seq===sequence)error.value=(e as Error).message}
 finally{if(seq===sequence)reading.value=false}
})
async function mutate(text:string,work:()=>Promise<void>){
 if(busy.value)return
 const p=props.pool
 busy.value=true;error.value=''
 try{
   await work()
   if(p!==props.pool)return
   clearEvent()
   flash((preview?'原型演示 · ':'')+text)
   emit('saved')
 }catch(e){error.value=(e as Error).message}
 finally{busy.value=false}
}
function startEdit(e:UnitEvent){editId.value=e.id;stage.value=e.stage;state.value=e.status;date.value=e.event_date}
async function updateUnit(action:'delete'|'link'|'event'|'revoke',id=0){
 const u=unit.value
 if(!u||dirty.value)return
 const revision=props.pool.letter.revision
 await mutate(({delete:'已删除单件',link:'已关联补件',event:'状态已保存',revoke:'已撤销登记'})[action],async()=>{
  if(action==='link'){
   if(!replacement.value.trim()||replacement.value.trim()===u.code)throw Error('请输入新建补件的完整编码。')
   if(!preview)await api('workdesk',{action:'link',original:u.code,replacement:replacement.value.trim()})
   return
  }
  if(action==='delete'){
   if(!preview)await api('unit-delete',{unit_id:u.id,revision},'DELETE')
   units.value=units.value.filter(row=>row.id!==u.id);unitId.value=null
   return
  }
  const revoke=action==='revoke'
  if(!revoke&&(!date.value||date.value>dateISO()||date.value<(stage.value==='recipient'&&u.dispatch_date||props.pool.letter.sent_date||'')))throw Error('请核对状态日期。')
  const input={unit_id:u.id,revision,event_id:revoke?id:editId.value,stage:stage.value,status:state.value,event_date:date.value}
  if(!preview)await api('unit-events',input,revoke?'DELETE':editId.value?'PUT':'POST')
  else {
   const e=history.value.find(row=>row.id===input.event_id)
   if(e)Object.assign(e,revoke?{deleted:1}:{status:state.value,event_date:date.value})
   else history.value.unshift({id:Date.now(),event_date:date.value!,status:state.value,stage:stage.value,can_edit:true,deleted:0})
  }
 })
}
</script>

<template>
<div class="stack allocation">
  <div class="actions">
    <small>共 {{total}} 件 · {{members.length}} 人参与 · 自留 {{self}} 件</small>
    <span class="spacer"/><small v-if="pool.locked">分配已锁定</small>
  </div>
  <n-collapse :accordion="true">
    <n-collapse-item title="物品与数量" name="items">
      <div class="stack">
        <div v-for="(i,j) in items" :key="i.id||'new-'+j" class="unit stack">
          <div class="row"><strong>明细 {{j+1}}</strong><span class="spacer"/>
            <small :class="{danger:retained[j]<0}">{{retained[j]<0?'超出 '+(-retained[j])+' 件':'自留 '+retained[j]+' 件'}}</small>
            <n-popconfirm v-if="contents&&(!i.id||can('remove_records'))" @positive-click="dropItem(j)">
              <template #trigger><n-button size="tiny" quaternary aria-label="移除明细"><Trash2/></n-button></template>移除这行和对应的分配？
            </n-popconfirm>
          </div>
          <div class="grid2">
            <StampFields v-model:value="i.stamp_name" :disabled="!!i.id||!contents">
            <label>戳号<n-input v-model:value="i.stamp_number" :disabled="!!i.id||!contents" maxlength="32" placeholder="多戳时必填"/></label></StampFields>
            <label>载体<n-input v-model:value="i.name" :disabled="!!i.id||!contents" maxlength="32"/></label>
            <label>寄递方式<n-select v-model:value="i.mailing_mode" :disabled="!!i.id||!contents" :options="modes"/></label>
          </div>
          <label class="row">总数<span class="spacer"/><n-input-number v-model:value="i.quantity" :disabled="!contents" :min="1" :max="1000" :precision="0" style="width:130px"/></label>
        </div>
        <n-button v-if="contents" :disabled="items.length>=50" @click="addItem"><template #icon><Plus/></template>添加载体</n-button>
        <small v-if="!items.length">尚未设置物品明细。</small>
        <small v-if="pool.plan.codes_printed">已打印的编码会保留。删除实物后，请作废相应旧标签。</small>
      </div>
    </n-collapse-item>
    <n-collapse-item title="合寄人分配" name="members">
      <div class="stack">
        <div class="row">
          <n-select v-if="members.length" v-model:value="memberIndex" :options="people" filterable :disabled="busy"/>
          <n-button v-if="contents" :disabled="members.length>=100||!items.length" @click="addMember"><template #icon><Plus/></template>参与人</n-button>
        </div>
        <small v-if="!items.length">请先添加物品，再分配数量。</small>
        <small v-else-if="!person">未分配的物品由寄出人自留。</small>
        <template v-if="person">
          <div class="grid2">
            <label>参与人称呼<n-input v-model:value="person.display_name" maxlength="128" :disabled="!contents"/></label>
            <label>邮件语言<n-select v-model:value="person.mail_language" :options="languages" :disabled="!contents"/></label>
          </div>
          <label>参与邮箱<n-input v-model:value="person.email" maxlength="254" :disabled="!contents" placeholder="邮箱用于关联参与账号"/></label>
          <label>回邮地址<n-input type="textarea" v-model:value="person.return_address" maxlength="2000" :rows="2" :disabled="!contents"/></label>
          <label v-for="(i,j) in items" :key="j" class="row">
            <span>{{i.stamp_name}} · {{i.name}}<small :class="{danger:retained[j]<0}">余 {{retained[j]}} / {{i.quantity}} 件</small></span>
            <span class="spacer"/><n-input-number v-model:value="person.quantities[j]" :min="0" :max="i.quantity||0" :precision="0" :disabled="!contents" style="width:130px;flex-shrink:0"/>
          </label>
          <n-popconfirm v-if="contents" @positive-click="dropMember">
            <template #trigger><n-button size="small" tertiary>移除此参与人</n-button></template>移除后相应物品将转为自留，保存后生效。
          </n-popconfirm>
        </template>
      </div>
    </n-collapse-item>
    <n-collapse-item title="编码、寄回日期与公开联系信息" name="plan">
      <div class="stack">
        <label>编码日期<n-date-picker type="date" v-model:formatted-value="plan.code_date" value-format="yyyy-MM-dd" :disabled="!!units.length||!editable" :clearable="false"/></label>
        <label>邮戳类型<n-input v-model:value="plan.stamp_type" maxlength="32" :disabled="!!units.length||!editable"/></label>
        <label>预计寄回日期<n-date-picker type="date" v-model:formatted-value="plan.expected_send_date" value-format="yyyy-MM-dd" :disabled="pool.notice_locked||!editable" clearable/></label>
        <n-checkbox v-model:checked="plan.contact_enabled" :disabled="!editable">允许持码人查看联系方式</n-checkbox>
        <template v-if="plan.contact_enabled">
          <small>扫码后可以查看下列内容。参与人模式会隐藏联系地址。</small>
          <label>微信号<n-input v-model:value="plan.contact_wechat" maxlength="128" :disabled="!editable"/></label>
          <label>手机号<n-input v-model:value="plan.contact_phone" maxlength="64" :disabled="!editable"/></label>
          <label>联系地址<n-input type="textarea" v-model:value="plan.contact_address" maxlength="2000" :rows="2" :disabled="!editable"/></label>
        </template>
      </div>
    </n-collapse-item>
    <n-collapse-item v-if="units.length" title="逐件登记与补寄" name="units">
      <div class="stack">
        <small v-if="dirty">请保存或还原分配和设置后，再登记单件状态。</small>
        <n-select v-model:value="unitId" :disabled="busy||dirty" :options="unitOptions" placeholder="查找或选择单件编码" filterable/>
        <template v-if="unit&&!dirty">
          <div class="row"><strong>{{owner}}</strong><small>{{unit.mailing_mode==='direct'?'实寄':'套寄'}} · {{labels[unit.state]||unit.state}}</small></div>
          <n-popconfirm v-if="!pool.locked&&can('remove_records')" @positive-click="updateUnit('delete')">
            <template #trigger><n-button :disabled="busy||reading">删除未寄出单件</n-button></template>确认删除 {{unit.code}}？对应数量会减少一件。
          </n-popconfirm>
          <template v-if="stages.length&&can('receive_units')">
            <div class="grid2">
              <label>登记环节<n-select v-model:value="stage" :options="stages" :disabled="busy||!!editId"/></label>
              <label>状态<n-select v-model:value="state" :options="statusOptions" :disabled="busy"/></label>
            </div>
            <label>状态日期<n-date-picker type="date" v-model:formatted-value="date" value-format="yyyy-MM-dd" :clearable="false" :disabled="busy"/></label>
            <div class="actions">
              <n-button v-if="editId" :disabled="busy" @click="clearEvent">取消修改</n-button>
              <n-popconfirm @positive-click="updateUnit('event')">
                <template #trigger><n-button type="primary" :disabled="reading" :loading="busy">{{editId?'保存登记修改':'登记状态'}}</n-button></template>
                确认更新 {{unit.code}} 的状态？{{stage==='origin'&&!pool.letter.returned_date?'同时记录整封信已收到。':''}}
              </n-popconfirm>
            </div>
          </template>
          <div v-if="canLink&&can('manage_records')" class="stack unit">
            <label>关联新建补件<n-input v-model:value="replacement" maxlength="200" placeholder="同一参与人的新补件编码" :disabled="busy"/></label>
            <n-popconfirm @positive-click="updateUnit('link')">
              <template #trigger><n-button :disabled="busy||!replacement.trim()"><template #icon><Link/></template>关联补件</n-button></template>
              确认将 {{replacement}} 关联为 {{unit.code}} 的补件？
            </n-popconfirm>
          </div>
          <p class="muted" v-if="reading">正在读取历史…</p>
          <div v-for="e in history" :key="e.id" class="actions log">
            <small>{{e.event_date}} · {{e.stage==='origin'?'原件':'寄回'}} · {{e.status==='received'&&e.stage==='recipient'?'已签收':labels[e.status]}} {{e.deleted?'（已撤销）':''}}</small>
            <span class="spacer"/>
            <template v-if="e.can_edit&&can('receive_units')&&!e.deleted">
              <n-button text type="primary" :disabled="busy" @click="startEdit(e)">修改</n-button>
              <n-popconfirm @positive-click="updateUnit('revoke',e.id)">
                <template #trigger><n-button text :disabled="busy">撤销</n-button></template>确认撤销这次登记？历史记录将保留。
              </n-popconfirm>
            </template>
          </div>
        </template>
      </div>
    </n-collapse-item>
    <n-collapse-item v-if="pool.messages?.length" :title="'扫码留言 · '+pool.messages.length" name="messages">
      <div v-for="(m,index) in pool.messages" :key="index" class="log">
        <small>{{m.created_at}} · {{m.code||'总包'}}</small>
        <p>{{m.message}}</p>
      </div>
    </n-collapse-item>
  </n-collapse>
  <n-alert v-if="error" type="error">{{error}}</n-alert>
  <div v-if="dirty&&can('manage_records')" class="actions">
    <n-button :disabled="busy" @click="reset">还原</n-button><span class="spacer"/>
    <n-popconfirm @positive-click="save">
      <template #trigger><n-button type="primary" :loading="busy"><template #icon><Check/></template>保存分配与设置</n-button></template>
      <div class="confirm-text">
        <p>核对 {{total}} 件物品，{{members.length}} 位参与人，自留 {{self}} 件。</p>
        <p v-if="changeCount">减少数量将删除对应的实物编码。</p>
        <p v-if="plan.contact_enabled">持码人可查看已填写的联系方式。</p>
      </div>
    </n-popconfirm>
  </div>
</div>
</template>
<style scoped>
.allocation{border-block:1px solid var(--line);padding:15px 0 20px;overflow-wrap:anywhere}
.allocation .stack{gap:14px}.allocation .unit{padding:14px;background:var(--soft);border-radius:10px}
.allocation .row>span>small{display:block}.allocation .log{padding:10px 0;border-top:1px solid var(--line);font-size:13px}
.allocation .log p{white-space:pre-wrap}.allocation .actions{gap:8px}.confirm-text{max-width:min(285px,65vw);line-height:1.65}
</style>
