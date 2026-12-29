<script setup lang="ts">
import BatchFees from './BatchFees.vue'
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { NAlert, NButton, NCheckbox, NDatePicker, NDrawer, NDrawerContent, NInput, NInputNumber, NPagination, NPopconfirm, NSelect } from 'naive-ui'
import { ArrowUpRight, Check, ChevronRight, Inbox, Mail, MapPin, Package, Printer, RefreshCw, Search, Send, Truck, UsersRound } from '@lucide/vue'
import { api, can, dateISO, flash, go, preview } from './core'

const props=defineProps<{mine:boolean}>()
type Directory={
  participant_id?:string,display_name?:string,email?:string,ready_count?:number,source_letters?:number,
  batch_count?:number,draft_count?:number,owner?:string,letter_id?:number,letter_no?:string,
  requested_postmark?:string,unit_count?:number,delivered_count?:number,received_count?:number,
  source_count?:number,batch_no?:string,dispatch_date?:string,tracking_number?:string,
}
type Unit={
  id:number,unit_id?:number,code:string,letter_no?:string,name:string,stamp_name?:string,state:string,
  received_date?:string,dispatch_date?:string,tracking_number?:string,letter_revision?:number,return_address?:string,
  batch_id?:number,batch_no?:string,batch_address?:string,batch_revision?:number,batch_status?:string,
  participant_id?:string,can_batch?:boolean,mailing_mode?:string,recipient_status?:string
}
type Item={item_id:number,name:string,quantity:number}
type Participation=Directory & {
  revision:number,can_edit_address:boolean,can_edit_quantity:boolean,return_address:string,
  units:Unit[],items:Item[],unit_pages:number,unit_page:number
}
type Plan={digest:string,total:number,batches:number,addresses:string[]}
type View='ready'|'batches'|'all'|'letters'
const view=ref<View>('ready')
const tabs=computed<{value:View,label:string}[]>(()=>props.mine
  ? [{value:'letters',label:'参与信件'},{value:'batches',label:'寄回批次'}]
  : [{value:'ready',label:'按人装包'},{value:'batches',label:'寄回批次'},{value:'all',label:'全部实物'}])
const labels:Record<string,string>={ready:'待装包',waiting:'待回收',received:'已回收',direct:'实寄',missing:'缺件',sent:'已寄回',delivered:'已签收',batched:'已装包',lost:'遗失',damaged:'损坏',resend:'补寄'}
const statusOptions=[{value:'',label:'全部状态'},...['ready','waiting','batched','sent','direct','missing','lost','damaged','resend'].map(value=>({value,label:labels[value]}))]
const carriers=[['china-post','中国邮政'],['sf','顺丰速运'],['yto','圆通速递'],['zto','中通快递'],['ups','UPS'],['fedex','FedEx']].map(([value,label])=>({value,label}))
const tone=(state:string)=>['delivered','received','ready'].includes(state)?'returned':['missing','lost','damaged'].includes(state)?'missing':['direct','sent'].includes(state)?'sent':'pending'
const isMineBatch=computed(()=>props.mine && view.value==='batches')
const filters=ref(''),search=ref(''),state=ref(''),verified=ref(true)
const list=ref<Directory[]>([]),active=ref<Directory>(),units=ref<Unit[]>([]),detail=ref<Participation>(),bulk=ref<Plan>()
const loading=ref(false),opening=ref(false),saving=ref(false),error=ref(''),readError=ref('')
const page=ref(1),pages=ref(1),total=ref(0),unitPage=ref(1),unitPages=ref(1)
const selected=ref<number[]>([]),address=ref(''),batch=ref<Unit[]>([]),drawer=ref(false)
const date=ref<string|null>(dateISO()),carrier=ref('china-post'),tracking=ref(''),receipt=ref(''),savingError=ref('')
const chosen=computed(()=>units.value.filter(u=>selected.value.includes(u.id)))
const addresses=computed(()=>bulk.value?.addresses||[...new Set(chosen.value.map(u=>u.return_address||'').filter(Boolean))])
const capacity=computed(()=>bulk.value?.total||selected.value.length)
const packable=computed(()=>!props.mine && (view.value==='ready' || view.value==='all' && state.value==='ready'))
const canPack=computed(()=>can('manage_records')&&packable.value)
const batches=computed(()=>{
  const groups=new Map<number,Unit[]>()
  for(const u of units.value)if(u.batch_id){
    const rows=groups.get(u.batch_id)||[];rows.push(u);groups.set(u.batch_id,rows)
  }
  return [...groups.values()]
})
const lock=computed(()=>saving.value||loading.value)
const currentBatch=computed(()=>batch.value[0])
const keyOf=(e:Directory)=>e.participant_id||[e.owner,e.batch_no||e.letter_id].join('-')
const personTitle=(e:Directory)=>e.display_name||e.requested_postmark||e.batch_no||'合寄记录'
function subtitle(e:Directory){
  if(props.mine)return e.batch_no?`${e.source_count} 封信 · ${e.unit_count} 件`:e.letter_no
  return e.email
}
function unitState(u:Unit){return u.recipient_status==='received'?'delivered':u.state}
const query=(parts:Record<string,string|number>)=>new URLSearchParams(Object.entries(parts).map(([k,v])=>[k,String(v)])).toString()

