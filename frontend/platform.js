(() => {
 const el=id=>document.getElementById(id), status=el('platformStatus');
 const base=(window.QSL_CONFIG?.apiBase||'../backend/api').replace(/\/$/,'');
 const callLabel=document.createElement('label');callLabel.textContent='显示名称';const callInput=document.createElement('input');callInput.name='display_name';callInput.required=true;callInput.maxLength=32;callLabel.append(callInput);el('createUser').prepend(callLabel);
 const policy=document.createElement('form');policy.className='form';policy.innerHTML='<h2>邀请码策略</h2><label class="checkbox-label"><input id="invitesEnabled" type="checkbox">允许使用邀请码注册</label><label>新邀请码有效天数<input id="inviteDays" type="number" min="1" max="3650" required></label><button type="submit" class="primary-button">保存策略</button>';
 el('platformAdmin').prepend(policy);policy.onsubmit=e=>{e.preventDefault();action({action:'invite_policy',enabled:el('invitesEnabled').checked,days:Number(el('inviteDays').value)});};
 document.querySelector('#platformInvites p').textContent='邀请码仅可注册一次。废弃或删除后不可再使用；已注册账号不受影响。';
 async function api(data) {const response=await fetch(base+'/platform.php',{method:data?'POST':'GET',headers:{'Content-Type':'application/json','X-Admin-Token':sessionStorage.getItem('qsl_admin_token')||window.QSL_CONFIG?.adminToken||''},...(data?{body:JSON.stringify(data)}:{})});const result=await response.json();if(!response.ok)throw new Error(result.error||'操作失败');return result.data;}
 let busy=false;
 async function action(data) {
  if(busy)return;busy=true;status.textContent='正在处理';
  const controls=[...document.querySelectorAll('#platformAdmin input,#platformAdmin button,#platformInvites input,#platformInvites button')].map(node=>[node,node.disabled]);
  let refreshed=false;
  controls.forEach(([node])=>node.disabled=true);
  try{const result=await api(data);await load();refreshed=true;return result;}
  catch(e){try{await load();refreshed=true;}catch{}status.textContent=e.message;}
  finally{controls.forEach(([node,disabled])=>{if(node.isConnected&&!(refreshed&&node.id==='createInvite'))node.disabled=disabled;});busy=false;}
 }
 function button(label,data) {const node=document.createElement('button');node.type='button';node.textContent=label;node.className='text-button';node.onclick=()=>{
  if(data.action==='delete_user'){const value=prompt('删除后无法登录，业务数据保留。请输入账号名称确认：'+data.username);if(value===null)return;return action({...data,confirm_username:value});}
  if(['delete_invite','ban_invite','revoke_invite','ban'].includes(data.action)&&!confirm('确认'+label+'？'))return;
  action(data);
 };return node;}
 async function load() {
  const data=await api();el('platformAdmin').hidden=!data.is_admin;el('platformInvites').hidden=!data.can_invite&&!data.invites.length;el('createInvite').disabled=!data.can_invite||!Number(data.invites_enabled);el('inviteUnavailable').hidden=data.can_invite;
  el('registrationOpen').checked=!!Number(data.registration_open);el('invitesEnabled').checked=!!Number(data.invites_enabled);el('inviteDays').value=data.invite_days;el('platformUsers').replaceChildren();el('inviteList').replaceChildren();
  const names={pending:'待审核',provisioning:'开通未完成',active:'已启用',disabled:'已停用',banned:'已封禁',deleted:'已删除'};
  for(const user of data.users){const row=document.createElement('section');row.className='account-settings-section';const title=document.createElement('h3');title.textContent=user.username+' · '+(names[user.status]||user.status);row.append(title);
   const detail=document.createElement('p');detail.textContent=(user.display_name||'未填写显示名称')+(user.ban_until?' · 封禁至 '+user.ban_until+' UTC':'');row.append(detail);
   if(user.status==='deleted'){el('platformUsers').append(row);continue;}
   if(['pending','provisioning'].includes(user.status))row.append(button('审核并开通',{action:'approve',id:user.id}));else row.append(button(user.status==='active'?'长期封禁':'解除封禁',{action:user.status==='active'?'ban':'enable',id:user.id}));
   const banForm=document.createElement('form');banForm.className='form-actions';const banLabel=document.createElement('label');banLabel.textContent='临时封禁截止（UTC）';const until=document.createElement('input');until.type='datetime-local';until.required=true;banLabel.append(until);const banButton=document.createElement('button');banButton.textContent='临时封禁';banButton.type='submit';banForm.append(banLabel,banButton);banForm.onsubmit=e=>{e.preventDefault();if(confirm('确认临时封禁 '+user.username+'？'))action({action:'ban',id:user.id,until:until.value});};row.append(banForm,button('删除账号',{action:'delete_user',id:user.id,username:user.username}));
   const permissions=document.createElement('fieldset');const legend=document.createElement('legend');legend.textContent='功能使用权限';permissions.append(legend);
   for(const [key,name]of Object.entries(data.features||{})){const label=document.createElement('label');label.className='checkbox-label';const check=document.createElement('input');check.type='checkbox';check.checked=user.permissions[key]!==false;check.onchange=()=>action({action:'permissions',id:user.id,permissions:{[key]:check.checked}});label.append(check,name);permissions.append(label);}row.append(permissions);
   const label=document.createElement('label');label.className='checkbox-label';const check=document.createElement('input');check.type='checkbox';check.checked=!!Number(user.can_invite);check.onchange=()=>action({action:'grant_invite',id:user.id,enabled:check.checked});label.append(check,'允许创建邀请码');row.append(label);el('platformUsers').append(row);
  }
  for(const invite of data.invites){const row=document.createElement('section');row.className='account-settings-section';const code=document.createElement('p');code.style.overflowWrap='anywhere';code.textContent=invite.code||'历史码：仅存哈希 '+invite.token_hash;row.append(code);
   const info=document.createElement('p');const state=Number(invite.deleted)?'已删除':Number(invite.banned)?'已封禁':Number(invite.revoked)?'已废弃':invite.used_by?'已使用':Date.parse(invite.expires_at.replace(' ','T')+'Z')<Date.now()?'已过期':!Number(data.invites_enabled)?'全局暂停':'可用';
   info.textContent=`${state} · 生成者：${invite.issuer_name||invite.issuer} ${invite.issuer_display_name||''} · 注册者显示名称：${invite.recipient_display_name||'未使用'} · 到期：${invite.expires_at} UTC`;row.append(info);
   if(!Number(invite.deleted)){
    row.append(button('废弃',{action:'revoke_invite',token_hash:invite.token_hash}),button('删除邀请码',{action:'delete_invite',token_hash:invite.token_hash}));
    if(data.is_admin){row.append(button(Number(invite.banned)?'解除封禁':'封禁邀请码',{action:Number(invite.banned)?'unban_invite':'ban_invite',token_hash:invite.token_hash}));
     if(!invite.used_by){const form=document.createElement('form');form.className='form-actions';const label=document.createElement('label');label.textContent='有效期截止（UTC）';const date=document.createElement('input');date.type='datetime-local';date.required=true;date.value=invite.expires_at.replace(' ','T').slice(0,16);label.append(date);const save=document.createElement('button');save.type='submit';save.textContent='修改有效期';form.append(label,save);form.onsubmit=e=>{e.preventDefault();action({action:'invite_expiry',token_hash:invite.token_hash,expires_at:date.value});};row.append(form);}
    }
   }el('inviteList').append(row);
  }
  status.textContent='';
  window.dispatchEvent(new CustomEvent('qsl-platform-loaded',{detail:{is_admin:data.is_admin,users:data.users}}));
 }
 el('registrationOpen').onchange=()=>action({action:'registration',enabled:el('registrationOpen').checked});
 el('createUser').onsubmit=async e=>{e.preventDefault();const input=Object.fromEntries(new FormData(e.target));if(!QslPasswordPolicy.valid(input.password)){status.textContent=QslPasswordPolicy.message;return;}const result=await action({action:'create',...input});if(result)e.target.reset();};
 el('createInvite').onclick=async()=>{const result=await action({action:'invite'});if(result)el('inviteCode').textContent=result.code;};
 load().catch(e=>status.textContent=e.message);
})();
