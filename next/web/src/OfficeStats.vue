<script setup lang="ts">
import {ref,onMounted} from 'vue'
import {NButton,NInput} from 'naive-ui'
import {api} from './core'
import {uiCount,uiText} from './locale'
const labels:Record<string,string>={complete:'全部盖到',partial:'部分盖到',declined:'未受理或退回',unavailable:'缺戳或停用'}
const term=ref(''),page=ref(1),rows=ref<any[]>([]),total=ref(0),busy=ref(false),error=ref('')
const ratio=(n:number,d:number)=>d?(100*n/d).toFixed(1)+'%':'—'
async function read(p=1){
 if(busy.value)return
 busy.value=true;error.value=''
 try{
  const r=await api('office-stats?page='+p+'&q='+encodeURIComponent(term.value.trim()))
  page.value=p;rows.value=r.rows;total.value=r.total
 }catch(e){error.value=(e as Error).message}finally{busy.value=false}
}
onMounted(()=>read())
</script>
<template>
<div class="stack">
 <form class="row" @submit.prevent="read(1)"><n-input v-model:value="term" placeholder="邮局、地区或邮编" :maxlength="100" clearable/><n-button :loading="busy" attr-type="submit">查询</n-button></form>
 <small>仅统计本账号。回信率以已寄信件为基数，求戳成功率只统计已填写反馈的回信。</small>
 <p class="danger" v-if="error">{{error}}</p>
 <p class="muted" v-else-if="!rows.length&&!busy">暂无已寄信件。</p>
 <section class="summary" v-for="(r,i) in rows" :key="i">
  <div class="row"><b>{{r.office}}</b><small>{{r.postal}}</small></div>
  <div class="matrix">
   <div>回信率 <b>{{ratio(r.returned,r.sent)}}</b><small>{{r.returned}} / {{r.sent}} 封</small></div>
   <div>成功率 <b>{{ratio(r.success,r.rated)}}</b><small>{{r.success}} / {{r.rated}} 封</small></div>
   <div>平均耗时 <b>{{r.returned?uiCount(Number(r.average_days.toFixed(1)),'days'):'—'}}</b><small>中位 {{r.returned?uiCount(r.median_days,'days'):'—'}}</small></div>
  </div>
  <small>{{uiText('最近全部盖到')}} · {{r.last_success||uiText('暂无记录')}}</small>
  <details class="reputation"><summary>网点反馈记录</summary>
   <small data-i18n-skip>{{r.address}}</small>
   <p>{{uiText('部分盖到')}} {{r.partial}} · {{uiText('缺戳或停用')}} {{r.unavailable}} · {{uiText('未受理或退回')}} {{r.declined}}</p>
   <small v-if="!r.rated">没有已评价回信，暂不判断受理情况。</small>
   <div v-for="(entry,j) in r.feedback" :key="j"><small>{{entry.date}} · {{uiText(labels[entry.result])}}</small><p v-if="entry.note" data-i18n-skip>{{entry.note}}</p></div>
  </details>
 </section>
 <div v-if="total>20" class="actions"><n-button :disabled="busy||page===1" @click="read(page-1)">上一页</n-button>{{page}} / {{Math.ceil(total/20)}}<n-button :disabled="busy||page*20>=total" @click="read(page+1)">下一页</n-button></div>
</div>
</template>
<style scoped>.reputation{line-height:1.75;overflow-wrap:anywhere;font-size:13px}.reputation summary{cursor:pointer;color:var(--blue)}.reputation>div{padding-top:8px;margin-top:8px;border-top:1px solid var(--line)}.summary{display:grid;gap:10px;padding:5px 0 15px;border-bottom:1px solid var(--line)}.matrix{display:grid;grid-template-columns:repeat(3,1fr);gap:8px;font-size:13px}.matrix div{display:grid;gap:2px}.matrix b{font-size:16px;font-variant-numeric:tabular-nums}</style>
