<script setup lang="ts">
import {computed,ref,onMounted,onBeforeUnmount,watch} from 'vue'
import {NButton,NDrawer,NDrawerContent} from 'naive-ui'
import {CalendarDays,ChevronLeft,ChevronRight,Layers,Clock3} from '@lucide/vue'
import {api,can,user,flash,go,show} from './core'
import {uiFill,uiText,shortWeek} from './locale'
import {dayInChina} from './stampTime'
import {openBook} from './stampBook'
import ChoiceStrip from './ChoiceStrip.vue'
type DayItem={date:string;event:string;title:string;letter_id?:number}
type Group={type:'return'|'outbound';title:string;ids:number[];items:number}
type Response={events:DayItem[];urgent:DayItem[];suggestions:Group[];overdue:number;due:number;expiring:number;month:string}
const opened=ref(false),mode=ref(0),info=ref<Response>(),busy=ref(false),problem=ref('')
const today=ref(dayInChina()),month=ref(today.value.slice(0,7)),selected=ref(''),group=ref<Group>(),notes=ref<any[]>([])
const days=computed(()=>{
 const [y,m]=month.value.split('-').map(Number)
 const first=new Date(Date.UTC(y,m-1,1)),n=new Date(Date.UTC(y,m,0)).getUTCDate()
 return [...Array((first.getUTCDay()+6)%7).fill(''),...Array.from({length:n},(_,i)=>month.value+'-'+String(i+1).padStart(2,'0'))] as string[]
})
const calendar=computed(()=>info.value?.events||[])
const onDate=(d:string)=>calendar.value.filter(e=>e.date===d)
const filtered=computed(()=>selected.value?onDate(selected.value):calendar.value)
const count=computed(()=>info.value?.suggestions.length||0)
let seq=0,timer=0
function lead(){
 try{return Math.min(3650,Math.max(1,Number(localStorage.getItem('postmark.late.'+encodeURIComponent(user.value?.username||'demo')))||30))}catch{return 30}
}
async function read(){
 const n=++seq
 problem.value='';busy.value=true
 try{
  const r=await api<Response>('agenda?month='+month.value+'&days='+Math.floor(lead()))
  if(seq===n)info.value=r
 }catch(e){if(seq===n)problem.value=(e as Error).message}finally{if(seq===n)busy.value=false}
}
function open(section=0){
 group.value=undefined;selected.value='';mode.value=section;opened.value=true;today.value=dayInChina();month.value=today.value.slice(0,7)
 void read()
}
function request(e:Event){open(Number((e as CustomEvent).detail)||0)}
function changeMonth(d:number){
 const [y,m]=month.value.split('-').map(Number)
 month.value=d?new Date(Date.UTC(y,m-1+d,1)).toISOString().slice(0,7):dayInChina().slice(0,7)
 selected.value='';void read()
}
function refresh(){if(!document.hidden)void read()}
onMounted(()=>{
 void read()
 window.addEventListener('records-updated',refresh)
 window.addEventListener('book-updated',refresh)
 window.addEventListener('open-agenda',request)
 timer=window.setInterval(()=>{if(today.value!==dayInChina()){today.value=dayInChina();if(!opened.value)month.value=today.value.slice(0,7)};refresh()},600000)
})
onBeforeUnmount(()=>{
 seq++;clearInterval(timer)
 window.removeEventListener('records-updated',refresh);window.removeEventListener('book-updated',refresh);window.removeEventListener('open-agenda',request)
})
watch(mode,()=>{group.value=undefined})
async function pick(item:DayItem){
 if(!item.letter_id){opened.value=false;openBook('list');return}
 try{
   const row=await api('letters?id='+item.letter_id)
   opened.value=false;show(row)
 }catch(e){flash((e as Error).message)}
}
async function compare(g:Group){
 busy.value=true;problem.value=''
 try{
  const items=await Promise.all(g.ids.slice(0,20).map(id=>api('letters?id='+id)))
  group.value=g;notes.value=items
 }catch(e){problem.value=(e as Error).message}
 finally{busy.value=false}
}
</script>
<template>
<section class="post-plan">
 <button type="button" class="when" @click="open(0)"><CalendarDays/>邮戳日历</button>
 <template v-if="info">
  <button v-if="info.due||info.expiring||info.overdue" class="when" @click="open(1)"><Clock3/>
   <span>{{[info.due&&uiFill('{0} 封待寄',info.due),info.expiring&&uiFill('{0} 项临期',info.expiring),info.overdue&&uiFill('{0} 封未回',info.overdue)].filter(Boolean).join(' · ')}}</span>
  </button>
  <button class="when" v-if="count" @click="open(2)"><Layers/>{{uiFill('{0} 组合寄建议',count)}}</button>
 </template>
