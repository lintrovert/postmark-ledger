import { ref } from 'vue'
import { api, preview, user } from './core'

export function displayVersion(value?:string){return value?'V.'+value:''}
export type Entry={
  version:string;channel?:'release'|'beta';published?:number;notes:string;bytes?:number;sha256?:string
}
export type News={current:Entry;available?:Entry;monitor?:boolean}
export type UpdateState=News&{
  app:string;domain:string;edition:'community'|'private';accept_push:boolean;push_url:string;
  paired:boolean;paired_at?:number;paired_site?:string;paired_channel?:'release'|'beta';pair_problem?:string
  source:string;ready:boolean;platform:string;demo:boolean;policy:'manual'|'notify'|'auto';channel:'release'|'beta'
  checking:boolean;installing:boolean;deferred:boolean;last_check?:number;result?:string;changed?:number;problem?:string
}
export const news=ref<News>()
let generation=0
export function resetNews(){generation++;news.value=undefined}
export async function refreshNews(){
  const account=user.value
  if(!account||preview||account.read_only_demo)return
  const query=++generation
  try{
    const data=await api<News>('changelog')
    if(user.value===account&&query===generation)news.value=data
  }catch{/* 更新信息不可用时不打断工作空间。 */}
}
export function displayTime(value?:number){
  if(!value)return '尚未检查'
  return new Date(value*1000).toLocaleString(document.documentElement.lang,{dateStyle:'medium',timeStyle:'short'})
}
