import type {Scene} from './stampArt'

export type StampInput = {
  region?: string; address?: string; institution_name?: string; office_name?: string
  requested_postmark?: string; stamp_kind?: string; stamp_name?: string
  scope?: string; destination_scope?: string; record_kind?: string
  province?: string; city?: string; district?: string
}
export type Place = {
  province: string; city: string; county: string; code: string; name: string
  scene?: Scene; aliases: string[]; picture?: string
}
import {readStamp, type Kind} from './stampKinds'
export type Design = {place:Place;kind:Kind|'combined';caption:string;label:string}

// 以行政区和地标名匹配。城市第一条为只指定戳种、没有指定景物时使用的市区图案。
const atlas: [string,string,string,string,string,Scene,...string[]][] = [
  ['360100','江西省','南昌市','','滕王阁','tengwang','滕王阁景区','赣江滕王阁'],
  ['360121','江西省','南昌市','南昌县','凤凰沟','orchard','凤凰沟景区'],
  ['360123','江西省','南昌市','安义县','安义古村群','anyi','安义古村','罗田古村'],
  ['360124','江西省','南昌市','进贤县','军山湖','junshan'],
  ['360200','江西省','景德镇市','','御窑博物馆','kilns','御窑厂','御窑'],
  ['360483','江西省','九江市','庐山市','五老峰','wulao','庐山','庐山五老峰'],
  ['361130','江西省','上饶市','婺源县','篁岭晒秋','huangling','篁岭','婺源篁岭'],
  ['330100','浙江省','杭州市','','西湖','westlake','三潭印月','西湖三潭印月','杭州西湖','湖滨'],
  ['330127','浙江省','杭州市','淳安县','千岛湖','islands','千岛湖景区'],
  ['330122','浙江省','杭州市','桐庐县','瑶琳仙境','cave','瑶琳洞'],
  ['330182','浙江省','杭州市','建德市','新安江水电站','dam','新安江大坝'],
  ['330483','浙江省','嘉兴市','桐乡市','乌镇','wuzhen','乌镇西栅','西栅'],
  ['330600','浙江省','绍兴市','','八字桥','shaoxing','绍兴八字桥'],
  ['110100','北京市','北京市','','天坛','tiantan','祈年殿','天坛祈年殿'],
  ['110100','北京市','北京市','','故宫','palace','故宫博物院','午门','紫禁城'],
  ['120100','天津市','天津市','','天津之眼','wheel','永乐桥摩天轮','天津之眼摩天轮'],
  ['310100','上海市','上海市','','东方明珠','pearl','东方明珠广播电视塔','陆家嘴'],
  ['350200','福建省','厦门市','','鼓浪屿日光岩','gulangyu','日光岩','鼓浪屿'],
  ['420100','湖北省','武汉市','','黄鹤楼','crane'],
  ['440100','广东省','广州市','','广州塔','canton','小蛮腰'],
  ['440300','广东省','深圳市','','平安金融中心','shenzhen','平安大厦'],
  ['450300','广西壮族自治区','桂林市','','象鼻山','elephant','象山景区'],
  ['450321','广西壮族自治区','桂林市','阳朔县','漓江山水','yangshuo','漓江','兴坪','黄布倒影'],
  ['610100','陕西省','西安市','','西安钟楼','bell','钟楼'],
  ['510100','四川省','成都市','','锦里','jinli','锦里古街'],
  ['140728','山西省','晋中市','平遥县','平遥古城','pingyao','迎薰门','南门'],
  ['620982','甘肃省','酒泉市','敦煌市','月牙泉','crescent','鸣沙山','鸣沙山月牙泉'],
  ['370200','山东省','青岛市','','栈桥','pier','回澜阁','栈桥回澜阁'],
  ['540100','西藏自治区','拉萨市','','布达拉宫','potala'],
  ['130100','河北省','石家庄市','','河北博物院','museum','河北省博物馆'],
  ['130133','河北省','石家庄市','赵县','赵州桥','zhaozhou','安济桥'],
  ['140100','山西省','太原市','','双塔寺','twins','永祚寺','双塔凌霄'],
  ['150100','内蒙古自治区','呼和浩特市','','五塔寺','five','慈灯寺','金刚座舍利宝塔'],
  ['210100','辽宁省','沈阳市','','沈阳故宫','dazheng','大政殿'],
  ['220100','吉林省','长春市','','净月潭','moonlake','净月潭国家森林公园'],
  ['230100','黑龙江省','哈尔滨市','','圣索菲亚教堂','sofia','圣索菲亚大教堂','索菲亚教堂'],
  ['320100','江苏省','南京市','','南京长江大桥','nanjing','长江大桥'],
  ['320500','江苏省','苏州市','','枫桥寒山寺','hanshan','寒山寺','枫桥'],
  ['321000','江苏省','扬州市','','瘦西湖五亭桥','wuting','五亭桥','瘦西湖'],
  ['330200','浙江省','宁波市','','天一阁','tianyi','天一阁藏书楼'],
  ['340100','安徽省','合肥市','','包公园清风阁','qingfeng','包公园','清风阁'],
  ['350100','福建省','福州市','','三坊七巷','lanes'],
  ['361123','江西省','上饶市','玉山县','三清山巨蟒出山','sanqing','巨蟒出山','三清山'],
  ['370100','山东省','济南市','','趵突泉','spring','趵突泉公园'],
  ['410100','河南省','郑州市','','二七纪念塔','erqi','二七塔'],
  ['430100','湖南省','长沙市','','橘子洲','orange','橘子洲头'],
  ['450100','广西壮族自治区','南宁市','','南宁国际会展中心','hibiscus','国际会展中心'],
  ['460100','海南省','海口市','','骑楼老街','arcade','骑楼'],
  ['500100','重庆市','重庆市','','洪崖洞','hongya','洪崖洞吊脚楼'],
  ['520100','贵州省','贵阳市','','甲秀楼','jiaxiu'],
  ['530100','云南省','昆明市','','滇池','dianchi','滇池海埂','海埂大坝'],
  ['620100','甘肃省','兰州市','','中山桥','zhongshan','黄河铁桥','黄河第一桥'],
  ['630100','青海省','西宁市','','东关清真大寺','dongguan','东关大寺'],
  ['640100','宁夏回族自治区','银川市','','银川鼓楼','gulou','鼓楼','十字鼓楼'],
  ['650100','新疆维吾尔自治区','乌鲁木齐市','','新疆国际大巴扎','bazaar','国际大巴扎','大巴扎'],
]
export const places: Place[]=atlas.map(([code,province,city,county,name,scene,...aliases])=>({code,province,city,county,name,scene,aliases}))

