<script lang="ts">
type Visibility='approved'|'pending'|'rejected'
type AtlasView='shared'|'mine'|'review'|'history'
type Details={
  scope:string,country:string,province:string,city:string,district:string,
  office_name:string,office_kind:string,address:string,postal_code:string,
  stamp_name:string,stamp_kind:string,stamp_no:string,device:string,upper_ring:string,lower_ring:string,
  longitude:number|null,latitude:number|null
}
type Card=Partial<Details>&{
  id:string,revision:number,visibility:Visibility,updated_at:string,office_key?:string,
  has_photo?:boolean,reason_code?:string,photo?:string,mine?:boolean
}
type Place={office_key:string,name:string,address:string,position:string|null,total:number,matched:number}
type ReviewEvent={id:number,stamp_id:string,revision:number,decision:string,reason_code:string,created_at:string}
type AtlasPage={rows?:Card[],offices?:Place[],history?:ReviewEvent[],more?:boolean,guest_open:boolean,map_available?:boolean}

const exampleCards:Card[]=[
  ['胜利路邮政所','江西省南昌市东湖区胜利路144号','滕王阁','风景日戳',115.888,28.686,'330008'],
  ['样例路邮政所','示例市东区样例路1号','玉兰花开','纪念戳',116.127,28.471,'000001'],
  ['样例路邮政所','示例市东区样例路1号','样例园','风景日戳',116.127,28.471,'000001'],
  ['新桥邮政支局（演示）','示例市新桥路8号','拱桥','普通日戳',115.68,28.54,'000002'],
  ['湖畔邮政所（演示）','示例市湖畔街3号','湖畔归帆','风景日戳',115.98,28.81,'000003'],
  ['霞光邮政所（演示）','示例市霞光路5号','朝霞','纪念戳',115.885,28.76,'000004']
].map(([office,address,name,kind,x,y,postal],i)=>({
  id:(i+1).toString().padStart(32,'0'),revision:1,updated_at:'2026-08-'+(21-i)+' 08:10:00',
  visibility:i===4?'pending':i===5?'rejected':'approved',mine:i>1,stamp_name:String(name),
  stamp_kind:String(kind),office_name:String(office),address:String(address),postal_code:String(postal),
  longitude:Number(x),latitude:Number(y),office_key:String(office),scope:'domestic',country:'中国大陆',
  device:'回墨',reason_code:i===5?'office':undefined
}))
let exampleGuest=false
let exampleID=20
const exampleEvents:ReviewEvent[]=[]
</script>

<script setup lang="ts">
import {eligible as bookAccess,openBook,pinStamp} from './stampBook'
import {computed,nextTick,onBeforeUnmount,onMounted,ref,watch} from 'vue'
import {NButton,NInput,NInputNumber,NSelect,NDrawer,NDrawerContent,NImage,NSwitch,NAlert} from 'naive-ui'
import {Plus,Minus,Search,MapPinned,MapPin,Scan,ShieldCheck,ChevronLeft,ChevronRight,X,ImagePlus,BookOpen,RefreshCw} from '@lucide/vue'
import {api,preview,can,admin,create,flash} from './core'
import {categories,fromAtlas} from './stampKinds'
import Stamp from './Stamp.vue'

const props=defineProps<{review:boolean}>()
const publicPage=window.location.pathname.replace(/\/$/,'')==='/stamp-map'
const view=ref<AtlasView>(props.review?'review':'shared')
const views=computed<{id:AtlasView,title:string}[]>(()=>props.review?
  [{id:'review',title:'待审核'},{id:'shared',title:'已公开'},{id:'history',title:'审核历史'}]:
  [{id:'shared',title:'共享图鉴'},{id:'mine',title:'我的投稿'}])
const statuses:Record<Visibility,string>={pending:'待审核',approved:'已公开',rejected:'已退回'}
const reasonOptions=[
  ['imprint','戳印不清晰'],['inscription','戳文需核对'],['office','网点信息需核对'],
  ['classification','戳种需核对'],['duplicate','重复投稿'],['other','其他原因']
].map(([value,label])=>({value,label}))
const reasonText=(code?:string)=>reasonOptions.find(r=>r.value===code)?.label||''
const decision:Record<string,string>={validated:'已提交',approve:'审核通过',reject:'已退回',revoke:'撤销公开',withdraw:'撤回投稿'}
const kindOptions=[...categories.map(c=>c.label),'纪念戳','临时戳','首日戳'].map(v=>({value:v,label:v}))
const territory=[{label:'中国大陆',value:'domestic'},{label:'国际及港澳台',value:'international'}]
const grouped=ref<Place[]>([]),cards=ref<Card[]>([]),history=ref<ReviewEvent[]>([])
const keyword=ref(''),applied=ref(''),category=ref<string|null>(null),guest=ref(false),mapAvailable=ref(false)
const loading=ref(false),writing=ref(false),problem=ref(''),showMap=ref(!props.review),pageNumber=ref(1),more=ref(false)
const cursor=ref<number[]>([]),office=ref<Place>()
const showPlaces=computed(()=>!props.review&&view.value==='shared'&&showMap.value)
const canEdit=computed(()=>!publicPage&&can('manage_records')&&!props.review)
const detail=ref<Card>(),drawer=ref(false),editor=ref(false),error=ref(''),reason=ref('office')
let serial=0

