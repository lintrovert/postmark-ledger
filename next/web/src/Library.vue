<script setup lang="ts">
import { ref,computed,onMounted,defineAsyncComponent,watch } from 'vue'
import StampLocations from './StampLocations.vue'
import {placeLabels} from './locations'
import {uiText} from './locale'
import { section, type OfficeQuery, type StampLocation } from './core'
import {stampTime,canRequestStamp} from './stampTime'
import ChoiceStrip from './ChoiceStrip.vue'
import OfficeStamps from './OfficeStamps.vue'
const Dispatch=defineAsyncComponent(()=>import('./Dispatch.vue'))
const Atlas=defineAsyncComponent(()=>import('./Atlas.vue'))
const OfficeDirectory=defineAsyncComponent(()=>import('./OfficeDirectory.vue'))
const PhotoLibrary=defineAsyncComponent(()=>import('./PhotoLibrary.vue'))
const PrintDesk=defineAsyncComponent(()=>import('./PrintDesk.vue'))
const Scanner=defineAsyncComponent(()=>import('./Scanner.vue'))
import { NButton,NInput,NSelect } from 'naive-ui'
import { ArrowUpRight,MapPin,Search,BookOpen,LocateFixed,ScanLine,Printer,Inbox,MailCheck } from '@lucide/vue'
import {go,preview,page,api,records,presets,show,flash,create,choices,type Office,type StampLead} from './core'
import {categories,readStamp} from './stampKinds'
import Stamp from './Stamp.vue'
defineProps<{title:string}>()
const guide=page.value==='atlas'
const direction=ref(0),officeName=ref(''),officeRegion=ref(''),officeRequest=ref<OfficeQuery>(),locationType=ref('')
const placeTypes=computed(()=>Object.entries({'':'不限类型',theme_post_office:placeLabels.theme_post_office,all_non_postal:'全部非邮政点',scenic_area:placeLabels.scenic_area,museum:placeLabels.museum,visitor_center:placeLabels.visitor_center,non_postal:placeLabels.non_postal}).map(([value,label])=>({value,label:uiText(label)})))
watch([officeName,officeRegion,locationType],()=>{officeRequest.value=undefined},{flush:'sync'})
function listStamps(){
 const office=officeName.value.trim(),region=officeRegion.value.trim()
 officeRequest.value={office,region,location_type:locationType.value||(!office?'places':'')}
}
const region=ref(preview?'南昌':''),keyword=ref(preview&&guide?'滕王阁':''),rows=ref<Office[]>(preview?presets:[]),selected=ref(0)
const current=computed(()=>rows.value[selected.value])
const leads=ref<StampLead[]>([]),visits=ref<StampLocation[]>([])
const stampCategory=ref('风景日戳'),landmarkHint=ref(''),areaHint=ref('')
watch(keyword,s=>{
 const found=readStamp(s).kinds
 if(found.length===1)stampCategory.value=categories.find(c=>c.kind===found[0])!.label
},{flush:'sync'})
const landmark=computed(()=>keyword.value.trim().replace(/(?:风景日戳|风景戳|景戳|文化日戳|文化戳|普通日戳|普通戳)$/,'').trim())
const query=computed(()=>[...new Set([region.value,areaHint.value,landmark.value,landmarkHint.value,stampCategory.value,'邮局'].filter(Boolean))].join(' '))
const canSearch=ref(false)
let revision=0
watch([keyword,region,stampCategory,landmarkHint,areaHint],()=>{
 revision++;rows.value=[];places.value=[];msg.value='';selected.value=0;sources.value=[];leads.value=[];visits.value=[]
},{flush:'sync'})
const busy=ref(false),msg=ref(''),sources=ref<{title:string,url:string}[]>([]),entry=ref('')
const mode=ref('guide')
const places=ref<{id:string,name:string,address:string,region:string}[]>([])
const safe=(url:string)=>/^https:\/\/[^/]+\//.test(url)
async function lookup(type:string,place=''){
 if(busy.value)return
 const request=revision
 msg.value='';selected.value=0;mode.value=type
 if(preview){
   rows.value=stampCategory.value!=='风景日戳'?[]:presets.filter(o=>(!region.value||o.address.includes(region.value))&&(!keyword.value||landmark.value==='滕王阁'||o.institution_name.includes(keyword.value)))
   if(!rows.value.length)msg.value='原型可使用南昌 · 滕王阁样例。'
   return
 }
 busy.value=true;sources.value=[]
 try{
  if(type==='map' && !place && !confirm('将确认的城市、地标和公开名录门牌发给高德估算距离？'))return

  rows.value=[];places.value=[];leads.value=[];visits.value=[]
  const point=landmarkHint.value.trim()||landmark.value
  const result=await api(type==='map'?'agent/map':'agent/guide',{region:region.value.trim(),keyword:type==='map'?point:landmark.value||point,stamp_kind:stampCategory.value,...(type==='map'?{nearby:true,geocode_catalog:true,landmark_id:place}:{stamp_name:landmark.value,landmark:landmarkHint.value.trim(),office_area:areaHint.value.trim(),online:type==='online'})})
  if (request!==revision)return
  places.value=result.landmarks||[]
  visits.value=result.locations||[]
  rows.value=(result.candidates||result.rows||result).map((r:any)=>({...r,institution_name:r.institution_name||r.name}))
  msg.value=result.warnings?.join(' ')||''
  leads.value=(result.leads||[]).filter((x:StampLead)=>!x.source.url||safe(x.source.url))
  sources.value=(result.sources||[]).filter((r:any)=>safe(r.url))
 }catch(e){if(request===revision)msg.value=(e as Error).message}finally{busy.value=false}
}
function useOffice(){
 if(!current.value||busy.value||!canRequestStamp(current.value))return
 create({region:region.value,keyword:landmark.value||landmarkHint.value,stamp_name:landmark.value,landmark:landmarkHint.value,office_area:areaHint.value,stamp_kind:stampCategory.value,nearby:false,total_quantity:null,items:[{name:'明信片',participant:'本人',stamp_name:guide?landmark.value+stampCategory.value:'',quantity:1}],return_request:'',warnings:[]},[current.value])
}
onMounted(()=>{
 if(guide&&!preview)void api('agent/settings').then(r=>canSearch.value=r.can_search).catch(()=>{})
 if(guide&&sessionStorage.getItem('guide')){
   const info=JSON.parse(sessionStorage.getItem('guide')||'{}')
   region.value=info.region;keyword.value=info.stamp_name||(info.landmark?'':info.keyword);landmarkHint.value=info.landmark||'';areaHint.value=info.office_area||'';stampCategory.value=info.stamp_kind||'风景日戳';sessionStorage.removeItem('guide')
   if(region.value&&(keyword.value||landmarkHint.value))void lookup('guide')
 }
})
</script>
<template>
<div class="page-head"><h1>{{title}}</h1><span class="spacer"/>
 <n-button v-if="guide" @click="go(section==='library'?'atlas':'atlas/library')">{{section==='library'?'返回查戳':'邮戳图鉴'}}</n-button>
 <n-button v-if="page==='dispatch'" @click="go(section==='scan'?'dispatch':'dispatch/scan')">{{section==='scan'?'返回寄回批次':'扫码核收'}}</n-button></div>