// 本地已核实的地标图可扩展到任意市县。只读取构建目录中的静态图片。
const photos=import.meta.glob<string>('./landmarks/*.{png,webp,jpg,jpeg}',{eager:true,query:'?url',import:'default'})
for(const [path,picture] of Object.entries(photos)){
  const [code,province,city,area,name]=path.slice(path.lastIndexOf('/')+1).replace(/\.[^.]+$/,'').split('_')
  if(!/^\d{6}$/.test(code)||!province||!city||!area||!name)throw Error('地标文件名错误 '+path)
  const old=places.find(p=>p.code===code&&p.name===name)
  if(old) old.picture=picture
  else places.push({code,province,city,county:area==='市区'?'':area,name,picture,aliases:[]})
}

const compact=(s='')=>s.replace(/[\s·，,、/（）()「」《》]/gu,'').replace(/^(?:中国大陆|中华人民共和国|中国邮政(?:集团有限公司)?|中国)?(?:\d{6})?/u,'')
const short=(s:string)=>s.replace(/(?:壮族自治区|回族自治区|维吾尔自治区|自治区|特别行政区|省|市)$/u,'')
const road=/^(?:路|大街|街|巷|大道|道|胡同|弄|北路|南路|西路|东路|中路|一街|二街|新村|社区|小区)/
const hasAdminSuffix=/^[\p{Script=Han}]{1,10}(?:县|旗|自治县|市)(?!场|政|民|局|区|中心|府|委|政府)/u

