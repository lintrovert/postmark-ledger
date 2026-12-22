export const categories = [
  {kind:'daily',label:'普通日戳',tag:'普通'},
  {kind:'scenic',label:'风景日戳',tag:'风景'},
  {kind:'culture',label:'文化日戳',tag:'文化'}
] as const
export type Kind = typeof categories[number]['kind']
const other=/纪念(?:邮政|邮|日)?戳|(?:宣传|临时|纪特|特种|首日|销票)(?:邮政|邮|日)?戳|机戳|纪戳/
export function readStamp(value=''){
  const set=new Set<Kind>()
  const name=value.replace(/(^|[（(+＋/、]\s*)(普通|风景|文化)(?=\s*[+＋/、]|$|[)）])/g,word=>word+'日戳')
    .replace(/(?:纪念|宣传|临时|纪特|特种|首日|销票)(?:邮政|邮|日)?戳|(?:风景|文化|普通)(?:邮政|邮)?日?戳|景戳|邮政日戳|日戳/g,word=>{
      if(other.test(word))return word
      set.add(word.startsWith('文化')?'culture':word.startsWith('风景')||word==='景戳'?'scenic':'daily')
      return ''
    })
    .replace(/[（(][\s、+＋/，,]*[)）]/g,'').replace(/^[、+＋/，,\s]+|[、+＋/，,\s]+$/g,'').trim()
  return {name,kinds:categories.filter(c=>set.has(c.kind)).map(c=>c.kind),other:other.test(value)}
}
export function writeStamp(name:string,kinds:Kind[]){
  const text=categories.filter(c=>kinds.includes(c.kind)).map(c=>c.label).join('＋')
  return name&&text?name+'（'+text+'）':name||text
}
export function fromAtlas(name:string,kind:string){
  const kinds=readStamp(kind).kinds
  return kinds.length?writeStamp(readStamp(name).name,kinds):name||kind
}
export function stampSummary(s:string){
  const rows=s.split('、').filter(Boolean).map(readStamp)
  const tags=categories.filter(c=>rows.some(r=>r.kinds.includes(c.kind)))
  const names=[...new Set(rows.map(r=>r.name).filter(Boolean))]
  return {tags,name:names.join('、')||(!tags.length?s:'')}
}
