<script setup lang="ts">
import ReceiptFinder from './ReceiptFinder.vue'
import {trustedParcel} from './publishedOrigin'
import {numberFor} from './printText'
import {onBeforeUnmount,ref} from 'vue'
import {NButton,NInput,NCheckbox} from 'naive-ui'
import {Camera,ScanLine} from '@lucide/vue'
import {api,preview,dateISO,flash,refresh,can,records,show} from './core'
const text=ref(''),video=ref<HTMLVideoElement>(),camera=ref(false),working=ref(false),message=ref('')
const pool=ref<any>(),units=ref<any[]>([]),checked=ref<number[]>([]),day=ref(dateISO()),ask=ref(false)
let stream:MediaStream|undefined,timer:number|undefined,version=0
function stop(){version++;clearTimeout(timer);stream?.getTracks().forEach(t=>t.stop());stream=undefined;camera.value=false}
onBeforeUnmount(stop)
async function start(){
 const ticket=++version
 try{
   const [source,{default:decode}]=await Promise.all([navigator.mediaDevices.getUserMedia({video:{facingMode:'environment'}}),import('jsqr')])
   if(version!==ticket){source.getTracks().forEach(t=>t.stop());return}
   stream=source;camera.value=true
   const player=video.value!;player.srcObject=stream;await player.play()
   const canvas=document.createElement('canvas'),ctx=canvas.getContext('2d',{willReadFrequently:true})!
   let last=''
   const next=async()=>{
    if(!camera.value||ticket!==version)return
    canvas.width=player.videoWidth;canvas.height=player.videoHeight
    if(canvas.width&&canvas.height){
     ctx.drawImage(player,0,0)
     const img=ctx.getImageData(0,0,canvas.width,canvas.height)
     const value=decode(img.data,img.width,img.height)?.data||''
     if(value&&value!==last){last=value;text.value=value;await scan()}
    }
    if(camera.value&&ticket===version)timer=window.setTimeout(next,230)
   }
   void next()
 }catch{stop();message.value='相机不可用，请用扫码枪或手工输入。'}
}
async function scan(){
 if(working.value||!text.value.trim())return
 if(preview){show(records.value.find(r=>r.status==='sent'),'receive');return}
 working.value=true;message.value=''
 try{
  const v=text.value.trim(),params=new URLSearchParams()
  if(/^https?:/i.test(v)){
   const url=await trustedParcel(v)
   params.set('token',url.searchParams.get('token')!)
   if(!url.searchParams.has('unit'))params.set('package','1')
  }else params.set('code',v)
  const response=await api('unit-receive?'+params)
  if(pool.value && response.letter.id!==pool.value.letter.id && checked.value.length)throw Error('此件属于另一封信。请先核收或清空上封信的选择。')
  if(!response.letter.sent_date)throw Error('请先登记寄出。')
  if(response.letter.revision!==pool.value?.letter.revision||response.letter.id!==pool.value?.letter.id)checked.value=[]
  pool.value=response
  units.value=response.units.filter((u:any)=>u.origin_status!=='received'&&u.mailing_mode!=='direct')
  if(!params.has('package')){
    const unit=units.value.find(u=>u.public_token===params.get('token')||u.code===v)
    if(unit&&!checked.value.includes(unit.id))checked.value.push(unit.id)
    message.value=unit?'已勾选本件，请核对。':'该件已收或属于实寄件。'
  }else message.value='已打开总包，请勾选实际收到的物品。'
  text.value='';ask.value=false
 }catch(e){message.value=(e as Error).message}finally{working.value=false}
}
async function receive(){
 if(!checked.value.length||!pool.value)return
 if(!ask.value){stop();ask.value=true;return}
 working.value=true
 try{
   await api('unit-receive',{token:pool.value.letter.public_token,revision:pool.value.letter.revision,package:true,confirmed:true,unit_ids:checked.value,received_date:day.value,finish:units.value.length===checked.value.length})
   flash('核收成功');pool.value=null;checked.value=[];ask.value=false;message.value='';await refresh()
 }catch(e){message.value=(e as Error).message}finally{working.value=false}
}
</script>
<template>
<div class="panel stack scanner-panel" v-if="can('receive_units')">
 <h2>核收实物</h2>
 <form class="actions" @submit.prevent="scan"><n-input :style="{flex:'1 1 240px'}" v-model:value="text" placeholder="扫描二维码或输入完整编码" maxlength="500"/><n-button type="primary" :disabled="working||!text.trim()" attr-type="submit"><ScanLine/>查找</n-button><n-button @click="camera?stop():start()"><Camera/>{{camera?'停止':'打开相机'}}</n-button></form>
 <video v-show="camera" ref="video" playsinline muted/>
 <p role="status" v-if="message">{{message}}</p>
 <ReceiptFinder v-if="!camera&&!working&&!checked.length&&can('cards')"/>
 <template v-if="pool"><h3>{{pool.letter.institution_name}} · {{numberFor(pool.letter)}}</h3>
  <n-checkbox v-for="unit in units" :key="unit.id" :checked="checked.includes(unit.id)" @update:checked="v=>{checked=v?[...checked,unit.id]:checked.filter(id=>id!==unit.id);ask=false}">{{unit.code}}</n-checkbox>
  <div class="actions"><label>收回日期<input type="date" v-model="day" :max="dateISO()" @change="ask=false"/></label><span class="spacer"/>
    <n-button @click="pool=null;checked=[];ask=false" :disabled="working">清空选择</n-button>
    <n-button type="primary" @click="receive" :disabled="!checked.length||working">{{ask?'确认核收':'核对'}} {{checked.length}} 件</n-button>
  </div>
 </template>
</div>
</template>
<style scoped>.scanner-panel{padding:24px}.scanner-panel video{width:min(100%,600px);border-radius:12px;margin:auto}.scanner-panel input[type=date]{padding:8px;border:1px solid var(--line);border-radius:7px;background:var(--paper)}</style>