function exampleRead(places=false):AtlasPage{
  if(view.value==='history')return {history:exampleEvents.slice(0,20),guest_open:exampleGuest}
  const selected=exampleCards.filter(r=>view.value==='review'?r.visibility==='pending':view.value==='mine'?r.mine:r.visibility==='approved')
  const matches=(r:Card)=>{
    if(view.value==='mine'&&r.visibility!=='approved')return !applied.value&&!category.value
    return (!category.value||r.stamp_kind===category.value)&&applied.value.split(/\s+/).every(s=>[r.office_name,r.stamp_name,r.address,r.stamp_kind,r.stamp_no,r.postal_code].join(' ').includes(s))
  }
  const groups=new Map<string,Place>()
  if(places){
    for(const r of selected){
      const key=r.office_key||r.id
      const item=groups.get(key)||{office_key:key,name:r.office_name||'',address:r.address||'',position:null,total:0,matched:0}
      item.total++
      if(matches(r))item.matched++
      if(r.longitude!=null&&r.latitude!=null)item.position=r.longitude+','+r.latitude
      groups.set(key,item)
    }
    return {offices:[...groups.values()].filter(v=>v.matched),guest_open:exampleGuest}
  }
  const rows=selected.filter(r=>matches(r)&&(!office.value||r.office_key===office.value.office_key)).map(r=>
    view.value==='mine'&&r.visibility!=='approved'?{id:r.id,revision:r.revision,updated_at:r.updated_at,visibility:r.visibility,reason_code:r.reason_code}:r)
  const start=(pageNumber.value-1)*12
  return {rows:rows.slice(start,start+12),more:start+12<rows.length,guest_open:exampleGuest}
}
function read(places=false):Promise<AtlasPage>{
  if(preview)return Promise.resolve(exampleRead(places))
  const p=new URLSearchParams()
  if(publicPage)p.set('public','1')
  if(view.value==='history'){
    p.set('history','1')
    if(cursor.value.length)p.set('before',String(cursor.value.at(-1)))
  }else{
    p.set('view',view.value)
    if(applied.value)p.set('query',applied.value)
    if(category.value)p.set('stamp_kind',category.value)
    if(places)p.set('offices','1')
    else{
      if(office.value)p.set('office',office.value.office_key)
      p.set('page',String(pageNumber.value))
    }
  }
  return api<AtlasPage>('stamp-atlas?'+p)
}
async function load(resetBounds=false){
  const seq=++serial
  problem.value='';loading.value=true
  try{
    const [data,map]=await Promise.all([read(),showPlaces.value?read(true):Promise.resolve(undefined)])
    if(seq!==serial)return
    cards.value=data.rows||[];history.value=data.history||[];more.value=!!data.more
    grouped.value=map?.offices||[];guest.value=data.guest_open;mapAvailable.value=!!data.map_available
    if(resetBounds&&showPlaces.value){await nextTick();fit()}
  }catch(e){
    if(seq===serial){problem.value=(e as Error).message;cards.value=[];grouped.value=[];history.value=[]}
  }finally{if(seq===serial)loading.value=false}
}
function filter(){
  office.value=undefined;pageNumber.value=1;cursor.value=[];applied.value=keyword.value.trim()
  void load(true)
}
function changeView(v:AtlasView){
  view.value=v;keyword.value='';category.value=null;cards.value=[];history.value=[];grouped.value=[];clearMap()
  filter()
}
function selectOffice(v?:Place){
  office.value=v;pageNumber.value=1
  void load()
}
function turn(delta:number){
  if(view.value==='history'){
    const last=history.value.at(-1)
    if(delta===1&&last)cursor.value.push(last.id)
    if(delta===-1)cursor.value.pop()
  }
  pageNumber.value+=delta;void load()
}
function imageURL(r:Card,full=false){
  if(!r.has_photo||!publicPage&&!can('gallery'))return ''
  const params=new URLSearchParams({id:r.id,revision:String(r.revision),image:full?'full':'thumb',view:view.value})
  if(publicPage)params.set('public','1')
  return preview?r.photo||'':'/api/stamp-atlas?'+params
}
function inspect(r:Card){
  detail.value=r;editor.value=false;error.value='';drawer.value=true;reason.value='office'
}
const blank=():Details=>({
  scope:'domestic',country:'',province:'',city:'',district:'',office_name:'',office_kind:'',address:'',postal_code:'',
  stamp_name:'',stamp_no:'',stamp_kind:'风景日戳',device:'',upper_ring:'',lower_ring:'',longitude:null,latitude:null
})
const input=ref<Details>(blank()),photo=ref(''),picking=ref(false)
function edit(r?:Card){
  const fresh=blank()
  if(r?.visibility==='approved'){
    for(const k of Object.keys(fresh) as (keyof Details)[]){
      if(r[k]!=null)Object.assign(fresh,{[k]:r[k]})
    }
  }
  input.value=fresh;photo.value='';detail.value=r;error.value='';editor.value=true;drawer.value=true
}
async function selectPhoto(event:Event){
  const field=event.target as HTMLInputElement
  const file=field.files?.[0]
  if(!file)return
  field.value=''
  if(!['image/png','image/jpeg'].includes(file.type)||file.size>1400*1024){
    error.value='请上传不超过 1400 KB 的 JPEG 或 PNG 图片。';return
  }
  picking.value=true;error.value=''
  try{
    photo.value=await new Promise<string>((resolve,reject)=>{
      const reader=new FileReader()
      reader.onload=()=>resolve(String(reader.result));reader.onerror=()=>reject(Error('无法读取图片。'))
      reader.readAsDataURL(file)
    })
  }catch(e){error.value=(e as Error).message}finally{picking.value=false}
}
function exampleSave(action:string,r?:Card){
  const i=exampleCards.findIndex(v=>r?.id===v.id)
  if(action==='delete'){if(i>=0)exampleCards.splice(i,1);return}
  const submission=['save','resubmit'].includes(action)
  let item:Card
  if(submission){
    item={...input.value,id:r?.id||String(++exampleID).padStart(32,'0'),revision:(r?.revision||0)+1,updated_at:new Date().toLocaleString(),
      visibility:'pending',office_key:input.value.office_name+'·'+input.value.address,mine:true,
      photo:photo.value||r?.photo,has_photo:!!(photo.value||r?.photo)}
    if(i>=0)exampleCards.splice(i,1)
    exampleCards.unshift(item)
  }else{
    item=exampleCards[i]
    if(!item)return
    item.visibility=action==='approve'?'approved':'rejected'
    item.reason_code=['reject','revoke'].includes(action)?reason.value:undefined
  }
  exampleEvents.unshift({stamp_id:item.id,id:++exampleID,revision:item.revision,decision:submission?'validated':action,
      reason_code:item.reason_code||'',created_at:new Date().toLocaleString()})
}
async function submit(action:string){
  const r=detail.value
  if(writing.value||picking.value)return
  const editing=['save','resubmit'].includes(action)
  if(editing){
    if(!input.value.stamp_name.trim()){error.value='请填写戳名。';return}
    if((input.value.longitude==null)!==(input.value.latitude==null)){error.value='请同时填写经纬度，或全部留空。';return}
  }
  const question:Record<string,string>={
    save:'确认提交审核？审核通过后，登录用户可查看投稿中的资料、坐标和戳图。',resubmit:'确认重新提交完整资料？',
    approve:'确认通过审核并公开此版本？',reject:'确认按所选原因退回这份投稿？',revoke:'确认撤销公开并退回这份投稿？',
    withdraw:'确认撤回这份投稿？之后需要重新填写资料。',delete:'确认永久删除这份投稿及其戳图？'
  }
  if(!window.confirm(question[action]))return
  writing.value=true;error.value=''
  try{
    if(preview)exampleSave(action,r)
    else await api('stamp-atlas',{action,id:r?.id,revision:r?.revision,
      ...(editing?{...input.value,photo:photo.value}:{}),...(['reject','revoke'].includes(action)?{reason_code:reason.value}:{})})
    flash(editing?'投稿已提交，等待审核。':'处理完成。')
    drawer.value=false
    if(editing)changeView('mine')
    else{pageNumber.value=1;await load(true)}
  }catch(e){error.value=(e as Error).message}finally{writing.value=false}
}
async function policy(next:boolean){
  if(!confirm(next?'允许未登录访客浏览已审核的图鉴、戳图和网点位置？':'关闭未登录访客的图鉴访问？'))return
  writing.value=true
  try{
    if(preview)exampleGuest=next
    else await api('stamp-atlas',{action:'policy',guest_open:next})
    guest.value=next
  }catch(e){flash((e as Error).message)}finally{writing.value=false}
}
function useStamp(r:Card){
  drawer.value=false
  create({region:'',keyword:r.office_name||'',nearby:false,total_quantity:null,return_request:'',warnings:[],
    items:[{name:'明信片',quantity:1,participant:'本人',stamp_name:fromAtlas(r.stamp_name||'',r.stamp_kind||'')}]},
    [{institution_name:r.office_name||'',address:r.address||'',postal_code:r.postal_code||'',source:'已审核邮戳图鉴',detail:'请核实目前可盖戳种'}])
}

