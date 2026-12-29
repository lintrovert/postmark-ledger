<script setup lang="ts">
import {ref,reactive} from 'vue'
import {NInput,NInputNumber,NButton} from 'naive-ui'
import {api,show,dateISO,preview} from './core'
const form=reactive({place:'',stamp:'',postal_code:'',date:'',count:null as number|null})
const rows=ref<any[]>([]),error=ref(''),busy=ref(false),searched=ref(false)
function clear(){rows.value=[];searched.value=false;error.value=''}
async function search(){
 if(busy.value)return
 clear();busy.value=true
 try{
  if(preview)throw Error('请在本机演示服务或正式站点核对信件。')
  const result=await api('receipt-match',{...form,count:form.count||0})
  rows.value=result.rows;searched.value=true
 }catch(e){error.value=(e as Error).message}finally{busy.value=false}
}
async function open(id:number){
 if(busy.value)return
 busy.value=true
 try{show(await api('letters?id='+id),'receive')}catch(e){error.value=(e as Error).message}finally{busy.value=false}
}
</script>
<template>
<details class="by-hint">
 <summary>二维码不清楚？按线索找信</summary>
 <form class="stack" @submit.prevent="search" :inert="busy" @input="clear">
  <div class="grid2"><label>城市或邮局<n-input v-model:value="form.place" :maxlength="80" placeholder="输入部分名称"/></label>
  <label>戳名或图案<n-input v-model:value="form.stamp" :maxlength="100" placeholder="输入关键词"/></label>
  <label>邮编<n-input v-model:value="form.postal_code" :maxlength="20" placeholder="保留开头的零"/></label>
  <label>戳面日期<input type="date" v-model="form.date" :max="dateISO()"/></label>
  <label>件数<n-input-number v-model:value="form.count" :min="1" :max="1000" :precision="0" placeholder="可选" @update:value="clear"/></label></div>
  <div class="actions"><n-button type="primary" attr-type="submit">查找未收信件</n-button><small>只查本账号，最多列出 3 封。</small></div>
 </form>
 <p role="alert" class="danger" v-if="error">{{error}}</p>
 <p v-else-if="searched&&!rows.length" class="muted">未找到匹配记录，请尝试其他线索。</p>
 <button v-for="r in rows" :key="r.id" class="hint-match" :disabled="busy" @click="open(r.id)">
  <b>{{r.number}} · {{r.office}}</b><span>{{r.stamp}} · {{r.sent}} 寄出 · {{r.quantity}} 件</span>
  <small>相符 · {{r.matches.join('、')}}<template v-if="r.doubts.length">　待核对 · {{r.doubts.join('、')}}</template></small>
 </button>
</details>
</template>
<style scoped>
.by-hint summary{color:var(--blue);cursor:pointer}.by-hint form{margin-top:14px}.hint-match{width:100%;display:grid;gap:4px;text-align:left;border-top:1px solid var(--line);padding:14px 0;margin-top:8px}.hint-match:hover{color:var(--blue)}
input[type=date]{width:100%;border-radius:7px;border:1px solid var(--line);background:var(--paper);color:inherit;padding:7px 10px;min-height:38px}
</style>