// 原型只在本组件中维护合成的装包和寄回记录。
const samples=preview?[
  {participant_id:'sample-1',display_name:'陈禾',email:'he@example.invalid'},
  {participant_id:'sample-2',display_name:'林舟',email:'zhou@example.invalid'},
  {participant_id:'sample-3',display_name:'周宁',email:'ning@example.invalid'}
]:[]
const sampleUnits=ref<Unit[]>(samples.flatMap((person,j)=>Array.from({length:6-j},(_,i)=>{
  const sent=i===5,packed=i===4||sent
  return {id:j*10+i+1,code:dateISO(-20-j).replaceAll('-','')+'-风景-明信片-'+(i+1),
    letter_no:'PM-'+dateISO(-20-j).replaceAll('-','')+'-'+(132-j*2-i%2),name:'明信片',
    stamp_name:i%2?'日光岩风景戳':'三潭印月',participant_id:person.participant_id,
    state:sent?'sent':packed?'batched':'ready',return_address:'示例回邮地址 · '+person.display_name,
    received_date:dateISO(-5),can_batch:!packed,batch_id:packed?j*10+i:undefined,
    batch_no:packed?'RT-'+dateISO(-3).replaceAll('-','')+'-'+(120+j*10+i):undefined,
    batch_address:'示例回邮地址 · '+person.display_name,batch_status:sent?'sent':'draft',
    dispatch_date:sent?dateISO(-2):undefined,tracking_number:sent?'TEST0001':undefined}
})))
const sampleShares=ref<Participation[]>(preview?['滕王阁风景日戳','三潭印月','日光岩风景戳'].map((stamp,i)=>({
  owner:'sample',letter_id:i+1,letter_no:'PM-'+dateISO(-10-i).replaceAll('-','')+'-'+(120-i),
  requested_postmark:stamp,unit_count:2,revision:1,return_address:'示例回邮地址 · 陈禾',
  items:[{item_id:1,name:stamp+' / 明信片',quantity:2}],units:sampleUnits.value.slice(i*2,i*2+2).map(u=>({...u,name:stamp+' / 明信片',state:i===0?'waiting':u.state==='ready'?'received':u.state})),
  can_edit_address:i<2,can_edit_quantity:i===0,unit_pages:1,unit_page:1
})):[])
const directorySize=10
function previewList():Directory[]{
  if(isMineBatch.value)return sampleShares.value.flatMap(v=>v.units.filter(u=>u.batch_no).map(u=>({
    owner:'sample',batch_no:u.batch_no,source_count:1,unit_count:1,dispatch_date:u.dispatch_date,tracking_number:u.tracking_number,received_count:u.state==='delivered'?1:0
  })))
  const entries:Directory[]=props.mine?sampleShares.value:samples.map(s=>{
    const own=sampleUnits.value.filter(u=>u.participant_id===s.participant_id)
    return {...s,ready_count:own.filter(u=>u.state==='ready').length,batch_count:new Set(own.map(u=>u.batch_id).filter(Boolean)).size}
  }).filter(e=>view.value==='ready'?e.ready_count:view.value==='batches'?e.batch_count:true)
  return entries.filter(e=>[personTitle(e),subtitle(e)].join(' ').includes(filters.value))
}

