(() => {
  const details=document.getElementById('securityEventsDetails'), list=document.getElementById('securityEventsList'), status=document.getElementById('securityEventsStatus');
  const refresh=document.getElementById('securityEventsRefresh'), more=document.getElementById('securityEventsMore');
  const names={login_success:'登录成功',login_failed:'登录验证失败',login_limited:'触发登录限流',password_check_failed:'当前密码验证失败',password_check_limited:'触发密码验证限流',password_changed:'登录密码已修改',email_changed:'管理员邮箱已修改',session_revoked:'单条登录会话已退出',sessions_revoked:'其他登录会话已退出'};
  let cursor=null,busy=false;
  names.email_verification_requested='已申请邮箱验证码';names.email_verified='邮箱验证成功';
  names.password_reset_requested='已申请密码找回';names.password_reset_completed='登录密码已通过邮箱重置';
  async function load(reset) {
    if(busy)return;
    busy=true;refresh.disabled=more.disabled=true;status.textContent='正在读取';
    if(reset){cursor=null;list.replaceChildren();more.hidden=true;}
    try {
      const data=await accountRequest({},false,'security-events.php'+(!reset&&cursor?'?before='+encodeURIComponent(cursor):''));
      if(!Array.isArray(data.events))throw Error('安全记录响应无效。');
      for(const event of data.events){
        const row=document.createElement('div');row.className='account-session-row';
        const label=document.createElement('div');label.textContent=names[event.event]||'未知安全事件';
        if(['session_revoked','sessions_revoked'].includes(event.event))label.textContent+=`（${event.affected_count} 个）`;
        const time=document.createElement('time'), date=new Date(event.created_at);
        time.textContent=Number.isNaN(date.getTime())?'时间未知':date.toLocaleString();row.append(label,time);list.append(row);
      }
      cursor=data.next_cursor;more.hidden=!cursor;status.textContent=list.childElementCount?'':'暂无安全记录。';
    } catch(error){status.textContent=error.message;}
    finally {busy=false;refresh.disabled=more.disabled=false;}
  }
  details.ontoggle=()=>{if(details.open)void load(true);};refresh.onclick=()=>load(true);more.onclick=()=>load(false);
})();
