<script setup lang="ts">
import {stampTime,canRequestStamp,mailSummary} from './stampTime'
import {computed,ref} from 'vue'
import {NModal,NButton,NInput} from 'naive-ui'
import {ArrowRight,ExternalLink,FileText,ChevronDown} from '@lucide/vue'
import StampLocations from './StampLocations.vue'
import {api,create,flash,can,preview,type Reply,type Office,type StampLead,type StampLocation,type Draft} from './core'
import {stampLabel,unitFor,greeting} from './printText'
const props=defineProps<{answer:Reply;searchable:boolean}>()
const draft=computed(()=>props.answer.draft)
const guide=computed(()=>props.answer.guide)
const manual=ref(false),showLetter=ref(false),more=ref(false),looking=ref(false)
const custom=ref<Office>({institution_name:'',address:'',postal_code:''})
const extra=ref<Office[]>([]),links=ref<{url:string;title:string;index?:number}[]>([])
const newLeads=ref<StampLead[]>([])
const newPlaces=ref<StampLocation[]>()
const places=computed(()=>newPlaces.value||props.answer.locations||[])
const leads=computed(()=>[...new Map([...newLeads.value,...(props.answer.leads||[])].filter(x=>x.source&&(x.source.url===''||x.source.url?.startsWith('https://'))).map(x=>[x.office_name,x])).values()])
const lead=computed(()=>leads.value[0])
const selected=ref<Office|undefined>(props.answer.candidates?.find(o=>o.institution_name===props.answer.draft?.office_hint))
const offices=computed(()=>[...new Map([...(props.answer.candidates||[]),...extra.value].map(r=>[r.institution_name+'|'+r.address,r])).values()])
const sources=computed(()=>[...new Map([...(props.answer.sources||[]),...links.value].filter(x=>/^https:\/\/[^/]+\//.test(x.url)).map(x=>[x.url,x])).values()])
const first=computed(()=>offices.value[0])
const keyword=computed(()=>[guide.value?.query,'盖戳'].filter(Boolean).join(' '))
const hints=computed(()=>{
 const g=guide.value
 return [g?.office_area&&'网点所在地 · '+g.office_area,g?.landmark&&'地标 · '+g.landmark].filter((value):value is string=>!!value)
})
const xhs=computed(()=>'https://www.xiaohongshu.com/search_result?keyword='+encodeURIComponent(keyword.value))
const issues=computed(()=>[...new Set((props.answer.warnings||[]).filter(x=>/重名|重复|未回收|冲突|超出|缺少|未能保存|历史对话暂不可用|已按本轮明确补充|核对重复/.test(x)))])
const total=computed(()=>draft.value?.items.reduce((sum,item)=>sum+(item.quantity||0),0)||0)
const self=computed(()=>draft.value?.items.every(i=>!i.participant||i.participant==='本人'))
const citation=computed(()=>{
 const pool=props.answer.candidates?.includes(first.value)?props.answer.sources:links.value
 return pool?.find(x=>x.index&&x.index===first.value?.source_index&&x.url.startsWith('https://'))
})
const sourceInfo=computed(()=>({web:'已检索网页',cached:'近期检索结果',earlier:'上次结果 · 本次未核实',failed:'联网失败，显示站内线索',limited:'联网次数已达上限',local:'站内查询'}[props.answer.search_status||'local']))
const needCount=computed(()=>!!draft.value?.stamp_count&&draft.value.items.length===1&&draft.value.stamp_count<total.value)
const active=computed(()=>draft.value?.items[0])
const question=computed(()=>!guide.value?.region&&!draft.value?.region?'这枚戳在哪个城市或县？':!guide.value?.keyword&&!draft.value?.keyword?'想盖哪一枚戳？':'没有查到可靠的盖戳网点。知道邮局名称的话，可以直接补充。')
function choose(office:Office){
 selected.value=office;more.value=false
 if(!canRequestStamp(office)){selected.value=undefined;flash('该戳不在可申请期限或受理范围内。');return}
 if(draft.value&&!manual.value&&/^(?:.{2,40})(?:邮政所|邮政支局|邮局|邮政局|营业所|支局)$/.test(office.institution_name))draft.value.office_hint=office.institution_name
 manual.value=false
}
function undo(){
 selected.value=undefined
 if(draft.value)draft.value.office_hint=''
}
function split(spare:boolean){
 const d=draft.value
 if(!d||!d.stamp_count||!active.value)return
 if(spare){
  const count=total.value-d.stamp_count
  active.value.quantity=d.stamp_count
  d.items.push({...active.value,quantity:count,stamp_name:'备用（不盖戳）'})
 }
 d.stamp_count=undefined
}
const quickDrafts=new Map<string,Draft>()
function requestOne(office:Office){
 if(!office.source_index&&!office.source?.includes("图鉴")){flash("该网点仅匹配了地点，请先核实持戳情况。");return}
 const g=guide.value
 if(!g||!can('manage_records')||!office.address||!canRequestStamp(office))return
 const key=JSON.stringify([office.institution_name,office.address,g.query])
 let d=quickDrafts.get(key)
 if(!d){
   d={region:g.region,keyword:g.keyword,stamp_name:g.stamp_name,stamp_kind:g.stamp_kind,landmark:g.landmark,office_area:g.office_area,nearby:false,total_quantity:null,return_request:'',warnings:[],items:[{name:'明信片',participant:'本人',quantity:1,stamp_name:g.landmark&&!g.stamp_name?g.stamp_kind||'风景日戳':(g.stamp_name||g.keyword)+'（'+(g.stamp_kind||'风景日戳')+'）'}]}
   quickDrafts.set(key,d)
 }
 create(d,offices.value,false,office)
}
function review(print=false){
 if(draft.value&&selected.value){
  if(!canRequestStamp(selected.value)){flash('请重新核对这枚戳的受理条件。');return}
  create(draft.value,offices.value,print,selected.value)
 }
}
async function lookup(){
 if(looking.value||!guide.value||preview)return
 looking.value=true
 try{
  const g=guide.value
  const result=await api('agent/guide',{region:g.region,keyword:g.keyword,stamp_name:g.stamp_name,stamp_kind:g.stamp_kind,landmark:g.landmark,office_area:g.office_area,online:true})
  extra.value=result.candidates||[]
  links.value=result.sources||[]
  newLeads.value=result.leads||[]
  newPlaces.value=result.locations||[]
  if(!links.value.length&&!newPlaces.value?.length)flash('没有找到可核对的网页来源。')
 }catch(e){flash((e as Error).message)}finally{looking.value=false}
}
</script>
<template>
<section class="draft-answer" :class="{located:places.length&&!first}">
 <template v-if="!selected||!draft">
  <div class="row lookup-head" v-if="guide">
   <strong>{{[guide.region,guide.stamp_name||(guide.landmark?'':guide.keyword),guide.stamp_kind].filter(Boolean).join(' · ')}}</strong>
   <small>{{sourceInfo}}</small>
  </div>
  <div v-if="hints.length" class="lookup-hints"><small v-for="hint in hints" :key="hint">{{hint}}</small></div>
  <StampLocations :places="places" :draft="draft" @select="choose"/>
  <div v-if="first" class="found-office">
   <div><b>{{first.institution_name}}</b><p>{{first.address}}　{{first.postal_code}}</p>
    <small>{{first.source}}<template v-if="first.source_index"> · {{stampTime(first)}}</template> · {{first.source_index||first.mail?mailSummary(first):'持戳及函寄待核实'}}</small>
    <a v-if="citation" class="lead-source" :href="citation.url" target="_blank" rel="noopener noreferrer">{{citation.title}} <ExternalLink/></a></div>
   <small v-if="!canRequestStamp(first)">请核对受理条件</small>
   <n-button v-if="draft&&canRequestStamp(first)" type="primary" size="small" @click="choose(first)">选这家</n-button>
   <n-button v-else-if="guide&&first.address&&canRequestStamp(first)&&can('manage_records')&&(first.source_index||first.source?.includes('图鉴'))" size="small" type="primary" secondary @click="requestOne(first)">一键求戳</n-button>
   <small v-else-if="canRequestStamp(first)">可继续补充载体和数量</small>
  </div>
  <div v-else-if="lead" class="found-office"><div>
    <b>{{lead.office_name}}</b><small>{{lead.reason}}。{{lead.source.url?'请打开原文核对。':'请按标题另行确认。'}}</small>
    <a v-if="lead.source.url" class="lead-source" :href="lead.source.url" target="_blank" rel="noopener noreferrer">{{lead.source.title}} <ExternalLink/></a>
    <small v-else>{{lead.source.title}}</small>
  </div></div>
  <p v-else-if="!places.length">{{question}}</p>
  <div class="actions small-tools">
   <button v-if="guide&&(!places.length||searchable)||sources.length||offices.length>1" class="linky" @click="more=!more">{{more?'收起':offices.length>1?'其他网点和出处':'查看出处'}}<ChevronDown/></button>
   <button v-if="draft" @click="manual=!manual">{{manual?'取消填写':places.length?'另填已核实的收件邮局':'手动填写网点'}}</button>
  </div>
  <div v-if="more" class="source-sheet">
   <small v-if="first">{{first.detail}}</small>
   <small v-for="o in leads.slice(first?0:1)" :key="o.office_name">{{o.office_name}} · {{o.reason}}</small>
   <button v-for="o in offices.slice(1)" :key="o.institution_name+o.address" :disabled="!canRequestStamp(o)" class="search-result" @click="draft?choose(o):requestOne(o)"><b>{{o.institution_name}}</b>{{o.postal_code}} {{o.address}} · {{mailSummary(o)}}</button>
   <a v-for="link in sources" :key="link.url" :href="link.url" rel="noopener noreferrer" target="_blank">{{link.title}} <ExternalLink/></a>
   <div class="actions" v-if="guide">
    <a :href="xhs" rel="noopener noreferrer" target="_blank">搜小红书 <ExternalLink/></a>
    <button v-if="searchable" class="linky" :disabled="looking" @click="lookup">{{looking?'正在查证…':'重新联网查证'}}</button>
   </div>
  </div>
  <div v-if="manual" class="source-sheet">
    <div class="grid2"><n-input v-model:value="custom.institution_name" placeholder="邮局名称"/><n-input v-model:value="custom.postal_code" placeholder="邮编"/></div>
    <n-input v-model:value="custom.address" placeholder="详细地址"/>
    <n-button size="small" :disabled="!custom.institution_name.trim()||!custom.address.trim()" @click="choose({...custom})">使用这个地址</n-button>
  </div>
 </template>
 <template v-else>
  <div class="row selected-office"><b>{{selected.institution_name}}</b><small>{{selected.address}}<template v-if="selected.source_index"> · {{stampTime(selected)}}</template></small><button class="linky" @click="undo">更换</button></div>
  <template v-if="needCount">
   <p>{{active?.name}}有 {{total}} {{unitFor(active?.name||'')}}，想怎么盖？</p>
   <div class="actions"><n-button size="small" @click="split(false)">每张都盖</n-button><n-button size="small" @click="split(true)">盖 {{draft.stamp_count}} 张，其余备用</n-button></div>
  </template>
  <template v-else>
   <div class="draft-lines"><div v-for="(item,j) in draft.items" :key="j">
    <span>{{item.participant||'本人'}} · {{item.name||'待填载体'}} {{item.quantity??'待填'}} {{unitFor(item.name)}}</span>
    <b>{{stampLabel(item.stamp_name)||'待填戳种'}}</b>
   </div></div>
   <small v-if="draft.return_request">寄回要求　{{draft.return_request}}</small>
   <small v-if="self">还有合寄人吗？有的话可在下方补充，没有可跳过。</small>
   <details v-if="issues.length" :open="true" class="agent-checks">
    <summary>{{issues[0]}}</summary><p v-for="s in issues.slice(1)" :key="s">{{s}}</p>
   </details>
   <div class="actions">
    <n-button size="small" @click="showLetter=true"><template #icon><FileText/></template>求戳信预览</n-button>
    <n-button size="small" type="primary" @click="review()">核对并建单<template #icon><ArrowRight/></template></n-button>
   </div>
  </template>
 </template>
</section>
<n-modal v-model:show="showLetter" preset="card" style="width:min(540px,94vw)" title="求戳信预览">
 <div v-if="draft" class="letter-preview">
   <p>尊敬的{{selected?.institution_name}}工作人员：</p>
   <p>{{greeting.full}}</p>
   <p v-for="(item,i) in draft.items" :key="i">{{item.name||'物品'}} {{item.quantity??'数量待填'}} {{unitFor(item.name)}}，{{item.stamp_name==='备用（不盖戳）'?'备用，请勿加盖':('烦请加盖'+(stampLabel(item.stamp_name)||'（戳种待填）'))}}。</p>
   <p v-if="!draft.return_request">盖好后烦请寄回。</p><p>{{greeting.closing}}</p>
   <small>仅供预览。确认建单后，可在打印页编辑正文及附言。</small>
   <div class="actions"><span class="spacer"/><n-button type="primary" @click="showLetter=false;review(can('print_labels'))">{{can('print_labels')?'核对建单并进入打印':'核对并建单'}}</n-button></div>
 </div>
</n-modal>
</template>
<style scoped>
.draft-answer.located{background:transparent;padding:0;border:0}.lookup-hints{display:flex;gap:4px 16px;flex-wrap:wrap}.lookup-hints small{font-size:12px}
.lead-source{font-size:12px}.lead-source .lucide{width:13px;height:13px}
.draft-answer{display:grid;gap:10px;padding:15px 17px;margin:9px 0 12px;background:var(--soft);border:1px solid var(--line);border-radius:10px;font-size:13px;overflow-wrap:anywhere}
.draft-lines,.source-sheet{display:grid;gap:6px}
.draft-lines>div,.lookup-head,.selected-office,.found-office{display:flex;align-items:center;flex-wrap:wrap;gap:4px 14px}
.lookup-head strong,.found-office b{font-size:14px}.found-office{justify-content:space-between}.found-office>div{display:grid;gap:1px}
.draft-lines>div b{color:var(--blue);font-weight:500}
.source-sheet{border-top:1px solid var(--line);padding-top:10px}
.small-tools{gap:14px}.small-tools button{color:var(--muted);font-size:12px}.small-tools button:hover{color:var(--blue)}
.source-sheet .lucide,.small-tools .lucide{width:14px;height:14px}
.agent-checks summary{cursor:pointer;color:#ac632c;width:fit-content}
.letter-preview{display:grid;gap:18px;line-height:1.9}
@media (max-width:540px){.found-office{gap:8px}.draft-answer{padding:12px}}
</style>
