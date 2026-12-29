import type {PostalPolicy} from './core'
export type Period={mail?:PostalPolicy;valid_from?:string;valid_until?:string;period_review?:boolean;expired?:boolean;upcoming?:boolean}
export function dayInChina(){
 return new Date(Date.now()+8*3600000).toISOString().slice(0,10)
}
function status(s:Period){
 if(s.period_review||s.valid_from&&s.valid_until&&s.valid_from>s.valid_until)return 'review'
 const today=dayInChina()
 if(s.expired||s.valid_until&&s.valid_until<today)return 'expired'
 if(s.valid_from?s.valid_from>today:s.upcoming)return 'upcoming'
 return 'available'
}
export function canRequestStamp(s:Period,today=dayInChina()){
 const m=s.mail
 return status(s)==='available'&&m?.status!=='onsite'&&m?.status!=='suspended'&&(!m?.send_by||m.send_by>=today)&&(!m?.arrive_by||m.arrive_by>=today)
}
export function mailSummary(s:Period){
 const m=s.mail
 if(!m)return '函寄待核实'
 const label={accepted:'公告受理函寄',onsite:'仅现场',suspended:'暂停函寄',review:'函寄条件待核实',unknown:'函寄待核实'}[m.status]
 return [label,m.arrive_by&&m.arrive_by+' 寄达截止',m.send_by&&m.send_by+' 交寄截止',m.address_review&&'另核函寄地址',m.hours].filter(Boolean).join(' · ')
}
export function shiftDay(day:string,days:number){
 if(!/^\d{4}-\d\d-\d\d$/.test(day))return ''
 const ts=Date.parse(day+'T00:00:00Z')
 if(!Number.isFinite(ts))return ''
 return new Date(ts+86400000*days).toISOString().slice(0,10)
}
export function dispatchAdvice(stamps:Period[],day:string,transit:number,margin:number){
 const deadlines=stamps.flatMap(s=>[s.mail?.arrive_by?shiftDay(s.mail.arrive_by,-transit-margin):'',s.mail?.send_by||'']).filter(Boolean).sort()
 const unknown=stamps.some(s=>s.mail?.status!=='accepted'||s.mail.address_review)
 const date=deadlines[0]
 const arrival=shiftDay(day,transit)
 const closed=stamps.some(s=>!canRequestStamp(s)||s.mail?.send_by&&s.mail.send_by<day||s.mail?.arrive_by&&s.mail.arrive_by<day)
 const late=stamps.some(s=>s.mail?.arrive_by&&s.mail.arrive_by<arrival)
 const risk=!!date&&!!day&&day>date
 const clash=stamps.some(s=>s.valid_from&&stamps.some(t=>t.valid_until&&s.valid_from!>t.valid_until))
 let message=closed?'有邮戳当前不可函寄或已超期。':clash?'所选邮戳的使用日期没有交集。':late?'预计寄达晚于收件截止日，请提前交寄。':risk?'预计可寄达，预留时间不足。':date?'建议最晚 '+date+' 交寄。':'未见明确函寄截止日。'
 if(unknown)message+=' 请向网点核对函寄条件和地址。'
 return {arrival,date,closed,risk,late,clash,unknown,message}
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