let sequence=0,detailSequence=0
function resetDetail(){
  units.value=[];batch.value=[];drawer.value=false;detail.value=undefined;bulk.value=undefined
  selected.value=[];address.value='';receipt.value='';readError.value='';savingError.value=''
  unitPage.value=unitPages.value=1
}
async function load(p=1,prefer=''){
  const seq=++sequence
  ++detailSequence
  resetDetail()
  loading.value=true;opening.value=false;error.value='';active.value=undefined;list.value=[]
  try{
    const path=props.mine?'my-pool':'dispatch'
    const type=props.mine?view.value==='batches'?'batches':'list':view.value==='ready'?'ready_users':view.value==='batches'?'batch_users':'users'
    const fake=preview?previewList():[]
    const result:{verified?:boolean,rows:Directory[],total:number,page:number,pages:number}=preview?
      {rows:fake,total:fake.length,page:1,pages:1}:await api(path+'?'+query({view:type,page:p,page_size:directorySize,q:filters.value}))
    if(seq!==sequence)return
    verified.value=result.verified!==false
    list.value=result.rows;total.value=result.total;page.value=result.page;pages.value=result.pages
    const first=result.rows.find(e=>keyOf(e)===prefer)||result.rows[0]
    if(first)await choose(first)
  }catch(e){if(seq===sequence)error.value=(e as Error).message}
  finally{if(seq===sequence)loading.value=false}
}
async function choose(entry:Directory,p=1){
  if(saving.value)return
  const seq=++detailSequence
  resetDetail()
  opening.value=true;active.value=entry
  try{
    if(props.mine){
      if(isMineBatch.value){
        const rows=preview?sampleShares.value.flatMap(s=>s.units.filter(u=>u.batch_no===entry.batch_no)):
          (await api('my-pool?'+query({view:'batch_detail',owner:entry.owner!,batch_no:entry.batch_no!}))).units
        if(seq===detailSequence)units.value=rows
      }else{
        const d:Participation=preview?JSON.parse(JSON.stringify(entry)):
          (await api('my-pool?'+query({view:'detail',owner:entry.owner!,letter_id:entry.letter_id!,unit_page:p}))).rows[0]
        if(seq!==detailSequence)return
        detail.value=d;address.value=d.return_address;units.value=d.units;unitPage.value=d.unit_page;unitPages.value=d.unit_pages
      }
    }else{
      const participant=entry.participant_id!
      const own=sampleUnits.value.filter(u=>u.participant_id===participant)
      if(view.value==='ready'){
        const r:Unit[]|Plan=preview?own.filter(u=>u.can_batch):await api('dispatch?'+query({view:'ready',participant,multi:1}))
        if(seq!==detailSequence)return
        if(Array.isArray(r)){units.value=r;selectAll(true)}else bulk.value=r
      }else{
        const packed=view.value==='batches'
        const r=preview?{rows:own.filter(u=>packed?!!u.batch_id:!state.value||u.state===state.value),page:1,pages:1}:
          await api('dispatch?'+query({view:packed?'batches':'list',participant,state:state.value,page:p,page_size:packed?5:25}))
        if(seq!==detailSequence)return
        units.value=r.rows;unitPage.value=r.page;unitPages.value=r.pages
      }
    }
  }catch(e){if(seq===detailSequence)readError.value=(e as Error).message}
  finally{if(seq===detailSequence)opening.value=false}
}
function switchView(value:View,prefer='',filter=''){
  if(saving.value)return
  view.value=value;filters.value=search.value='';state.value=filter;verified.value=true
  void load(1,prefer)
}
function selectAll(value:boolean){selected.value=value?units.value.filter(u=>u.can_batch).map(u=>u.id):[]}
function selectOne(id:number,value:boolean){
  selected.value=value?[...selected.value,id]:selected.value.filter(n=>n!==id)
}
watch(addresses,a=>{if(packable.value)address.value=a.length===1?a[0]:''})
function find(){filters.value=search.value.trim();void load()}
function reload(){if(!saving.value)void load(page.value,active.value?keyOf(active.value):'')}
watch(()=>props.mine,mine=>switchView(mine?'letters':'ready'),{immediate:true})
onMounted(()=>window.addEventListener('records-updated',reload))
onBeforeUnmount(()=>{sequence++;detailSequence++;window.removeEventListener('records-updated',reload)})

