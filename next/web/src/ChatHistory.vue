<script setup lang="ts">
import {stampTime} from './stampTime'
import {ref,watch} from 'vue'
import {NDrawer,NDrawerContent,NButton,NPopconfirm} from 'naive-ui'
import {ChevronLeft,ChevronRight,MessageSquare,Trash2} from '@lucide/vue'
import {api,flash,preview,type Reply} from './core'
type Session={conversation:string;title:string;created:number}
type Turn={id:number;message:string;answer:Reply;created:number}
const open=defineModel<boolean>('show',{required:true})
const emit=defineEmits<{resume:[string,Turn[]];removed:[string]}>()
const rooms=ref<Session[]>([]),messages=ref<Turn[]>([]),room=ref(''),busy=ref(false),next=ref(0),error=ref('')
let version=0
function date(value:number){return new Date(value*1000).toLocaleString('zh-CN',{month:'numeric',day:'numeric',hour:'2-digit',minute:'2-digit',hour12:false})}
async function fetchRows(id='',more=false){
 const current=++version
 busy.value=true;error.value='';room.value=id
 if(!more){messages.value=[];rooms.value=[];next.value=0}
 try{
  if(preview)return
  const params=new URLSearchParams()
  if(id)params.set('conversation',id)
  if(more&&next.value)params.set('before',String(next.value))
  const data=await api('agent/history?'+params)
  if(version!==current)return
  next.value=data.before
  if(id)messages.value=[...data.items,...messages.value]
  else rooms.value=[...rooms.value,...data.items]
 }catch(e){if(current===version)error.value=(e as Error).message}
 finally{if(current===version)busy.value=false}
}
async function remove(id:string){
 try{await api('agent/history?conversation='+id,undefined,'DELETE');emit('removed',id);await fetchRows()}
 catch(e){flash((e as Error).message)}
}
watch(open,v=>{if(v)void fetchRows();else{++version;messages.value=[];rooms.value=[]}})
</script>
<template>
<n-drawer v-model:show="open" width="min(500px,100vw)">
 <n-drawer-content title="历史对话" closable>
  <p class="danger" v-if="error">{{error}}</p>
  <template v-if="!room">
   <div v-for="item in rooms" :key="item.conversation" class="history-room">
    <button class="history-link" @click="fetchRows(item.conversation)"><MessageSquare/><span>{{item.title}}<small>{{date(item.created)}}</small></span><ChevronRight/></button>
    <n-popconfirm negative-text="取消" positive-text="删除" @positive-click="remove(item.conversation)">
     <template #trigger><button aria-label="删除这段对话" class="square"><Trash2/></button></template>只删除这段对话，已建立的信件会保留。
    </n-popconfirm>
   </div>
   <p class="empty" v-if="!busy&&!error&&!rooms.length">{{preview?'离线预览不保存对话':'还没有已保存的对话'}}</p>
  </template>
  <button v-else class="linky" @click="fetchRows()"><ChevronLeft/>返回全部对话</button>
  <p class="empty" v-if="busy">正在读取…</p>
  <n-button v-if="next" :disabled="busy" @click="fetchRows(room,true)" block secondary>加载更早的记录</n-button>
  <article v-for="entry in messages" :key="entry.id" class="history-turn">
   <small>{{date(entry.created)}}</small>
   <p class="bubble">{{entry.message}}</p><p>{{entry.answer.reply}}</p>
   <small v-if="entry.answer.guide">{{entry.answer.guide.query}}</small>
   <div v-for="s in entry.answer.office_stamps?.stamps" :key="s.stamp_name+s.stamp_kind+s.stamp_no">{{s.stamp_name}} {{s.stamp_kind===s.stamp_name?'':'· '+s.stamp_kind}} · {{s.source}}<small> · {{stampTime(s)}}</small></div>
   <p v-for="o in entry.answer.candidates?.slice(0,3)" :key="o.institution_name+o.address">{{o.institution_name}}　{{o.address}} {{o.postal_code}}<small v-if="o.source_index"> · {{stampTime(o)}}</small></p>
   <div v-for="(row,i) in entry.answer.draft?.items" :key="i">{{row.participant||'本人'}} · {{row.name}} × {{row.quantity??'待填'}} · {{row.stamp_name}}</div>
   <small v-if="entry.answer.draft?.return_request">{{entry.answer.draft.return_request}}</small>
   <p v-for="l in entry.answer.letters" :key="l.id">{{l.institution_name}} · {{l.letter_no}}</p>
   <small v-for="lead in entry.answer.leads" :key="lead.office_name">{{lead.office_name}} · {{lead.reason}}</small>
   <a v-for="s in entry.answer.sources" :key="s.url" :href="s.url" target="_blank" rel="noopener noreferrer">{{s.title}}</a>
  </article>
  <template #footer v-if="room&&messages.length">
   <n-button :disabled="busy" type="primary" @click="emit('resume',room,messages);open=false">继续这段对话</n-button>
  </template>
 </n-drawer-content>
</n-drawer>
</template>
<style scoped>
.history-room,.history-link{display:flex;align-items:center;gap:10px}.history-room,.history-turn{border-bottom:1px solid var(--line)}
.history-link{flex:1;text-align:left;line-height:1.6;padding:16px 0;min-width:0}.history-link span{display:grid;gap:4px;flex:1;overflow-wrap:anywhere}
.history-link:hover{color:var(--blue)}.history-turn{display:grid;gap:8px;line-height:1.7;padding:16px 0;overflow-wrap:anywhere}.history-turn>a{font-size:13px}
</style>
