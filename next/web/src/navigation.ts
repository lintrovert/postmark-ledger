import { UserRound, ShieldCheck, Mail, Monitor, MapPin, Cpu, UsersRound,SlidersHorizontal,Globe,Truck,BookOpenCheck,ScrollText,CloudDownload,Database } from '@lucide/vue'
import { computed } from 'vue'
import { page,section,admin,can } from './core'

export const inSettings=computed(()=>page.value==='account'||(page.value==='admin'&&admin.value))
export const navItems=computed(()=>page.value==='admin'&&admin.value?[
  ['site','站点与页脚',Globe],['users','用户与权限',UsersRound],['ai','AI 模型',Cpu],['tracking','物流服务',Truck],['review','邮戳审核',BookOpenCheck],['database','数据库',Database],['updates','系统更新',CloudDownload],['audit','操作日志',ScrollText]
] as const:([
  ['profile','个人资料',UserRound],['address','回邮地址',MapPin],['security','登录与安全',ShieldCheck],['email','邮箱验证',Mail],['theme','外观与语言',Monitor],['templates','邮件模板',SlidersHorizontal]
] as const).filter(([key])=>(key!=='address'||can('address'))&&(key!=='templates'||can('notifications'))))
export const activeSettings=computed(()=>navItems.value.find(a=>a[0]===section.value)||navItems.value[0])