function matchPlace(value:string,place:Place):boolean{
  let s=compact(value)
  if(!s)return false
  if(place.province!==place.city){
    for(const province of [place.province,short(place.province)]){
      if(s.startsWith(province)){s=s.slice(province.length);break}
    }
  }
  const city=short(place.city)
  const full=s.startsWith(place.city)
  const hasCity=full||s.startsWith(city)&&!road.test(s.slice(city.length))
  if(hasCity){
    const rest=s.slice((full?place.city:city).length)
    if(place.county){
      if(rest.startsWith(place.county))return true
      // 南昌县与南昌市只差一个行政后缀，县级名称必须完整匹配。
      return !full && s.startsWith(place.county)
    }
    if(/^(?:县|旗|自治县)/.test(rest))return false
    if(!/^[^县旗市]{1,9}区/u.test(rest)&&hasAdminSuffix.test(rest))return false
    return true
  }
  return !!place.county&&s.startsWith(place.county)
}

function choicesFor(row:StampInput):Place[]{
  const areaCode=[row.district,row.city].find(c=>c&&/^\d{6}$/.test(c))
  let matches:Place[]=[]
  if(areaCode){
    if(row.province && /^\d{6}$/.test(row.province) && areaCode.slice(0,2)!==row.province.slice(0,2))return []
    if(row.city && /^\d{6}$/.test(row.city) && areaCode.slice(0,4)!==row.city.slice(0,4))return []
    matches=places.filter(p=>p.code===areaCode)
    // 仅对市辖区沿用所属市，不为未收录的县、县级市等套用上级图。
    if(!matches.length){
      if(Number(areaCode.slice(-2))>20||Number(areaCode.slice(-2))===0)return []
      matches=places.filter(p=>p.code===areaCode.slice(0,4)+'00'&&!p.county)
      if(!matches.length)return []
    }
  }
  const structured=row.region||[...new Set([row.province,row.city,row.district].filter(v=>v&&!/^\d+$/.test(v)))].join('')
  const address=compact(row.address)
  const office=compact(row.institution_name||row.office_name)
  for(const [i,field] of [address,structured,office].entries()){
    if(!field)continue
    const candidates=places.filter(p=>matchPlace(field,p))
    if(!candidates.length){
      if(i!==2&&/^[\p{Script=Han}]{1,8}(?:省|市|县|自治区|自治州|旗)/u.test(field)&&!matches.some(m=>field===m.province))return []
      continue
    }
    if(matches.length){
      // 不将同名地标或街道跨城市匹配。父级信息可以确认县的归属，但不能取代县名。
      matches=matches.filter(m=>candidates.some(p=>p.city===m.city&&(!m.county||!p.county||p.county===m.county)))
      if(!matches.length)return []
      if(!matches.some(m=>m.county)&&candidates.some(p=>p.county)){
        matches=candidates.filter(p=>p.county&&matches.some(m=>m.city===p.city))
      }
    }else matches=candidates
  }
  const local=matches.filter(p=>p.county)
  return local.length?local:matches
}

export function stampFor(row:StampInput):Design|undefined{
  if(row.record_kind==='postcard'||row.scope==='international'||row.destination_scope==='international')return
  const text=row.requested_postmark||row.stamp_name||''
  const parsed=readStamp(row.stamp_kind||text)
  if(!parsed.kinds.length||parsed.other)return
  const kind=parsed.kinds.includes('scenic')?(parsed.kinds.includes('daily')?'combined':'scenic'):parsed.kinds.includes('culture')?'culture':'daily'
  const options=choicesFor(row)
  if(!options.length||new Set(options.map(p=>p.code)).size!==1)return
  const clean=compact(readStamp(text).name).replace(/^[的求盖]+|景区$|邮戳$/g,'')
  const explicit=options.filter(p=>[p.name,...p.aliases].some(a=>clean===a||clean===short(p.city)+a||clean===p.county+a))
  const place=explicit[0]||options[0]
  if(kind!=='daily'&&clean&&!explicit.length&&![short(place.city),place.city,place.county].includes(clean))return
  const caption=place.county||short(place.city)
  const label=kind==='daily'?caption+' · 普通日戳':[caption,place.name,kind==='combined'?'风景日戳＋普通日戳':kind==='scenic'?'风景日戳':'文化日戳'].join(' · ')
  return {place,kind,caption,label}
}
