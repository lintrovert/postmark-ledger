<script setup lang="ts">
import {ref,computed} from 'vue'
import {NInput,NInputNumber,NButton,NSelect} from 'naive-ui'
import {uiText,uiCount} from './locale'
import {api,can,flash} from './core'
import ChoiceStrip from './ChoiceStrip.vue'
const props=defineProps<{row:any}>()
const data=ref<any>(),error=ref(''),busy=ref(false)
const rules=['equal','units','manual'],labels=['去程','回程','分寄']
const money=ref<number[]>([0,0,0]),manual=ref<Record<string,number>>({}),rule=ref(0)
const fen=(n:number)=>Math.round((n||0)*100)
const linked=computed(()=>data.value?.linked?.length>0)
const extra=(id:string)=>(data.value?.linked||[]).reduce((v:number,x:any)=>v+(x.member_id===id?x.amount:0),0)
const total=computed(()=>money.value.reduce((n,v,i)=>n+(i===2&&linked.value?0:fen(v)),0))
const shares=computed(()=>{
 const all=(data.value?.shares||[]) as {id:string;label:string;count:number}[]
 const sum=all.reduce((v,x)=>v+(rule.value===1?x.count:1),0)
 const list=all.map(x=>{
  const raw=total.value*(rule.value===1?x.count:1)
  return {...x,amount:rule.value===2?fen(manual.value[x.id]):Math.floor(raw/sum),fraction:raw%sum}
 })
 if(rule.value!==2){
  const left=total.value-list.reduce((v,x)=>v+x.amount,0)
  for(const x of [...list].sort((a,b)=>b.fraction-a.fraction).slice(0,left))x.amount++
 }
 return list
})
const difference=computed(()=>total.value-shares.value.reduce((v,x)=>v+x.amount,0))
const outcome=ref({result:'',note:''})
const statuses=[{value:'complete',label:'全部盖到'},{value:'partial',label:'部分盖到'},{value:'unavailable',label:'缺戳或停用'},{value:'declined',label:'未受理或退回'},{value:'',label:'不记入统计'}]
async function update(part=''){
 if(busy.value)return
 busy.value=true;error.value=''
 try{
  const [outbound,back,forward]=money.value.map(fen)
  const body=part?{letter_revision:props.row.revision,...(part==='fees'?{revision:data.value.fee_revision,fees:{outbound,return:back,forward:linked.value?0:forward,rule:rules[rule.value],manual:Object.fromEntries(shares.value.map(x=>[x.id,x.amount]))}}:{revision:data.value.outcome_revision,outcome:outcome.value})}:undefined
  const info=await api('letter-notes?id='+props.row.id,body,part?'PUT':'GET')
  data.value=info
  if(part!=='outcome'){
   const f=info.fees
   rule.value=rules.indexOf(f.rule)
   money.value=[f.outbound/100,f.return/100,(info.linked?.length?info.linked_total:f.forward)/100]
   manual.value=Object.fromEntries(info.shares.map((x:any)=>[x.id,x.amount/100]))
  }
  if(part!=='fees')outcome.value=info.outcome
  if(part){flash('已保存');window.dispatchEvent(new Event('records-updated'))}
 }catch(e){error.value=(e as Error).message}finally{busy.value=false}
}
function changeRule(v:number){
 if(v===2)manual.value=Object.fromEntries(shares.value.map(x=>[x.id,x.amount/100]))
 rule.value=v
}
</script>
<template>
<details class="notebook" @toggle="e=>{if((e.currentTarget as HTMLDetailsElement).open&&!data)update()}">
 <summary>{{row.returned_date?'求戳反馈与邮费':'邮费分摊'}}</summary>
 <p role="alert" v-if="error" class="danger">{{error}}</p>
 <div v-if="data" class="stack" :inert="busy">
  <template v-if="row.returned_date">
   <label>实际求戳结果<n-select v-model:value="outcome.result" :options="statuses.map(s=>({...s,label:uiText(s.label)}))"/></label>
   <n-input v-model:value="outcome.note" :maxlength="240" placeholder="补充说明，仅本人可见"/>
   <div class="actions" v-if="can('receive_units')&&can('manage_records')"><n-button secondary :disabled="!outcome.result&&!data.outcome_revision" @click="update('outcome')">保存反馈</n-button></div>
  </template>
  <div class="row"><b>邮费合计</b><span class="spacer"/>¥ {{((total+(data.linked_total||0))/100).toFixed(2)}}</div>
  <div class="amounts"><label v-for="(label,i) in labels" :key="i">{{uiText(label+'（元）')}}<n-input-number :aria-label="label+'邮费'" v-model:value="money[i]" :disabled="i===2&&linked" :min="0" :max="1000000" :precision="2" :show-button="false"/></label></div>
  <template v-if="linked">
   <small v-for="part in data.linked" :key="part.batch_no+part.member_id">批次 {{part.batch_no}} · 本封 ¥ {{(part.amount/100).toFixed(2)}}</small>
   <small>分寄费计入对应参与人。下方分摊规则只分配去程和回程。</small>
   <small class="danger" v-if="data.prior_forward">原手填分寄费 ¥ {{(data.prior_forward/100).toFixed(2)}} 已排除，保存将以批次费用替代。</small>
  </template>
  <ChoiceStrip label="分摊方式" :options="['按人均分','按件数','手动填写']" :value="rule" @update:value="changeRule"/>
  <small v-if="data.stale" class="danger">参与人已有变化，请重新分配。</small>
  <div v-for="r in shares" :key="r.id" class="row"><span>{{r.label}} · {{r.count}} 件</span><span class="spacer"/>
    <n-input-number v-if="rule===2" v-model:value="manual[r.id]" :aria-label="r.label+'分摊'" :precision="2" :min="0" :max="3000000" :show-button="false" style="width:130px"/>
    <b v-if="rule!==2||linked">¥ {{((r.amount+extra(r.id))/100).toFixed(2)}}</b>
  </div>
  <small v-if="difference" class="danger">{{uiCount(Math.abs(difference)/100,'fee')}}</small>
  <small>只作个人记账。可在寄回批次中统一设置跨信分摊。</small>
  <div class="actions"><n-button v-if="can('manage_records')" type="primary" :disabled="!!difference" @click="update('fees')">保存分摊</n-button></div>
 </div>
 <small v-else-if="busy">正在读取…</small>
</details>
</template>
<style scoped>.notebook{padding:14px;border:1px solid var(--line);border-radius:11px}.notebook summary{cursor:pointer;font-weight:550}.stack{margin-top:14px}.amounts{display:grid;grid-template-columns:repeat(3,minmax(0,1fr));gap:8px}.row{overflow-wrap:anywhere}.row span:first-child{min-width:0}</style>