// GCJ-02 经纬度使用 Web Mercator 投影。缩放和平移完全本地计算。
type Point={x:number,y:number}
const area=ref<HTMLElement>(),width=ref(680),height=ref(305),zoom=ref(5),center=ref<Point>({x:.81,y:.41})
const mapURL=ref(''),mapBusy=ref(false)
let mapSequence=0,observer:ResizeObserver|undefined,drag:{x:number,y:number,from:Point}|undefined
const clamp=(n:number,lo:number,hi:number)=>Math.max(lo,Math.min(hi,n))
function project(lng:number,lat:number):Point{
  const a=clamp(lat,-85,85)*Math.PI/180
  return {x:(lng+180)/360,y:(1-Math.asinh(Math.tan(a))/Math.PI)/2}
}
function location({x,y}:Point){
  return {lng:360*x-180,lat:Math.atan(Math.sinh(Math.PI*(1-2*y)))*180/Math.PI}
}
const origin=computed(()=>location(center.value))
const scale=computed(()=>256*2**zoom.value)
const mapped=computed(()=>grouped.value.flatMap(place=>{
  if(!place.position)return []
  const [a,b]=place.position.split(',').map(Number)
  return Number.isFinite(a)&&Number.isFinite(b)?[{place,...project(a,b)}]:[]
}))
const pins=computed(()=>{
  const visible:{x:number,y:number,places:Place[]}[]=[]
  for(const point of mapped.value){
    const x=(point.x-center.value.x)*scale.value+width.value/2,y=(point.y-center.value.y)*scale.value+height.value/2
    if(x<0||y<0||x>width.value||y>height.value)continue
    const neighbor=visible.find(p=>Math.abs(x-p.x)<36&&Math.abs(y-p.y)<36)
    if(neighbor)neighbor.places.push(point.place)
    else visible.push({x,y,places:[point.place]})
  }
  return visible
})
const ruler=computed(()=>{
  const step=90/(2**Math.max(1,zoom.value-1)),loc=origin.value
  const lines:{key:string,x:number,y:number,vertical:boolean,text:string}[]=[]
  for(let i=-9;i<=9;i++){
    const lng=(Math.floor(loc.lng/step)+i)*step,lat=(Math.floor(loc.lat/step)+i)*step
    const digits=step>=1?1:step>=.01?2:4
    const x=(project(lng,0).x-center.value.x)*scale.value+width.value/2
    const y=(project(0,lat).y-center.value.y)*scale.value+height.value/2
    if(x>0&&x<width.value)lines.push({key:'x'+i,x,y:0,vertical:true,text:lng.toFixed(digits)+'°'})
    if(y>0&&y<height.value&&Math.abs(lat)<=85)lines.push({key:'y'+i,x:0,y,vertical:false,text:lat.toFixed(digits)+'°'})
  }
  return lines
})
function clearMap(){
  mapSequence++
  if(mapURL.value)URL.revokeObjectURL(mapURL.value)
  mapURL.value='';mapBusy.value=false
}
function fit(){
  clearMap()
  if(!mapped.value.length)return
  let x=1,y=1,x1=0,y1=0
  for(const p of mapped.value){x=Math.min(x,p.x);x1=Math.max(x1,p.x);y=Math.min(y,p.y);y1=Math.max(y1,p.y)}
  center.value={x:(x+x1)/2,y:(y+y1)/2}
  const k=Math.min((width.value-84)/Math.max(.000001,x1-x),(height.value-90)/Math.max(.000001,y1-y))/256
  zoom.value=clamp(Math.floor(Math.log2(Math.max(1,k))),1,14)
}
function adjust(delta:number){
  clearMap();zoom.value=clamp(zoom.value+delta,1,17)
}
function focusPlace(place:Place){
  selectOffice(place)
  if(place.position){
    const [x,y]=place.position.split(',').map(Number)
    clearMap();center.value=project(x,y);zoom.value=Math.max(zoom.value,12)
  }
}
function pickPin(places:Place[]){
  if(places.length===1){selectOffice(places[0]);return}
  if(zoom.value===17){
    const i=places.findIndex(p=>p.office_key===office.value?.office_key)
    selectOffice(places[(i+1)%places.length]);return
  }
  const p=places[0].position!.split(',').map(Number)
  center.value=project(p[0],p[1]);adjust(2)
}
function pointerDown(e:PointerEvent){
  if(e.button!==0||(e.target as HTMLElement).closest('button'))return
  area.value?.setPointerCapture(e.pointerId)
  drag={x:e.clientX,y:e.clientY,from:center.value}
}
function pointerMove(e:PointerEvent){
  if(!drag)return
  clearMap()
  center.value={x:clamp(drag.from.x-(e.clientX-drag.x)/scale.value,0,1),y:clamp(drag.from.y-(e.clientY-drag.y)/scale.value,.0001,.9999)}
}
async function basemap(){
  if(preview||mapBusy.value||!mapAvailable.value||view.value!=='shared')return
  if(!confirm('只将当前地图中心坐标、缩放级别和画布大小发送给高德加载底图，网点和戳图留在本地。'))return
  clearMap();const seq=mapSequence;mapBusy.value=true
  const q=new URLSearchParams({basemap:'1',lng:origin.value.lng.toFixed(6),lat:origin.value.lat.toFixed(6),zoom:String(zoom.value),width:String(width.value),height:String(height.value)})
  try{
    const r=await fetch('/api/stamp-atlas?'+q,{credentials:'same-origin',cache:'no-store'})
    if(!r.ok||!r.headers.get('Content-Type')?.startsWith('image/'))throw Error('高德底图暂不可用，可继续使用坐标视图。')
    const blob=await r.blob()
    if(seq===mapSequence)mapURL.value=URL.createObjectURL(blob)
  }catch(e){if(seq===mapSequence)flash((e as Error).message)}finally{if(seq===mapSequence)mapBusy.value=false}
}
watch(area,el=>{
  observer?.disconnect()
  if(!el)return
  observer=new ResizeObserver(()=>{
    const w=el.clientWidth,h=el.clientHeight
    if(w>0&&(width.value!==w||height.value!==h)){width.value=w;height.value=h;fit()}
  })
  observer.observe(el)
},{flush:'post'})
watch(()=>props.review,rev=>{drawer.value=false;showMap.value=!rev;changeView(rev?'review':'shared')})
onMounted(()=>{void load(true)})
onBeforeUnmount(()=>{serial++;observer?.disconnect();clearMap()})
</script>

