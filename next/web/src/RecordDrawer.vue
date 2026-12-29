<script setup lang="ts">
import { computed, ref, watch, reactive } from 'vue'
import { NDrawer,NDrawerContent,NButton,NInput,NInputNumber,NCheckbox,NAlert,NSelect } from 'naive-ui'
import {numberFor} from './printText'
import StampFields from './StampFields.vue'
import StampText from './StampText.vue'
import MailPlan from './MailPlan.vue'
import EnvelopeCheck from './EnvelopeCheck.vue'
import SavedPlan from './SavedPlan.vue'
import {duplicates} from './stampBook'
import {canRequestStamp,type DeliveryPlan} from './stampTime'
import {chosenStamps} from './core'
import {readStamp,writeStamp} from './stampKinds'
import RecordDetails from './RecordDetails.vue'
import {draftID,printAfterCreate,chosenDraftOffice,go} from './core'
import { Plus,Trash2,Check,MapPin } from '@lucide/vue'
import { api,drawer,mode,selected,draft,choices,refresh,states,preview,can,flash,show,records,dateISO,page,type Office,type RecordRow } from './core'
const data=ref<RecordRow>(),busy=ref(false),loading=ref(false),error=ref(''),date=ref(''),tracking=ref(''),ask=ref(false)
const bundle=ref<any>(),carrier=ref('china-post'),recipient=ref('工作人员'),returnAddress=ref(''),international=ref(false),country=ref(''),stampDate=ref(''),email=ref('')
const carriers=['china-post','sf','yto','zto','ups','fedex'].map((value,i)=>({value,label:['中国邮政','顺丰','圆通','中通','UPS','FedEx'][i]}))
const officeQuery=ref(''),points=ref<any[]>([]),officeNotice=ref(''),recheck=ref(false)
let placeVersion=0
function placeChanged(){
 if(draft.value)draft.value.office_hint=''
 placeVersion++;choices.value=[];points.value=[];officeNotice.value=''
 recheck.value=!!(dest.institution_name||dest.address);clear()
}
async function find(map=false,point=''){
 if(busy.value)return
 const d=draft.value!
 const query=officeQuery.value.trim()
 if(!query){error.value='请输入邮局名、地标或邮编。';return}
 if(map&&!point&&!confirm('将城市、地标和名录中的公开网点地址发送给高德查询附近邮局？'))return
 if(preview){officeNotice.value='预览中的地点为示例，未请求外部服务。';return}
 const current=++placeVersion
 busy.value=true;clear();officeNotice.value='';points.value=[];choices.value=[]
 try{
  const result=map?await api('agent/map',{region:d.region,keyword:query,landmark_id:point,nearby:true,geocode_catalog:true}):await api('offices?query='+encodeURIComponent((d.region+' '+query).trim()))
  if(current!==placeVersion)return
  choices.value=result.candidates||result.rows||[]
  points.value=result.landmarks||[]
  officeNotice.value=result.warnings?.join(' ')||(!choices.value.length?'暂无匹配网点':'')
 }catch(e){error.value=(e as Error).message}finally{busy.value=false}
}
async function reload(){
 if(preview||!data.value)return
 try{bundle.value=await api('letter-pool?letter_id='+data.value.id);data.value=bundle.value.letter
  units.value=bundle.value.units.filter((u:any)=>u.mailing_mode!=='direct'&&u.origin_status!=='received')
  await refresh();window.dispatchEvent(new Event('records-updated'))
 }catch(e){error.value=(e as Error).message}
}
const units=ref<{id:number,code:string}[]>([]),marked=ref<number[]>([]),own=ref(true),card=ref(false),subject=ref('')
const dest=reactive({institution_name:'',address:'',postal_code:''})
const people=reactive<Record<string,{email:string,return_address:string}>>({})
const total=computed(()=>draft.value?.items.reduce((v,i)=>v+(i.quantity||0),0)||0)
const repeats=computed(()=>duplicates(dest.institution_name,draft.value?.items.map(i=>i.stamp_name)||[]).filter(x=>['planned','received','got','sent'].includes(x.progress?.state||x.body.state)))
const aliases=computed(()=>[...new Set(draft.value?.items.map(i=>i.participant.trim()).filter(v=>v&&v!=='本人'))])
watch(aliases,a=>{for(const k of a)people['@'+k]??={email:'',return_address:''}},{immediate:true})
const title=computed(()=>({detail:'信件详情',mail:'登记寄出',receive:'登记回收',create:card.value?'新建明信片':'新建求戳信'})[mode.value])
const status=computed(()=>data.value?.status||'pending')
const scheduleBlocked=ref(false),mailPlan=ref<DeliveryPlan>(),pickedOffice=ref<Office>()
function applyAddress(address:string,postal:string){dest.address=address;dest.postal_code=postal;clear()}
const deadlines=computed(()=>{
 const o=chosenDraftOffice.value||pickedOffice.value
 if(!o||dest.institution_name!==o.institution_name)return []
 if(chosenDraftOffice.value&&chosenStamps.value.length)return chosenStamps.value
 return o.mail||o.valid_from||o.valid_until?[o]:[]
})
watch(deadlines,()=>{scheduleBlocked.value=false;clear()})
let id='',ver=0
function choose(o:Office){pickedOffice.value=o.institution_name?o:undefined;Object.assign(dest,{institution_name:o.institution_name,address:o.address,postal_code:o.postal_code||''});recheck.value=false}
function clear(){ask.value=false;error.value=''}
watch(drawer,async value=>{
 const current=++ver
 if(!value){for(const k of Object.keys(people))delete people[k];return}
 clear();date.value=dateISO();tracking.value='';units.value=[];marked.value=[];subject.value=''
 choose({institution_name:'',address:'',postal_code:''})
 card.value=page.value==='postcards'||selected.value?.record_kind==='postcard'
 if(draft.value)id=draftID(draft.value)
 data.value=selected.value
 if(mode.value==='create'){
   international.value=false;country.value='';recipient.value=card.value?'':'工作人员'
   returnAddress.value='';email.value='';stampDate.value='';points.value=[];officeNotice.value=''
   if(chosenDraftOffice.value)choose(chosenDraftOffice.value)
   loading.value=false;officeQuery.value=draft.value?.office_area||draft.value?.landmark||draft.value?.keyword||'';return
 }
 const row=selected.value;if(!row)return
 loading.value=true
 try{
 let pool
  if(!preview){
    if(card.value) data.value=await api('letters?id='+row.id)
    else{pool=await api('letter-pool?letter_id='+row.id);if(current!==ver)return;data.value=pool.letter}
  }
  bundle.value=pool
  tracking.value=data.value?.tracking_number||''
  carrier.value=(data.value as any)?.outbound_carrier||'china-post'
  units.value=preview?Array.from({length:row.unit_count||0},(_,i)=>({id:i+1,code:'明信片 · '+(i+1)})):
   (pool?.units||[]).filter((u:any)=>u.mailing_mode!=='direct'&&u.origin_status!=='received')
 }catch(e){error.value=(e as Error).message;data.value=undefined}finally{if(current===ver)loading.value=false}
},{immediate:true})
function payload(){
 const d=draft.value!
 if(recheck.value)throw Error('检索地点有变化，请重新选择网点或核实已有地址。')
 if(!dest.institution_name.trim()||!dest.address.trim())throw Error('请核实收件名称和地址。')
 if(card.value)return {...dest,record_kind:'postcard',postcard_subject:subject.value,request_id:id,recipient_name:recipient.value,notification_email:email.value,return_address:returnAddress.value}
 if(scheduleBlocked.value||deadlines.value.some(s=>!canRequestStamp(s)))throw Error('有邮戳超出受理范围，请重新核对网点或日期。')
 if(stampDate.value&&deadlines.value.some(s=>s.valid_from&&stampDate.value<s.valid_from||s.valid_until&&stampDate.value>s.valid_until))throw Error('指定戳日超出已知的使用期限。')
 if(!d.items.length||!total.value||total.value>1000||d.total_quantity!=null&&d.total_quantity!==total.value)throw Error('请核对明细数量和留言总数。')
 const rows=d.items.map(r=>{
  if(r.stamp_name.includes('／'))return {...r,stamp_name:r.stamp_name.trim()}
  const parsed=readStamp(r.stamp_name)
  return {...r,stamp_name:parsed.kinds.length?writeStamp(parsed.name,parsed.kinds):r.stamp_name.trim()}
 })
 const stamps=[...new Set(rows.map(r=>r.stamp_name))]
 const unique=new Set(rows.map(r=>JSON.stringify([r.participant,r.name,r.stamp_name])))
 if(unique.size!==d.items.length)throw Error('同一参与人的物品与戳种重复，请合并数量或区分代称。')
 const items:{name:string,stamp_name:string,stamp_number:string,mailing_mode:string,quantity:number}[]=[]
 const shares=new Map(aliases.value.map(a=>[a,[] as number[]]))
 for(const row of rows){
  if(!row.participant||!row.stamp_name||!row.name||!row.quantity||!Number.isInteger(row.quantity)||row.quantity<1)throw Error('请填写参与人、载体和正整数数量，并选择邮戳类别或填写戳名。')
  let idx=items.findIndex(i=>i.stamp_name===row.stamp_name&&i.name===row.name)
  if(idx<0){idx=items.length;items.push({name:row.name,stamp_name:row.stamp_name,stamp_number:stamps.length>1?String(stamps.indexOf(row.stamp_name)+1).padStart(2,'0'):'',mailing_mode:'enclosed',quantity:0})}
  items[idx].quantity+=row.quantity
  if(row.participant!=='本人'){
    const share=shares.get(row.participant)!
    share[idx]=(share[idx]||0)+row.quantity
  }
 }
 const members=aliases.value.map(a=>{
   const person=people['@'+a];if(!person?.email||!person.return_address)throw Error('请补齐合寄人的邮箱和地址。')
   return {...person,display_name:a,quantities:items.map((_,i)=>shares.get(a)![i]||0)}
 })
 return {...dest,record_kind:'postmark',destination_scope:international.value?'international':'domestic',destination_country:country.value,recipient_name:recipient.value,return_address:returnAddress.value,postmark_date:stampDate.value||null,requested_postmark:stamps.join('、'),notes:d.return_request,
  mail_plan:mailPlan.value,
  ai_draft:{id,confirmed:true,items,members,total_quantity:total.value,plan:{stamp_type:stamps.length>1?'混合':'求戳'}}}
}
async function submit(){
 if(busy.value||loading.value)return
 const r=data.value
 try{
  const form=mode.value==='create'?payload():null
  let created=0
  if(!form&&(!r||!date.value||date.value>dateISO()))throw Error('请核实信件和登记日期。')
  if(mode.value==='receive'&&units.value.length&&!marked.value.length)throw Error('请勾选实际收到的物品。')
  if(!ask.value){
    error.value=''
    if(!preview&&form&&!card.value&&draft.value){
      busy.value=true
      const result=await api('agent',{review:draft.value,office:{institution_name:dest.institution_name,address:dest.address}})
      draft.value.warnings=result.warnings||[]
    }
    ask.value=true;return
  }
  busy.value=true
  if(preview){
    if(form){
      records.value.unshift({...form,items:'ai_draft' in form?form.ai_draft.items:undefined,id:records.value.length+1,letter_no:'PM-'+dateISO().replaceAll('-','')+'-'+(129+records.value.length),revision:1,unit_count:total.value,status:'pending'} as RecordRow)
      created=records.value[0].id
    }else if(r){
      if(mode.value==='mail')Object.assign(r,{status:'sent',sent_date:date.value,tracking_number:tracking.value})
      if(mode.value==='receive')Object.assign(r,{status:'returned',returned_date:date.value})
    }
  }else if(form)created=(await api('letters',form)).id
  else if(r){
   if(mode.value==='mail')await api('letters?id='+r.id,{action:'send',revision:r.revision,sent_date:date.value,outbound_carrier:carrier.value,tracking_number:tracking.value},'PUT')
   if(mode.value==='receive'){
    if(units.value.length)await api('unit-receive',{package:true,token:r.public_token,revision:r.revision,confirmed:true,unit_ids:marked.value,received_date:date.value,finish:marked.value.length===units.value.length})
    else await api('letter-receive?token='+r.public_token,{revision:r.revision,returned_date:date.value})
   }
  }
  if(created&&printAfterCreate.value&&can('print_labels')){
   printAfterCreate.value=false
   go('print/'+created+'/request')
  }
  drawer.value=false;flash(preview?'已更新预览数据':title.value+'已完成')
  await refresh();window.dispatchEvent(new Event('records-updated'))
 }catch(e){error.value=(e as Error).message;ask.value=false}finally{busy.value=false}
}
</script>
<template>
<n-drawer v-model:show="drawer" width="min(520px, 100vw)" :mask-closable="!busy&&!ask" :close-on-esc="!busy">
 <n-drawer-content :title="title" :closable="!busy" :native-scrollbar="false">
  <div class="stack detail" @input="clear" @change="clear">
   <p v-if="loading">正在读取…</p>
   <template v-else-if="mode==='create'&&draft">
    <details v-if="!card&&(!chosenDraftOffice||!dest.address)" :open="!!draft.keyword&&!dest.address" class="finder">
     <summary>查询收件网点</summary>
     <div class="grid2"><label>所在城市<n-input v-model:value="draft.region" @update:value="placeChanged" placeholder="例如，南昌"/></label><label>网点或地标<n-input v-model:value="officeQuery" @update:value="placeChanged" placeholder="名称或邮编" @keydown.enter.prevent="find()"/></label></div>
     <div class="actions"><n-button @click="find()" :disabled="busy">查名录</n-button><n-button @click="find(true)" :disabled="busy||!draft.region">用高德查附近</n-button></div>
     <button v-for="p in points" class="search-result" :key="p.id" @click="find(true,p.id)">{{p.name}} · {{p.address}}</button>
     <small role="status">{{officeNotice}}</small>
    </details>
    <template v-if="choices.length&&(!chosenDraftOffice||!dest.address)"><h3>选择收件网点</h3>
     <button v-for="o in choices" :key="o.institution_name+o.address" class="place" :class="{selected:dest.address===o.address}" @click="choose(o);clear()">
       <strong>{{o.institution_name}}</strong><small>{{o.address}}</small><small>{{o.source}} {{o.detail}}</small>
     </button>
    </template>
    <div class="row" v-if="chosenDraftOffice&&dest.address">
     <h3>收件网点</h3><span class="spacer"/>
     <button class="linky" @click="chosenDraftOffice=undefined;pickedOffice=undefined;clear()">更换网点</button>
    </div>
    <div class="grid2 destination"><label>{{card?'收件人':'邮局或机构'}}<n-input v-model:value="dest.institution_name" placeholder="收件名称"/></label><label>邮政编码<n-input v-model:value="dest.postal_code" placeholder="邮编"/></label></div>
    <label>收件地址<n-input v-model:value="dest.address" placeholder="填写详细地址" type="textarea" :rows="2"/></label>
    <n-checkbox v-if="recheck" @update:checked="v=>{if(v)recheck=false;clear()}">已重新核实收件网点和地址</n-checkbox>
    <MailPlan v-if="!card" :key="pickedOffice?.institution_name||'manual'" :stamps="deadlines" :address="dest.address" :postal="dest.postal_code" :original="pickedOffice?.address" :zip="pickedOffice?.postal_code" :target="stampDate" @address="applyAddress" @change="(v,p)=>{scheduleBlocked=v;mailPlan=p;clear()}"/>
    <details class="finder">
      <summary>收件人、寄递范围及回邮资料</summary>
      <label>收件姓名<n-input v-model:value="recipient"/></label>
      <n-checkbox v-if="!card" v-model:checked="international" @update:checked="clear">中国大陆以外地区</n-checkbox>
      <label v-if="international">国家或地区<n-input v-model:value="country"/></label>
      <label>单独回邮地址<n-input v-model:value="returnAddress" placeholder="默认使用账号地址"/></label>
      <label v-if="!card">所求邮戳日期<input type="date" v-model="stampDate"/></label>
    </details>
    <template v-if="card"><label>明信片主题<n-input v-model:value="subject"/></label><label>通知邮箱<n-input v-model:value="email" placeholder="选填"/></label></template>
    <template v-else>
     <div class="row"><h3>物品与分配</h3><span class="spacer"/><small>合计 {{total}} 件</small></div>
     <small v-if="repeats.length">收藏中已有关联信件或收集记录，请核对 {{repeats.map(x=>x.body.stamp_name).join('、')}}。</small>
     <small>同一件盖多种戳可多选，分开盖请分两行。</small>
     <div v-for="(r,i) in draft.items" :key="i" class="grid2 block">
       <label>参与人<n-input v-model:value="r.participant" placeholder="自留填本人"/></label><label>载体<n-input v-model:value="r.name"/></label>
       <label v-if="r.stamp_name.includes('／')">同张加盖（用 ／ 分隔）<n-input type="textarea" :maxlength="160" v-model:value="r.stamp_name" @update:value="clear"/></label>
       <StampFields v-if="!r.stamp_name.includes('／')" v-model:value="r.stamp_name" @update:value="clear">
       <label>数量<div class="row"><n-input-number v-model:value="r.quantity" :min="1" :max="1000" @update:value="clear"/><button class="square" @click="draft.items.splice(i,1);clear()" aria-label="删除明细"><Trash2/></button></div></label>
       </StampFields>
       <label v-else>数量<div class="row"><n-input-number v-model:value="r.quantity" :min="1" :max="1000" @update:value="clear"/><button class="square" @click="draft.items.splice(i,1);clear()" aria-label="删除明细"><Trash2/></button></div></label>
     </div>
     <div class="row"><n-button @click="draft.items.push({participant:'本人',stamp_name:'',name:'明信片',quantity:1});clear()" size="small"><Plus/>添加物品</n-button>
     <n-button v-if="draft.items.some(r=>!r.participant)" size="small" @click="draft.items.forEach(i=>i.participant||='本人');clear()">未署名归本人</n-button></div>
     <div class="grid2" v-for="p in aliases" :key="p"><label>{{p}} 的邮箱<n-input v-model:value="people['@'+p].email" placeholder="仅用于合寄"/></label><label>回信地址<n-input v-model:value="people['@'+p].return_address" placeholder="回信地址"/></label></div>
     <label>留言总件数<n-input-number v-model:value="draft.total_quantity" :min="1" :max="1000" placeholder="未说明可留空" @update:value="clear"/></label>
     <label>寄回要求与备注<n-input type="textarea" :rows="2" v-model:value="draft.return_request" placeholder="按留言填写"/></label>
     <small v-for="v in draft.warnings" :key="v">{{v}}</small>
    </template>
   </template>
   <template v-else-if="data">
    <small :title="data.letter_no">{{numberFor(data)}}</small>
    <div class="row"><h2>{{data.institution_name}}</h2><span class="spacer"/><span :class="['badge',status]">{{states[status]}}</span></div>
    <div class="stack block"><p>{{data.address||'地址待填写'}}　{{data.postal_code}}</p><p v-if="card">{{data.postcard_subject}}</p><StampText v-else :value="data.requested_postmark"/><p v-if="data.notes">{{data.notes}}</p><small v-if="data.sent_date">寄出于 {{data.sent_date}}　{{data.tracking_number}}</small><small v-if="data.returned_date">回收于 {{data.returned_date}}</small></div>
    <RecordDetails v-if="mode==='detail'" :row="data" :pool="bundle" @saved="reload"/>
    <SavedPlan v-if="!card&&!preview&&mode==='mail'" :row="data" :send-day="date"/>
    <EnvelopeCheck v-if="mode==='mail'&&!card&&bundle" :letters="[{...data,items:bundle.items}]"/>
    <template v-if="mode==='mail'||mode==='receive'"><label>登记日期<input type="date" :max="dateISO()" v-model="date"/></label>
     <label v-if="mode==='mail'">物流公司<n-select v-model:value="carrier" :options="carriers" @update:value="clear"/></label>
     <label v-if="mode==='mail'">寄出单号<n-input v-model:value="tracking" placeholder="平信可留空"/></label>
     <template v-else-if="units.length"><div class="row"><h3>已收 {{marked.length}} / {{units.length}}</h3><span class="spacer"/><button @click="marked=units.map(u=>u.id);clear()" class="linky">全选本包</button></div>
      <n-checkbox v-for="u in units" :key="u.id" :checked="marked.includes(u.id)" @update:checked="v=>{marked=v?[...marked,u.id]:marked.filter(k=>k!==u.id);clear()}">{{u.code}}</n-checkbox>
     </template>
    </template>
   </template>
   <n-alert v-if="error" type="warning">{{error}}</n-alert>
   <n-alert v-if="ask" type="info">请复核以上内容。{{mode==='create'?'确认后将创建待寄信件。':mode==='mail'?'只登记已寄出的信件，不会购买邮资。':marked.length===units.length?'确认后将结束核收。':'只核收已选物品，其余留待核对。'}}</n-alert>
  </div>
  <template #footer>
    <div class="actions"><n-button :disabled="busy" @click="ask?clear():drawer=false">{{ask?'返回核对':'取消'}}</n-button>
    <n-button v-if="mode!=='detail'" type="primary" @click="submit" :loading="busy" :disabled="loading">{{ask?'确认'+title:'核对信息'}}</n-button>
    <n-button v-else-if="status==='pending'&&can('send_parcels')" type="primary" @click="mode='mail'">登记寄出</n-button>
    <n-button v-else-if="!card&&status==='sent'&&can('receive_units')" type="primary" @click="mode='receive'">登记回收</n-button></div>
  </template>
 </n-drawer-content>
</n-drawer>
</template>
<style scoped>
.detail{padding-bottom:16px}.place,.block{border-radius:10px;padding:14px;background:var(--soft);text-align:left;border:1px solid var(--line)}
.finder{border:1px solid var(--line);padding:12px 14px;border-radius:10px}.finder summary{cursor:pointer;font-weight:550}.finder[open]>*+*{margin-top:10px}
.place{display:grid;gap:5px}.place.selected{border-color:var(--blue);background:var(--tint)}
input[type=date]{padding:10px;border:1px solid var(--line);border-radius:8px;background:var(--paper);color:var(--ink)}
</style>
