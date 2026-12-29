<script setup lang="ts">
import {ref,computed} from 'vue'
import {NButton,NInputNumber,NPopconfirm} from 'naive-ui'
import {uiCount,uiText,uiFill} from './locale'
import {api,flash} from './core'
import ChoiceStrip from './ChoiceStrip.vue'
const props=defineProps<{id:number}>()
const data=ref<any>(),rule=ref(0),total=ref(0),manual=ref<Record<number,number>>({}),busy=ref(false),error=ref('')
const methods=['units','equal','manual']
const split=computed(()=>{
 const rows=(data.value?.cost.parts||[]) as {id:number;number:string;count:number}[]
 const sum=rows.reduce((n,p)=>n+(rule.value===0?p.count:1),0)
 const cents=Math.round((total.value||0)*100)
 const list=rows.map(p=>{
  const n=cents*(rule.value===0?p.count:1)
  return {...p,amount:rule.value===2?Math.round((manual.value[p.id]||0)*100):Math.floor(n/sum),rest:n%sum}
 })
 if(rule.value!==2){
  const left=cents-list.reduce((n,r)=>n+r.amount,0)
  for(const item of [...list].sort((a,b)=>b.rest-a.rest).slice(0,left))item.amount++
 }
 return list
})
const diff=computed(()=>Math.round((total.value||0)*100)-split.value.reduce((n,r)=>n+r.amount,0))
function change(n:number){
 if(n===2)manual.value=Object.fromEntries(split.value.map(p=>[p.id,p.amount/100]))
 rule.value=n
}
async function run(write=false,clear=false){
 if(busy.value)return
 busy.value=true;error.value=''
 try{
  const body=write?{clear,revision:data.value.revision,batch_revision:data.value.batch_revision,total:Math.round(total.value*100),rule:methods[rule.value],manual:Object.fromEntries(split.value.map(x=>[x.id,x.amount]))}:undefined
  const r=await api('batch-fees?id='+props.id,body,write?'PUT':'GET')
  data.value=r;total.value=r.cost.total/100;rule.value=methods.indexOf(r.cost.rule)
  manual.value=Object.fromEntries(r.cost.parts.map((p:any)=>[p.id,p.amount/100]))
  if(write)flash(clear?'已解除批次费用关联':'已按来源信件分摊')
 }catch(e){error.value=(e as Error).message}finally{busy.value=false}
}
</script>
<template>
<details class="batch-fees" @toggle="e=>{if((e.target as HTMLDetailsElement).open)run()}">
 <summary>跨信邮费分摊</summary>
 <div class="stack" v-if="data" :inert="busy">
  <label>本批寄回费用（元）<n-input-number v-model:value="total" :min="0" :max="1000000" :precision="2" :clearable="false"/></label>
  <ChoiceStrip label="分至来源信件" :options="['按件数','按信均分','手动填写']" :value="rule" @update:value="change"/>
  <div v-for="p in split" :key="p.id" class="row"><span>PM-{{String(p.id).padStart(6,'0')}} · {{uiFill('{0} 件',p.count)}}</span><span class="spacer"/>
   <n-input-number v-if="rule===2" v-model:value="manual[p.id]" :min="0" :precision="2" :show-button="false" style="width:118px"/>
   <b v-else>¥ {{(p.amount/100).toFixed(2)}}</b>
  </div>
  <small v-if="diff" class="danger">{{uiCount(Math.abs(diff)/100,'fee')}}</small>
  <small>保存后各封信自动计入本批分寄费，排除手填的分寄金额。取消装包时解除关联。</small>
  <div class="actions">
   <n-button size="small" type="primary" :disabled="!!diff||total==null" @click="run(true)">保存批次邮费</n-button>
   <n-popconfirm v-if="data.revision" @positive-click="run(true,true)"><template #trigger><n-button size="small">清除费用</n-button></template>{{uiText('解除各封来源信与本批费用的关联？')}}</n-popconfirm>
  </div>
 </div>
 <p v-if="error" role="alert" class="danger">{{error}}</p>
</details>
</template>
<style scoped>.batch-fees{border:1px solid var(--line);border-radius:10px;padding:14px}.batch-fees summary{font-weight:550;cursor:pointer}.batch-fees>.stack{margin-top:12px}</style>
