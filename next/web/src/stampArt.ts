// 96 × 72 的矢量底稿。日戳使用同一套轮廓和单色油墨，保留地标的结构。
type Tone='far'|'mid'|'ink'|'light'|'red'|'gold'|'water'
export type Layer={tone:Tone,d:string,stroke?:number}
const path=(tone:Tone,d:string,stroke?:number):Layer=>({tone,d,stroke})
const circle=(x:number,y:number,r:number)=>`M${x-r} ${y}a${r} ${r} 0 1 0 ${r*2} 0a${r} ${r} 0 1 0 ${-2*r} 0Z`
const sun=(x=74,y=16,r=8)=>path('gold',circle(x,y,r))
const lake=[
  path('far','M0 35L13 28 20 31 35 21 47 30 58 27 79 36 94 26 96 28V57H0Z'),
  path('mid','M0 38Q18 28 40 41Q63 48 74 38L90 33 96 36V53H0Z'),
  path('water','M0 47H96V72H0Z'),
  path('light','M-1 51H30M37 51H58M75 51H94M6 58H19M31 57H61M12 65H38M62 65H83M42 69H60',1.4)
]
const windows=(x:number,y:number,count:number,w=3,h=4,g=3)=>Array.from({length:count},(_,i)=>`M${x+i*(w+g)} ${y}h${w}v${h}h-${w}z`).join('')
function roof(x:number,y:number,w:number,h:number,tone:Tone='ink'):Layer{
 const a=x-w/2,b=x+w/2
 return path(tone,`M${a} ${y-3} Q${a+5} ${y+3} ${x-w*.19} ${y-h} L${x+w*.19} ${y-h} Q${b-5} ${y+3} ${b} ${y-3} l-4 6 H${a+4}Z`)
}
function level(x:number,y:number,w:number,h=7):Layer[]{
 return [path('red',`M${x-w*.31} ${y+1}h${w*.62}v${h+1}h-${w*.62}z`),
  path('light',windows(x-w*.27,y+3,5,w*.065,h-3,w*.055)),
  roof(x,y,w,6),path('gold',`M${x-w*.39} ${y+2}H${x+w*.39}`,1.3)]
}
const steps=[
 path('ink','M14 52H82V61H14Z'),
 path('light','M43 52H53L59 61H37Z'),
 path('mid','M43 55H53M41 58H55',1.3)
]
const willows=[path('ink','M0 1Q14 12 33 4M0 4Q5 13 16 15',2.6),path('mid','M8 8Q13 18 6 32M15 7Q19 15 13 24M20 7Q27 17 20 26M28 6Q32 10 30 17',2)]
const boat=(x:number,y:number)=>[path('ink',`M${x} ${y}q12 3 25-1l-4 5h-17z`),path('light',`M${x+12} ${y-17}l-9 16h9z`),path('red',`M${x+14} ${y-13}l6 11h-6z`)]
const karst=[path('far','M0 35Q8 7 16 26Q24 42 29 27Q37-6 47 31Q53 38 63 19Q71 4 78 31Q90 15 96 40V50H0Z'),
 path('mid','M0 51Q9 46 12 29C19 10 25 46 39 46Q65 55 73 32Q83 12 96 38V55H0Z')]
