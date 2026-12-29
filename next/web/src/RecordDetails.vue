<script setup lang="ts">
import SavedPlan from './SavedPlan.vue'
import LetterNotes from './LetterNotes.vue'
import {user as currentViewer} from './core'
import {ref,computed,reactive} from 'vue'
import {NButton,NInput,NSelect,NPopconfirm,NAlert} from 'naive-ui'
import {api,preview,can,go,drawer,flash,refresh,dateISO,records,mode} from './core'
import PhotoLibrary from './PhotoLibrary.vue'
import StampFields from './StampFields.vue'
import PoolEdit from './PoolEdit.vue'
const props=defineProps<{row:any,pool?:any}>()
const emit=defineEmits<{saved:[]}>()
const card=computed(()=>props.row.record_kind==='postcard')
const edit=ref(false),busy=ref(false),err=ref(''),notice=ref<any>(),tracking=ref<any>(),leg=ref('outbound')
const form=reactive<any>({})
const permitted=can('manage_records')
const fields=['institution_name','address','recipient_name','postal_code','notes','return_address','requested_postmark','postmark_date','tracking_number','return_tracking_number','postcard_subject','notification_email','return_carrier','outbound_carrier','destination_scope','destination_country','mail_language']
const carriers=['china-post','sf','yto','zto','ups','fedex'].map((value,i)=>({value,label:['中国邮政','顺丰','圆通','中通','UPS','FedEx'][i]}))
function start(){
 for(const field of fields)form[field]=props.row[field]||''
 form.destination_scope||='domestic';form.mail_language||='zh';form.return_carrier||='china-post';form.outbound_carrier||='china-post'
 edit.value=true
}
async function run(fn:()=>Promise<void>){
 if(busy.value)return
 busy.value=true;err.value=''
 try{await fn()}catch(e){err.value=(e as Error).message}finally{busy.value=false}
}
async function save(remove=false){
 await run(async()=>{
   const body=remove?{revision:props.row.revision}:{...form,postmark_date:form.postmark_date||null,revision:props.row.revision}
   if(preview){
     if(remove)records.value=records.value.filter(r=>r.id!==props.row.id)
     else Object.assign(props.row,form)
   }else await api('letters?id='+props.row.id,body,remove?'DELETE':'PUT')
   if(remove)drawer.value=false
   else{edit.value=false;emit('saved')}
   await refresh();window.dispatchEvent(new Event('records-updated'))
   flash(remove?'已删除信件':'已保存信件')
 })
}
function track(update=false){
 void run(async()=>{
   tracking.value=null
   const url='letter-tracking?leg='+leg.value+'&id='+props.row.id
   tracking.value=preview?{reason:'预览不查询真实单号。'}:await api(url,update?{}:undefined)
 })
}
function mail(id?:number){
 void run(async()=>{
   notice.value=null
   const url='letter-mail?id='+props.row.id+(id?'&member_id='+id:'')
   const info=preview?{subject:'回收通知预览',body:'演示数据，不发送邮件。',enabled:false}:await api(url)
   notice.value={...info,url}
 })
}
async function deliver(){
 await run(async()=>{
   if(preview||!notice.value?.enabled)return
   const n=notice.value
   const result=await api(n.url,{action:'send',confirm:true,preview_digest:n.preview_digest})
   notice.value=null;flash(result.simulated?'模拟发送成功':'通知已提交');emit('saved')
 })
}
</script>
<template>
<div class="stack">
 <div class="actions">
  <n-button v-if="permitted" size="small" @click="edit?edit=false:start()">{{edit?'取消修改':'编辑资料'}}</n-button>
  <n-button size="small" v-if="can('print_labels')" @click="drawer=false;go('print/'+row.id)">打印与导出</n-button>
  <n-button v-if="pool&&!pool.plan.inventory_closed&&row.returned_date&&can('receive_units')" size="small" @click="mode='receive'">继续核收</n-button>
  <n-popconfirm v-if="can('remove_records')" @positive-click="save(true)"><template #trigger><n-button size="small" type="error" quaternary>删除</n-button></template>确认删除这封信和相关明细？</n-popconfirm>
 </div>
 <form v-if="edit" class="stack" @submit.prevent="save()">
  <div class="grid2"><label>收件机构<n-input v-model:value="form.institution_name"/></label><label>收件人<n-input v-model:value="form.recipient_name"/></label></div>
  <div class="grid2"><label>邮编<n-input v-model:value="form.postal_code"/></label><label v-if="!card">寄递范围<n-select v-model:value="form.destination_scope" :options="[{value:'domestic',label:'中国大陆'},{value:'international',label:'其他国家或地区'}]"/></label></div>
  <label v-if="form.destination_scope==='international'">国家或地区<n-input v-model:value="form.destination_country"/></label>
  <label>收件地址<n-input type="textarea" :rows="2" v-model:value="form.address"/></label>
  <div v-if="!card" class="grid2"><template v-if="row.requested_postmark?.match(/[、／]/)"><label>邮戳明细<n-input v-model:value="form.requested_postmark"/></label><label>所求日期<input type="date" v-model="form.postmark_date"/></label></template><StampFields v-else v-model:value="form.requested_postmark"><label>所求日期<input type="date" v-model="form.postmark_date"/></label></StampFields></div>
  <div v-else class="grid2"><label>明信片主题<n-input v-model:value="form.postcard_subject"/></label><label>通知邮箱<n-input v-model:value="form.notification_email"/></label></div>
  <div class="grid2"><label>物流公司<n-select :options="carriers" v-model:value="form.outbound_carrier"/></label><label>寄出单号<n-input v-model:value="form.tracking_number"/></label></div>
  <div class="grid2" v-if="!card"><label>回邮公司<n-select :options="carriers" v-model:value="form.return_carrier"/></label><label>回邮单号<n-input v-model:value="form.return_tracking_number"/></label></div>
  <label>单独回邮地址<n-input v-model:value="form.return_address"/></label><label>备注<n-input type="textarea" :rows="2" v-model:value="form.notes"/></label>
  <n-button type="primary" :loading="busy" attr-type="submit">保存信件</n-button>
 </form>
 <n-alert v-if="err" type="warning">{{err}}</n-alert>
 <SavedPlan v-if="pool&&!edit&&!card&&!preview&&!currentViewer?.read_only_demo" :key="'plan'+row.revision" :row="row" @saved="emit('saved')"/>
 <LetterNotes v-if="pool&&!edit&&!card&&!preview&&!currentViewer?.read_only_demo" :key="row.letter_no+':'+row.revision" :row="row"/>
 <PoolEdit v-if="pool&&!edit" :pool="pool" @saved="emit('saved')"/>
 <details v-if="row.sent_date&&!card" class="expander"><summary>物流进度</summary><div class="stack">
   <div class="actions"><n-select v-model:value="leg" style="width:110px" :options="[{value:'outbound',label:'寄出'},{value:'return',label:'回邮'}]" @update:value="tracking=null"/>
   <n-button :disabled="busy" @click="track()">读取轨迹</n-button>
   <n-popconfirm v-if="tracking?.can_refresh" @positive-click="track(true)"><template #trigger><n-button>刷新</n-button></template>将运单号发送给已配置的物流服务商？</n-popconfirm></div>
   <template v-if="tracking"><small>{{tracking.carrier}} {{tracking.number}} {{tracking.reason||tracking.result?.status}}</small><p v-for="e in tracking.result?.events" :key="e.time">{{e.time}} · {{e.description}}</p></template>
 </div></details>
 <details v-if="can('notifications')&&(card||pool?.members?.length)" class="expander"><summary>通知与邮件预览</summary>
  <div class="actions"><n-button v-if="card" @click="mail()">预览明信片通知</n-button>
  <n-button v-for="m in pool?.members" :key="m.id" @click="mail(m.id)">预览 · {{m.display_name}}</n-button></div>
  <div class="notice" v-if="notice"><strong>{{notice.subject}}</strong><small>{{notice.email}}</small><p style="white-space:pre-wrap">{{notice.body}}</p>
   <n-popconfirm v-if="notice.enabled" @positive-click="deliver"><template #trigger><n-button type="primary" :loading="busy">确认通知</n-button></template>将向预览收件人发送这封邮件，是否继续？</n-popconfirm><small v-else>尚未启用邮件服务。</small>
  </div>
 </details>
 <PhotoLibrary v-if="can('gallery')&&(card||row.returned_date)" :letter="row.id"/>
</div>
</template>
<style scoped>.expander{padding:14px;border:1px solid var(--line);border-radius:11px}.expander summary{cursor:pointer;font-weight:550}.expander[open] summary{margin-bottom:14px}input[type=date]{border-radius:7px;border:1px solid var(--line);background:var(--paper);padding:8px;width:100%;min-width:0}</style>
