(() => {
 const panel=document.createElement('details');panel.id='platformAudit';panel.hidden=true;panel.className='platform-audit';
 panel.innerHTML='<summary>平台操作记录</summary><form class="audit-filters"><label>操作类型<select id="auditAction"><option value="">全部操作</option></select></label><label>相关账号<select id="auditUser"><option value="">全部账号</option></select></label><button type="submit">刷新记录</button></form><p id="auditStatus" role="status"></p><ol id="auditRows" class="audit-rows"></ol><div class="form-actions"><button id="auditPrevious" type="button">上一页</button><span id="auditPage"></span><button id="auditNext" type="button">下一页</button></div>';
 document.querySelector('main').append(panel);
 const el=id=>document.getElementById(id),form=panel.querySelector('form'),state=el('auditStatus');
 const base=(window.QSL_CONFIG?.apiBase||'../backend/api').replace(/\/$/,'');
 let allowed=false,users=[],cursors=[''],page=0,next=null,requestId=0,controller;
 const names={root:'系统管理员',system:'系统'};
 const fields={status:'状态',until:'封禁截止（UTC）',enabled:'启用',days:'有效天数',permissions:'功能权限',method:'注册方式',expires_at:'到期时间（UTC）'};
 const values={active:'已启用',pending:'待开通',banned:'已封禁',deleted:'已删除',admin:'管理员创建',public:'公开注册',invite:'邀请码注册'};
 const features={cards:'寄送记录',gallery:'图片图库',notifications:'寄信邮件通知',address:'回邮地址设置'};
 function textValue(value){return value===null?'长期':typeof value==='boolean'?(value?'是':'否'):(values[value]||String(value));}
 function person(row,prefix){return names[row[prefix]]||[row[prefix+'_name'],row[prefix+'_display_name']].filter(Boolean).join(' · ')||row[prefix];}
 function options(select,items,first){const value=select.value;select.replaceChildren(new Option(first,''),...items.map(([key,label])=>new Option(label,key)));if([...select.options].some(o=>o.value===value))select.value=value;}
 function reset(){cursors=[''];page=0;next=null;}
 async function load(){
  if(!allowed||!panel.open)return;
  controller?.abort();controller=new AbortController();const serial=++requestId;
  state.textContent='正在读取操作记录';panel.setAttribute('aria-busy','true');
  el('auditRows').replaceChildren();el('auditPrevious').disabled=true;el('auditNext').disabled=true;el('auditPage').textContent='';
  const query=new URLSearchParams({action:el('auditAction').value,user:el('auditUser').value,before:cursors[page]});
  try{
   const response=await fetch(base+'/platform-audit.php?'+query,{headers:{'X-Admin-Token':sessionStorage.getItem('qsl_admin_token')||window.QSL_CONFIG?.adminToken||''},signal:controller.signal,cache:'no-store'});
   const result=await response.json();if(!response.ok)throw new Error(result.error||'无法读取操作记录');
   if(serial!==requestId)return;
   const data=result.data;options(el('auditAction'),Object.entries(data.actions),'全部操作');
   for(const row of data.items){
    const item=document.createElement('li'),title=document.createElement('strong'),meta=document.createElement('p'),detail=document.createElement('p'),time=document.createElement('time');
    title.textContent=data.actions[row.action]||row.action;time.dateTime=row.created_at.replace(' ','T')+'Z';time.textContent=row.created_at+' UTC';
    meta.textContent='操作人：'+person(row,'actor')+' · 对象：'+(row.target==='platform'?'全平台':row.target.length===64?'邀请码 '+row.target.slice(0,12):person(row,'target'));
    detail.textContent=Object.entries(row.details||{}).map(([key,value])=>{
     if(key==='permissions')return '功能权限：'+Object.entries(value).map(([name,on])=>(features[name]||name)+' '+textValue(on)).join('、');
     return (fields[key]||key)+'：'+textValue(value);
    }).join(' · ');
    item.append(title,time,meta);if(detail.textContent)item.append(detail);el('auditRows').append(item);
   }
   next=data.next_before;state.textContent=data.items.length?'':'暂无操作记录';el('auditPage').textContent='第 '+(page+1)+' 页';
   el('auditPrevious').disabled=page===0;el('auditNext').disabled=!next;
  }catch(error){if(serial===requestId&&error.name!=='AbortError')state.textContent=error.message;}
  finally{if(serial===requestId)panel.removeAttribute('aria-busy');}
 }
 window.addEventListener('qsl-platform-loaded',event=>{
  allowed=event.detail.is_admin===true;panel.hidden=!allowed;users=event.detail.users||[];
  if(!allowed){controller?.abort();requestId++;el('auditRows').replaceChildren();return;}
  options(el('auditUser'),[['root','系统管理员'],['system','系统'],...users.map(user=>[user.id,user.username+(user.display_name?' · '+user.display_name:'')])],'全部账号');reset();load();
 });
 panel.addEventListener('toggle',()=>{if(panel.open)load();});
 form.onsubmit=event=>{event.preventDefault();reset();load();};
 for(const id of ['auditAction','auditUser'])el(id).onchange=()=>{reset();load();};
 el('auditPrevious').onclick=()=>{if(page>0){page--;load();}};
 el('auditNext').onclick=()=>{if(next){cursors[++page]=next;load();}};
})();
