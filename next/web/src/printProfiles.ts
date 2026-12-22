import { ref, computed, watch } from 'vue'
import { user, preview } from './core'
import type { PrintMode } from './printText'

const labelPapers=['60x40','40x30','50x30','60x80','80x50','100x70','100x100','100x150','custom']
const envelopes:Record<string,string>={'176x125':'3 号 / B6','220x110':'5 号 / DL','230x120':'ZL','229x162':'C5','324x229':'C4','162x114':'C6'}
const media={
 address:['收件标签','回邮标签','信封'],qr:['求戳总包','单件'],checklist:['A4 纸','贴纸'],request:['A4 纸','贴纸'],cover:['贴纸']
}
export type Profile={paper:string;vertical:boolean;detail:boolean;customW:number;customH:number;x:number;y:number;font:number|null;dpi:number;zip:boolean;spacing:number;sender:boolean;showNo:boolean;original:boolean}
function preset(mode:PrintMode,sub:number):Profile{
 const env=mode==='address'&&sub===2
 const paper=env?'220x110':mode==='qr'?(sub===1?'40x30':'30x30'):mode==='request'?(sub===1?'100x70':'210x297'):mode==='checklist'?(sub===1?'80x50':'210x297'):'60x40'
 return {paper,vertical:paper==='210x297',detail:mode!=='cover',customW:env?220:80,customH:env?110:50,x:0,y:0,font:null,dpi:300,zip:true,spacing:0,sender:false,showNo:true,original:false}
}
function paperChoices(mode:PrintMode,sub:number){
 if(mode==='address'&&sub===2)return [...Object.keys(envelopes),'custom']
 if(mode==='qr')return ['30x30','40x40',...labelPapers]
 if(['request','checklist'].includes(mode)&&!sub)return ['210x297']
 return labelPapers
}
function sanitize(mode:PrintMode,sub:number,source:Partial<Profile>={}){
 const p=preset(mode,sub)
 const valid=(v:unknown,min:number,max:number):v is number=>typeof v==='number'&&Number.isFinite(v)&&v>=min&&v<=max
 if(paperChoices(mode,sub).includes(source.paper||''))p.paper=source.paper!
 for(const key of ['vertical','detail','zip','sender','showNo','original'] as const)if(typeof source[key]==='boolean')p[key]=source[key]
 if(p.paper==='210x297')p.vertical=true
 for(const k of ['x','y'] as const)if(valid(source[k],-20,20))p[k]=source[k]!
 if(valid(source.font,7,22))p.font=source.font
 if([0,1,2].includes(source.spacing!))p.spacing=source.spacing!
 if(source.dpi===203)p.dpi=203
 if(valid(source.customW,20,350))p.customW=source.customW
 if(valid(source.customH,20,350))p.customH=source.customH
 return p
}

// 设备的纸张及偏移量与打印机有关。只在当前浏览器分账号保存白名单选项。
export function usePrintProfiles(batch:Readonly<{value:boolean}>){
 const storage='postmark.print.v2.'+(preview?'preview.':'')+encodeURIComponent(user.value?.username||'')
 const prefs=ref<{remember:boolean;start:PrintMode;tabs:Record<string,number>;saved:Record<string,Profile>}>({remember:true,start:'address',tabs:{},saved:{}})
 const failed=ref(false)
 try{
  const raw=JSON.parse(localStorage.getItem(storage)||'{}')
  if(raw.remember===false)prefs.value.remember=false
  if(typeof raw.start==='string'&&Object.hasOwn(media,raw.start))prefs.value.start=raw.start
  for(const name of Object.keys(media) as PrintMode[]){
   for(const prefix of ['','batch-']){
    const tag=prefix+name
    for(let i=0;i<media[name].length;i++){
     if(i===raw.tabs?.[tag])prefs.value.tabs[tag]=i
     const key=tag+i
     if(raw.saved?.[key])prefs.value.saved[key]=sanitize(name,i,raw.saved[key])
    }
   }
  }
 }catch{failed.value=true}
 const mode=ref<PrintMode>('address'),sub=ref(0),profile=ref(preset('address',0))
 const tag=computed(()=>(batch.value?'batch-':'')+mode.value)
 const papers=computed(()=>paperChoices(mode.value,sub.value).map(value=>{
  const prefix=envelopes[value]?envelopes[value]+' · ':''
  return {value,label:value==='custom'?'自定义尺寸':prefix+value.replace('x',' × ')+' mm'}
 }))
 const mediaOptions=computed(()=>batch.value?(mode.value==='qr'?['寄回总包']:['收件标签','回邮标签','信封']):media[mode.value])
 function setMode(next:PrintMode,index?:number){
  mode.value=next
  const n=index??(prefs.value.remember?prefs.value.tabs[tag.value]:0)
  sub.value=mediaOptions.value[n]?n:0
  profile.value=sanitize(next,sub.value,prefs.value.remember?prefs.value.saved[tag.value+sub.value]:{})
 }
 function setPaper(value:string){
  profile.value.paper=value
  const [w,h]=value.split('x').map(Number)
  if(w&&h)profile.value.vertical=h>w
 }
 function restore(){profile.value=preset(mode.value,sub.value)}
 watch(profile,()=>{
  if(prefs.value.remember){
   prefs.value.tabs[tag.value]=sub.value
   prefs.value.saved[tag.value+sub.value]=sanitize(mode.value,sub.value,profile.value)
  }
 },{deep:true})
 watch(()=>prefs.value.remember,on=>{
  if(!on){prefs.value.tabs={};prefs.value.saved={}}
  else profile.value={...profile.value}
 })
 watch(prefs,()=>{try{localStorage.setItem(storage,JSON.stringify(prefs.value));failed.value=false}catch{failed.value=true}},{deep:true})
 return {mode,sub,profile,mediaOptions,papers,setMode,setPaper,restore,prefs,failed}
}
