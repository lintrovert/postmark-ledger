<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { NAlert, NButton, NInput, NPopconfirm } from 'naive-ui'
import { CheckCircle2, Mail, MapPin, Package, Send, Stamp } from '@lucide/vue'
import { api, preview, siteName } from './core'

type Piece={
  code:string,display_code:string,stamp_name:string,stamp_number?:string,carrier:string,
  mailing_mode?:string,received_date?:string,delivered_date?:string,dispatch_date?:string,
  recipient_status?:string,origin_sent_date?:string,returned_date?:string
}
type PublicData={
  letter_no?:string,postcard_subject?:string,sent_date?:string,delivered_date?:string,visitor_message?:string,return_address?:string,
  letter?:{letter_no:string,requested_postmark:string,address?:string,institution_name:string,sent_date?:string,returned_date?:string,sender_id:string,participant_mode:boolean},
  contact?:Record<string,string>,package?:boolean,items?:Piece[],batch?:{batch_no:string,status:string,sent_date?:string,delivered_date?:string},owner?:string
}
const path=location.pathname.replace(/\/$/,'')
const postcard=path==='/confirm',parcel=path==='/parcel',returning=path==='/return-parcel'
const params=new URLSearchParams(location.search),token=params.get('token')||'',tenant=params.get('tenant')||''
const query=new URLSearchParams({token})
if(tenant)query.set('tenant',tenant)
if(parcel&&params.get('unit')==='1')query.set('unit','1')
const endpoint=(postcard?'letter-public':parcel?'postmark-public':'return-public')+'?'+query
const info=ref<PublicData>(),message=ref(''),busy=ref(false),saving=ref(false),error=ref(''),feedback=ref(''),signed=ref(false)
const letter=computed(()=>info.value?.letter)
const batch=computed(()=>info.value?.batch)
const single=computed(()=>info.value?.package===false)
const title=computed(()=>postcard?info.value?.postcard_subject||'明信片签收':returning?'寄回总包':single.value?'单件求戳信息':'求戳信总包')
const recordNo=computed(()=>info.value?.letter_no||letter.value?.letter_no||batch.value?.batch_no)
const sent=computed(()=>info.value?.sent_date||letter.value?.sent_date||batch.value?.sent_date)
const delivered=computed(()=>info.value?.delivered_date||batch.value?.delivered_date||(single.value?info.value?.items?.[0]?.delivered_date:undefined))
const mayReceive=computed(()=>{
  if(delivered.value||signed.value||!sent.value)return false
  if(returning)return true
  if(!single.value||!letter.value?.participant_mode)return false
  const unit=info.value?.items?.[0]
  return !!unit&&(unit.mailing_mode==='direct'||!!unit.dispatch_date)
})
const contacts=computed(()=>[['wechat','微信号'],['phone','手机号'],['address','联系地址']].filter(([key])=>info.value?.contact?.[key]))
const items=computed(()=>info.value?.items||[])
async function read(){
  error.value=''
  if(!(postcard||parcel||returning)||!/^[0-9a-f]{32}$/.test(token)||tenant&&tenant!=='root'&&!/^[0-9a-f]{32}$/.test(tenant)
    ||['tenant','unit','token'].some(k=>params.getAll(k).length>1)){error.value='二维码不完整，请扫描原标签。';return}
  if(preview){error.value='请在运行中的求戳信服务里打开扫码链接。';return}
  busy.value=true
  try{info.value=await api<PublicData>(endpoint)}catch(e){error.value=(e as Error).message}finally{busy.value=false}
}
async function submit(receive=false){
  if(!info.value||saving.value||receive&&!mayReceive.value)return
  saving.value=true;error.value='';feedback.value=''
  try{
    if(receive){
      const result=await api('participant-receive',{owner:info.value.owner||letter.value?.sender_id,token,batch:returning,confirmed:true,
        ...(batch.value?{expected_batch_no:batch.value.batch_no}:{})})
      signed.value=true
      feedback.value=result.message
      await read()
    }else if(postcard){
      if(!sent.value||delivered.value)return
      info.value=await api<PublicData>(endpoint,{message:message.value.trim()})
      message.value=''
    }else if(parcel&&message.value.trim()){
      const result=await api(endpoint,{message:message.value.trim()})
      feedback.value=result.message
      message.value=''
    }
  }catch(e){error.value=(e as Error).message}
  finally{saving.value=false}
}
watch([title,siteName],()=>{document.title=title.value+' · '+siteName.value},{immediate:true})
onMounted(()=>{
 void read()
 if(!preview)void api('site').then(r=>{if(r.site_name)siteName.value=r.site_name}).catch(()=>{})
})
</script>

