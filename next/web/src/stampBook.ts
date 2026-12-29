import {ref,watch,computed} from 'vue'
import {api,user,can,preview,flash,type Office,type StampAtOffice} from './core'
export type Entry={
 online?:boolean;manual_state?:boolean
 type:'wish'|'note'|'branch'|'area'|'subject';region:string;office:string;stamp_name:string;stamp_kind:string;stamp_no:string
 state:string;valid_from:string;valid_until:string;source_url:string;note:string;remind_days:number
}
export type EntryRow={progress?:{state:string;letter_id:number;number:string};key:string;revision:number;updated:number;body:Entry}
export type Tab='list'|'alerts'|'import'|'stats'
export const entries=ref<EntryRow[]>([]),alerts=ref<{id:string;title:string;message:string}[]>([])
export const webAllowed=ref(false)
export const watchReports=ref<{key:string;body:{time:number;state:string;hits?:{url:string;title:string}[]}}[]>([])
export const opened=ref(false),tab=ref<Tab>('list'),unavailable=ref(false),bookError=ref('')
export const editor=ref<Entry>(),original=ref<EntryRow>()
export const eligible=computed(()=>!preview&&!!user.value&&!user.value.read_only_demo&&can('cards'))
let sequence=0
watch(()=>user.value?.username,()=>{sequence++;opened.value=false;entries.value=[];alerts.value=[];watchReports.value=[];webAllowed.value=false;editor.value=undefined;original.value=undefined})
export function fresh(type:Entry['type']='wish',patch:Partial<Entry>={}):Entry{
 return {type,region:'',office:'',stamp_name:'',stamp_kind:'',stamp_no:'',state:'wanted',valid_from:'',valid_until:'',source_url:'',note:'',remind_days:7,...patch}
}
export async function reloadBook(){
 const seq=++sequence
 if(!eligible.value)return
 try{
  const data=await api('stamp-book')
  if(seq!==sequence)return
  entries.value=data.records;alerts.value=data.alerts;watchReports.value=data.reports||[];webAllowed.value=!!data.online_allowed;unavailable.value=data.unavailable;bookError.value=''
 }catch(e){if(seq===sequence)bookError.value=(e as Error).message}
}
export function openBook(target:Tab='list'){
 tab.value=target;editor.value=undefined;original.value=undefined;opened.value=true
 void reloadBook()
}
export function editEntry(body:Entry,prior?:EntryRow){
 editor.value={...body};original.value=prior;opened.value=true
}
export function pinStamp(o:Partial<Office>,s?:Partial<StampAtOffice>){
 if(!eligible.value||!can('manage_records'))return
 const b=fresh(s?'wish':'branch',{region:o.region||'',office:o.institution_name||'',stamp_name:s?.stamp_name||'',stamp_kind:s?.stamp_kind||'',stamp_no:s?.stamp_no||'',source_url:s?.link?.url||'',valid_from:s?.valid_from||'',valid_until:s?.valid_until||''})
 const same=entries.value.find(r=>r.body.type===b.type&&r.body.region===b.region&&r.body.office===b.office&&r.body.stamp_name===b.stamp_name&&r.body.stamp_kind===b.stamp_kind&&r.body.stamp_no===b.stamp_no)
 tab.value='list'
 if(same)flash('已在收藏中，可修改进度或提醒')
 editEntry(same?.body||b,same)
}
export function duplicates(office:string,names:string[]){
 return entries.value.filter(({body:b})=>['wish','note'].includes(b.type)&&b.stamp_name&&(!b.office||b.office===office)&&names.some(x=>x.includes(b.stamp_name)&&(!b.stamp_kind||x.includes(b.stamp_kind))&&(!b.stamp_no||x.includes(b.stamp_no))))
}
