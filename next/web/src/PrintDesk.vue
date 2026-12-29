<script setup lang="ts">
import {ref,computed,watch,nextTick,onMounted,onBeforeUnmount} from 'vue'
import {NButton,NSelect,NSwitch,NInputNumber,NInput} from 'naive-ui'
import {Printer,Download,Mail,QrCode,FileText,Sticker,Sparkles,ChevronLeft,ChevronRight,SlidersHorizontal,RectangleHorizontal,RectangleVertical,RotateCcw} from '@lucide/vue'
import {api,preview,can,section,route,records,user} from './core'
import {numberFor,qrType,requestFacts,greeting,type PrintCard,type PrintMode} from './printText'
import ChoiceStrip from './ChoiceStrip.vue'
import { usePrintProfiles } from './printProfiles'
import QRCode from 'qrcode'
import {publishedOrigin} from './publishedOrigin'
import ExportDialog from './ExportDialog.vue'
import EnvelopeCheck from './EnvelopeCheck.vue'

const modes=[
 {value:'address',label:'收件地址',icon:Mail},
 {value:'qr',label:'二维码',icon:QrCode},
 {value:'request',label:'求戳信',icon:FileText},
 {value:'cover',label:'外封贴纸',icon:Sticker}
] as const
const selected=ref<number[]>([]),list=ref<PrintCard[]>([]),cards=ref<PrintCard[]>([])
const copies=ref(1),at=ref(0),advanced=ref(false),defaultBack=ref('')
const notes=ref<Partial<Record<PrintMode,string>>>({}),phone=ref(''),signature=ref('')
const note=computed({get:()=>notes.value[mode.value]||'',set:v=>{notes.value[mode.value]=v}})
const intro=ref(greeting.full),closing=ref(greeting.closing),short=ref(greeting.short)
const error=ref(''),busy=ref(false),generating=ref(false),printing=ref(false)
const textStatus=ref(''),ai=ref(false)
const printedOrigin=ref(''),outputHost=ref(location.hostname),exporting=ref(false)
const batch=computed(()=>section.value.startsWith('batch-'))
const {mode,sub,profile:cfg,mediaOptions,papers,setMode,setPaper,restore,prefs,failed}=usePrintProfiles(batch)
const qr=computed(()=>mode.value==='qr')
const docs=computed(()=>['checklist','request','cover'].includes(mode.value))
const detailed=computed(()=>cfg.value.detail)
const a4=computed(()=>cfg.value.paper==='210x297')
const unitMode=computed(()=>!batch.value&&qr.value&&sub.value===1)
const envelope=computed(()=>mode.value==='address'&&sub.value===2)
const senderOnly=computed(()=>mode.value==='address'&&sub.value===1)
const wantBack=computed(()=>senderOnly.value||envelope.value&&cfg.value.sender)
const back=(c:PrintCard)=>c.return_address?.trim()||defaultBack.value
const hasPostcard=computed(()=>!batch.value&&list.value.some(c=>selected.value.includes(c.id)&&c.record_kind==='postcard'))
const letterMenu=computed(()=>mode.value==='checklist'||mode.value==='request')
const lastDocument=ref<PrintMode>('request')
const enabledModes=computed(()=>modes.filter(m=>!batch.value||m.value==='address'||m.value==='qr'))
const dimBase=computed(()=>cfg.value.paper==='custom'?[cfg.value.customW||80,cfg.value.customH||50]:cfg.value.paper.split('x').map(Number))
const dims=computed(()=>{
 const [w,h]=dimBase.value
 return cfg.value.vertical?[Math.min(w,h),Math.max(w,h)]:[Math.max(w,h),Math.min(w,h)]
})
const paper=computed(()=>({width:dims.value[0]+'mm',height:dims.value[1]+'mm',
 '--move-x':(cfg.value.x||0)+'mm','--move-y':(cfg.value.y||0)+'mm',
 fontSize:cfg.value.font?cfg.value.font+'pt':undefined}))