function village(x:number,y:number){
 return [path('light',`M${x} ${y}v-16l11-6 12 6v16z`),
 path('ink',`M${x-3} ${y-16}l14-9 15 9 -4 2 -11-6 -10 6z`+windows(x+4,y-11,3,3,6,3))]
}
const inkWater=path('mid','M2 62H20M28 65H44M56 61H85M66 68H96',1.6)
const wall=path('red','M0 48H96V72H0Z')
const arch=path('ink','M40 70V58a8 8 0 0 1 16 0V70z')
const rail=path('light','M9 50H87M9 53H87',1.4)
function ripple(x:number,y:number){
 return [path('ink',`M${x-6} ${y}l3-4a5 5 0 1 1 6 0l3 4z M${x-5} ${y-11}h10l-5-5z M${x-2} ${y-15}l2-5 2 5z`),
 path('light',circle(x,y-8,1.8)+`M${x-7} ${y+1}h14v1h-14z`)]
}
function tower(x:number,base:number,levels:number):Layer[]{
 const top=base-levels*6
 return [path('ink',`M${x} ${top-6}l-9 ${base-top+6}h18Z`),
  ...Array.from({length:levels},(_,i)=>roof(x,top+6*i,12+i*2,3)),
  path('gold',Array.from({length:levels},(_,i)=>`M${x-2} ${top+4+i*6}h4`).join(''),1.5)]
}
function dome(x:number,y:number,r:number):Layer[]{
 return [path('ink',`M${x} ${y-2*r}c${-r} ${r} ${-r*1.6} ${r*1.4} ${-.8*r} ${2*r}h${1.6*r}Q${x+1.7*r} ${y-r*.6} ${x} ${y-2*r}Z`),
  path('gold',circle(x,y-2*r-1,2))]
}
const river=path('water','M0 56H96V72H0Z')
const hills=[path('far','M0 37L24 15 40 31 49 26 55 32 71 18 96 37V72H0Z'),
 path('mid','M0 39L13 34 37 48 65 38 71 41 96 31V72H0Z')]