<template>
<div class="receipt">
  <header class="receipt-head"><span class="brandmark"><Stamp/></span><b>{{siteName}}</b></header>
  <article class="panel stack">
    <header class="row">
      <div class="sym"><Mail v-if="postcard"/><Package v-else/></div>
      <div><h1>{{title}}</h1><small>{{recordNo}}</small></div>
    </header>
    <p class="muted" v-if="busy">正在读取…</p>
    <template v-if="info">
      <div v-if="delivered" class="accepted row"><CheckCircle2/>已于 {{delivered}} 签收</div>
      <div v-else-if="!sent" class="notice">尚未登记寄出。</div>
      <template v-if="postcard">
        <p v-if="sent" class="muted">{{sent}} 寄出</p>
        <p v-if="info.visitor_message" class="message">{{info.visitor_message}}</p>
        <div v-if="info.return_address" class="stack"><h3 class="row"><MapPin/>回邮地址</h3><p class="message">{{info.return_address}}</p></div>
      </template>
      <template v-else>
        <dl>
          <template v-if="letter">
            <dt>所求邮戳</dt><dd>{{letter.requested_postmark||'未填写'}}</dd>
            <dt>求戳机构</dt><dd>{{letter.institution_name}}</dd>
            <template v-if="letter.address"><dt>机构地址</dt><dd>{{letter.address}}</dd></template>
          </template>
          <template v-if="sent"><dt>寄出日期</dt><dd>{{sent}}</dd></template>
          <template v-if="letter?.returned_date"><dt>回收日期</dt><dd>{{letter.returned_date}}</dd></template>
          <template v-for="[key,label] in contacts" :key="key"><dt>{{label}}</dt><dd>{{info.contact?.[key]}}</dd></template>
        </dl>
        <section v-if="items.length">
          <h2>实物明细 · {{items.length}} 件</h2>
          <div class="items">
            <div class="piece" v-for="u in items" :key="u.code">
              <strong>{{u.stamp_name||letter?.requested_postmark}} {{u.stamp_number}} · {{u.carrier}}</strong>
              <small>{{u.display_code}} {{u.mailing_mode==='direct'?' · 实寄':''}}</small>
              <small v-if="u.recipient_status==='received'||u.delivered_date">已签收 {{u.delivered_date}}</small>
              <small v-else-if="u.dispatch_date">已于 {{u.dispatch_date}} 寄回</small>
              <small v-else-if="u.received_date">已于 {{u.received_date}} 核收</small>
            </div>
          </div>
        </section>
        <div v-if="mayReceive" class="stack">
          <p class="muted">需使用参与合寄时已验证邮箱的账号。可先在新窗口<a href="/#mine" target="_blank" rel="noopener noreferrer">登录</a>，再回到这里签收。</p>
          <n-popconfirm @positive-click="submit(true)">
            <template #trigger><n-button type="primary" :loading="saving">{{returning?'整包签收':'单件签收'}}</n-button></template>
            已核对实物，确认收到全部 {{items.length}} 件？
          </n-popconfirm>
        </div>
      </template>
      <section v-if="parcel||postcard&&sent&&!delivered" class="stack">
        <label>{{postcard?'签收留言（可选，持码人可见）':'给寄出者留言'}}
          <n-input type="textarea" v-model:value="message" :disabled="saving" :maxlength="postcard?2000:1000" show-count :autosize="{minRows:3,maxRows:6}" placeholder="请勿填写个人敏感信息"/>
        </label>
        <n-popconfirm v-if="postcard" @positive-click="submit()">
          <template #trigger><n-button type="primary" :loading="saving">确认收到明信片</n-button></template>确认已收到这张明信片？提交后留言不可修改。
        </n-popconfirm>
        <n-button v-else :disabled="!message.trim()" :loading="saving" @click="submit()"><template #icon><Send/></template>提交留言</n-button>
      </section>
    </template>
    <n-alert v-if="feedback" type="success">{{feedback}}</n-alert>
    <n-alert v-if="error" type="error">{{error}}</n-alert>
    <n-button v-if="error&&!info&&!preview" :loading="busy" @click="read">重新读取</n-button>
  </article>
</div>
</template>

<style scoped>
.receipt{width:min(570px,calc(100% - 32px));margin:0 auto;padding:28px 0 56px;overflow-wrap:anywhere}
.receipt-head{display:flex;align-items:center;gap:10px;font-size:18px;margin:0 0 22px 3px}
.receipt article{padding:28px;gap:22px}.receipt h1{font-size:22px}.receipt .sym{color:var(--blue);background:var(--tint)}
.receipt dl{display:grid;grid-template-columns:auto minmax(0,1fr);gap:12px 22px;margin:0}.receipt dt{color:var(--muted)}.receipt dd{margin:0}
.receipt .accepted{color:#197355;background:#e2f5ed;padding:12px 16px;border-radius:9px}
.receipt .items{margin-top:8px;max-height:46dvh;overflow:auto}.receipt .piece{display:grid;gap:4px;padding:13px 0;border-top:1px solid var(--line)}
.receipt .message{white-space:pre-wrap;line-height:1.75}.receipt a{font-weight:600;margin:0 3px}
@media(max-width:580px){.receipt{padding-top:16px}.receipt-head{margin-bottom:16px}.receipt article{padding:19px;gap:18px}.receipt h1{font-size:19px}}
</style>