function inspect(rows:Unit[]){
  batch.value=rows;date.value=dateISO();tracking.value='';carrier.value='china-post';savingError.value='';drawer.value=true
}
async function commit(action:'pack'|'send'|'cancel'|'edit'|'receive'){
  if(!active.value||saving.value||opening.value)return
  const entry=active.value
  const prefer=keyOf(entry)
  const dest=address.value.trim()
  const seq=sequence
  saving.value=true;savingError.value=''
  try{
    if(action==='pack'){
      if(!dest||capacity.value<1)throw Error('请确认实物和本批回邮地址。')
      const body=bulk.value?{action:'pack_all',participant:entry.participant_id,digest:bulk.value.digest,return_address:dest}:
        {units:chosen.value.map(u=>({id:u.id,revision:u.letter_revision})),return_address:dest}
      if(preview){
        const id=Date.now()
        for(const u of chosen.value)Object.assign(u,{state:'batched',can_batch:false,batch_id:id,batch_no:'RT-'+dateISO().replaceAll('-','')+'-'+String(id).slice(-4),batch_status:'draft',batch_address:dest})
      }else await api('dispatch',body)
    }else if(action==='send'||action==='cancel'){
      const b=currentBatch.value
      if(!b?.batch_id)throw Error('请重新选择寄回批次。')
      if(action==='send'&&(!date.value||date.value>dateISO()||carrier.value!=='china-post'&&!tracking.value.trim()))throw Error('请核对实际寄回日期和物流单号。')
      if(preview){
        for(const u of batch.value)Object.assign(u,action==='cancel'?{state:'ready',batch_id:undefined,batch_no:undefined,can_batch:true}:
          {state:'sent',batch_status:'sent',tracking_number:tracking.value,dispatch_date:date.value})
      }else await api('dispatch?id='+b.batch_id,{action,revision:b.batch_revision,sent_date:date.value||'',carrier:carrier.value,tracking_number:tracking.value.trim()},'PUT')
    }else if(action==='edit'){
      const d=detail.value!
      if(!dest||d.items.some(i=>i.quantity==null||!Number.isInteger(i.quantity)))throw Error('请检查回邮地址和数量。')
      if(preview){
        const sample=sampleShares.value.find(v=>v.letter_id===d.letter_id)!
        sample.return_address=dest
        if(d.can_edit_quantity){
          const n=d.items[0].quantity
          sample.items=d.items;sample.unit_count=n
          sample.units=Array.from({length:n},(_,i)=>({...sampleUnits.value[0],id:i+1,code:'示例明信片-'+(i+1),name:d.items[0].name,state:'waiting'}))
        }
      }else await api('my-pool',{owner:d.owner,letter_id:d.letter_id,revision:d.revision,return_address:dest,
        ...(d.can_edit_quantity?{quantities:d.items.map(i=>({item_id:i.item_id,quantity:i.quantity}))}:{})},'PUT')
    }else{
      if(preview){for(const u of units.value)u.state='delivered'}
      else await api('participant-receive',{owner:entry.owner,token:receipt.value.trim(),batch:true,expected_batch_no:entry.batch_no,confirmed:true})
    }
    if(seq!==sequence)return
    flash((preview?'原型演示 · ':'')+({pack:'已装包，待登记寄回',send:'已登记寄回',cancel:'已取消装包，物品已退回待装包清单',edit:'参与资料已保存',receive:'已登记签收'})[action])
    drawer.value=false;saving.value=false
    if(action==='pack')switchView('batches',prefer)
    else await load(page.value,prefer)
  }catch(e){if(seq===sequence)savingError.value=(e as Error).message}
  finally{saving.value=false}
}
</script>
<template>
<div class="dispatch stack">
  <section class="actions tools">
    <div class="switcher" :aria-label="mine?'我的参与':'寄回管理'">
      <button v-for="t in tabs" :key="t.value" :aria-pressed="view===t.value" :disabled="saving" @click="switchView(t.value)">{{t.label}}</button>
    </div>
    <div class="spacer"/>
    <form v-if="!isMineBatch" class="row" @submit.prevent="find">
      <n-input v-model:value="search" :placeholder="mine?'单号、戳名或实物编码':'参与人、邮箱或参与编号'" maxlength="200" clearable :disabled="saving" @clear="search='';find()">
        <template #prefix><Search/></template>
      </n-input>
      <n-button attr-type="submit" :disabled="lock">查询</n-button>
    </form>
    <n-button quaternary circle :loading="loading" :disabled="saving" aria-label="刷新" title="刷新" @click="reload"><template #icon><RefreshCw/></template></n-button>
  </section>
  <n-alert v-if="error" type="error">{{error}}</n-alert>
  <section v-else-if="mine&&!verified" class="panel empty">
    <Inbox/><p>验证账号邮箱后，即可查看使用该邮箱参与的合寄。</p>
    <n-button type="primary" @click="go('account/email')">验证邮箱</n-button>
  </section>
  <div v-else class="columns">
    <section class="panel directory">
      <div class="ledger-head">
        <component :is="mine?Inbox:UsersRound"/>
        <h2>{{mine?(isMineBatch?'寄回批次':'我的信件'):'参与人'}}</h2>
        <small>{{total}}</small>
      </div>
      <div class="picker">
        <button v-for="e in list" :key="keyOf(e)" class="entry" :class="{current:active&&keyOf(e)===keyOf(active)}" :disabled="saving" @click="choose(e)">
          <span v-if="!mine" class="avatar">{{personTitle(e)[0]}}</span>
          <span class="identity">
            <strong>{{personTitle(e)}}</strong><small>{{subtitle(e)}}</small>
          </span>
          <small v-if="e.ready_count!=null&&view==='ready'" class="amount">{{e.ready_count}} 件</small>
          <small v-else-if="e.batch_count!=null&&view==='batches'" class="amount">{{e.batch_count}} 批</small>
          <ChevronRight v-else/>
        </button>
      </div>
      <p v-if="!list.length" class="empty">{{loading?'正在读取…':filters?'没有匹配的记录':view==='ready'?'暂无待装包的参与人':'暂无记录'}}</p>
      <div v-if="pages>1" class="pager"><n-pagination simple :page="page" :page-count="pages" :disabled="lock" @update:page="p=>load(p)"/></div>
    </section>
    <section class="panel work">
      <div v-if="!active" class="empty">
        <Package/>
        <p>{{loading?'正在读取…':view==='ready'?'逐件核收后，可将同一参与人的物品合并寄回。':mine?'有参与记录后，可在这里核对物品和寄回进度。':'选择一位参与人查看明细。'}}</p>
      </div>
      <template v-else>
        <header class="actions heading">
          <div class="spaced">
            <h2>{{personTitle(active)}}</h2><small>{{subtitle(active)}}</small>
          </div>
          <div class="spacer"/>
          <n-select v-if="view==='all'" v-model:value="state" style="width:125px" :options="statusOptions" :disabled="opening||saving" @update:value="()=>choose(active!)"/>
          <span v-else-if="isMineBatch" class="badge" :class="active.dispatch_date?'sent':'pending'">{{active.dispatch_date?'已寄回':'待寄回'}}</span>
          <span v-else-if="view==='ready'&&!opening" class="badge returned">待装包 {{bulk?.total||units.length}} 件</span>
        </header>
        <p v-if="opening" class="empty">正在核对明细…</p>
        <n-alert v-else-if="readError" type="error">{{readError}}</n-alert>
        <template v-else-if="!mine&&view==='batches'">
          <button v-for="rows in batches" :key="rows[0].batch_id" class="batch row" @click="inspect(rows)">
            <span class="sym"><Package/></span>
            <span class="spaced"><strong>{{rows[0].batch_no}}</strong><small>{{rows.length}} 件 · {{rows[0].dispatch_date||'等待登记寄回'}} {{rows[0].tracking_number}}</small></span>
            <span class="spacer"/>
            <span class="badge" :class="rows[0].batch_status==='sent'?'sent':'pending'">{{rows[0].batch_status==='sent'?'已寄回':'待寄回'}}</span>
            <ArrowUpRight/>
          </button>
          <p v-if="!batches.length" class="empty">暂无寄回批次</p>
        </template>
        <template v-else>
          <div class="subhead row">
            <n-checkbox v-if="canPack&&!bulk&&units.length" :checked="selected.length===units.length" :indeterminate="!!selected.length&&selected.length<units.length" :disabled="saving" @update:checked="selectAll">全选本页</n-checkbox>
            <strong v-else>实物明细</strong>
            <span class="spacer"/>
            <small v-if="canPack">已选 {{capacity}} 件</small>
            <small v-else-if="mine">{{detail?.unit_count||active.unit_count||0}} 件</small>
            <small v-else>可切换到「待装包」状态选择物品</small>
          </div>
          <div v-if="bulk" class="notice">
            {{bulk.total}} 件将分成 {{bulk.batches}} 批，每批最多 100 件。
            <n-button text type="primary" :disabled="saving" @click="switchView('all',active!.participant_id,'ready')">逐件选择</n-button>
          </div>
          <div v-else class="pieces">
            <div v-for="u in units" :key="u.unit_id||u.id||u.code" class="piece row">
              <n-checkbox v-if="canPack" :checked="selected.includes(u.id)" :disabled="saving||!u.can_batch" :aria-label="'选择 '+u.code" @update:checked="v=>selectOne(u.id,v)"/>
              <Mail v-else/>
              <div class="spaced">
                <strong>{{u.stamp_name?u.stamp_name+' · ':''}}{{u.name}}</strong>
                <small>{{u.code}}</small>
                <small v-if="u.letter_no">{{u.letter_no}}</small>
                <small v-if="mine&&u.tracking_number">{{u.tracking_number}}</small>
              </div>
              <span class="spacer"/>
              <span class="badge" :class="tone(unitState(u))">{{labels[unitState(u)]||u.state}}</span>
            </div>
            <p v-if="!units.length" class="empty">暂无对应实物</p>
          </div>
          <div v-if="canPack&&capacity" class="stack form">
            <label><span class="row"><MapPin/>本批回邮地址</span>
              <n-input type="textarea" :autosize="{minRows:2,maxRows:5}" v-model:value="address" maxlength="2000" placeholder="核对参与人姓名、收件地址和邮编" :disabled="saving"/>
            </label>
            <div v-if="addresses.length>1" class="spaced">
              <small>所选物品的回邮地址不同，请核对后选用或手动填写。</small>
              <button v-for="a in addresses" :key="a" class="address" :disabled="saving" @click="address=a">{{a}}</button>
            </div>
            <div class="actions">
              <small>装包后可单独登记寄回。</small><span class="spacer"/>
              <n-popconfirm @positive-click="commit('pack')">
                <template #trigger><n-button type="primary" :loading="saving" :disabled="!address.trim()"><template #icon><Package/></template>确认装包</n-button></template>
                确认把 {{active.display_name}} 的 {{capacity}} 件物品装入 {{bulk?.batches||1}} 个寄回批次？
              </n-popconfirm>
            </div>
          </div>
          <div v-if="detail" class="stack form">
            <label v-if="detail.can_edit_address">我的回邮地址
              <n-input type="textarea" v-model:value="address" :autosize="{minRows:2,maxRows:5}" maxlength="2000" :disabled="saving" placeholder="填写完整回邮地址"/>
            </label>
            <div v-else class="spaced"><strong>回邮地址</strong><small>{{detail.return_address}}</small></div>
            <template v-if="detail.can_edit_quantity">
              <label v-for="item in detail.items" :key="item.item_id" class="row">
                <span>{{item.name}}</span><span class="spacer"/>
                <n-input-number v-model:value="item.quantity" :min="0" :max="1000" :precision="0" style="width:125px" :disabled="saving"/>
              </label>
            </template>
            <div v-if="detail.can_edit_address" class="actions">
              <small>{{detail.can_edit_quantity?'增加数量时只可使用未分配的实物。':'已寄出，数量不可更改。'}}</small><span class="spacer"/>
              <n-popconfirm @positive-click="commit('edit')">
                <template #trigger><n-button type="primary" :loading="saving" :disabled="!address.trim()">保存修改</n-button></template>确认更新本封信的参与资料？
              </n-popconfirm>
            </div>
            <small v-else>已有物品寄给你，参与资料已锁定。</small>
          </div>
          <div v-if="isMineBatch&&active.dispatch_date" class="stack form">
            <div class="row"><Truck/><span>{{active.dispatch_date}} 寄回</span><small>{{active.tracking_number||'无物流单号'}}</small></div>
            <template v-if="active.received_count!==active.unit_count">
              <label v-if="!preview">寄回总包签收码<n-input v-model:value="receipt" maxlength="32" placeholder="输入总包二维码中的 32 位签收码" :disabled="saving"/></label>
              <n-popconfirm @positive-click="commit('receive')">
                <template #trigger><n-button type="primary" :disabled="!preview&&!/^[a-f0-9]{32}$/.test(receipt.trim())" :loading="saving">确认整包签收</n-button></template>
                已核对包内全部 {{active.unit_count}} 件物品，确认收到？
              </n-popconfirm>
            </template>
            <span v-else class="row"><Check/>全部物品已签收</span>
          </div>
        </template>
        <div v-if="unitPages>1&&!readError" class="pager"><n-pagination simple :page="unitPage" :page-count="unitPages" :disabled="saving||opening" @update:page="p=>choose(active!,p)"/></div>
        <n-alert v-if="savingError&&!drawer" type="error">{{savingError}}</n-alert>
      </template>
    </section>
  </div>
