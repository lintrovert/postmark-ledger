<script setup lang="ts">
import {eligible as bookAccess,openBook} from './stampBook'
import {uiCount,uiText} from './locale'
import {ref,computed} from 'vue'
import {NButton,NInput,NSelect,NInputNumber} from 'naive-ui'
import {api,preview,show,go,records,flash,user} from './core'
const task=ref('late'),rows=ref<any[]>([]),busy=ref(false),open=ref(false),original=ref(''),replacement=ref(''),page=ref(1),more=ref(false)
const pref='postmark.late.'+encodeURIComponent(user.value?.username||'demo')
function savedDays(){try{const n=Number(localStorage.getItem(pref));if(Number.isInteger(n)&&n>0&&n<=3650)return n}catch{}return 30}
const days=ref<number|null>(savedDays())
const states=computed(()=>[{label:uiCount(days.value||30,'late'),value:'late'},{label:uiText('缺件与损坏'),value:'missing'},{label:uiText('待装包'),value:'pack'},{label:uiText('待寄回'),value:'ship'},{label:uiText('补寄记录'),value:'replacements'}])
async function load(){
 if(task.value==='late'){days.value=Math.max(1,Math.min(days.value||30,3650));try{localStorage.setItem(pref,String(days.value));window.dispatchEvent(new Event('book-updated'))}catch{}}
 open.value=true;busy.value=true
 try{
   const data=preview?{rows:records.value.filter(r=>r.status==='sent').map(r=>({label:r.letter_no,detail:r.institution_name,letter_id:r.id}))}:await api('workdesk?view='+(task.value==='replacements'?'replacements':'tasks')+'&kind='+task.value+'&days='+(days.value||30)+'&page='+page.value)
   rows.value=data.rows;more.value=data.has_more
 }catch(e){flash((e as Error).message)}finally{busy.value=false}
}
async function pick(r:any){
 if(r.batch_id||task.value==='pack')return go('dispatch')
 try{show(preview?records.value.find(l=>l.id===r.letter_id):await api('letters?id='+r.letter_id))}catch(e){flash((e as Error).message)}
}
async function link(){
 if(!original.value||!replacement.value||!confirm('核对两件编码后建立补寄关联？'))return
 try{if(!preview)await api('workdesk',{action:'link',original:original.value,replacement:replacement.value})
 flash('已登记补寄关系');original.value='';replacement.value='';await load()}catch(e){flash((e as Error).message)}
}
</script>
<template>
<section class="panel stack task-panel">
 <div class="row task-head"><h2>寄送待办</h2><span class="spacer"/><n-select :style="{width:'100%'}" v-model:value="task" :options="states" @update:value="()=>{page=1;load()}"/><n-button size="small" @click="open?open=false:load()">{{open?'收起':'查看'}}</n-button></div>
 <template v-if="open">
  <div v-if="task==='late'" class="row"><span>未回收</span><n-input-number v-model:value="days" :min="1" :max="3650" :precision="0" aria-label="未回天数" style="width:118px" @keyup.enter="page=1;load()"/><span>天及以上</span><n-button :loading="busy" @click="page=1;load()">应用</n-button></div>
  <button v-if="bookAccess&&task==='late'" class="linky" @click="openBook('stats')">按网点查看回信率和平均耗时</button>
  <div class="actions" v-if="task==='replacements'"><n-input style="flex:1" placeholder="原件编码" v-model:value="original"/><n-input style="flex:1" placeholder="补件编码" v-model:value="replacement"/><n-button @click="link">关联</n-button></div>
  <p class="muted" v-if="!rows.length&&!busy">没有匹配的待办</p>
  <button class="search-result" v-for="(r,i) in rows" :key="i" @click="pick(r)">{{r.label||r.original}} · {{r.detail||r.replacement}}</button>
  <div v-if="more||page>1" class="pager"><n-button :disabled="page===1" @click="page--;load()">上一页</n-button>{{page}}<n-button :disabled="!more" @click="page++;load()">下一页</n-button></div>
 </template>
</section>
</template>
<style scoped>.task-panel{padding:16px 22px;margin-top:18px}.task-panel>.row{flex-wrap:wrap}.task-panel>.task-head{display:grid;grid-template-columns:max-content 1fr minmax(0,170px) max-content;gap:9px}
@media(max-width:460px){.task-panel>.task-head{grid-template-columns:minmax(0,1fr) max-content}.task-head .spacer{display:none}.task-head h2{grid-column:1/-1}}</style>
