<script setup lang="ts">
import {ref} from 'vue'
import {NButton,NInput,NSelect} from 'naive-ui'
import {api,preview,show,go,records,flash} from './core'
const task=ref('late'),rows=ref<any[]>([]),busy=ref(false),open=ref(false),original=ref(''),replacement=ref(''),page=ref(1),more=ref(false)
const states=[{label:'寄出超过 30 天',value:'late'},{label:'缺件与损坏',value:'missing'},{label:'待装包',value:'pack'},{label:'待寄回',value:'ship'},{label:'补寄记录',value:'replacements'}]
async function load(){
 open.value=true;busy.value=true
 try{
   const data=preview?{rows:records.value.filter(r=>r.status==='sent').map(r=>({label:r.letter_no,detail:r.institution_name,letter_id:r.id}))}:await api('workdesk?view='+(task.value==='replacements'?'replacements':'tasks')+'&kind='+task.value+'&page='+page.value)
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
 <div class="row"><h2>寄送待办</h2><span class="spacer"/><n-select :style="{width:'175px'}" v-model:value="task" :options="states" @update:value="()=>{page=1;load()}"/><n-button size="small" @click="open?open=false:load()">{{open?'收起':'查看'}}</n-button></div>
 <template v-if="open">
  <div class="actions" v-if="task==='replacements'"><n-input style="flex:1" placeholder="原件编码" v-model:value="original"/><n-input style="flex:1" placeholder="补件编码" v-model:value="replacement"/><n-button @click="link">关联</n-button></div>
  <p class="muted" v-if="!rows.length&&!busy">没有匹配的待办</p>
  <button class="search-result" v-for="(r,i) in rows" :key="i" @click="pick(r)">{{r.label||r.original}} · {{r.detail||r.replacement}}</button>
  <div v-if="more||page>1" class="pager"><n-button :disabled="page===1" @click="page--;load()">上一页</n-button>{{page}}<n-button :disabled="!more" @click="page++;load()">下一页</n-button></div>
 </template>
</section>
</template>
<style scoped>.task-panel{padding:16px 22px;margin-top:18px}.task-panel>.row{flex-wrap:wrap}</style>
