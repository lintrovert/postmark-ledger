import {uiText,productName} from './locale'
import { ref, computed, reactive } from 'vue'
// 沿用改名前保存在浏览器里的打印、提醒和已读设置。
try{for(const old of Object.keys(localStorage).filter(k=>/^postmark[._-]/.test(k))){
  const name=old.replace('postmark','postrace'),value=localStorage.getItem(old)
  if(value!==null&&localStorage.getItem(name)===null)localStorage.setItem(name,value)
  localStorage.removeItem(old)
}}catch{}

export const preview=import.meta.env.MODE==='prototype'
// 站长自定义的名称原样显示，默认名称随界面语言变化。
const savedName=ref('邮迹')
export const siteName=computed({get:()=>savedName.value==='邮迹'?productName.value:savedName.value,set:(name:string)=>{savedName.value=name}})
export type Session={site_name?:string,username:string,display_name?:string,is_admin:boolean,email?:string,permissions?:Record<string,boolean>,demo?:boolean,theme?:string,language?:string,read_only_demo?:boolean}
export type RecordRow={items?:import('./printText').PrintItem[],id:number,letter_no:string,institution_name:string,address:string,requested_postmark:string,
  unit_count:number,status:string,sent_date?:string,returned_date?:string,created_at?:string,public_token?:string,
  postal_code?:string,tracking_number?:string,notes?:string,revision:number,record_kind?:string,postcard_subject?:string,missing_count?:number}
export type Item={participant:string,name:string,stamp_name:string,quantity:number|null}
export type StampTarget={stamp_name?:string;stamp_kind?:string;landmark?:string;office_area?:string}
export type Draft=StampTarget&{stamp_count?:number;office_hint?:string,region:string,keyword:string,nearby:boolean,items:Item[],return_request:string,total_quantity:number|null,warnings:string[]}
export type StampLead={office_name:string;reason:string;source:{index:number;title:string;url:string}}
export type PostalPolicy={status:'accepted'|'onsite'|'suspended'|'review'|'unknown';arrive_by?:string;send_by?:string;hours?:string;source_url?:string;address_review?:boolean;address?:string;postal_code?:string;address_conflict?:boolean}
export type Office={period_review?:boolean;mail?:PostalPolicy;valid_from?:string;valid_until?:string;id?:string|number;edited?:boolean;source_index?:number;institution_name:string,address:string,postal_code:string,region?:string,source?:string,detail?:string,distance_m?:number}
export type OfficeQuery={office:string;location_type?:string;region?:string;office_id?:string;refresh?:boolean;local_only?:boolean}
export type StampAtOffice={mail?:PostalPolicy;valid_from?:string;upcoming?:boolean;period_review?:boolean;period_source?:StampLead['source'];stamp_name:string;stamp_kind:string;stamp_no?:string;source:string;link?:StampLead['source'];valid_until?:string;expired?:boolean}
export type StampLocation={region:string;location_type:string;location_name:string;venue_name?:string;venue_type?:string;location_detail?:string;access_note?:string;holding_status:string;mail_office_name?:string;mail_office?:Office;stamp:StampAtOffice}
export type OfficeInventory={locations?:StampLocation[];reusable?:boolean;motifs?:{names:string;source:StampLead['source']}[];unconfirmed_titles?:string[];related?:StampLead['source'][];query:OfficeQuery;office?:Office;choices?:Office[];stamps:StampAtOffice[];search_status:string;note?:string}
export type Intent='office_stamps'|'create'|'check'|'mail'|'receive'|'stamp'|'unknown'
export interface Reply {locations?:StampLocation[];office_stamps?:OfficeInventory;leads?:StampLead[];search_status?:string;intent:Intent,reply:string,mode?:string,mock?:boolean,sources?:{index?:number,title:string,url:string}[],draft?:Draft,letters?:RecordRow[],warnings?:string[],changes?:string[],
  candidates?:Office[],guide?:StampTarget&{office_name?:string;keyword:string,region:string,query:string,search_url:string}}