<OfficeDirectory v-if="page==='offices'"/>
<PhotoLibrary v-else-if="page==='gallery'"/>
<PrintDesk v-else-if="page==='print'"/>
<Scanner v-else-if="page==='dispatch' && section==='scan'"/>
<Dispatch v-else-if="page==='dispatch'||page==='mine'" :mine="page==='mine'"/>
<Atlas v-else-if="guide && section==='library'" :review="false"/>
<template v-else-if="guide">
  <ChoiceStrip class="direction" label="查询方式" v-model:value="direction" :options="['按戳找地点','按地点查戳']"/>
  <div v-show="direction===1">
   <form class="panel searchline office-query" @submit.prevent="listStamps">
    <label>城市或区县（选填）<n-input v-model:value="officeRegion" placeholder="缩小范围" maxlength="20" clearable/></label>
    <label class="location-picker">地点类别<n-select v-model:value="locationType" :options="placeTypes"/></label>
    <label>邮局或盖戳点<n-input v-model:value="officeName" placeholder="邮局、景区、场馆或游客中心" maxlength="80" clearable/></label>
    <n-button type="primary" attr-type="submit"><template #icon><Search/></template>{{locationType||!officeName.trim()?uiText('浏览现场点'):uiText('查询地点')}}</n-button>
   </form>
   <OfficeStamps v-if="officeRequest" :query="officeRequest"/>
  </div>
  <div v-show="direction===0">
  <form class="panel guide-form" @submit.prevent="lookup('guide')">
   <div class="searchline">
    <label>所在城市<n-input v-model:value="region" placeholder="城市" maxlength="50"/></label>
    <label class="kind-picker">邮戳类别<n-select v-model:value="stampCategory" :options="categories.map(c=>({label:c.label,value:c.label}))"/></label>
    <label>所求戳名<n-input v-model:value="keyword" placeholder="输入图案或戳名" maxlength="80" clearable/></label>
    <n-button type="primary" attr-type="submit" :loading="busy"><template #icon><Search/></template>{{guide?'查找邮戳':'查询名录'}}</n-button>
    <n-button v-if="guide" @click="lookup('map')" :disabled="busy"><template #icon><LocateFixed/></template>高德查附近</n-button>
   </div>
   <details class="guide-filter" :open="!!(areaHint||landmarkHint)">
    <summary>补充定位线索</summary>
    <div class="grid2">
     <label>网点所在地<n-input v-model:value="areaHint" placeholder="区县、乡镇或街道" maxlength="32" clearable/></label>
     <label>地标<n-input v-model:value="landmarkHint" placeholder="景点、场馆等" maxlength="32" clearable/></label>
    </div>
   </details>
  </form>
  <div v-if="msg" class="notice">{{msg}}</div>
  <div v-if="places.length" class="panel stack office-detail"><h3>选择地标位置</h3>
   <button class="search-result" v-for="point in places" :key="point.id" @click="lookup('map',point.id)">{{point.name}} · {{point.address||point.region}}</button></div>
  <StampLocations v-if="visits.length" :places="visits" class="visit-results"/>
  <div class="split" :class="{'has-places':visits.length&&!rows.length}">
    <section v-if="rows.length||!visits.length" class="panel offices">
      <header class="ledger-head"><h2>候选邮局</h2><span class="spacer"/><small>{{rows.length}} 家</small></header>
      <button v-for="(o,i) in rows" :key="i" class="office-option" :class="{picked:i===selected}" @click="selected=i">
        <span class="row"><MapPin/><strong>{{o.institution_name}}</strong><small v-if="o.distance_m">约 {{o.distance_m}} 米</small></span>
        <small>{{o.address}}</small><small v-if="o.source">{{o.source}}</small>
      </button>
      <p class="empty" v-if="!rows.length">{{busy?'正在检索…':'输入城市和关键词查询'}}</p>
    </section>
    <section class="panel office-detail stack">
      <template v-if="current">
        <div class="row"><Stamp :record="{...current,region:current.region||region,stamp_kind:stampCategory,stamp_name:landmark}"/><div><h2>{{current.institution_name}}</h2><small>{{current.postal_code||'邮编待查'}} · {{current.address}}</small></div></div>
        <div v-if="guide" class="stamp-clue">
          <h3>{{[landmark,stampCategory].filter(Boolean).join(' · ')}}</h3>
          <small v-if="current.source_index">{{stampTime(current)}}</small>
          <p>{{current.detail||'地点匹配，仍需确认戳种与函寄服务。'}}</p>
          <a v-if="preview&&selected===0" href="https://post.smzdm.com/p/ad79prdz/" target="_blank" rel="noopener noreferrer">查看公开记录 <ArrowUpRight/></a>
        </div>
        <div><n-button v-if="canRequestStamp(current)" type="primary" @click="useOffice">用此网点建单</n-button></div>
      </template>
      <template v-if="guide">
        <div class="actions"><h3>公开攻略</h3><span class="spacer"/><n-button v-if="canSearch" :disabled="busy" @click="lookup('online')" size="small">百炼联网查证</n-button></div>
        <template v-for="lead in leads" :key="lead.office_name">
          <a class="source" v-if="lead.source.url" :href="lead.source.url" target="_blank" rel="noopener noreferrer">{{lead.office_name}} · {{lead.reason}}<ArrowUpRight/></a>
          <small v-else>{{lead.office_name}} · {{lead.reason}}<br>{{lead.source.title}}</small>
        </template>
        <a class="source" v-for="source in sources" :key="source.url" :href="source.url" target="_blank" rel="noopener noreferrer">{{source.title}}<ArrowUpRight/></a>
        <a class="source" v-if="keyword||landmarkHint" :href="'https://www.xiaohongshu.com/search_result?keyword='+encodeURIComponent(query)" target="_blank" rel="noopener noreferrer"><BookOpen/>在小红书搜索「{{query}}」<ArrowUpRight/></a>
        <small>攻略仅供参考。景区纪念章与邮政日戳不同，寄出前请核对营业和函寄情况。</small>
      </template>
    </section>
  </div>
  </div>