<template>
<section class="atlas stack">
  <div class="atlas-tools">
    <h1 v-if="publicPage">邮戳图鉴</h1>
    <div v-else class="atlas-tabs">
      <button v-for="tab in views" :key="tab.id" :aria-pressed="view===tab.id" @click="changeView(tab.id)">{{tab.title}}</button>
    </div>
    <span class="spacer"/>
    <label v-if="review&&admin" class="atlas-toggle"><n-switch :value="guest" :disabled="loading||writing" @update:value="policy"/>开放访客浏览</label>
    <n-button v-if="!publicPage&&!review&&bookAccess" @click="openBook()">我的集戳</n-button>
    <n-button v-if="canEdit" type="primary" @click="edit()"><template #icon><Plus/></template>投稿邮戳</n-button>
  </div>
  <form v-if="view!=='history'" class="atlas-tools" @submit.prevent="filter">
    <n-input v-model:value="keyword" class="atlas-find" clearable placeholder="搜戳名、戳文、网点或地址" maxlength="160" @clear="keyword='';filter()">
      <template #prefix><Search/></template>
    </n-input>
    <n-select v-model:value="category" class="atlas-kind" clearable :options="kindOptions" placeholder="全部戳种" @update:value="v=>{category=v;filter()}"/>
    <n-button attr-type="submit" :loading="loading">查询</n-button>
    <n-button v-if="view==='shared'&&!review" :secondary="showMap" @click="showMap=!showMap;filter()">
      <template #icon><MapPinned/></template>{{showMap?'收起分布':'网点分布'}}
    </n-button>
  </form>
  <n-alert v-if="problem" type="error">{{problem}} <button class="linky" @click="load()"><RefreshCw/>重试</button></n-alert>
  <small v-if="preview">当前为离线示例。戳图、位置和审核结果仅用于演示，刷新后重置。</small>
  <section v-if="showPlaces&&grouped.length" class="atlas-map panel">
    <div>
      <div ref="area" class="atlas-canvas" role="group" aria-label="网点坐标分布，可拖动平移" @pointerdown="pointerDown" @pointermove="pointerMove" @pointerup="drag=undefined" @pointercancel="drag=undefined" @lostpointercapture="drag=undefined">
        <img v-if="mapURL" class="atlas-base" :src="mapURL" alt="高德地图底图" draggable="false"/>
        <template v-else>
          <span v-for="l in ruler" :key="l.key" :class="['gridline',l.vertical?'vertical':'horizontal']" :style="{left:l.x+'px',top:l.y+'px'}">{{l.text}}</span>
          <small v-if="!mapped.length" class="map-note">匹配网点暂无坐标</small>
        </template>
        <button v-for="pin in pins" :key="pin.places[0].office_key" class="atlas-pin" :class="{active:pin.places.some(p=>p.office_key===office?.office_key)}"
          :style="{left:pin.x+'px',top:pin.y+'px'}" :title="pin.places.map(p=>p.name).join('、')" @click="pickPin(pin.places)">
          <b>{{pin.places.length>1?pin.places.length:pin.places[0].matched}}</b>
          <span v-if="pins.length<6||pin.places.some(p=>p.office_key===office?.office_key)">{{pin.places.length>1?pin.places.length+' 家网点':pin.places[0].name}}</span>
        </button>
        <div class="atlas-zoom">
          <button aria-label="放大" :disabled="zoom>=17" @click="adjust(1)"><Plus/></button>
          <button aria-label="缩小" :disabled="zoom<=1" @click="adjust(-1)"><Minus/></button>
          <button aria-label="显示所有网点" @click="fit"><Scan/></button>
        </div>
      </div>
      <div class="atlas-map-foot">
        <small>{{mapURL?'高德底图':'坐标分布'}} · GCJ-02 · {{mapped.length}} 家已定位</small>
        <button v-if="mapAvailable" class="linky" :disabled="mapBusy" @click="mapURL?clearMap():basemap()">{{mapURL?'关闭底图':mapBusy?'加载中…':'加载高德底图'}}</button>
      </div>
    </div>
    <div class="atlas-places">
      <h3>匹配网点 <small>{{grouped.length}} 家</small></h3>
      <button v-for="p in grouped" :key="p.office_key" :class="{active:p.office_key===office?.office_key}" @click="focusPlace(p)">
        <span><MapPin/><b>{{p.name||'未填写网点名'}}</b></span><small>{{p.address||'地址待核实'}}</small>
        <small>匹配 {{p.matched}} 枚 · 共 {{p.total}} 枚{{!p.position?' · 暂无坐标':''}}</small>
      </button>
    </div>
  </section>
  <div v-if="office" class="atlas-tools"><b>{{office.name}}</b><button class="linky" @click="selectOffice();fit()"><X/>清除网点筛选</button></div>
  <small v-if="view==='mine'">投稿须经审核后公开。待审和退回的内容已隐藏，重新提交时请完整填写。</small>
  <div v-if="view==='history'" class="panel atlas-history">
    <div v-for="item in history" :key="item.id">
      <strong>{{decision[item.decision]||item.decision}}</strong>
      <span>投稿 {{item.stamp_id.slice(-8)}} · 第 {{item.revision}} 版</span>
      <small v-if="item.reason_code">{{reasonText(item.reason_code)}}</small><span class="spacer"/><small>{{item.created_at}}</small>
    </div>
  </div>
  <div v-else class="atlas-grid">
    <button v-for="r in cards" :key="r.id" class="panel atlas-card" @click="inspect(r)">
      <div class="atlas-photo" :class="{uncertain:!r.stamp_name}">
        <img v-if="imageURL(r)" :src="imageURL(r)" :alt="r.stamp_name+' 的缩略图'" loading="lazy"/>
        <template v-else-if="r.stamp_name"><Stamp :record="r"/><small>类别示意</small></template>
        <ShieldCheck v-else/>
      </div>
      <div class="atlas-copy">
        <small>{{r.stamp_kind||statuses[r.visibility]}}<template v-if="view==='mine'&&r.stamp_name"> · {{statuses[r.visibility]}}</template></small>
        <strong>{{r.stamp_name||'投稿 '+r.id.slice(-8)}}</strong>
        <p>{{r.office_name||reasonText(r.reason_code)||r.updated_at.slice(0,10)}}</p>
        <small v-if="r.stamp_name&&!imageURL(r)" class="atlas-no-photo">暂无戳图</small>
        <small v-if="r.stamp_name&&r.stamp_no">戳号 {{r.stamp_no}}</small>
      </div>
      <ChevronRight/>
    </button>
  </div>
  <p v-if="!problem&&(view==='history'?!history.length:!cards.length)" class="panel empty">{{loading?'读取中…':view==='review'?'当前没有待审核的投稿。':view==='mine'?'暂无匹配投稿。':view==='history'?'暂无审核历史。':'未找到匹配的邮戳，请尝试其他关键词。'}}</p>
  <div v-if="more||pageNumber>1" class="atlas-tools">
    <n-button size="small" :disabled="loading||pageNumber===1" @click="turn(-1)"><ChevronLeft/>上一页</n-button>
    <small>第 {{pageNumber}} 页</small>
    <n-button size="small" :disabled="loading||!more" @click="turn(1)">下一页<ChevronRight/></n-button>
  </div>
