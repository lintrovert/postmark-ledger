<script setup lang="ts">
import {uiFill,uiText} from './locale'
import {computed,onMounted,ref} from 'vue'
import {NButton,NInput,NPopconfirm} from 'naive-ui'
import {api,can,flash} from './core'
import {dayInChina,dispatchAdvice,type DeliveryPlan} from './stampTime'
import MailPlan from './MailPlan.vue'
const props=defineProps<{row:any;sendDay?:string}>()
const emit=defineEmits<{saved:[]}>()
const info=ref<{plan:DeliveryPlan|null;revision:number;letter_revision:number}>(),changed=ref<DeliveryPlan>()
const blocked=ref(false),busy=ref(false),message=ref(''),editing=ref(false)
const addr=ref(''),postal=ref(''),plan=computed(()=>info.value?.plan)
const check=computed(()=>plan.value?dispatchAdvice(plan.value.stamps,props.sendDay||plan.value.planned_date,plan.value.transit_days,plan.value.margin_days,props.row.postmark_date):null)
const url='mail-plan?id='+props.row.id
function edit(){addr.value=props.row.address;postal.value=props.row.postal_code;message.value='';editing.value=true}
async function load(){
 try{info.value=await api(url)}catch(e){message.value=(e as Error).message}
}
onMounted(load)
async function save(clear=false){
 if(!info.value||busy.value||(!clear&&(blocked.value||!changed.value)))return
 busy.value=true;message.value=''
 try{
  const update=changed.value?.mail_address!==props.row.address||changed.value?.mail_postal!==props.row.postal_code
  info.value=await api(url,{letter_revision:props.row.revision,revision:info.value.revision,clear,plan:clear?null:changed.value},'PUT')
  editing.value=false;flash(clear?'已清除计划':'交寄计划已保存')
  if(update&&!clear)emit('saved')
  window.dispatchEvent(new Event('records-updated'))
 }catch(e){message.value=(e as Error).message}finally{busy.value=false}
}
</script>
<template>
<section v-if="message||info&&(plan||!sendDay&&!row.sent_date&&can('manage_records'))" class="saved-plan">
 <div class="row"><b>交寄计划</b><span class="spacer"/>
  <button v-if="!sendDay&&!row.sent_date&&can('manage_records')&&!editing" type="button" @click="edit" class="linky">{{plan?'调整计划':'添加计划'}}</button>
 </div>
 <template v-if="plan&&!editing">
  <small>{{uiFill('{0} 交寄 · 在途 {1} 天 · 预留 {2} 天',plan.planned_date,plan.transit_days,plan.margin_days)}}</small>
  <small v-if="!row.sent_date&&check" :class="{danger:check.risk}">{{plan.planned_date<dayInChina()?uiText('计划日期已过。'):''}}{{check.date&&!check.risk?uiFill('建议最晚 {0} 交寄。',check.date):uiText(check.message)}}</small>
  <small v-if="plan.office_address!==row.address">{{uiText('网点地址')}} · {{plan.office_address}}</small>
  <small v-if="plan.mail_address!==row.address" class="danger">收件地址已改变，请重新核对函寄条件。</small>
 </template>
 <div v-if="editing" class="stack" :inert="busy">
  <MailPlan :stamps="plan?.stamps||[]" :target="row.postmark_date" :initial="plan" :address="addr" :postal="postal" :original="row.address" :zip="row.postal_code" @address="(a,p)=>{addr=a;postal=p}" @change="(b,p)=>{blocked=b;changed=p}"/>
  <label>函寄地址<n-input v-model:value="addr" type="textarea" :rows="2"/></label>
  <label>函寄邮编<n-input v-model:value="postal"/></label>
  <small>保存后将按此地址打印，名录中的原网点地址不变。</small>
  <div class="actions"><n-button size="small" @click="editing=false;message=''">取消修改</n-button>
   <n-popconfirm v-if="plan" @positive-click="save(true)"><template #trigger><n-button size="small">清除计划</n-button></template>{{uiText('清除计划将保留当前信件地址。继续吗？')}}</n-popconfirm>
   <n-button size="small" type="primary" :disabled="blocked||!changed||!addr.trim()" @click="save()">保存计划</n-button>
  </div>
 </div>
 <small v-if="message" role="alert" class="danger">{{message}}</small>
</section>
</template>
<style scoped>.saved-plan{display:grid;gap:7px;line-height:1.6;overflow-wrap:anywhere}.saved-plan b{font-weight:550}.saved-plan small{display:block}</style>