export const dateISO=(days=0)=>{
  const date=new Date()
  date.setDate(date.getDate()+days)
  return [date.getFullYear(),('0'+(date.getMonth()+1)).slice(-2),('0'+date.getDate()).slice(-2)].join('-')
}
export const demoSession=(admin=true):Session=>({username:admin?'admin':'member',display_name:admin?'林川':'陈禾',is_admin:admin,demo:true})
export const user=ref<Session|null>(preview?demoSession():null)
export const can=(right:string)=>!!user.value?.is_admin || user.value?.permissions?.[right]===true || preview
export const admin=computed(()=>!!user.value?.is_admin)
const previousRoutes:Record<string,string>={letters:'home',postcards:'postcards',account:'account',platform:'admin/users',shipments:'print','stamp-atlas':'atlas/library','address-book':'offices',received:'gallery',dispatch:'dispatch','my-pool':'mine',workdesk:'home',notifications:'account/templates'}
const priorPath=location.pathname.split('/').filter(Boolean).at(-1)||''
const priorSection=new URLSearchParams(location.search).get('section')
const oldBatch=priorPath==='shipments'?new URLSearchParams(location.search).get('batch'):''
const initial=oldBatch&&/^[1-9]\d*$/.test(oldBatch)?'print/batch-'+oldBatch:priorPath==='account'&&priorSection?(['ai','tracking','website'].includes(priorSection)?'admin/'+(priorSection==='website'?'site':priorSection):'account/'+priorSection):previousRoutes[priorPath]||'home'
export const route=ref(location.hash.slice(1)||initial)
export const page=computed(()=>route.value.split('/')[0]||'home')
export const section=computed(()=>route.value.split('/')[1]||'')
export function go(p:string) {
  if(p.startsWith('admin') && !admin.value) p='home'
  location.hash=p; route.value=p;window.scrollTo({top:0})
}
window.onhashchange=()=>{route.value=location.hash.slice(1)||'home'; window.scrollTo({top:0})}
export const toast=ref('')
let timer:number
export function flash(msg:string){toast.value=uiText(msg);clearTimeout(timer);timer=window.setTimeout(()=>toast.value='',3500)}
export async function api<T=any>(path:string,body?:unknown,method=body?'POST':'GET',signal?:AbortSignal):Promise<T>{
  if(preview) throw Error('原型仅使用本地示例数据。')
  const headers:Record<string,string>={}
  if(!(body instanceof FormData))headers['Content-Type']='application/json'
  const pin=sessionStorage.getItem('postrace-browser')
  if(pin&&path!=='auth')headers['X-Admin-Token']=pin
  const res=await fetch('/api/'+path,{method,signal,cache:'no-store',credentials:'same-origin',headers,
    body:body instanceof FormData?body:body?JSON.stringify(body):undefined})
  if(signal?.aborted)throw signal.reason
  if(res.status===401||path==='auth?action=logout'&&res.ok){user.value=null;sessionStorage.removeItem('postrace-browser')}
  const reply=await res.json()
  if(!res.ok)throw Error(uiText(reply.error||'操作未完成，请重试。'))
  if(path==='auth'&&reply.data?.browser_session)sessionStorage.setItem('postrace-browser',reply.data.browser_session)
  return reply.data
}
const examples=[
  ['胜利路邮政所','江西 · 南昌','滕王阁风景日戳','pending','4','江西省南昌市东湖区胜利路144号','330008'],
  ['西湖邮政支局','浙江 · 杭州','三潭印月风景日戳','sent','6','浙江省杭州市西湖区（模拟）'],
  ['鼓浪屿邮政支局','福建 · 厦门','日光岩风景戳','returned','3','福建省厦门市思明区（模拟）'],
  ['故宫邮局','北京 · 东城','故宫博物院','sent','2'],
  ['北湖邮政所','江西 · 南昌','普通日戳','sent','5','江西省南昌市东湖区叠山路395号','330006'],
  ['西安钟楼邮局','陕西 · 西安','钟楼纪念戳','pending','3'],
  ['黄鹤楼邮局','湖北 · 武汉','黄鹤楼风景戳','returned','8','湖北省武汉市武昌区（模拟）'],
  ['锦里邮局','四川 · 成都','锦里古街','pending','2']
]
export const records=ref<RecordRow[]>(preview?examples.map(([name,_,stamp,status,count,address,postal_code],i)=>({
 id:i+1,institution_name:name,address:address||'',requested_postmark:stamp,unit_count:+count,status,
 items:[{name:'明信片',stamp_name:stamp,quantity:+count,mailing_mode:'enclosed'}],
 letter_no:'PM-'+dateISO(-i*3).replaceAll('-','')+'-'+(128-i),postal_code,
 created_at:dateISO(-i*3), sent_date:status==='pending'?'':dateISO(-i*3),returned_date:status==='returned'?dateISO(-i):'',revision:1,record_kind:'postmark'
})):[])
export function region(r:RecordRow){
  return (preview?examples.find(a=>a[0]===r.institution_name)?.[1]:null)||r.address?.match(/^.*?[市州]/)?.[0]||''
}
export const states:Record<string,string>={pending:'待寄出',sent:'在途中',returned:'已回收',missing:'有缺件',delivered:'已签收'}
export const stats=reactive({total:0,pending:0,sent:0,returned:0})
let serial=0
export const refresh=async()=>{
  if(preview||!can('cards'))return
  const version=++serial,previous=user.value
  const list=await api('workspace')
  if(version!==serial||previous!==user.value)return
  records.value=list.rows||[]
  Object.assign(stats,list.counts)
}
export const counts=computed(()=>preview?{total:records.value.length,
  pending:records.value.filter(r=>r.status==='pending').length,
  sent:records.value.filter(r=>r.status==='sent').length,
  returned:records.value.filter(r=>r.status==='returned').length}:stats)
