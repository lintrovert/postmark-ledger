<script setup lang="ts">
import {ref,computed,watch} from 'vue'
import {NInputNumber} from 'naive-ui'
import {dayInChina,dispatchAdvice,mailSummary,type Period} from './stampTime'
const props=defineProps<{stamps:Period[]}>()
const emit=defineEmits<{change:[boolean]}>()
const day=ref(dayInChina()),days=ref(3),margin=ref(1)
const advice=computed(()=>dispatchAdvice(props.stamps,day.value,days.value,margin.value))
const blocked=computed(()=>!day.value||day.value<dayInChina()||advice.value.closed||advice.value.clash)
watch([blocked,day,days,margin,()=>props.stamps],()=>emit('change',blocked.value),{immediate:true})
</script>
<template>
<details class="mail-plan" :open="!!advice.date||advice.closed||advice.clash">
 <summary :class="{warn:advice.risk||blocked}">{{advice.message}}</summary>
 <div class="plan-inputs">
  <label>计划交寄<input aria-label="计划交寄日期" type="date" :min="dayInChina()" v-model="day"/></label>
  <label>在途（天）<n-input-number aria-label="在途天数" v-model:value="days" :min="1" :max="180" :precision="0" :clearable="false" :show-button="false"/></label>
  <label>预留（天）<n-input-number aria-label="预留天数" v-model:value="margin" :clearable="false" :min="0" :max="60" :precision="0" :show-button="false"/></label>
 </div>
 <small v-if="day&&day>=dayInChina()">预计 {{advice.arrival}} 到局，仅供参考。按寄出邮戳截止的项目不扣在途天数。</small>
 <small v-else class="danger">请选择今天或之后的日期。</small>
 <small v-for="(s,i) in stamps" :key="i">{{'stamp_name' in s?s.stamp_name+' · ':''}}{{mailSummary(s)}} <a v-if="s.mail?.source_url?.startsWith('https://')" :href="s.mail.source_url" target="_blank" rel="noopener noreferrer">公告原文</a></small>
</details>
</template>
<style scoped>
.mail-plan{font-size:13px;line-height:1.65}.mail-plan small{display:block;margin-top:5px}.mail-plan summary{cursor:pointer;color:var(--blue)}.mail-plan .warn{color:var(--sub);font-weight:600}
.plan-inputs{margin:10px 0;display:grid;grid-template-columns:minmax(138px,1.6fr) repeat(2,minmax(74px,1fr));gap:8px;align-items:end}
.plan-inputs label{min-width:0}.plan-inputs input[type=date]{width:100%;min-width:0;font:inherit;background:var(--paper);color:inherit;padding:6px;border:1px solid var(--line);border-radius:7px;min-height:38px}
@media(max-width:570px){.plan-inputs{grid-template-columns:1fr 1fr}.plan-inputs label:first-child{grid-column:1/-1}}
</style>
