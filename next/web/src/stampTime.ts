type Period={valid_from?:string;valid_until?:string;period_review?:boolean;expired?:boolean;upcoming?:boolean}
function dayInChina(){
 return new Date(Date.now()+8*3600000).toISOString().slice(0,10)
}
function status(s:Period){
 if(s.period_review||s.valid_from&&s.valid_until&&s.valid_from>s.valid_until)return 'review'
 const today=dayInChina()
 if(s.expired||s.valid_until&&s.valid_until<today)return 'expired'
 if(s.valid_from?s.valid_from>today:s.upcoming)return 'upcoming'
 return 'available'
}
export const canRequestStamp=(s:Period)=>status(s)==='available'
export function stampTime(s:Period){
 const state=status(s)
 if(state==='review')return '使用期限待核对'
 const prefix=state==='expired'?'已过期 · ':state==='upcoming'?'未启用 · ':''
 if(s.valid_from&&s.valid_until)return prefix+(s.valid_from===s.valid_until?'仅 '+s.valid_from:s.valid_from+' 至 '+s.valid_until)
 if(s.valid_until)return prefix+'有效至 '+s.valid_until
 if(s.valid_from)return prefix+s.valid_from+' 起，未见截止日'
 return '未查到明确期限'
}