export const presets:Office[]=[
 {institution_name:'胜利路邮政所',address:'江西省南昌市东湖区胜利路144号',postal_code:'330008',source:'公开攻略 · 2026 年 8 月',detail:'有收集滕王阁风景日戳的记录，函寄前请核实。',distance_m:593},
 {institution_name:'象山北路邮政所',address:'江西省南昌市东湖区象山北路111号',postal_code:'330008',source:'高德 · 邮局名录',detail:'尚无匹配的风景戳记录',distance_m:1013},
 {institution_name:'北湖邮政所',address:'江西省南昌市东湖区叠山路395号',postal_code:'330006',source:'高德 · 邮局名录',detail:'尚无匹配的风景戳记录',distance_m:1159}
]
export const selected=ref<RecordRow>()
const draftIDs=new WeakMap<Draft,string>()
export function draftID(d:Draft){
 let id=draftIDs.get(d)
 if(!id){id=dateISO().replaceAll('-','')+Array.from(crypto.getRandomValues(new Uint8Array(10)),b=>b.toString(16).padStart(2,'0')).join('');draftIDs.set(d,id)}
 return id
}
export const mode=ref<'detail'|'mail'|'receive'|'create'>('detail')
export const drawer=ref(false)
export const draft=ref<Draft>()
export const choices=ref<Office[]>([])
export const lastRow=ref<RecordRow>()
export function show(r?:RecordRow,action:typeof mode.value='detail') {
  selected.value=r;mode.value=action;drawer.value=true
  if(r)lastRow.value=r
}
export const printAfterCreate=ref(false)
export const chosenDraftOffice=ref<Office>()
export const chosenStamps=ref<StampAtOffice[]>([])
export function create(d?:Draft,offices?:Office[],print=false,chosen?:Office,stamps:StampAtOffice[]=[]){
  chosenStamps.value=stamps
  chosenDraftOffice.value=chosen
  printAfterCreate.value=print
  draft.value=d||{keyword:'',region:'',nearby:false,total_quantity:null,warnings:[],return_request:'',items:[{name:'明信片',stamp_name:'',quantity:1,participant:'本人'}]}
  choices.value=offices||[];show(undefined,'create')
}