const surface=ref<HTMLElement>(),room=ref(0)
let observer:ResizeObserver|undefined
const scale=computed(()=>Math.min(a4.value?1:1.65,(room.value||760)/(dims.value[0]*96/25.4),(a4.value?790:475)/(dims.value[1]*96/25.4)))
let generation=0,searchVersion=0,debounce:number,writing=0,initVersion=0
async function search(term=''){
 const seq=++searchVersion
 const rows:PrintCard[]=preview?records.value.filter(r=>r.institution_name.includes(term)||numberFor(r).includes(term.toUpperCase())):(await api('letters?view=list&page_size=50&q='+encodeURIComponent(term))).rows
 if(seq===searchVersion)list.value=[...new Map([...list.value.filter(r=>selected.value.includes(r.id)),...rows].map(row=>[row.id,row])).values()]
}
function searchLater(q:string){
 clearTimeout(debounce)
 debounce=window.setTimeout(()=>search(q).catch(e=>error.value=e.message),200)
}
function getURL(c:PrintCard,origin:string){
 const url=new URL(c.return_batch?'/return-parcel':c.record_kind==='postcard'?'/confirm':'/parcel',origin)
 url.searchParams.set('token',c.public_token||'SAMPLE')
 if(c.tenant_id)url.searchParams.set('tenant',c.tenant_id)
 if(c.unit)url.searchParams.set('unit','1')
 return url.href
}
async function reload(){
 const seq=++generation
 error.value='';busy.value=true;cards.value=[]
 const ids=[...selected.value]
 try{
  let data:PrintCard[]=[]
  if(preview)data=records.value.filter(r=>ids.includes(r.id)).map(c=>({...c,items:(c as PrintCard).items||[]}))
  else if(unitMode.value&&hasPostcard.value)throw Error('明信片使用独立签收码，请切换至明信片。')
  else if(batch.value)data=(await api('return-print?batch_id='+section.value.slice(6))).cards
  else if(ids.length){
   if(unitMode.value){
    for(const letter of ids){
     if(seq!==generation)return
     data.push(...(await api('letter-units-print?letter_id='+letter)).cards)
     if(data.length>1000)throw Error('每次最多打印 1000 件。')
    }
   }else data=(await api('letters?view=print&ids='+ids.join(','))).cards
  }
  if(seq!==generation)return
  if(data.length>1000)throw Error('每次最多打印 1000 件。')
  if(!batch.value&&!unitMode.value&&data.length!==ids.length)throw Error('所选信件有变化，请重新选择。')
  if(wantBack.value&&data.some(c=>!c.return_address?.trim())&&!defaultBack.value&&can('address')&&!preview){
   defaultBack.value=(await api('settings')).return_address?.trim()||''
  }
  if(mode.value==='address'&&data.some(c=>!senderOnly.value&&!c.address?.trim()||wantBack.value&&!back(c)))throw Error(wantBack.value?'请先补齐收件地址和回邮地址。':'请先补齐收件地址。')
  if(docs.value){
   if(data.some(c=>c.record_kind==='postcard'))throw Error('请仅选择求戳信。普通明信片可打印收件地址或二维码。')
   // 按信件读取实物清单。参与人、联系方式及内部备注不进入打印内容。
   if(!preview)for(let i=0;i<data.length;i+=4){
    if(seq!==generation)return
    await Promise.all(data.slice(i,i+4).map(async c=>{
     const pool=await api('letter-pool?letter_id='+c.id)
     Object.assign(c,pool.letter,{items:pool.items})
    }))
   }
  }
  if(seq!==generation)return
  if(qr.value&&data.length){
   const origin=await publishedOrigin()
   if(seq!==generation)return
   printedOrigin.value=origin
   outputHost.value=new URL(origin).hostname
   for(const c of data){
    if(seq!==generation)return
    if(!preview&&!c.public_token)throw Error('缺少签收凭证，请刷新后重新选择。')
    c.qr=await QRCode.toDataURL(getURL(c,origin),{width:Math.ceil(30*cfg.value.dpi/25.4),margin:4,errorCorrectionLevel:'M'})
   }
  }
  if(seq===generation)cards.value=data
 }catch(e){if(seq===generation)error.value=(e as Error).message}finally{if(seq===generation)busy.value=false}
}
function openMode(next:PrintMode){
 switchMode(next==='request'?lastDocument.value:next)
}
function switchMode(next:PrintMode,index?:number){
 if((next===mode.value&&(index===undefined||index===sub.value))||printing.value)return
 const changed=mode.value!==next
 setMode(next,index)
 if(letterMenu.value)lastDocument.value=mode.value
 if(changed){writing++;generating.value=false;advanced.value=false}
 copies.value=1
 void reload()
}
function selectLetters(){
 at.value=0
 if(hasPostcard.value&&(docs.value||unitMode.value))setMode('address',0)
 notes.value={};phone.value='';signature.value='';resetText()
 // 仅在同一历史记录下恢复所选编号，避免刷新后误用列表第一行。
 try{history.replaceState({...history.state,printSelection:{account:user.value?.username,ids:[...selected.value],hash:location.hash}},'')}catch{}
 void reload()
}
function resetCurrent(){restore();void reload()}
function resetText(){
 writing++;ai.value=false;generating.value=false;textStatus.value=''
 intro.value=greeting.full;short.value=greeting.short;closing.value=greeting.closing
}
async function generate(){
 const seq=++writing
 generating.value=true;textStatus.value=''
 try{
  const text=preview?{full:'您好！因喜爱集邮，特地来信求戳。烦请您按下列说明加盖邮戳，衷心感谢！',short:'您好！烦请按以下说明加盖邮戳，谢谢！',closing:'祝您工作顺心！',mock:true}:await api('agent/letter',{style:'polite'})
  if(seq!==writing)return
  intro.value=text.full;short.value=text.short;closing.value=text.closing
  ai.value=true
  textStatus.value=text.mock?'本地模拟生成，未调用外部模型。':'已生成，请在打印前核对正文。'
 }catch(e){if(seq===writing)textStatus.value=(e as Error).message+' 已保留原文。'}
 finally{if(seq===writing)generating.value=false}
}
async function init(){
 const ver=++initVersion
 ++generation;cards.value=[];error.value='';selected.value=[]
 setMode('address');copies.value=1
 phone.value='';signature.value='';notes.value={};resetText()
 if(!batch.value){
  await search()
  if(ver!==initVersion)return
  const id=Number(section.value)||Number(new URLSearchParams(location.search).get('units'))||list.value[0]?.id
  const previous=history.state?.printSelection
  const canRestore=previous?.hash===location.hash&&previous?.account===user.value?.username&&Array.isArray(previous?.ids)&&previous.ids.length<=100&&previous.ids.every((v:number)=>Number.isSafeInteger(v)&&v>0)
  selected.value=canRestore?[...previous.ids]:id?[id]:[]
  const missing=selected.value.filter(k=>!list.value.some(r=>r.id===k))
  if(!preview&&missing.length){
   const rows=(await api('letters?view=print&ids='+missing.join(','))).cards
   if(ver!==initVersion)return
   list.value.unshift(...rows)
  }
  const start=hasPostcard.value?'address':route.value.split('/')[2]==='request'?'request':prefs.value.start
  setMode(start)
  if(letterMenu.value)lastDocument.value=start
  if(preview&&unitMode.value)setMode('qr',0)
  if(hasPostcard.value&&unitMode.value)setMode('qr',0)
  const requested=new URLSearchParams(location.search)
  if(requested.has('units')&&!hasPostcard.value&&!preview)setMode('qr',1)
 }
 await reload()
}
watch(section,()=>init().catch(e=>{busy.value=false;error.value=e.message}),{immediate:true})
onMounted(()=>{
 observer=new ResizeObserver(entries=>room.value=entries[0].contentRect.width)
 if(surface.value)observer.observe(surface.value)
})
onBeforeUnmount(()=>{observer?.disconnect();clearTimeout(debounce);generation++;initVersion++;writing++})
const formatted=computed(()=>cards.value.map(c=>({c,...requestFacts(c)})))
const pages=computed(()=>formatted.value.flatMap(data=>{
 const rows=docs.value&&detailed.value?data.lines:[]
 const perPage=a4.value?(mode.value==='request'?9:14):mode.value==='cover'?3:mode.value==='request'?(dims.value[1]>=100?5:2):(dims.value[1]>=100?9:4)
 const count=Math.max(1,Math.ceil(rows.length/perPage))
 return Array.from({length:count},(_,i)=>({...data,part:i+1,count,rows:rows.slice(i*perPage,(i+1)*perPage)}))
}))
const hasMissing=computed(()=>docs.value&&formatted.value.some(data=>!data.summary||data.lines.some(l=>!l.stamp)))
const noCounts=computed(()=>docs.value&&formatted.value.some(data=>!data.lines.length))
const over=ref(false)
function measure(){
 over.value=Array.from(document.querySelectorAll('.paper-wrap .label-page')).some(e=>{
  if(e.scrollHeight>e.clientHeight+1||e.scrollWidth>e.clientWidth+1)return true
  const frame=e.getBoundingClientRect()
  return [...e.children].some(el=>{
   const box=el.getBoundingClientRect()
   return box.left<frame.left-.6||box.top<frame.top-.6||box.right>frame.right+.6||box.bottom>frame.bottom+.6
  })
 })
}
watch([pages,cfg,note,signature,phone,intro,short,closing,scale,copies,at],()=>nextTick(measure),{flush:'post',deep:true})
watch(pages,()=>{at.value=0})
const outputCount=computed(()=>pages.value.length*(copies.value||1))
const invalid=computed(()=>over.value||hasMissing.value||outputCount.value>1000||!copies.value||cfg.value.paper==='custom'&&(!cfg.value.customW||!cfg.value.customH))
watch(()=>cfg.value.dpi,()=>{if(qr.value&&!busy.value)void reload()})
function move(delta:number){at.value=Math.max(0,Math.min(pages.value.length-1,at.value+delta))}
async function print(){
 if(!cards.value.length||busy.value||printing.value||generating.value||invalid.value)return
 printing.value=true;error.value=''
 try{
  await nextTick()
  await document.fonts.ready
  await Promise.all(Array.from(document.querySelectorAll<HTMLImageElement>('.label-page img')).map(im=>im.decode()))
  measure()
  if(invalid.value)return
  if(!preview&&qr.value){
   const current=await publishedOrigin()
   if(!cards.value.length||current!==printedOrigin.value){await reload();throw Error('站点地址已变更，请核对新二维码后再打印。')}
  }
  if(!preview&&qr.value&&!batch.value){
   const ids=unitMode.value?selected.value:cards.value.filter(c=>c.record_kind==='postmark').map(c=>c.id)
   if(ids.length){
    if(!confirm('正式打印求戳信二维码将锁定实物编码。即使取消打印对话框也会保留锁定，是否继续？'))return
    await api('letter-print-mark',{letter_ids:ids,units:unitMode.value?cards.value.map(c=>({token:c.public_token,code:c.record_no})):[]})
   }
  }
  const style=document.createElement('style')
  style.textContent='@media print{@page{margin:0;size:'+paper.value.width+' '+paper.value.height+'}}'
  document.head.appendChild(style)
  try{window.print()}finally{style.remove()}
 }catch(e){error.value=(e as Error).message}finally{printing.value=false}
}
function download(){
 const cell=(v:unknown)=>'"'+String(v||'').replace(/^[\s\uFEFF]*[=+@-]/,"'$&").replaceAll('"','""')+'"'
 const csv=['短号,原单号,收件人,地址,邮编,邮戳',...cards.value.map(c=>[numberFor(c),c.record_no||c.letter_no,c.institution_name,c.address,c.postal_code,c.requested_postmark].map(cell).join(','))].join('\r\n')
 const a=document.createElement('a');a.href=URL.createObjectURL(new Blob(['\uFEFF',csv],{type:'text/csv;charset=utf-8'}));a.download='寄送清单.csv';a.click();setTimeout(()=>URL.revokeObjectURL(a.href),500)
}
</script>
<template>
<ExportDialog v-if="exporting" :ids="selected" @close="exporting=false" @brief="download();exporting=false"/>
<div class="print-studio">
 <nav aria-label="打印内容" class="panel print-types">
  <button v-for="m in enabledModes" :key="m.value" :disabled="printing||hasPostcard&&m.value!=='address'&&m.value!=='qr'" :aria-pressed="m.value==='request'?letterMenu:m.value===mode" @click="openMode(m.value)"><component :is="m.icon"/>{{m.label}}</button>
 </nav>
 <div class="print-layout">
 <section class="panel print-tools" :inert="printing">
   <div class="row"><h3>打印设置</h3><span class="spacer"/>
    <button class="pref-btn" :aria-expanded="advanced" @click="advanced=!advanced"><SlidersHorizontal/>{{advanced?'收起偏好':'打印偏好'}}</button>
   </div>
   <label v-if="!batch" class="pick-mail">选择信件
    <n-select v-model:value="selected" multiple remote filterable clearable max-tag-count="responsive" :max="100" :disabled="printing" placeholder="输入编号或名称" :options="list.map(r=>({label:r.institution_name+' · '+numberFor(r),value:r.id}))" @search="searchLater" @update:value="selectLetters"/>
   </label>
   <ChoiceStrip v-if="letterMenu" label="打印内容" :value="mode==='request'?0:1" :options="['求戳信','清单']" :disabled="printing" @update:value="v=>switchMode(v?'checklist':'request')"/>
   <ChoiceStrip v-if="mediaOptions.length>1&&!(qr&&(preview||hasPostcard))" :value="sub" :label="qr?'二维码类型':mode==='address'?'地址类型':'打印介质'" :options="mediaOptions" :disabled="printing" @update:value="v=>switchMode(mode,v)"/>
   <label v-if="!a4">纸张规格<n-select :value="cfg.paper" :options="papers" :disabled="printing" @update:value="setPaper"/></label>
   <div v-if="cfg.paper==='custom'" class="print-pair">
    <label>宽度（mm）<n-input-number v-model:value="cfg.customW" :min="20" :max="350" :precision="1" :show-button="false"/></label>
    <label>高度（mm）<n-input-number v-model:value="cfg.customH" :min="20" :max="350" :precision="1" :show-button="false"/></label>
   </div>
   <ChoiceStrip v-if="!a4&&dims[0]!==dims[1]" :value="cfg.vertical?1:0" label="纸张方向" :options="['横向','纵向']" :disabled="printing" @update:value="v=>cfg.vertical=!!v">
    <template #default="{index}"><RectangleVertical v-if="index"/><RectangleHorizontal v-else/></template>
   </ChoiceStrip>
   <ChoiceStrip v-if="docs" :value="detailed?0:1" label="求戳要求" :options="['逐项列明','简写']" @update:value="v=>cfg.detail=v===0"/>
   <div v-if="advanced" class="print-more">
    <label v-if="!batch">默认打开<n-select v-model:value="prefs.start" :options="[...modes.map(m=>({value:m.value,label:m.label})),{value:'checklist',label:'求戳信 · 清单'}]"/></label>
    <div class="row">记住各类打印设置<span class="spacer"/><n-switch aria-label="记住各类打印设置" v-model:value="prefs.remember"/></div>
    <small>只在本机为当前账号保存。份数、信件和个人信息不会保存。</small>
    <div class="print-pair">
     <label>左右偏移（mm）<n-input-number v-model:value="cfg.x" :min="-20" :max="20" :step="0.5" :precision="1"/></label>
     <label>上下偏移（mm）<n-input-number v-model:value="cfg.y" :min="-20" :max="20" :step="0.5" :precision="1"/></label>
    </div>
    <label v-if="!qr">字号（pt）<n-input-number clearable v-model:value="cfg.font" :min="7" :max="22" placeholder="自动" :precision="1"/></label>
    <template v-if="mode==='address'&&!senderOnly">
     <div class="row">显示邮编<span class="spacer"/><n-switch aria-label="显示邮编" v-model:value="cfg.zip"/></div>
     <ChoiceStrip v-if="cfg.zip" label="邮编间距" :value="cfg.spacing" :options="['紧凑','标准','分格']" @update:value="v=>cfg.spacing=v"/>
     <div class="row" v-if="envelope&&can('address')">附回邮地址<span class="spacer"/><n-switch aria-label="附回邮地址" v-model:value="cfg.sender" @update:value="reload"/></div>
    </template>
    <template v-if="qr">
     <ChoiceStrip label="打印分辨率" :value="cfg.dpi===203?0:1" :options="['203 dpi','300 dpi']" @update:value="v=>cfg.dpi=v?300:203"/>
     <div class="row">显示编号<span class="spacer"/><n-switch v-model:value="cfg.showNo" aria-label="显示编号"/></div>
     <div class="row" v-if="cfg.showNo&&unitMode">使用实物原码<span class="spacer"/><n-switch aria-label="使用实物原码" v-model:value="cfg.original"/></div>
    </template>
    <button class="pref-btn" @click="resetCurrent"><RotateCcw/>还原当前版式</button>
    <p v-if="failed" class="danger">当前浏览器未能保存偏好。</p>
   </div>
   <template v-if="docs">
    <template v-if="mode==='request'">
     <div class="print-writing">
      <div class="row"><span>信件正文</span><span class="spacer"/>
       <button v-if="ai||intro!==greeting.full||short!==greeting.short||closing!==greeting.closing" class="pref-btn" @click="resetText">恢复模板</button>
       <n-button secondary size="small" v-if="can('manage_records')" :loading="generating" @click="generate"><template #icon><Sparkles/></template>{{ai?'重新生成':'AI 生成'}}</n-button>
      </div>
      <small v-if="textStatus" role="status">{{textStatus}}</small>
      <n-input aria-label="信件正文" v-if="a4" v-model:value="intro" type="textarea" :rows="3" :maxlength="300"/>
      <n-input aria-label="贴纸短文" v-else v-model:value="short" type="textarea" :rows="2" :maxlength="100"/>
      <small v-if="can('manage_records')">默认使用固定模板。AI 只写问候与致谢，不发送订单资料。</small>
     </div>
     <details class="print-details"><summary>祝语、署名与电话</summary>
      <label v-if="a4">祝语<n-input v-model:value="closing" :maxlength="60"/></label>
      <label>署名<n-input v-model:value="signature" :maxlength="36" placeholder="选填"/></label>
      <label>联系电话<n-input v-model:value="phone" :maxlength="30" placeholder="选填，仅印在求戳信上"/></label>
     </details>
    </template>
    <label>附言（选填）<n-input v-model:value="note" type="textarea" :autosize="{minRows:1,maxRows:3}" :maxlength="280" placeholder="如有备用戳卡，可在这里说明"/></label>
    <small v-if="cards.length>1">本次选中的全部信件共用附言和署名。</small>
   </template>
   <EnvelopeCheck v-if="docs&&cards.length" :letters="cards"/>
   <small v-if="qr&&(user?.demo||preview||['localhost','127.0.0.1','[::1]'].includes(outputHost))">本机二维码仅用于测试，请勿用于实际邮寄。</small>
   <small v-if="qr&&cards.length&&!preview">扫码地址 · {{outputHost}}</small>
   <p v-if="noCounts" class="print-warning">部分信件没有物品明细，仅列所求邮戳，不推算数量。</p>
   <p v-if="hasMissing" class="danger">有信件缺少所求邮戳，请先补齐。</p>
   <p v-if="over&&cards.length" class="danger">内容超出纸张，请调整规格、偏移或文字。</p>
   <p v-if="outputCount>1000" class="danger">每次最多打印 1000 张，请减少份数。</p>
   <p v-if="error" class="danger" role="alert">{{error}}</p>
   <div class="print-footer">
    <div class="row"><b>打印份数</b><span class="spacer"/><n-input-number v-model:value="copies" :min="1" :max="20" :precision="0" :clearable="false" @blur="copies||=1"/></div>
    <div class="row">
     <n-button v-if="can('export_records')" :disabled="busy||(!cards.length&&preview)" @click="batch||unitMode||preview?download():exporting=true"><template #icon><Download/></template>导出</n-button>
     <n-button class="start-print" :disabled="!cards.length||invalid||generating" :loading="busy||printing" type="primary" @click="print"><template #icon><Printer/></template>打印{{outputCount?' · '+outputCount+(a4?' 页':' 张'):''}}</n-button>
    </div>
   </div>
 </section>
 <section class="panel preview-area">
  <header class="preview-heading row">
   <h3>打印预览</h3><small>{{a4?'A4 · ':''}}{{dims.join(' × ')}} mm</small><span class="spacer"/>
   <div class="flip-pages" v-if="pages.length>1">
    <button :disabled="at===0" @click="move(-1)" aria-label="上一张"><ChevronLeft/></button><span>{{at+1}} / {{pages.length}}</span>
    <button :disabled="at===pages.length-1" @click="move(1)" aria-label="下一张"><ChevronRight/></button>
   </div>
  </header>
  <div ref="surface" class="paper-wrap" :class="{'print-invalid':invalid||busy}">
   <p v-if="!cards.length" class="print-empty">{{busy?'正在生成预览…':error?'请核对打印设置':'请选择要打印的信件'}}</p>
   <template v-for="n in (outputCount<=1000?copies||1:1)" :key="n">
    <article v-for="(p,i) in pages" :key="mode+'-'+p.c.id+'-'+p.part" :style="{...paper,zoom:scale}" :class="['label-page','paper-'+mode,{'offstage':i!==at||n!==1,envelope,a4,tiny:dims[0]<50||dims[1]<35,mini:!a4&&(dims[0]<=60||dims[1]<=40)}]">
     <div v-if="mode==='address'" class="mailing">
      <template v-if="senderOnly">{{back(p.c)}}</template>
      <template v-else>
       <b v-if="p.c.postal_code&&cfg.zip" :style="{letterSpacing:['.06em','.3em','.75em'][cfg.spacing]}">{{p.c.postal_code}}</b>
       <p>{{p.c.address}}</p>
       <strong>{{p.c.institution_name}}<template v-if="p.c.recipient_name&&p.c.recipient_name!==p.c.institution_name">　{{p.c.recipient_name}}</template></strong>
       <p v-if="envelope&&cfg.sender" class="sender-text">寄件人　{{back(p.c)}}</p>
      </template>
     </div>
     <template v-else-if="qr">
      <img :src="p.c.qr" :alt="qrType(p.c)+'二维码'"/>
      <div class="qr-caption"><strong>{{qrType(p.c)}}</strong><span v-if="cfg.showNo">{{unitMode&&cfg.original?p.c.record_no:numberFor(p.c)}}</span></div>
     </template>
   <div v-else class="request-content">
    <div v-if="p.count>1" class="print-part">{{p.c.institution_name}} · {{p.part}} / {{p.count}}</div>
    <template v-if="mode==='request'">
     <template v-if="p.part===1">
      <p class="salutation">尊敬的{{p.c.institution_name}}工作人员：</p>
      <p class="request-intro">{{a4?intro:short}}</p>
     </template>
     <p v-if="p.contents&&p.count===1&&(!detailed||a4)" class="contents">内含{{p.contents}}。</p>
    </template>
    <template v-else-if="mode==='checklist'">
     <div class="checklist-heading"><b>求戳清单</b><span v-if="p.total">共 {{p.total}} 件</span></div>
     <p class="to-office">{{p.c.institution_name}}</p>
    </template>
    <b class="sticker-title" v-else>集邮求戳</b>
    <p v-if="p.date" class="want-date">所求日期　{{p.date}}</p>
    <div v-if="p.rows.length" class="stamp-lines">
     <div v-for="(line,i) in p.rows" :key="i" class="print-line">
      <span>{{line.count}}</span><strong>{{line.stamp}}<template v-if="line.together">（同件加盖）</template><template v-if="line.direct"> · 实寄</template></strong>
     </div>
    </div>
    <template v-else>
     <p v-if="mode==='checklist'&&p.contents">{{p.contents}}</p>
     <p :class="['stamp-wanted',{highlight:mode==='cover'}]">{{mode==='cover'?'':'烦请加盖'}}{{p.summary}}</p>
    </template>
    <template v-if="p.part===p.count">
     <p v-if="note" class="print-note">{{note}}</p>
     <template v-if="mode==='request'">
      <p class="request-end">{{detailed?p.instruction:p.simpleInstruction}}</p>
      <p v-if="a4&&closing">{{closing}}</p>
      <p v-if="signature||phone" class="signed">{{signature}}<template v-if="phone">{{signature?'　':''}}联系电话　{{phone}}</template></p>
     </template>
     <p v-else-if="mode==='cover'" class="sticker-end">烦请转交盖戳人员，谢谢！</p>
    </template>
   </div>

    </article>
   </template>
  </div>
  <footer class="preview-caption">
   <span v-if="pages[at]">{{pages[at].c.institution_name}} · {{numberFor(pages[at].c)}}</span>
   <small>实际大小打印 · 关闭页眉和页脚</small>
  </footer>
 </section>
 </div>
</div>
</template>
<style src="./print.css"></style>
