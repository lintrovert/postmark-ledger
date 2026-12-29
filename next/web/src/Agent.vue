<script setup lang="ts">
import {numberFor} from './printText'
import { nextTick,ref,shallowRef,onMounted,onBeforeUnmount } from 'vue'
import {openBook,eligible as bookEnabled} from './stampBook'
import ChatHistory from './ChatHistory.vue'
import OfficeStamps from './OfficeStamps.vue'
import AgentDraft from './AgentDraft.vue'
import { ArrowUp,LoaderCircle,Sparkles,FilePlus2,Search,Inbox,MapPinned,ArrowRight,RotateCcw,History,Landmark } from '@lucide/vue'
import {api,can,preview,admin,records,states,lastRow,show,create,presets,flash,go,type Reply,type Intent,type RecordRow,type Draft} from './core'
const historyOpen=ref(false),restored=ref(false)
const text=ref(''),chat=ref<{message:string,answer:Reply}[]>([]),feed=ref<HTMLElement>(),input=ref<HTMLTextAreaElement>()
const pending=shallowRef<{message:string;controller:AbortController}>()
const stopButton=ref<HTMLButtonElement>(),stopped=ref(false)
const shortcuts=[['帮我寄两张明信片去南昌滕王阁附近的邮局，一张盖风景戳，一张盖普通日戳，先别合并寄回','留言建单',FilePlus2],['检查还没寄出的信件','检查待寄',Search],['有哪些信可以登记回收','登记回收',Inbox],['南昌滕王阁的风景日戳去哪里盖？','找风景戳',MapPinned],['南昌胜利路邮政所有哪些戳？','按邮局查戳',Landmark]] as const
const newConversation=()=>Array.from(crypto.getRandomValues(new Uint8Array(16)),b=>b.toString(16).padStart(2,'0')).join('')
let conversation=newConversation()
let prior:Draft|undefined
const searchable=ref(false),engine=ref(preview?'演示模式':'')
onMounted(async()=>{
 if(preview||!can('manage_records'))return
 try{
  const settings=await api('agent/settings')
  searchable.value=settings.can_search
  engine.value=settings.mock?'演示模式':settings.enabled?settings.model:'本地规则'
 }catch{}
})
function example(message:string){stopped.value=false;text.value=message;input.value?.focus()}
function local(message:string):Reply{
  if(/去哪里|哪里盖|在哪|攻略|哪家|查戳/.test(message))return {intent:'stamp',reply:'可先核对胜利路邮政所的公开盖戳记录。',guide:{region:'南昌',keyword:'滕王阁',query:'南昌 滕王阁 风景日戳',search_url:''},candidates:presets}
  if(/帮我寄|明信片|建单|再加/.test(message)){
    const d=prior&&message.includes('再加')?JSON.parse(JSON.stringify(prior)): {region:'南昌',keyword:'滕王阁',nearby:true,return_request:'先别合并寄回',total_quantity:2,warnings:[],items:[{participant:'本人',name:'明信片',quantity:1,stamp_name:'风景戳'},{participant:'本人',name:'明信片',quantity:1,stamp_name:'普通日戳'}]}
    if(message.includes('再加')){d.items[0].quantity+=2;d.total_quantity+=2}
    return {intent:'create',reply:'南昌 · 滕王阁　'+d.total_quantity+' 张明信片，'+d.return_request+'。',draft:d,candidates:presets}
  }
  const intent:Intent=/回收|核收|收齐/.test(message)&&!/检查|未回收/.test(message)?'receive':/已寄|登记寄出|寄出了|邮寄/.test(message)?'mail':'check'
  const status=intent==='mail'||/待寄|没寄|未寄/.test(message)?'pending':intent==='receive'||/在途|未回收/.test(message)?'sent':''
  const matched=records.value.filter(r=>(!status||r.status===status)&&(!/南昌/.test(message)||r.address.includes('南昌')))
  return {intent,reply:'找到 '+matched.length+' 封'+(states[status]||'相关')+'信件。',letters:matched}
}
function contextFor(answer?:Reply):Draft|undefined{
 if(answer?.draft)return answer.draft
 const g=answer?.guide
 if(!g||answer?.intent!=='stamp')return
 const mark=g.stamp_name||(g.landmark?'':g.keyword)
 return {region:g.region,keyword:g.keyword,office_hint:g.office_name,stamp_name:g.stamp_name,stamp_kind:g.stamp_kind,landmark:g.landmark,office_area:g.office_area,nearby:false,total_quantity:null,return_request:'',warnings:[],items:[{name:'',participant:'本人',stamp_name:mark?mark+'（'+(g.stamp_kind||'风景日戳')+'）':g.stamp_kind||'风景日戳',quantity:null}]}
}
function cancelPending(){
 const current=pending.value
 pending.value=undefined
 current?.controller.abort()
}
onBeforeUnmount(cancelPending)
function stop(){
 if(!pending.value)return
 text.value=pending.value.message
 cancelPending()
 stopped.value=true
 nextTick(()=>input.value?.focus({preventScroll:true}))
}
async function send(){
 const message=text.value.trim()
 if(pending.value||!message)return
 if(bookEnabled.value){
  const command=message.replace(/^(帮我|请|看看|看一下|查看|打开|检查|我的|查一下|查查|一下|\s)+/,'').replace(/[？?。！!\s]+$/,'')
  const area=/^(邮戳日历|交寄日历|日历|求戳日历)$/.test(command)?0:/^(近期提醒|哪些戳快到期|快停用的戳|交寄提醒|寄信管家|临期邮戳|临期提醒)$/.test(command)?1:/^(合寄建议|有哪些可以合寄|哪些信可以合寄|哪些可以一起寄回|哪些可以合寄)$/.test(command)?2:-1
  if(area>=0){text.value='';window.dispatchEvent(new CustomEvent('open-agenda',{detail:area}));return}
  if(/^(回信统计|邮局信用|邮局口碑|求戳成功率|集戳|收藏|订阅提醒|导入攻略)$/.test(command)){
   text.value='';openBook(command==='导入攻略'?'import':command==='订阅提醒'?'alerts':/集戳|收藏/.test(command)?'list':'stats');return
  }
 }
 const current={message:text.value,controller:new AbortController()}
 pending.value=current
 text.value='';stopped.value=false
 nextTick(()=>{
  if(pending.value!==current)return
  if(feed.value)feed.value.scrollTop=feed.value.scrollHeight
  stopButton.value?.focus({preventScroll:true})
  stopButton.value?.scrollIntoView({block:'nearest'})
 })
 try{
  const result=preview?local(message):await api<Reply>('agent',{
   message,conversation,previous:prior,letter_no:/这封|上面那封|这一封/.test(message)?lastRow.value?.letter_no:undefined
  },'POST',current.controller.signal)
  // 只接收本次仍在等待的回复，停止和切换对话后也可能有旧响应到达。
  if(pending.value!==current)return
  restored.value=false;prior=contextFor(result);chat.value.push({message,answer:result})
 }catch(e){
  if(pending.value!==current)return
  text.value=current.message
  flash(e instanceof TypeError?'连接中断，请稍后重新发送。':(e as Error).message)
 }finally{
  if(pending.value===current){
   const focused=document.activeElement===stopButton.value
   pending.value=undefined
   await nextTick()
   if(feed.value)feed.value.scrollTop=(feed.value.lastElementChild as HTMLElement)?.offsetTop||0
   if(focused)input.value?.focus({preventScroll:true})
  }
 }
}
function pick(r:RecordRow,intent:Intent){
 const row=records.value.find(row=>row.id===r.id)||r
 show(row,intent==='mail'&&can('send_parcels')?'mail':intent==='receive'&&can('receive_units')?'receive':'detail')
}
function resume(id:string,turns:{message:string;answer:Reply}[]){
 clear();conversation=id;restored.value=true;chat.value=turns.slice()
 const recent=chat.value.at(-1)?.answer
 prior=contextFor(recent)
 if(recent?.letters?.length===1)lastRow.value=recent.letters[0]
 nextTick(()=>{if(feed.value)feed.value.scrollTop=feed.value.scrollHeight;input.value?.focus()})
}
function clear(){cancelPending();stopped.value=false;restored.value=false;conversation=newConversation();prior=undefined;lastRow.value=undefined;chat.value=[];text.value=''}
function guide(answer:Reply){if(answer.guide)sessionStorage.setItem('guide',JSON.stringify({keyword:answer.guide.keyword,region:answer.guide.region,stamp_kind:answer.guide.stamp_kind,stamp_name:answer.guide.stamp_name,landmark:answer.guide.landmark,office_area:answer.guide.office_area}));go('atlas')}
</script>
<template>
<section class="agent" @keydown.esc="stop">
 <div class="agent-head"><Sparkles/><b>寄信助手</b><button v-if="engine==='本地规则'&&admin" class="engine" @click="go('admin/ai')">本地规则 · 设置模型</button><small class="engine" v-else-if="engine">{{engine}}</small><span class="spacer"></span><button v-if="chat.length||pending" @click="clear" class="linky"><RotateCcw/>新对话</button><small v-else class="agent-prompt">生成草稿后，由你确认</small><button class="linky history-open" @click="historyOpen=true" aria-label="历史对话"><History/>历史对话</button></div>
 <ChatHistory v-model:show="historyOpen" @resume="resume" @removed="id=>{if(id===conversation)clear()}"/>
 <div v-if="chat.length||pending" class="chat" ref="feed" aria-live="polite">
  <div v-for="(pair,i) in chat" :key="i" :inert="!!pending">
   <p class="bubble">{{pair.message}}</p><p v-if="i!==chat.length-1||restored||!pair.answer.office_stamps&&!pair.answer.draft&&pair.answer.intent!=='stamp'">{{pair.answer.reply}}</p>
   <small v-if="(i!==chat.length-1||restored)&&pair.answer.guide" class="prior-topic">{{pair.answer.guide.query}}</small>
   <template v-if="i===chat.length-1&&!restored">
    <OfficeStamps v-if="pair.answer.office_stamps" :key="pair.message+i" :initial="pair.answer.office_stamps"/>
    <AgentDraft v-else-if="pair.answer.draft||pair.answer.intent==='stamp'" :key="pair.message+i" :answer="pair.answer" :searchable="searchable"/>
    <button v-if="pair.answer.intent==='stamp'" class="linky" @click="guide(pair.answer)">查看网点和盖戳攻略<ArrowRight/></button>
    <button class="search-result" v-for="r in pair.answer.letters" :key="r.id" @click="pick(r,pair.answer.intent)"><strong>{{r.institution_name}}</strong><small :title="r.letter_no">{{numberFor(r)}}</small><span class="spacer"/>{{states[r.status]}} <ArrowRight/></button>
    <template v-if="!pair.answer.draft&&pair.answer.intent!=='stamp'"><p v-for="s in pair.answer.warnings" :key="s" class="notice">{{s}}</p></template>
   </template>
  </div>
  <p v-if="pending" class="bubble pending-message">{{pending.message}}</p>
  <small v-else-if="restored">已恢复历史对话。可继续补充，暂未提交任何操作。</small>
 </div>
 <form @submit.prevent="send">
  <textarea v-show="!pending" ref="input" v-model="text" rows="2" maxlength="4000" @input="stopped=false" @keydown.enter.exact="e=>{if(!e.isComposing){e.preventDefault();if(!e.repeat)send()}}"
   :placeholder="chat.length?'补充要求，或继续查询…':'输入邮局名查有哪些戳，或告诉我想求什么戳…'" aria-label="输入寄信指令"></textarea>
  <div v-if="pending" class="processing">
   <span role="status"><LoaderCircle aria-hidden="true"/>正在处理…</span>
   <button ref="stopButton" type="button" class="send stop" aria-label="停止处理" title="停止处理（Esc）" @click="stop" @keydown.enter="e=>{if(e.repeat)e.preventDefault()}"><span aria-hidden="true"></span></button>
  </div>
  <div v-else class="composer"><button v-for="[m,label,icon] in shortcuts" :key="label" type="button" class="example" @click="example(m)"><component :is="icon"/>{{label}}</button><span class="spacer"/>
   <button type="submit" class="send" :disabled="!text.trim()" aria-label="发送指令"><ArrowUp/></button>
  </div>
 </form>
 <small v-if="stopped" class="privacy" role="status">已停止，可修改后重新发送。</small>
 <small v-else-if="text" class="privacy">{{preview?'原型演示使用示例数据，推荐使用上方示例。':'同一对话中的查戳、建单内容可能发送给模型。请使用代称，勿输入私人资料。'}}</small>
</section>
</template>
<style scoped>
.history-open{display:flex;align-items:center;gap:4px}.history-open .lucide{width:15px;height:15px}
.chat{position:relative;max-height:min(62vh,535px)}
.prior-topic{display:block;overflow-wrap:anywhere}
.pending-message{margin-bottom:2px}
.processing,.processing [role=status]{display:flex;align-items:center;gap:8px}
.processing{justify-content:space-between;padding-top:12px;color:var(--sub);font-size:13px}
.processing .lucide{color:var(--blue);animation:spin 1s linear infinite}
.stop span{width:13px;height:13px;background:currentColor;border-radius:2px}
@keyframes spin{to{transform:rotate(360deg)}}
@media(prefers-reduced-motion:reduce){.processing .lucide{animation:none}}
.engine{color:var(--muted);font-size:12px;min-width:0;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
button.engine:hover{color:var(--blue)}
.agent-head b,.agent-head .linky{white-space:nowrap;flex:none}
@media(max-width:680px){.composer .example:nth-of-type(4){display:none}}
@media(max-width:680px){.agent-prompt{display:none}.engine{max-width:28%}.agent-head:has(.linky:not(.history-open)) .engine{display:none}.agent-head{flex-wrap:wrap}}
</style>