</section>

<n-drawer v-model:show="drawer" width="min(540px,100vw)" :mask-closable="!writing&&!picking" :close-on-esc="!writing&&!picking">
  <n-drawer-content :title="editor?(detail?'重新提交邮戳':'投稿邮戳'):review?'核对投稿':'邮戳详情'" :closable="!writing&&!picking">
    <div class="atlas-detail">
      <n-alert v-if="error" type="error">{{error}}</n-alert>
      <template v-if="editor">
        <small>仅填写可公开的邮戳与营业网点信息。请先遮挡图中的姓名、门牌、信件编号和联系方式。</small>
        <div class="atlas-form">
          <label class="wide">戳名 *<n-input v-model:value="input.stamp_name" maxlength="160" placeholder="例如，滕王阁"/></label>
          <label>邮戳类别<n-select v-model:value="input.stamp_kind" filterable tag :options="kindOptions"/></label>
          <label>戳号<n-input v-model:value="input.stamp_no" maxlength="60" placeholder="选填"/></label>
          <label>上环戳文<n-input v-model:value="input.upper_ring" maxlength="180" placeholder="选填"/></label>
          <label>下环戳文<n-input v-model:value="input.lower_ring" maxlength="180" placeholder="选填"/></label>
          <label>戳具<n-input v-model:value="input.device" maxlength="60" placeholder="例如，回墨"/></label>
          <label>适用地区<n-select v-model:value="input.scope" :options="territory"/></label>
          <label v-if="input.scope==='international'" class="wide">国家或地区<n-input v-model:value="input.country" maxlength="100" placeholder="国家或地区"/></label>
          <label>网点名称<n-input v-model:value="input.office_name" maxlength="160" placeholder="邮局全称"/></label>
          <label>网点类型<n-input v-model:value="input.office_kind" maxlength="60" placeholder="例如，邮政所"/></label>
          <label class="wide">营业地址<n-input v-model:value="input.address" maxlength="500" placeholder="公开网点的完整地址"/></label>
          <label class="wide">邮政编码<n-input v-model:value="input.postal_code" maxlength="20" placeholder="选填"/></label>
          <template v-if="input.scope==='domestic'">
            <label>经度（GCJ-02）<n-input-number v-model:value="input.longitude" :min="-180" :max="180" :show-button="false" placeholder="选填"/></label>
            <label>纬度（GCJ-02）<n-input-number v-model:value="input.latitude" :min="-90" :max="90" :show-button="false" placeholder="选填"/></label>
          </template>
        </div>
        <template v-if="can('gallery')">
          <label class="atlas-upload"><ImagePlus/>{{picking?'正在读取':photo?'替换戳图':'选择戳图'}}<input type="file" accept="image/png,image/jpeg" :disabled="picking||writing" @change="selectPhoto"/></label>
          <small>仅 JPEG 或 PNG，最大 1400 KB、1200 万像素。{{detail?.has_photo?'未选图时保留当前戳图。':''}}</small>
          <img v-if="photo" :src="photo" class="atlas-upload-preview" alt="准备提交的戳图"/>
          <button v-if="photo" class="linky" @click="photo=''">取消选图</button>
        </template>
      </template>
      <template v-else-if="detail">
        <small>{{statuses[detail.visibility]}} · 第 {{detail.revision}} 版 · {{detail.updated_at}}</small>
        <template v-if="detail.stamp_name">
          <n-image v-if="imageURL(detail,true)" class="atlas-large" :src="imageURL(detail,true)" :alt="detail.stamp_name" object-fit="contain"/>
          <div v-else class="atlas-placeholder"><Stamp :record="detail"/><small>未提供可查看的戳图</small></div>
          <h2>{{detail.stamp_name}}</h2>
          <dl>
            <dt>戳种及戳号</dt><dd>{{[detail.stamp_kind,detail.stamp_no].filter(Boolean).join(' · ')||'未填写'}}</dd>
            <dt>上下环戳文</dt><dd>{{[detail.upper_ring,detail.lower_ring].filter(Boolean).join(' / ')||'未填写'}}</dd>
            <dt>戳具</dt><dd>{{detail.device||'未填写'}}</dd>
            <dt>邮局</dt><dd>{{detail.office_name||'未填写'}} {{detail.office_kind}}</dd>
            <dt>地址</dt><dd>{{detail.country}} {{detail.address||'未填写'}} {{detail.postal_code}}</dd>
            <template v-if="detail.longitude!=null"><dt>坐标</dt><dd>{{detail.longitude}}, {{detail.latitude}}</dd></template>
          </dl>
          <small v-if="!review">图鉴收录过往记录，寄出前请向网点确认当前可盖戳种及函寄服务。</small>
        </template>
        <template v-else>
          <h2>投稿 {{detail.id.slice(-8)}}</h2>
          <p>{{detail.visibility==='pending'?'审核中，正文和图片暂时隐藏。':'请重新填写完整投稿。如有图片，请重新选择。'}}</p>
          <p v-if="detail.reason_code">退回原因　{{reasonText(detail.reason_code)}}</p>
        </template>
        <label v-if="review&&admin" class="atlas-decision">退回或撤销原因<n-select v-model:value="reason" :options="reasonOptions"/></label>
      </template>
    </div>
    <template #footer>
      <div class="atlas-tools">
        <n-button v-if="editor" type="primary" :disabled="picking" :loading="writing" @click="submit(detail?.visibility==='rejected'?'resubmit':'save')">提交审核</n-button>
        <template v-else-if="detail">
          <template v-if="review&&admin">
            <n-button :disabled="writing" type="error" secondary @click="submit(detail.visibility==='pending'?'reject':'revoke')">{{detail.visibility==='pending'?'退回投稿':'撤销公开'}}</n-button>
            <n-button v-if="detail.visibility==='pending'" type="primary" :loading="writing" @click="submit('approve')">审核通过</n-button>
          </template>
          <template v-else-if="canEdit&&view==='mine'">
            <n-button v-if="can('remove_records')" type="error" secondary :disabled="writing" @click="submit('delete')">删除</n-button>
            <n-button v-if="detail.visibility==='pending'" :disabled="writing" @click="submit('withdraw')">撤回</n-button>
            <n-button v-else :disabled="writing" @click="edit(detail)">{{detail.visibility==='approved'?'编辑投稿':'重新投稿'}}</n-button>
          </template>
          <n-button v-if="canEdit&&bookAccess&&detail.visibility==='approved'" @click="pinStamp({region:detail.city||detail.district||'',institution_name:detail.office_name||''},{stamp_name:detail.stamp_name,stamp_kind:detail.stamp_kind,stamp_no:detail.stamp_no});drawer=false">加入想求</n-button>
          <n-button v-if="canEdit&&detail.visibility==='approved'&&detail.office_name&&detail.scope==='domestic'" type="primary" @click="useStamp(detail)"><template #icon><BookOpen/></template>用此网点建单</n-button>
        </template>
      </div>
    </template>
  </n-drawer-content>
