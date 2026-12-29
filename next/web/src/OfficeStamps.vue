<script setup lang="ts">
import {computed,ref,watch,onBeforeUnmount} from 'vue'
import {pinStamp,eligible as bookAccess} from './stampBook'
import {NButton,NCheckbox,NInputNumber} from 'naive-ui'
import {ArrowUpRight,ChevronRight,MapPin,RefreshCw} from '@lucide/vue'
import {api,preview,create,can,drawer,type Office,type Draft,type StampAtOffice,type OfficeInventory,type OfficeQuery} from './core'
import ChoiceStrip from './ChoiceStrip.vue'
import StampLocations from './StampLocations.vue'
import {stampTime,canRequestStamp,mailSummary} from './stampTime'
import {fromAtlas} from './stampKinds'

const props=defineProps<{initial?:OfficeInventory;query?:OfficeQuery;compact?:boolean}>()
const previous=ref<OfficeInventory>(),result=ref<OfficeInventory>(),busy=ref(false),error=ref(''),more=ref(false)
const office=computed(()=>result.value?.office)
const stamps=computed(()=>result.value?.stamps||[])
const visible=computed(()=>more.value?stamps.value:stamps.value.slice(0,4))
const drafts=new Map<string,Draft>()
const xhs=computed(()=>office.value?'https://www.xiaohongshu.com/search_result?keyword='+encodeURIComponent([office.value.region,office.value.institution_name,'邮戳'].filter(Boolean).join(' ')):'')
let sequence=0
const status=computed(()=>({web:'已检索网页',cached:'近期检索',earlier:'沿用上次结果',failed:'联网查询未完成',limited:'联网查询已达上限',local:'本站资料'}[result.value?.search_status||'local']))
async function load(q:OfficeQuery){
 const current=++sequence
 error.value='';busy.value=true;more.value=false
 try{
  if(preview){error.value='请在本机演示服务或正式站点使用完整名录。';return}
  const response=await api<OfficeInventory>('agent/office-stamps',q)
  if(current===sequence)result.value=response
 }catch(e){if(current===sequence)error.value=(e as Error).message}
 finally{if(current===sequence)busy.value=false}
}
watch(()=>[props.query,props.initial] as const,()=>{
 sequence++;busy.value=false;more.value=false;error.value='';previous.value=undefined;result.value=props.initial
 if(!props.initial&&props.query)void load(props.query)
},{immediate:true})
onBeforeUnmount(()=>{sequence++})
function choose(row:Office){
 if(!result.value||!row.id)return
 previous.value=result.value
 void load({...result.value.query,office_id:String(row.id),refresh:false})
}
const grouping=ref(false),picked=ref<StampAtOffice[]>([]),layout=ref(0),spare=ref(0),problem=ref('')
const permitted=computed(()=>stamps.value.filter(s=>canRequestStamp(s)))
function cancelGroup(){
 grouping.value=false;picked.value=[];spare.value=layout.value=0;problem.value=''
}
watch(result,cancelGroup)
function toggle(s:StampAtOffice,value:boolean){
 picked.value=value?[...picked.value,s]:picked.value.filter(x=>x!==s)
 problem.value=''
}
function labelOf(s:StampAtOffice){
 const label=fromAtlas(s.stamp_name,s.stamp_kind)
 return s.stamp_no?label+'（戳号 '+s.stamp_no+'）':label
}
function combine(){
 const dest=office.value
 const selection=picked.value
 if(!dest||busy.value||drawer.value||!selection.length||!can('manage_records'))return
 if(selection.some(s=>!stamps.value.includes(s)||!canRequestStamp(s))){problem.value='戳期已变，请重新选择。';return}
 const labels=selection.map(labelOf)
 const markRows=layout.value?[labels.join('／')]:labels
 if(markRows.some(s=>Array.from(s).length>160)||Array.from([...markRows,...(spare.value?['备用（不盖戳）']:[])].join('、')).length>255){problem.value='戳名过长，请分开制作求戳信。';return}
 const key=JSON.stringify([dest.id,dest.address,labels,layout.value,spare.value])
 let d=drafts.get(key)
 if(!d){
  const items=markRows.map(stamp_name=>({participant:'本人',name:'明信片',quantity:1,stamp_name}))
  if(spare.value)items.push({participant:'本人',name:'明信片',quantity:spare.value,stamp_name:'备用（不盖戳）'})
  d={region:dest.region||'',keyword:selection[0].stamp_name.slice(0,64),nearby:false,total_quantity:null,return_request:'',warnings:[],items}
  drafts.set(key,d)
 }
 create(d,[dest],false,dest,selection)
}
function requestMark(item:StampAtOffice){
 const dest=office.value
 if(!dest||busy.value||!canRequestStamp(item)||drawer.value||!can('manage_records'))return
 const key=JSON.stringify([dest.id,dest.address,item.stamp_kind,item.stamp_name,item.stamp_no,item.valid_from,item.valid_until])
 let draft=drafts.get(key)
 if(!draft){
  const stamp=fromAtlas(item.stamp_name,item.stamp_kind)
  draft={region:dest.region||'',keyword:item.stamp_name.slice(0,64),nearby:false,total_quantity:null,return_request:'',warnings:[],
    items:[{name:'明信片',quantity:1,participant:'本人',stamp_name:item.stamp_no?stamp+'（戳号 '+item.stamp_no+'）':stamp}]}
  drafts.set(key,draft)
 }
 create(draft,[dest],false,dest,[item])
}
</script>
<template>
<section  :class="['office-stamps',{compact,'only-places':result?.locations?.length&&!office&&!result.choices?.length}]" aria-label="网点邮戳" :aria-busy="busy">
 <button v-if="previous&&!busy" class="linky expand" type="button" @click="result=previous;previous=undefined;error=''">重新选择网点</button>
 <p v-if="busy" role="status">正在核对网点和可盖的邮戳…</p>
 <p v-else-if="error" class="danger" role="alert">{{error}}</p>
 <template v-else-if="result">
  <small v-if="result.note&&result.locations?.length">{{result.note}}</small>
  <StampLocations :places="result.locations"/>
  <template v-if="!office&&(!result.locations?.length||result.choices?.length)">
   <b>{{result.choices?.length?'请先选定邮局':'没有找到匹配的邮局或盖戳点'}}</b>
   <small>{{result.note||(result.choices?.length?'请按所在区县和地址区分。':'请补充城市、场馆或地点全名。')}}</small>
   <button v-for="o in result.choices" :key="o.id" class="office-pick" @click="choose(o)">
    <MapPin/><span><strong>{{o.institution_name}}</strong><small>{{o.address}}　{{o.postal_code}}</small></span><ChevronRight/>
   </button>
  </template>
  <template v-else-if="office">
   <div class="row stamp-top"><b>{{compact?'本局邮戳':office.institution_name}}</b>
    <small>{{stamps.length}} 款 · {{status}}</small><span class="spacer"/>
    <button v-if="bookAccess&&can('manage_records')" class="linky" @click="pinStamp(office)">关注本局</button>
    <n-button v-if="permitted.length>1&&can('manage_records')" size="small" secondary @click="grouping?cancelGroup():grouping=true">{{grouping?'取消多选':'同局多选'}}</n-button>
    <button v-if="result.search_status!=='local'||result.reusable&&!result.query.local_only" type="button" title="重新联网查询" aria-label="重新联网查询" @click="load({...result.query,refresh:true})"><RefreshCw/></button>
   </div>
   <small v-if="!compact||!query?.office_id">{{office.address}}　{{office.postal_code}}</small>
   <p v-if="!stamps.length&&!result.motifs?.length" class="inventory-empty">暂未找到能对上这家邮局的戳种记录。</p>
   <div v-for="group in result.motifs" :key="group.source.url" class="motif">
    <strong>{{group.names}}</strong>
    <small>报道未逐一说明戳种。<a :href="group.source.url" rel="noopener noreferrer" target="_blank">查看原文 <ArrowUpRight/></a></small>
   </div>
   <details v-if="!stamps.length&&(result.related?.length||result.unconfirmed_titles?.length)" class="related">
    <summary>待核对的公开资料</summary>
    <small>以下资料尚未证实由本局盖戳。</small>
    <a v-for="s in result.related" :key="s.url" :href="s.url" rel="noopener noreferrer" target="_blank">{{s.title}}<ArrowUpRight/></a>
    <small v-for="s in result.unconfirmed_titles" :key="s" class="hint-title">仅有标题 · {{s}}</small>
   </details>
   <small v-if="!stamps.length&&!office.edited&&!result.query.local_only"><a :href="xhs" target="_blank" rel="noopener noreferrer">在小红书查看相关笔记 <ArrowUpRight/></a></small>
   <div v-for="s in visible" :key="s.stamp_kind+s.stamp_name+s.stamp_no" class="office-mark">
    <n-checkbox v-if="grouping" :disabled="!canRequestStamp(s)" :aria-label="'选择 '+s.stamp_name" :checked="picked.includes(s)" @update:checked="v=>toggle(s,v)"/>
    <div class="mark-details">
     <div class="mark-title"><strong>{{s.stamp_name}}</strong>
      <span v-if="s.stamp_kind!==s.stamp_name" class="kind">{{s.stamp_kind}}</span>
      <span v-if="s.stamp_no" class="mark-number">戳号 {{s.stamp_no}}</span>
      <button v-if="bookAccess&&can('manage_records')&&!grouping" class="linky" @click="pinStamp(office,s)">想求</button>
     </div>
     <small>
      <a v-if="s.link?.url?.startsWith('https://')" :href="s.link.url" target="_blank" rel="noopener noreferrer" :title="s.link.title">{{s.source}} <ArrowUpRight/></a>
      <template v-else>{{s.source}}</template>
      <template v-if="s.stamp_name===s.stamp_kind&&s.stamp_kind!=='普通日戳'"> · 图案未注明</template>
      <span class="stamp-time" :class="{uncertain:!canRequestStamp(s)}">{{stampTime(s)}}</span>
      <a v-if="s.period_source?.url?.startsWith('https://')&&s.period_source.url!==s.link?.url" :href="s.period_source.url" target="_blank" rel="noopener noreferrer">期限出处 <ArrowUpRight/></a>
     </small>
     <small :class="{uncertain:!canRequestStamp(s)}">{{mailSummary(s)}}</small>
    </div>
    <n-button v-if="!grouping&&canRequestStamp(s)&&can('manage_records')" size="small" type="primary" secondary @click="requestMark(s)">一键求戳</n-button>
   </div>
   <button v-if="stamps.length>4" class="linky expand" @click="more=!more">{{more?'收起':'查看全部 '+stamps.length+' 款'}}</button>
   <div v-if="grouping&&picked.length" class="group-options">
    <ChoiceStrip label="明信片安排" :options="['每枚一张','同张加盖']" :value="layout" @update:value="n=>layout=n"/>
    <div class="row"><span>备用张数</span><n-input-number :style="{width:'118px'}" aria-label="备用张数" v-model:value="spare" :min="0" :max="100" :precision="0"/></div>
    <div class="row"><b>共 {{(layout?1:picked.length)+(spare||0)}} 张 · 加盖 {{picked.length}} 次</b><span class="spacer"/><n-button size="small" type="primary" @click="combine" :disabled="busy">合成一封</n-button></div>
    <p v-if="problem" role="alert" class="danger">{{problem}}</p>
   </div>
   <details v-if="stamps.length&&result.unconfirmed_titles?.length" class="related">
    <summary>其他线索 · 待核对</summary>
    <small v-for="s in result.unconfirmed_titles" :key="s" class="hint-title">仅有标题 · {{s}}</small>
   </details>
   <small v-if="result.note">{{result.note}}</small>
   <small v-else-if="stamps.length">记录仅供参考。请在寄出前确认戳种和函寄服务。</small>
  </template>
 </template>
