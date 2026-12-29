import {api,preview} from './core'

// 生成和验证二维码共用服务端核准的站点来源。读取失败时不猜测地址。
export async function publishedOrigin(){
 if(preview)return location.origin==='null'?'https://example.test':location.origin
 const data=await api<{url:string}>('home-screen')
 if(!data.url)throw Error('请在站点设置中核对访问地址。')
 const url=new URL(data.url,location.origin)
 if(!['http:','https:'].includes(url.protocol)||url.username||url.password||url.pathname!=='/')
  throw Error('站点地址无效，请联系管理员。')
 return url.origin
}
export async function trustedParcel(value:string){
 const link=new URL(value)
 if(!['http:','https:'].includes(link.protocol)||link.username||link.password||link.pathname!=='/parcel'||
  link.searchParams.getAll('token').length!==1||!/^[a-f0-9]{32}$/.test(link.searchParams.get('token')||'')||
  (link.origin!==location.origin&&link.origin!==await publishedOrigin()))
   throw Error('请使用本站求戳信二维码。')
 return link
}