const peaks=path('mid','M0 49L5 29 12 26 17 39 25 18 31 22 38 6 43 10 48 31 52 25 61 37 76 14 83 21 85 37 94 24 96 29V72H0Z')
export const scenes={
  tengwang:[sun(78,14),...lake,
   path('mid','M4 43H92V52H4Z'),roof(15,44,27,6),roof(81,44,27,6),
   path('red','M7 47H23V52H7ZM73 47H89V52H73Z'),
   path('ink','M48 4V12M34 10H62',2.3),
   ...level(48,17,50,9),...level(48,30,61,9),...level(48,43,72,10),
   path('red','M42 32H54V40H42Z'),path('gold','M46 35H50',2),
   ...steps,inkWater],
  westlake:[sun(59,17,8),...lake,...willows,
   path('ink','M0 47Q20 27 43 45L42 47Q20 35 6 48ZM71 39H96V47H71Z'),
   path('ink','M80 21V15M78 25H83L85 41H76Z',1.8),
   ...[23,28,33].map((y,i)=>roof(80,y,12+3*i,3)),
   ...ripple(22,63),...ripple(48,58),...ripple(72,64),inkWater],
  orchard:[sun(23,19),...lake,
   path('ink','M84 73Q80 39 61 25M75 44Q59 41 44 33M68 32Q79 24 83 16M61 24L50 14',3.8),
   path('red',circle(46,13,9)+circle(67,22,10)+circle(85,12,10)+circle(39,29,7)+circle(87,33,8)),
   path('light',circle(47,11,3)+circle(64,19,3)+circle(84,14,3)+circle(39,29,2)),...boat(9,59)],
  anyi:[sun(19,12),...lake,...village(6,52),...village(68,52),
   path('light','M21 68V27H29V21H37V15L48 9 59 15V21H67V27H75V68Z'),
   path('ink','M19 27H29V21H37V15L48 9 59 15V21H67V27H77M21 35H75M25 62H71',3),
   path('red','M39 68V40H57V68ZM31 28H65V33H31Z'),path('ink','M48 42V68',2)],
  junshan:[sun(65,18,10),...lake,...boat(51,53),
   path('ink','M10 67L18 36M10 65Q15 48 8 45M17 59L29 40M21 63L32 54M8 67H38',2.5),
   path('gold','M17 39L19 27M28 42L34 31',4),inkWater],
  kilns:[sun(15,18),...lake,path('red','M12 52V17L19 17 22 52 M27 53V9H34L38 53'),
   path('red','M1 63V47Q17 18 39 34Q62 11 79 38Q94 38 96 61Z'),
   path('ink','M6 61V51Q21 27 34 49L33 61ZM40 61L42 41Q54 17 70 41L72 61ZM75 61Q78 33 96 53V61Z'),
   path('gold','M1 64H95M3 46Q18 22 36 37M37 40Q56 8 77 38',2.4)],
  wulao:[sun(76,15),peaks,path('ink','M0 64L20 41 29 50 45 24 54 45 62 41 71 54 86 35 96 59V72H0Z'),
   path('light','M6 56Q28 46 43 48T94 42M41 57Q60 60 80 53',3)],
  huangling:[sun(17,15),peaks,...village(27,41),...village(53,46),...village(10,60),...village(39,65),...village(70,64),
   path('ink','M3 67L76 58 94 63V72H3Z'),path('red',circle(25,62,6)+circle(54,60,6)+circle(78,64,6)),
   path('gold',circle(40,64,6)+circle(66,59,5))],
  islands:[sun(),...lake,path('ink','M1 55Q7 43 17 46T29 57ZM33 66Q45 50 53 55L67 66ZM56 47Q64 33 80 42L92 47Z'),
   path('light','M1 58H30M28 69H72M52 49H94',2),...boat(66,57)],
  cave:[path('ink','M0 0H96V72H0Z'),path('mid','M3 54L9 12 20 27 35 8 50 15 65 10 89 18 96 55V70H0Z'),
   path('far','M15 55Q32 1 63 23Q78 29 85 55Z'),
   path('ink','M8 0L17 39 23 15 27 19 31 6 41 36 48 15 58 26 65 9 76 47 91 0ZM5 72L24 36 33 61 45 53 55 67 68 38 82 67 91 54V72Z'),
   path('gold','M17 32L21 12M41 31L45 13M76 40L81 16',2)],
  dam:[sun(),...lake,path('ink','M3 32H93V62H3Z'),
   path('light',windows(8,37,8,7,12,3)),path('red','M6 30H91M19 25H39',4),
   path('water','M12 43L22 72H88L75 43Z'),path('light','M14 42L26 71M30 42L39 71M45 42L53 71M60 42L68 71M75 42L83 71',2)],
  wuzhen:[sun(),...lake,...village(3,46),...village(22,44),...village(72,47),...village(53,44),
    path('ink','M4 55Q44 16 92 55V60H70Q48 29 26 60H4Z'),path('light','M6 51Q45 14 89 51',2),inkWater],
  shaoxing:[sun(67,12),...lake,...willows,...village(64,44),
    path('ink','M0 51H23L37 39H63L80 52H96V60H76L58 48H39L26 60H0ZM34 43H42V61H34ZM57 43H65V61H57Z'),
    path('light','M3 48H22L36 36H64L81 49H94',2),inkWater],
  tiantan:[sun(72,16),...lake,path('red','M25 37H71V54H25Z'),path('gold',circle(48,8,3)),
    path('ink','M48 9Q55 18 70 22Q48 28 26 22Q42 16 48 9ZM34 25H62L77 32Q48 37 19 32ZM31 36H65L82 41Q48 46 14 41Z'),
    path('gold',windows(30,45,7,3,7,2.5)),...steps,rail,path('light','M8 62H88V65H8Z')],
  palace:[sun(),...lake,wall,...level(48,25,59,12),roof(48,38,70,6),
    path('gold','M17 38H79M5 46H91',2),roof(11,41,23,6),roof(85,41,23,6),arch,path('ink',windows(17,55,2,6,15,4)+windows(63,55,2,6,15,4))],
  wheel:[sun(14,16),...lake,path('light',circle(48,31,25)+circle(48,31,22)),
    path('ink',circle(48,31,27)+circle(48,31,25)),
    path('ink','M26 62L48 31 70 62M4 56H92',3.6),
    path('mid','M22 31H74M48 6V48M31 13L65 49M65 13L31 49',1.4),
    path('red',circle(48,31,5)),inkWater],
  pearl:[sun(65,16),...lake,
    path('mid','M7 51V28H17V50H56L59 24 66 21 70 49 74 11 80 9 85 51Z'),
    path('ink','M21 55L31 38V21H36V38L46 55M34 6V27',3),
    path('red',circle(34,23,6)+circle(34,41,10)),path('light','M28 22H40M24 40H44',1.8),inkWater],
  gulangyu:[sun(21,18),...lake,
    path('mid','M5 54L10 42 23 36 28 24 36 22 41 13 52 10 65 19 68 32 77 33 89 53Z'),
    path('light','M36 22L41 13 52 10 63 18M25 37L32 29 39 27',2.3),...village(41,55),
    path('red','M34 41Q52 8 71 41ZM52 24V19',2),path('ink','M3 56H90V60H3Z'),inkWater],
  crane:[sun(19,16),...lake,path('ink','M48 4V12',2),
    ...[15,24,33,42,51].flatMap((y,i)=>level(48,y,32+i*7,6)),path('ink','M11 58H84V62H11Z'),inkWater],
  canton:[sun(75,16),...lake,path('ink','M31 58Q52 31 34 14L60 10Q43 37 64 58ZM48 5V14',2),
    path('gold','M34 57L57 12M61 57L37 14M37 20L56 17M39 49H58',1.8),inkWater],
  shenzhen:[sun(24,19),...lake,path('ink','M9 52V36L21 32V52H28V26H36V52H40L44 17 50 4 56 18 60 52H66V29L75 24V52H81V36H90V54H9Z'),
    path('light','M50 12V52M16 38V49M70 32V48',1.8),inkWater],
  elephant:[sun(73,14),...lake,
    path('ink','M0 51V29Q17 17 35 20L49 26Q73 26 72 55H64Q60 36 49 38Q39 39 38 54Z'),
    path('mid','M0 31L17 26 38 29 31 49H0Z'),path('light',circle(59,32,1.9)),inkWater],
  yangshuo:[sun(61,16),...lake,...karst,...boat(30,57),inkWater],
  bell:[sun(17,12),...lake,path('red','M13 50H83V71H13Z'),arch,...level(48,21,38,8),...level(48,32,56,8),
    ...level(48,42,70,8),rail,path('gold','M48 7V15',3)],
  jinli:[sun(21,20),...lake,...village(1,57),...village(72,57),...level(48,24,53,12),
    path('ink','M16 36H80V42H16ZM23 40H30V70H23ZM66 40H73V70H66ZM33 42H63V54H33Z'),
    path('gold','M39 47H57',4),path('red',circle(15,47,6)+circle(81,47,6))],
  pingyao:[sun(73,17),...lake,wall,arch,path('ink','M0 43H96V50H0Z'+windows(3,37,9,6,6,5)),
    ...level(48,21,42,9),...level(48,32,59,8),path('gold','M48 10V15',2)],
  crescent:[sun(67,14,10),path('gold','M0 37L24 18 48 36Q64 45 80 28L96 14V72H0Z'),
    path('red','M-4 55Q43 14 85 44Q62 39 43 53T0 69Z'),path('water','M4 52Q49 67 94 37Q69 75 19 64Z'),
    ...level(30,25,21,5),...level(30,33,28,6),path('ink','M10 40H61V45H10Z')],
  pier:[sun(22,13),...lake,...level(64,28,30,7),...level(64,37,43,10),
    path('ink','M39 48H90V53H39ZM56 51L35 72H8L51 49Z'),path('light','M16 70L51 51M31 70L54 52',1.5)],
  potala:[sun(21,16),peaks,
    path('light','M4 66L8 46H15V34H24V26H37V34H75V46H89L94 66Z'),
    path('red','M34 45V18H67V27H74V45Z'),path('gold','M35 17H67M11 45H24M54 14H62',3),
    path('ink',windows(20,37,3,3,5,2)+windows(39,23,5,3,5,2)+windows(39,34,6,3,6,2)+windows(15,50,12,3,6,3)),
    path('mid','M0 70L35 57H65L96 70Z')],
  museum:[sun(78,11),...hills,path('ink','M9 22H87V59H9Z'),
    path('light','M3 15H93V24H3Z M4 58H92V62H4Z M0 64H96V67H0Z'+windows(10,25,10,4,32,4)),
    path('red','M33 19H63',3)],
  zhaozhou:[sun(65,14),...lake,...willows,path('ink','M0 39Q47 12 96 39V60H89Q48 20 7 60H0ZM8 41Q14 31 20 40L8 48ZM76 40Q84 31 89 41L89 48Z'),
    path('light','M0 36Q48 10 96 36M4 59Q48 15 92 59',2),inkWater],
  twins:[sun(45,15),...hills,...tower(25,57,7),...tower(68,57,8),
    ...level(47,54,30,6),path('ink','M0 60H96V72H0Z')],
  five:[sun(81,13),...hills,
    ...[15,31,47,63,79].map(x=>path('ink',`M${x-5} 45l5 ${x===47?-40:-29} 5 ${x===47?40:29}z`)),
    path('red','M6 41H90V67H6Z'),path('ink',windows(11,49,8,5,11,5)),path('gold','M8 44H88M4 66H92',3),
    path('ink',windows(9,31,5,12,3,4)+windows(9,25,5,12,3,4))],
  dazheng:[sun(77,15),...hills,path('red','M22 36H74L79 57H17Z'),
    path('gold','M48 8L16 32H80Z'),roof(48,31,82,10),roof(48,39,75,7,'gold'),
    path('ink',windows(26,43,6,5,11,3)),...steps],
  moonlake:[sun(66,16,11),...lake,
    path('ink','M0 52L6 30 10 37 18 17 27 44 33 27 40 54ZM60 36Q81 34 96 22V43Z'),
    path('ink','M53 48V14M46 21L53 12 61 21M43 27H62',3),inkWater],
  sofia:[sun(18,15),...hills,
    path('red','M14 62V37H26V46H32V23H64V46H70V37H82V62Z'),
    ...dome(48,33,13),...dome(20,38,7),...dome(76,38,7),
    path('light','M38 64V48a10 10 0 1 1 20 0V64Z'),path('ink','M42 64V49a6 6 0 1 1 12 0V64Z'),
    path('gold','M7 64H89M32 33H64',3)],
  nanjing:[sun(63,12),...lake,
    path('ink','M0 36H96V41H0ZM0 50H96V53H0ZM10 53H19V66H10ZM77 53H86V66H77Z'),
    path('ink','M0 39L13 51 25 39 37 51 49 39 61 51 73 39 85 51 96 39',3),
    path('red','M9 10H17V35H9ZM20 14H25V35H20ZM28 19H32V35H28Z'),inkWater],
  hanshan:[sun(31,14),...lake,...tower(67,46,5),...village(27,49),
    path('ink','M0 54Q28 26 59 54V62H49Q25 37 8 62H0Z'),...willows,inkWater],
  wuting:[sun(26,13),...lake,
    path('ink','M4 59V43H92V59H84V54Q77 43 70 54V59H62V55Q48 31 34 55V59H26V54Q19 43 12 54V59Z'),
    ...level(48,28,33,10),...level(18,36,26,7),...level(78,36,26,7),rail,inkWater],
  tianyi:[sun(70,10),...hills,...level(48,23,82,16),...level(48,42,90,13),
    path('ink','M11 56H85V61H11Z M36 24H60V32H36Z'),path('gold','M40 28H56',2),...willows],
  qingfeng:[sun(23,15),...lake,...level(58,18,30,8),...level(58,28,36,8),...level(58,38,42,8),...level(58,48,50,8),
    path('ink','M3 54Q17 38 34 54H30Q17 45 7 54Z'),inkWater],
  lanes:[sun(64,13),...hills,
    path('light','M0 70V14H7Q21 34 32 20V35H40V51H56V31H64V10Q78 33 88 13H96V70Z'),
    path('ink','M0 12H7Q22 31 33 17V32H41V53H55V29H63V7Q78 30 88 11H96M7 29V70M85 32V70M35 43V70M62 42V70',3),
    path('red',circle(21,39,6)+circle(74,39,6)),path('mid','M43 53L33 72H63L53 53Z')],
  sanqing:[sun(19,18),peaks,
    path('ink','M33 70Q50 64 54 31L48 19 53 9 61 7 68 13 62 19 64 44 78 70Z'),
    path('light','M58 13L55 18 59 24M5 51Q20 44 39 50M52 60H96',2.2)],
  spring:[sun(),...lake,...level(48,27,67,13),path('ink','M9 41H88V45H9Z'),
    path('light','M14 62Q23 30 33 62M36 60Q48 18 60 60M61 64Q72 36 82 64',4),
    path('light','M7 63H88M19 68H75',2)],
  erqi:[sun(76,12),...hills,path('light','M23 17H46V63H23ZM48 17H71V63H48Z'),
    ...[34,59].flatMap(x=>[roof(x,15,29,6),...Array.from({length:6},(_,i)=>roof(x,29+i*5,28,2)),
      path('red',circle(x,21,5)),path('light',`M${x} 18v3h2`,1.6)]),
    path('ink','M17 62H77V67H17Z')],
  orange:[sun(19,15),...lake,path('ink','M4 55L26 44 57 45 91 55Z'),
    path('light','M32 47L38 19 46 13 64 16 80 33 66 31 80 45 51 47Z'),
    path('mid','M40 21L46 13 64 16 80 33 64 27 71 39 53 44 58 27 50 18Z')],
  hibiscus:[sun(20,12),...hills,
    path('ink','M2 49H94V63H2Z M35 48Q48-21 61 48Z'),
    path('light','M38 49Q22 48 11 21Q36 23 44 44L48 15 52 44Q63 21 85 21Q73 49 57 49Z'),
    path('mid','M14 47H82M6 55H90',2),path('red','M31 63V54H65V63Z')],
  arcade:[sun(),...hills,
    path('light','M0 68V25H22V14H38L47 5 58 14H74V25H96V68Z'),
    path('red','M2 29H94M19 17H74M0 43H96',3),
    path('ink',windows(5,31,9,5,10,5)+windows(26,20,5,6,7,3)+
      [11,29,47,65,83].map(x=>`M${x-7} 69V56a7 7 0 0 1 14 0V69z`).join(''))],
  hongya:[sun(76,14),...hills,
    path('ink','M4 17H31V28H52V43H80V61H4Z'),path('red','M4 18H32M8 31H52M2 45H82',4),
    path('gold',windows(9,21,3,4,5,3)+windows(9,34,6,4,7,3)+windows(9,49,10,4,6,3)),
    path('ink','M76 58V24M60 32L76 24 96 34M54 33H96',2.4),river,inkWater],
  jiaxiu:[sun(20,13),...lake,...level(56,18,36,7),...level(56,29,44,8),...level(56,41,52,10),
    path('ink','M22 52H88V59H22ZM0 55Q12 41 25 55V60Q12 48 0 60Z'),inkWater],
  dianchi:[sun(69,19,11),...lake,path('ink','M0 43L12 23 25 24 38 31 42 40 56 44Z'),
    path('ink','M9 9Q18 8 22 15Q26 8 35 8M39 23Q45 22 49 27Q53 22 60 22',2.6),...boat(38,60)],
  zhongshan:[sun(71,9),peaks,river,
    path('ink','M0 49H96V54H0ZM19 54H25V65H19ZM69 54H75V65H69Z'),
    path('light','M0 47Q9 15 22 47Q46 1 72 47Q85 18 96 47M9 34V47M34 32V47M47 26V47M59 32V47M84 34V47',2.6),inkWater],
  dongguan:[sun(21,15),...hills,path('light','M10 60V27H20V39H28V26H68V39H76V27H86V60Z'),
    ...dome(48,32,10),...dome(15,25,5),...dome(81,25,5),
    path('ink','M37 60V44Q48 28 59 44V60Z'+windows(15,44,3,4,14,3)+windows(63,44,3,4,14,3))],
  gulou:[sun(),...hills,path('red','M15 44H81V72H15Z'),arch,...level(48,18,39,8),...level(48,29,52,9),
    roof(48,41,72,6),path('light',circle(48,30,6)),path('ink','M48 25V30H51',2),rail],
  bazaar:[sun(24,14),...hills,path('red','M12 63V37H57V63ZM65 64L70 18H80L85 64Z'),
    ...dome(75,20,6),...dome(34,38,10),path('ink','M24 64V50Q34 34 44 50V64Z'),
    path('gold','M63 23H87M67 34H83M65 42H85M64 50H86M1 65H95',3)]
} satisfies Record<string,Layer[]>
export type Scene=keyof typeof scenes