</section>
</template>
<style scoped>
.office-stamps{display:grid;gap:8px;border:1px solid var(--line);border-radius:10px;background:var(--paper);padding:16px 20px;margin:10px 0;overflow-wrap:anywhere;min-width:0}
.agent .office-stamps,.office-stamps.compact{background:var(--soft);padding:13px 16px}
.group-options{display:grid;gap:12px;padding-top:14px;border-top:1px solid var(--line)}.group-options .row{flex-wrap:wrap}.stamp-top,.mark-title{display:flex;align-items:center;flex-wrap:wrap;gap:6px 10px}
.stamp-top button[title]{display:flex;color:var(--muted)}
.office-mark,.office-pick{display:flex;gap:12px;align-items:center;justify-content:space-between;border-top:1px solid var(--line);padding:12px 0 4px;text-align:left;line-height:1.5}
.office-mark>.mark-details,.office-pick span{display:grid;gap:4px;min-width:0;flex:1}
.office-pick:hover{color:var(--blue)}
.office-mark small,.office-stamps small,.inventory-empty{font-size:12.5px}
.office-mark a{display:inline-flex;align-items:center;gap:3px}
.office-mark :deep(.lucide){width:13px;height:13px}
.kind,.mark-number{font-size:12px;color:var(--muted)}
.kind{padding:2px 7px;border-radius:5px;background:var(--hover);font-weight:500;color:var(--sub)}
.related{font-size:13px;line-height:1.6}.related summary{color:var(--muted);cursor:pointer}.related a{display:flex;margin-top:6px}
.uncertain{color:var(--sub);font-weight:550}.hint-title,.related small{display:block;margin-top:6px}.office-mark :deep(.n-button){flex-shrink:0}
.expand{justify-self:start}.motif{display:grid;gap:4px;line-height:1.7}.motif a{display:inline-flex;align-items:center}.stamp-time{display:inline-block;max-width:100%;text-wrap:balance}.stamp-time::before{content:" · ";white-space:pre}.office-mark small{line-height:1.65}
@media(max-width:550px){.stamp-time{display:block}.stamp-time::before{content:none}.office-stamps,.agent .office-stamps,.office-stamps.compact{padding:13px}.office-mark{gap:8px}.stamp-top{gap:5px}}
.office-stamps.only-places,.agent .office-stamps.only-places{background:transparent;border:0;padding:0}
</style>
