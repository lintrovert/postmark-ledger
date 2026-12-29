<script setup lang="ts">
import {ref,onMounted} from 'vue'
import {NButton,NInput} from 'naive-ui'
import {api} from './core'
import {uiCount} from './locale'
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
  <small>最近全部盖到 · {{r.last_success||'暂无记录'}}</small>
 </section>
 <div v-if="total>20" class="actions"><n-button :disabled="busy||page===1" @click="read(page-1)">上一页</n-button>{{page}} / {{Math.ceil(total/20)}}<n-button :disabled="busy||page*20>=total" @click="read(page+1)">下一页</n-button></div>
</div>
</template>
<style scoped>.summary{display:grid;gap:10px;padding:5px 0 15px;border-bottom:1px solid var(--line)}.matrix{display:grid;grid-template-columns:repeat(3,1fr);gap:8px;font-size:13px}.matrix div{display:grid;gap:2px}.matrix b{font-size:16px;font-variant-numeric:tabular-nums}</style>