</section>
<n-drawer v-model:show="opened" width="min(570px,100vw)">
 <n-drawer-content title="寄信管家" closable :native-scrollbar="false">
  <div class="agenda-stack stack">
   <ChoiceStrip label="查看" :options="['日历','近期提醒','合寄建议']" :value="mode" @update:value="v=>mode=v"/>
   <p v-if="problem" class="danger" role="alert">{{problem}}</p>
   <template v-if="mode===0">
    <div class="row"><b>{{month}}</b><span class="spacer"/><button class="square" aria-label="上一个月" :disabled="busy" @click="changeMonth(-1)"><ChevronLeft/></button><n-button size="small" :disabled="busy" @click="changeMonth(0)">本月</n-button><button class="square" aria-label="下一个月" :disabled="busy" @click="changeMonth(1)"><ChevronRight/></button></div>
    <div class="stamp-month">
     <span v-for="d in shortWeek" :key="d">{{d}}</span>
     <template v-for="(day,i) in days" :key="i">
      <span v-if="!day"></span>
      <button v-else :class="{today:day===today}" :aria-pressed="day===selected" :aria-label="day+' · '+uiFill('{0} 项',onDate(day).length)" @click="selected=day===selected?'':day">
       {{Number(day.slice(-2))}}<i v-if="onDate(day).length"/>
      </button>
     </template>
    </div>
    <small>{{uiText('按北京时间显示。')}} {{uiText(selected?'再点一次日期可看全月。':'圆点表示当天有安排。')}}</small>
   </template>
   <small v-else-if="mode===1">未来七天的时限、交寄安排和已到提醒天数的未回信件。未回收仅显示最近 30 封。</small>
   <template v-if="mode!==2">
    <div v-if="!busy&&!(mode?info?.urgent:filtered)?.length" class="empty">暂无相关安排</div>
    <button v-for="(e,i) in (mode?info?.urgent:filtered)" :key="i" class="agenda-line" @click="pick(e)">
     <small>{{e.date}} · {{uiText(e.event)}}</small><b data-i18n-skip>{{e.title}}</b>
    </button>
   </template>
   <template v-else-if="!group">
    <small>仅比较同一地址和收件人的待寄信，或可归到同一参与人的已收物品。先核对日期和分寄要求。</small>
    <p v-if="!busy&&!count" class="muted">暂无可合寄的记录。</p>
    <button v-for="(g,i) in info?.suggestions" :key="i" class="agenda-line" @click="compare(g)">
     <small>{{uiText(g.type==='outbound'?'同局待寄':'同人寄回')}} · {{uiFill('{0} 封',g.ids.length)}} {{g.type==='return'?uiFill('{0} 件',g.items):''}}</small><b>{{g.title}}</b>
    </button>
   </template>
   <template v-else>
    <button class="linky" @click="group=undefined">返回合寄建议</button>
    <b>{{group.title}}</b>
    <small>核对前 20 封。原编号和状态保留，查看建议不会合并或改动信件。</small>
    <button class="agenda-line" v-for="r in notes" :key="r.id" @click="opened=false;show(r)">
     <b>{{r.institution_name}} · {{r.requested_postmark}}</b>
     <small>{{r.postmark_date||uiText('未指定戳日')}} · {{uiFill('{0} 件',r.unit_count)}} {{r.notes}}</small>
    </button>
    <n-button v-if="group.type==='return'&&can('manage_records')" @click="opened=false;go('dispatch')">前往按人装包</n-button>
   </template>
   <small role="status" v-if="busy">正在核对…</small>
  </div>
 </n-drawer-content>
</n-drawer>
</template>
<style scoped>
.post-plan{display:flex;flex-wrap:wrap;gap:6px 20px;margin:14px 2px;align-items:center}
.when{display:flex;align-items:center;gap:6px;color:var(--sub);font-weight:500;padding:4px 0;font-size:13px;text-align:left}
.when:hover,.agenda-line:hover{color:var(--blue)}.when svg{height:16px;width:16px}
.stamp-month{display:grid;grid-template-columns:repeat(7,minmax(0,1fr));gap:4px;text-align:center;align-items:center}
.stamp-month>span{color:var(--muted);font-size:12px;padding-bottom:6px}
.stamp-month button{position:relative;min-height:42px;font-variant-numeric:tabular-nums;border-radius:8px}
.stamp-month button.today{box-shadow:inset 0 0 0 1px var(--blue)}
.stamp-month button:hover{background:var(--hover)}.stamp-month button[aria-pressed=true]{background:var(--blue);color:#fff}
.stamp-month i{position:absolute;width:4px;height:4px;border-radius:50%;background:currentColor;bottom:4px;left:calc(50% - 2px)}
.agenda-line{text-align:left;display:grid;gap:6px;border-top:1px solid var(--line);padding-top:12px;overflow-wrap:anywhere;line-height:1.65;font-size:14px}.agenda-line b{font-weight:500}
@media(max-width:450px){.post-plan{gap:2px 12px}.stamp-month{gap:2px}}
</style>