</template>
</template>
<style scoped>
.office-query .location-picker{flex:0 0 156px}
@media(max-width:640px){.office-query .location-picker{flex-basis:100%}}
.visit-results{margin-bottom:16px}.split.has-places{grid-template-columns:minmax(0,1fr)}
.direction{max-width:292px;margin-bottom:16px;gap:0}
.direction :deep(span:first-child){position:absolute;clip-path:inset(50%)}
@media(max-width:600px){.direction{max-width:none}.office-query label,.office-query button{flex-basis:100%}}
.guide-form{margin-bottom:20px}.guide-form .searchline{margin-bottom:0;padding-bottom:14px}.guide-filter{padding:0 24px 17px}.guide-filter summary{cursor:pointer;color:var(--muted);font-size:13px}.guide-filter .grid2{margin-top:12px}
.searchline{display:flex;align-items:end;gap:12px;padding:21px 24px;margin-bottom:20px;flex-wrap:wrap}.searchline label{flex:1 1 210px}.searchline label:first-child:not(:only-of-type){max-width:210px}
.searchline .kind-picker{flex:1 1 125px;max-width:155px}
.split{display:grid;grid-template-columns:minmax(290px,2fr) minmax(0,3fr);gap:20px;align-items:start}
.offices{overflow:hidden}.office-option{display:grid;width:100%;text-align:left;gap:5px;border-top:1px solid var(--line);padding:17px 22px}.office-option.picked{background:var(--tint);box-shadow:inset 3px 0 var(--blue)}.office-option:hover{background:var(--hover)}
.office-option .row{flex-wrap:wrap}.office-option .row small{margin-left:auto}.office-option>small{padding-left:28px}.office-option svg{color:var(--blue)}
.office-detail{padding:26px}.office-detail .stamp{width:76px}.stamp-clue{border-top:1px solid var(--line);padding-top:18px;line-height:1.9}.stamp-clue p{margin:5px 0}.source{display:flex;gap:8px;align-items:center;font-weight:500}.library-item{padding:16px 24px}.library-item:last-child{border:none}
@media(max-width:800px){.guide-filter{padding-inline:17px}.split{grid-template-columns:1fr}.searchline{padding:17px}.searchline label:first-child:not(:only-of-type){max-width:none}.office-detail{padding:19px}}
</style>