</div>

<n-drawer v-model:show="drawer" width="min(490px,100vw)" :mask-closable="!saving" :close-on-esc="!saving">
  <n-drawer-content title="寄回批次" :closable="!saving">
    <section v-if="currentBatch" class="stack detail">
      <div class="spaced"><h2>{{currentBatch.batch_no}}</h2><small>{{active?.display_name}} · {{batch.length}} 件</small></div>
      <p class="notice">{{currentBatch.batch_address}}</p>
      <BatchFees v-if="!mine&&can('manage_records')&&!preview&&currentBatch.batch_id" :id="currentBatch.batch_id" :key="currentBatch.batch_id"/>
      <n-button v-if="can('print_labels')" :disabled="saving" @click="drawer=false;go('print/batch-'+currentBatch.batch_id)">
        <template #icon><Printer/></template>打印寄回标签
      </n-button>
      <div class="pieces">
        <div class="piece spaced" v-for="u in batch" :key="u.id">
          <strong>{{u.stamp_name}} · {{u.name}}</strong><small>{{u.code}} · {{u.letter_no}}</small>
        </div>
      </div>
      <template v-if="currentBatch.batch_status==='sent'">
        <strong>已于 {{currentBatch.dispatch_date}} 寄回</strong><small>{{currentBatch.tracking_number||'无物流单号'}}</small>
      </template>
      <template v-else>
        <template v-if="can('send_parcels')">
          <label>实际寄回日期<n-date-picker type="date" v-model:formatted-value="date" value-format="yyyy-MM-dd" :clearable="false" :disabled="saving"/></label>
          <label>物流公司<n-select v-model:value="carrier" :options="carriers" :disabled="saving"/></label>
          <label>物流单号<n-input v-model:value="tracking" maxlength="128" :disabled="saving" :placeholder="carrier==='china-post'?'平信可留空':'请输入物流单号'"/></label>
        </template>
        <div class="actions">
          <n-popconfirm v-if="can('remove_records')" @positive-click="commit('cancel')">
            <template #trigger><n-button :disabled="saving">取消装包</n-button></template>确认取消这个批次并将物品退回待装包清单？
          </n-popconfirm>
          <span class="spacer"/>
          <n-popconfirm v-if="can('send_parcels')" @positive-click="commit('send')">
            <template #trigger><n-button type="primary" :loading="saving"><template #icon><Send/></template>登记寄回</n-button></template>确认本批 {{batch.length}} 件已寄出？登记后不可再取消。
          </n-popconfirm>
        </div>
      </template>
      <n-alert v-if="savingError" type="error">{{savingError}}</n-alert>
    </section>
  </n-drawer-content>
