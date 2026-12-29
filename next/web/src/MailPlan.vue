<script setup lang="ts">
import {ref,computed,watch} from 'vue'
import {uiFill,uiText} from './locale'
import {NInputNumber} from 'naive-ui'
import {dayInChina,dispatchAdvice,stampTime,mailSummary,type Period,type DeliveryPlan} from './stampTime'
const props=defineProps<{stamps:Period[];initial?:DeliveryPlan|null;target?:string;address:string;postal:string;original?:string;zip?:string}>()
const emit=defineEmits<{change:[boolean,DeliveryPlan|undefined];address:[string,string]}>()
const day=ref(props.initial?.planned_date||(props.stamps.length?dayInChina():'')),days=ref(props.initial?.transit_days??3),margin=ref(props.initial?.margin_days??1)
const advice=computed(()=>dispatchAdvice(props.stamps,day.value,days.value,margin.value,props.target))
const blocked=computed(()=>!!(day.value||props.stamps.length)&&(!day.value||day.value<dayInChina()||!days.value||margin.value==null||advice.value.closed||advice.value.clash))
const candidates=computed(()=>[...new Map(props.stamps.filter(s=>s.mail?.address&&!s.mail.address_conflict).map(s=>[s.mail!.address+'|'+s.mail!.postal_code,s.mail!])).values()])
const conflict=computed(()=>candidates.value.length>1||props.stamps.some(s=>s.mail?.address_conflict))
const original=computed(()=>props.initial?.office_address||props.original||'')
const zip=computed(()=>props.initial?.office_address?props.initial.office_postal||'':props.zip||'')
const plan=computed<DeliveryPlan|undefined>(()=>!day.value?undefined:{
 planned_date:day.value,transit_days:days.value,margin_days:margin.value,
 office_address:original.value||props.address,office_postal:original.value?zip.value:props.postal,
 mail_address:props.address,mail_postal:props.postal,
 stamps:props.stamps.map(({stamp_name,stamp_kind,stamp_no,valid_from,valid_until,mail})=>({stamp_name,stamp_kind,stamp_no,valid_from,valid_until,mail}))
})
watch([blocked,plan],()=>emit('change',blocked.value,plan.value),{immediate:true,deep:true})
</script>
<template>
<details class="mail-plan" :open="!!advice.date||advice.risk||!!candidates.length||!!initial">
 <summary :class="{warn:advice.risk||blocked}">{{day?(advice.date&&!advice.risk?uiFill('建议最晚 {0} 交寄。',advice.date):uiText(advice.message)):uiText('设置交寄计划（可选）')}}</summary>
 <div class="plan-inputs">
  <label>计划交寄<input aria-label="计划交寄日期" type="date" :min="dayInChina()" v-model="day"/></label>
  <label>在途（天）<n-input-number aria-label="在途天数" v-model:value="days" :min="1" :max="180" :precision="0" :clearable="false" :show-button="false"/></label>
  <label>预留（天）<n-input-number aria-label="预留天数" v-model:value="margin" :clearable="false" :min="0" :max="60" :precision="0" :show-button="false"/></label>
 </div>
 <small v-if="day&&day>=dayInChina()">{{uiFill('预计 {0} 到局',advice.arrival)}}<template v-if="advice.date&&advice.risk"> · {{uiFill('建议最晚 {0} 交寄。',advice.date)}}</template> {{advice.estimated?uiText('根据戳期估算，未确认收件截止日。'):stamps.some(s=>s.mail?.send_by)?uiText('交寄截止按寄出日期核对。'):''}}</small>
 <small v-else-if="blocked" class="danger">请选择今天或之后的日期。</small>
 <small v-if="advice.unknown">请核实函寄条件与收件地址。</small>
 <small v-for="(s,i) in stamps" :key="i">{{[s.stamp_name,stampTime(s),mailSummary(s)].filter(Boolean).join(' · ')}} <a v-if="s.mail?.source_url?.startsWith('https://')" :href="s.mail.source_url" target="_blank" rel="noopener noreferrer">公告原文</a></small>
 <div v-if="conflict" class="danger">发现不同函寄地址，请分开寄或手工核对。</div>
 <div v-for="m in candidates" :key="m.address+'|'+m.postal_code" class="source">
  <b>公告函寄地址</b> {{m.postal_code}} {{m.address}}
  <button type="button" v-if="!conflict&&(address!==m.address||!!m.postal_code&&postal!==m.postal_code)" class="linky" @click="emit('address',m.address!,m.postal_code||'')">采用此地址</button>
 </div>
 <div v-if="original&&(original!==address||!!zip&&zip!==postal)" class="source">
  <b>原网点地址</b> {{zip}} {{original}}
  <button type="button" class="linky" @click="emit('address',original,zip)">恢复网点地址</button>
 </div>
</details>
</template>
<style scoped>
.mail-plan{font-size:13px;line-height:1.65}.mail-plan small{display:block;margin-top:5px}.mail-plan summary{cursor:pointer;color:var(--blue)}.source{margin-top:8px;overflow-wrap:anywhere}.source button{display:block;margin-top:4px}.mail-plan .warn{color:var(--blue);font-weight:600}
.plan-inputs{margin:10px 0;display:grid;grid-template-columns:minmax(138px,1.6fr) repeat(2,minmax(74px,1fr));gap:8px;align-items:end}
.plan-inputs label{min-width:0}.plan-inputs input[type=date]{width:100%;min-width:0;font:inherit;background:var(--paper);color:inherit;padding:6px;border:1px solid var(--line);border-radius:7px;min-height:38px}
@media(max-width:570px){.plan-inputs{grid-template-columns:1fr 1fr}.plan-inputs label:first-child{grid-column:1/-1}}
</style>
