<script setup lang="ts">
import { computed,ref,onMounted,onBeforeUnmount,defineAsyncComponent } from 'vue'
const AgendaDesk=defineAsyncComponent(()=>import('./AgendaDesk.vue'))
const TaskList=defineAsyncComponent(()=>import('./TaskList.vue'))
import { NButton,NInput } from 'naive-ui'
import { BookOpen,Plus,ArrowUp,ArrowUpRight,ScanLine,Search,ChevronRight,Inbox,ArrowRight,CheckCheck,Clock3,Mails,SlidersHorizontal,PackageCheck,ArrowDownLeft,Send,RefreshCw,Ellipsis,Stamp as StampIcon,MapPinned } from '@lucide/vue'
import Stamp from './Stamp.vue'
import {numberFor} from './printText'
import StampText from './StampText.vue'
import {eligible as bookAccess,openBook,alerts} from './stampBook'
import Agent from './Agent.vue'
import { records,states,counts,refresh,go,show,create,page,section,can,region,api,preview,flash,type RecordRow } from './core'
const home=page.value==='home', postcards=page.value==='postcards'
const filter=ref(!home&&!postcards&&['sent','pending','returned','missing'].includes(section.value)?section.value:'total'),word=ref(''),list=ref<RecordRow[]>([]),p=ref(1),num=ref(0)
const cards=[{key:'total',title:'全部信件',icon:Mails},{key:'pending',title:'待寄出',icon:Clock3},{key:'sent',title:'在途中',icon:Send},{key:'returned',title:'已回收',icon:PackageCheck}] as const
const pageSize=home?6:12
const title=home?'工作台':postcards?'明信片':'求戳信'
const rows=computed(()=>preview||home&&filter.value==='total'?records.value.filter(r=>(postcards?r.record_kind==='postcard':r.record_kind!=='postcard')&&(filter.value==='total'||r.status===filter.value)&&[r.letter_no,numberFor(r),r.requested_postmark,r.institution_name,r.address].join(' ').includes(word.value.trim())):list.value)
const display=computed(()=>!preview&&!home?rows.value:rows.value.slice((p.value-1)*pageSize,p.value*pageSize))
const total=computed(()=>preview||home?rows.value.length:num.value)
let serial=0,timer:number
async function load(){
  if(preview||home&&filter.value==='total')return
  const seq=++serial
  try{const data=await api('letters?'+new URLSearchParams({view:'list',q:word.value.trim(),page:String(p.value),page_size:String(pageSize),kind:postcards?'postcard':'postmark',status:filter.value==='total'?'':filter.value}))
  if(seq===serial){list.value=data.rows;num.value=data.total}}catch(e){flash((e as Error).message)}
}
function apply(k:string){filter.value=k;p.value=1;void load()}
function find(){p.value=1;clearTimeout(timer);timer=window.setTimeout(load,200)}
function turn(dir:number){p.value+=dir;void load()}
function action(r:RecordRow){
 if(!postcards && r.status==='pending' && can('send_parcels'))show(r,'mail')
 else if(!postcards&&r.status==='sent'&&can('receive_units'))show(r,'receive')
 else show(r)
}
onMounted(()=>{void load(); window.addEventListener('records-updated',load)})
onBeforeUnmount(()=>{window.removeEventListener('records-updated',load);clearTimeout(timer)})
</script>
<template>
<div class="page-head"><h1>{{title}}</h1><span class="spacer"></span>
 <n-button v-if="!postcards && can('receive_units')" class="scan" @click="go('dispatch/scan')"><template #icon><ScanLine/></template>扫码核收</n-button>
 <n-button v-if="can('manage_records')" type="primary" @click="create()"><template #icon><Plus/></template>新建{{postcards?'明信片':'求戳信'}}</n-button>
</div>
<Agent v-if="home&&can('manage_records')"/>
<AgendaDesk v-if="home&&bookAccess"/>
<div v-if="!postcards" class="summary-tabs">
 <button v-for="card in cards" :key="card.key" :aria-pressed="filter===card.key" :class="[card.key,{chosen:filter===card.key}]" @click="apply(card.key)">
  <span class="sym"><component :is="card.icon"/></span>
  <span class="metric"><small>{{card.title}}</small><b>{{counts[card.key]}}</b></span>
  <ChevronRight class="metric-arrow"/>
 </button>
</div>
<section class="panel ledger">
 <header class="ledger-head"><h2>{{home?(filter==='total'?'近期信件':states[filter]):'记录列表'}}</h2><span class="spacer"/>
   <n-input v-if="!home" :style="{width:'min(60%,320px)'}" v-model:value="word" clearable placeholder="搜索编号、邮局或戳名" @update:value="find"><template #prefix><Search :size="16"/></template></n-input>
   <template v-else>
    <button v-if="bookAccess" class="linky" @click="openBook(alerts.length?'alerts':'list')"><BookOpen/>我的集戳<span v-if="alerts.length"> · {{alerts.length}}</span></button>
    <button class="linky" @click="go('letters/'+filter)">查看全部 <ArrowRight/></button>
   </template>
 </header>
 <div class="table-shell"><table><thead><tr>
   <th>{{postcards?'收件人':'收件网点'}}</th><th>{{postcards?'主题':'所求邮戳'}}</th><th v-if="!postcards">件数</th><th>状态</th><th>寄出日期</th><th>操作</th>
 </tr></thead>
 <tbody><tr v-for="row in display" :key="row.id" @click="show(row)">
   <td><button class="office-cell" @click.stop="show(row)"><Stamp v-if="!postcards" :record="row"/><span><strong>{{row.institution_name}}</strong><small>{{region(row)||numberFor(row)}}</small></span></button></td>
   <td><template v-if="postcards">{{row.postcard_subject}}</template><StampText v-else :value="row.requested_postmark"/></td>
   <td v-if="!postcards">{{row.unit_count||0}}</td>
   <td><span :class="['badge',row.missing_count?'missing':row.status]">{{row.missing_count?'缺 '+row.missing_count+' 件':states[row.status]||row.status}}</span></td>
   <td class="date">{{row.sent_date||'—'}}</td>
   <td><button class="row-link" @click.stop="action(row)">{{!postcards&&row.status==='pending'&&can('send_parcels')?'登记寄出':!postcards&&row.status==='sent'&&can('receive_units')?'登记回收':'查看详情'}}<ChevronRight/></button></td>
 </tr></tbody></table></div>
 <p v-if="!display.length" class="empty">暂无符合条件的记录</p>
 <footer v-if="!home && total>pageSize" class="pager"><small>共 {{total}} 封</small><span class="spacer"/><n-button size="small" @click="turn(-1)" :disabled="p<=1">上一页</n-button>{{p}}<n-button size="small" @click="turn(1)" :disabled="p*pageSize>=total">下一页</n-button></footer>
</section>
<TaskList v-if="home"/>
</template>