</n-drawer>
</template>
<style scoped>
.dispatch{gap:17px}.tools form{width:min(355px,100%)}.switcher{display:flex;gap:4px;border-radius:10px;background:var(--side);padding:4px;border:1px solid var(--line)}
.switcher button{font-weight:550;padding:7px 16px;color:var(--muted);border-radius:7px}.switcher button[aria-pressed=true]{color:var(--blue);background:var(--paper);box-shadow:0 1px 4px #13244c15}
.columns{display:grid;gap:18px;align-items:start;grid-template-columns:minmax(265px,2fr) minmax(0,4fr)}
.directory,.work{overflow:hidden}.ledger-head svg,.tools form svg,.piece>svg,.form svg,.entry>svg{color:var(--muted)}.ledger-head small{margin-left:auto;font-variant-numeric:tabular-nums}
.entry,.batch{width:100%;text-align:left;border-top:1px solid var(--line);padding:17px 20px;display:flex;align-items:center;gap:12px}
.entry:hover,.batch:hover{background:var(--hover)}.entry.current{background:var(--tint);box-shadow:inset 3px 0 var(--blue)}
.identity,.spaced{min-width:0;display:grid;gap:4px;overflow-wrap:anywhere}.identity{flex:1}.identity strong,.identity small{overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
.avatar,.amount,.badge{flex-shrink:0}.amount{color:var(--blue);font-weight:550}.heading{padding:20px 24px}.heading .spaced{flex:1}
.subhead{background:var(--soft);border-block:1px solid var(--line);padding:10px 24px;font-size:13px}.pieces{max-height:min(52vh,550px);overflow:auto}
.piece{padding:14px 24px;gap:14px}.piece+.piece{border-top:1px solid var(--line)}.piece small{font-variant-numeric:tabular-nums;font-size:12px}
.form{padding:20px 24px;border-top:1px solid var(--line)}.form .address{font-size:13px;text-align:left;padding:10px 12px;background:var(--soft);border-radius:7px;overflow-wrap:anywhere}
.form .address:hover{color:var(--blue)}.empty p{margin:12px 0}.empty>svg.lucide{width:28px;height:28px;opacity:.7}
.work>.notice,.work>.n-alert{margin:14px 20px}.sym{background:var(--tint);color:var(--blue)}.detail .piece{padding:12px 0;gap:4px}.detail .notice{overflow-wrap:anywhere;margin:0}
@media(max-width:900px){.columns{grid-template-columns:1fr}.picker{max-height:235px;overflow:auto}.tools .spacer{display:none}.tools form{flex:1 1 265px}.directory .ledger-head{min-height:auto;padding-block:13px}}
@media(max-width:660px){.entry,.batch,.piece,.heading,.form,.subhead{padding:13px 15px}.entry,.batch,.piece{gap:9px}.picker{max-height:180px}.batch .sym{display:none}.columns{gap:13px}.switcher{width:100%}.switcher button{padding:7px 5px;flex:1}.tools form{flex:1 1 180px}.subhead small{font-size:12px}.tools,.actions{gap:8px}}
</style>