</n-drawer>
</template>

<style scoped>
.atlas{min-width:0;gap:16px}.atlas-tools,.atlas-tabs,.atlas-map-foot,.atlas-toggle,.atlas-history>div,.atlas-upload{display:flex;align-items:center;gap:10px;flex-wrap:wrap}
.atlas-tabs{background:var(--soft);border:1px solid var(--line);border-radius:10px;padding:3px;gap:3px}
.atlas-tabs button{padding:7px 13px;border-radius:7px;color:var(--muted);font-size:13px;font-weight:550}
.atlas-tabs button[aria-pressed=true]{background:var(--paper);color:var(--blue);box-shadow:var(--shade)}
.atlas-toggle{font-size:13px;color:var(--sub)}.atlas-find{flex:1;min-width:185px}.atlas-kind{width:145px}
.atlas-map{display:grid;grid-template-columns:minmax(0,1fr) 255px;overflow:hidden}
.atlas-canvas{height:305px;overflow:hidden;position:relative;touch-action:none;cursor:grab;user-select:none;background:linear-gradient(145deg,color-mix(in srgb,var(--tint) 55%,var(--paper)),var(--soft))}
.atlas-canvas:active{cursor:grabbing}.atlas-base{position:absolute;inset:0;width:100%;height:100%;object-fit:cover}
.gridline{position:absolute;color:var(--muted);font-size:10px;opacity:.72;padding:5px;line-height:1;pointer-events:none}
.vertical{border-left:1px dashed color-mix(in srgb,var(--muted) 25%,transparent);height:100%}
.horizontal{border-top:1px dashed color-mix(in srgb,var(--muted) 25%,transparent);width:100%}
.map-note{position:absolute;top:48%;width:100%;text-align:center}.atlas-map-foot{padding:9px 16px;justify-content:space-between;border-top:1px solid var(--line)}
.atlas-pin{position:absolute;transform:translate(-50%,-50%);display:grid;justify-items:center;place-items:center;isolation:isolate}
.atlas-pin b{display:grid;place-items:center;color:white;background:#4056c9;width:30px;height:30px;border:2px solid white;border-radius:50%;box-shadow:0 2px 7px #24356840}
.atlas-pin span{pointer-events:none;position:absolute;top:32px;white-space:nowrap;max-width:155px;overflow:hidden;text-overflow:ellipsis;background:var(--paper);box-shadow:var(--shade);padding:3px 8px;font-size:12px;border-radius:6px}
.atlas-pin.active,.atlas-pin:hover{z-index:3}.atlas-pin.active b,.atlas-pin:hover b{background:#137665;outline:4px solid #1376652a}
.atlas-zoom{position:absolute;right:12px;top:12px;display:grid;background:var(--paper);border:1px solid var(--line);border-radius:9px;overflow:hidden;box-shadow:var(--shade);z-index:4}
.atlas-zoom button{height:34px;width:34px;display:grid;place-items:center}.atlas-zoom button:hover{background:var(--hover)}.atlas-zoom button+button{border-top:1px solid var(--line)}
.atlas-places{border-left:1px solid var(--line);max-height:345px;overflow:auto;scrollbar-width:thin}
.atlas-places h3{padding:14px 18px}.atlas-places button{width:100%;display:grid;gap:3px;text-align:left;padding:13px 18px;border-top:1px solid var(--line);overflow-wrap:anywhere}
.atlas-places span{display:flex;align-items:center;gap:7px}.atlas-places svg{width:16px;color:var(--blue)}
.atlas-places button.active,.atlas-places button:hover{background:var(--tint)}
.atlas-history>div{padding:14px 18px}.atlas-history>div+div{border-top:1px solid var(--line)}.atlas-history:empty{display:none}
.atlas-grid{display:grid;gap:12px;grid-template-columns:repeat(auto-fill,minmax(min(270px,100%),1fr))}
.atlas-card{text-align:left;padding:18px;display:flex;align-items:center;gap:14px}.atlas-card:hover{border-color:var(--blue)}
.atlas-copy{display:grid;gap:4px;flex:1;min-width:0}.atlas-copy>*{text-overflow:ellipsis;white-space:nowrap;overflow:hidden}
.atlas-copy p{color:var(--sub);font-size:13px}.atlas-copy strong{font-size:16px}.atlas-card>svg{color:var(--muted);width:15px}
.atlas-photo{width:76px;height:76px;border-radius:10px;display:grid;justify-items:center;align-content:center;gap:2px;background:var(--soft)}
.atlas-photo img{max-width:76px;max-height:76px;border-radius:7px}.atlas-photo small{font-size:11px}.uncertain svg{width:28px;height:28px;color:var(--muted)}
.atlas-photo:not(.uncertain):not(:has(img,.stamp)),.atlas-photo:has(.stamp)+.atlas-copy .atlas-no-photo{display:none}
.atlas-detail{display:grid;gap:15px;overflow-wrap:anywhere}.atlas-detail dl{display:grid;grid-template-columns:92px minmax(0,1fr);margin:0;gap:13px}
.atlas-detail dt{color:var(--muted)}.atlas-detail dd{margin:0}.atlas-large{justify-content:center}
.atlas-large :deep(img),.atlas-upload-preview{width:100%;max-height:300px;object-fit:contain}.atlas-placeholder{display:grid;gap:10px;justify-items:center;padding:28px;border-radius:10px;background:var(--soft)}.atlas-placeholder .stamp{width:118px}
.atlas-form{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:14px}.atlas-form .wide{grid-column:1/-1}
.atlas-form label,.atlas-decision{display:grid;gap:6px;font-size:13px;color:var(--sub);min-width:0}
.atlas-upload{position:relative;border:1px dashed var(--line);border-radius:9px;padding:14px;justify-content:center;color:var(--blue)}
.atlas-upload:focus-within{outline:2px solid var(--blue)}.atlas-upload input{opacity:0;position:absolute;inset:0;width:100%;cursor:pointer}
@media(max-width:850px){.atlas-map{grid-template-columns:minmax(0,1fr)}.atlas-places{border-left:0;border-top:1px solid var(--line);max-height:210px}.atlas-canvas{height:260px}.atlas-kind{width:125px}}
@media(max-width:540px){.atlas-find{flex-basis:100%}.atlas-kind{flex:1;min-width:95px}.atlas-tools{gap:8px}.atlas-tabs button{padding:6px 10px}.atlas-photo{width:64px;height:64px}.atlas-photo img{max-width:64px;max-height:64px}.atlas-card{padding:14px}}
</style>
