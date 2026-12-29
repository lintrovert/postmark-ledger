import type {PostalPolicy} from './core'
export type DeliveryPlan={planned_date:string;transit_days:number;margin_days:number;office_address:string;office_postal:string;mail_address:string;mail_postal:string;stamps:Period[]}
export type Period={stamp_name?:string;stamp_kind?:string;stamp_no?:string;mail?:PostalPolicy;valid_from?:string;valid_until?:string;period_review?:boolean;expired?:boolean;upcoming?:boolean}
export function dayInChina(){
 return new Date(Date.now()+8*3600000).toISOString().slice(0,10)
}
function status(s:Period,today=dayInChina()){
 if(s.period_review||s.valid_from&&s.valid_until&&s.valid_from>s.valid_until)return 'review'
 if(s.expired||s.valid_until&&s.valid_until<today)return 'expired'
 if(s.valid_from?s.valid_from>today:s.upcoming)return 'upcoming'
 return 'available'
}
export function canRequestStamp(s:Period,today=dayInChina()){
 const m=s.mail
 return status(s,today)==='available'&&m?.status!=='onsite'&&m?.status!=='suspended'&&(!m?.send_by||m.send_by>=today)&&(!m?.arrive_by||m.arrive_by>=today)
}
export function mailSummary(s:Period){
 const m=s.mail
 if(!m)return '函寄待核实'
 const label={accepted:'公告受理函寄',onsite:'仅现场',suspended:'暂停函寄',review:'函寄条件待核实',unknown:'函寄待核实'}[m.status]
 return [label,m.arrive_by&&m.arrive_by+' 寄达截止',m.send_by&&m.send_by+' 交寄截止',m.address_conflict?'函寄地址有分歧':m.address_review&&'另核函寄地址',m.hours].filter(Boolean).join(' · ')
}
export function shiftDay(day:string,days:number){
 if(!/^\d{4}-\d\d-\d\d$/.test(day))return ''
 const ts=Date.parse(day+'T00:00:00Z')
 if(!Number.isFinite(ts))return ''
 return new Date(ts+86400000*days).toISOString().slice(0,10)
}
export function dispatchAdvice(stamps:Period[],day:string,transit:number,margin:number,target='',today=dayInChina()){
 const deadlines:string[]=[]
 const arrival=shiftDay(day,transit)
 const starts=stamps.map(s=>s.valid_from||'').sort().at(-1)
 const ends=stamps.map(s=>s.valid_until||'').filter(Boolean).sort()[0]
 let closed=false,late=false,afterPeriod=false,estimated=false
 for(const s of stamps){
  const m=s.mail
  if(!canRequestStamp(s,today)||m?.send_by&&day>m.send_by||m?.arrive_by&&day>m.arrive_by)closed=true
  if(m?.send_by)deadlines.push(m.send_by)
  if(m?.arrive_by){
   deadlines.push(shiftDay(m.arrive_by,-transit-margin))
   if(arrival>m.arrive_by)late=true
  }
  if(s.valid_until){
   if(arrival>s.valid_until)afterPeriod=true
   if(!m?.arrive_by&&!m?.send_by){
    deadlines.push(shiftDay(s.valid_until,-transit-margin));estimated=true
    if(day>s.valid_until)closed=true
   }
  }
 }
 if(target)deadlines.push(shiftDay(target,-transit-margin))
 const date=deadlines.filter(Boolean).sort()[0]
 const unknown=stamps.some(s=>s.mail?.status!=='accepted'||s.mail?.address_review)
 const clash=!!(ends&&starts&&starts>ends||target&&(starts&&target<starts||ends&&target>ends))
 const afterTarget=!!target&&arrival>target
 const risk=closed||clash||late||afterPeriod||afterTarget||!!date&&day>date
 const message=closed?'交寄日已超出受理范围。':clash?'指定戳日或使用期限不相符。':late?'预计寄达晚于收件截止日。':afterTarget?'预计寄达晚于指定戳日。':afterPeriod?'预计寄达时戳期已过，请核对补盖条件。':risk?'预计可寄达，预留时间不足。':date?'建议最晚 '+date+' 交寄。':'未见明确函寄截止日。'
 return {arrival,date,risk,closed,late,clash,unknown,message,estimated,afterPeriod,afterTarget}
}
export function stampTime(s:Period){
 const state=status(s)
 if(state==='review')return '使用期限待核对'
 const prefix=state==='expired'?'已过期 · ':state==='upcoming'?'未启用 · ':''
 if(s.valid_from&&s.valid_until)return prefix+(s.valid_from===s.valid_until?'仅 '+s.valid_from:s.valid_from+' 至 '+s.valid_until)
 if(s.valid_until)return prefix+'有效至 '+s.valid_until
 if(s.valid_from)return prefix+s.valid_from+' 起，未见截止日'
 return '未查到明确期限'
}
