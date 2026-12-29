import { readStamp,writeStamp } from './stampKinds'

export type PrintItem={name:string;stamp_name:string;quantity:number;mailing_mode?:string}
export type PrintCard={
  id:number;letter_no:string;record_no?:string;institution_name:string;recipient_name?:string
  postal_code?:string;address:string;return_address?:string;requested_postmark?:string;postmark_date?:string;record_kind?:string
  items?:PrintItem[];unit?:boolean;return_batch?:boolean;public_token?:string;tenant_id?:string;qr?:string
}
export type PrintMode='address'|'qr'|'checklist'|'request'|'cover'

export function qrType(c:PrintCard){
  if(c.return_batch)return '寄回总包'
  if(c.unit)return '单件'
  if(c.record_kind==='postcard')return '明信片'
  return '求戳总包'
}
export function numberFor(c:Pick<PrintCard,'letter_no'|'record_no'|'id'|'unit'|'record_kind'|'return_batch'>){
  if(c.unit)return 'U-'+String(c.id).padStart(6,'0')
  const prefix=c.return_batch?'RT':c.record_kind==='postcard'?'PC':'PM'
  return prefix+'-'+String(c.id).padStart(6,'0')
}
export function unitFor(name:string){
  if(/信封|实寄封|信件/.test(name))return '封'
  if(/邮票/.test(name))return '枚'
  if(/明信片|卡|片|纸/.test(name))return '张'
  return '件'
}
export function stampLabel(value:string):string{
  if(value.includes('／'))return value.split('／').map(stampLabel).join('／')
  const p=readStamp(value)
  return p.kinds.length&&!p.other?writeStamp(p.name,p.kinds):value.trim()
}
export function requestFacts(c:PrintCard){
  const groups=new Map<string,PrintItem>()
  const supplies=new Map<string,number>()
  for(const item of c.items||[]){
    const stamp=stampLabel(item.stamp_name)
    const key=JSON.stringify([item.name,stamp,item.mailing_mode])
    const prev=groups.get(key)
    if(prev)prev.quantity+=item.quantity
    else groups.set(key,{...item,stamp_name:stamp})
    supplies.set(item.name,(supplies.get(item.name)||0)+item.quantity)
  }
  const lines=[...groups.values()].map(item=>{
    const count=item.name+' '+item.quantity+' '+unitFor(item.name)
    const together=item.stamp_name.includes('／')||readStamp(item.stamp_name).kinds.length>1
    return {count,stamp:item.stamp_name,direct:item.mailing_mode==='direct',together}
  })
  const total=lines.length?[...groups.values()].reduce((v,i)=>v+i.quantity,0):0
  const stamps=lines.length?lines.filter(l=>l.stamp!=='备用（不盖戳）').map(l=>l.stamp):(c.requested_postmark||'').split('、').filter(Boolean).map(stampLabel)
  const summary=[...new Set(stamps)].join('、')
  const contents=[...supplies].map(([name,n])=>name+' '+n+' '+unitFor(name)).join('、')
  const date=c.postmark_date||''
  const direct=lines.some(l=>l.direct)
  const enclosed=lines.some(l=>!l.direct)
  const instruction=direct?(enclosed?'请将标注实寄的物品分别寄出，其余盖好后寄回。':'盖好后请按所附地址分别实寄。'):'盖好后烦请寄回。'
  const simpleInstruction=direct&&enclosed?'请将实寄件按所附地址寄出，其余盖好后寄回。':instruction
  return {lines,total,summary,contents,date,instruction,simpleInstruction}
}

export const greeting={
  full:'您好！我是一名集邮爱好者，因不便亲自前往，特来信向贵局求戳。烦请您在工作之便，按下方说明加盖邮戳。感谢您的帮助！',
  short:'您好！烦请按以下要求加盖邮戳，感谢您的帮助！',
  closing:'祝您工作顺利，万事顺遂！'
}
