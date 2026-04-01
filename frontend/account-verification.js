(() => {
  const fields=document.getElementById('emailVerificationFields'), form=document.getElementById('emailVerificationForm');
  const code=document.getElementById('emailVerificationCode'), send=document.getElementById('emailVerificationSend'), confirm=document.getElementById('emailVerificationConfirm');
  const label=document.getElementById('emailVerificationState'), reason=document.getElementById('emailVerificationReason'), status=document.getElementById('emailVerificationStatus');
  const refresh=document.getElementById('emailVerificationRefresh');
  let state=null, supported=false, busy=false, generation=0, retryUntil=0;
  function controls() {
    const seconds=Math.max(0,Math.ceil((retryUntil-Date.now())/1000));
    form.hidden=state?.verified===true;
    fields.disabled=busy||!state;
    refresh.disabled=busy||!supported;
    send.disabled=busy||!state?.can_send||seconds>0;
    send.textContent=seconds>0?`重新发送（${seconds} 秒）`:'发送验证码';
    code.disabled=confirm.disabled=busy||!state?.pending||state?.verified;
  }
  function render(data) {
    if(typeof data?.verified!=='boolean'||typeof data?.pending!=='boolean')throw Error('邮箱验证状态响应无效。');
    state=data; retryUntil=Date.now()+Math.min(3600,Math.max(0,Number(data.retry_after)||0))*1000;
    label.textContent=data.verified?'邮箱已验证':'邮箱未验证';
    const date=data.verified_at?new Date(data.verified_at):null;
    reason.textContent=data.verified&&date&&!Number.isNaN(date.getTime())?`验证时间：${date.toLocaleString()}`:data.reason||'';
    if(data.verified||!data.pending)code.value='';
    controls();
  }
  async function load() {
    if(busy||!supported)return;
    const current=++generation;busy=true;state=null;controls();label.textContent='正在读取';reason.textContent='';
    try {const data=await accountRequest({},false,'email-verification.php');if(current===generation)render(data);}
    catch(error){if(current===generation){state=null;label.textContent='验证状态无法读取';status.textContent=error.message;}}
    finally {if(current===generation){busy=false;controls();}}
  }
  async function submit(action) {
    if(busy||credentialsBusy||!credentialsEditable||!state)return;
    if(action==='send'&&send.disabled||action==='confirm'&&confirm.disabled)return;
    const input={action};if(action==='confirm')input.code=code.value;
    busy=true;credentialsBusy=true;emailFields.disabled=passwordFields.disabled=sessionsFields.disabled=true;controls();
    status.textContent=action==='send'?'正在发送验证码':'正在验证';
    try {
      render(await accountRequest({method:'POST',body:JSON.stringify(input)},false,'email-verification.php'));
      status.textContent=action==='send'?(state.verified?'邮箱已验证，无需重新发送。':'验证邮件已提交，请检查已保存的邮箱；验证码 10 分钟内有效。'):'邮箱验证成功。';
    } catch(error) {
      status.textContent=error.message;
      try {render(await accountRequest({},false,'email-verification.php'));}
      catch {state=null;label.textContent='验证状态无法读取';}
    } finally {
      code.value='';busy=false;credentialsBusy=false;
      emailFields.disabled=passwordFields.disabled=sessionsFields.disabled=!credentialsEditable;
      controls();
    }
  }
  window.addEventListener('qsl-account-loaded',event=>{
    supported=!!event.detail.email_verification;
    if(!supported){state=null;reason.textContent='当前账号暂不支持邮箱验证。';controls();return;}
    if(!busy)render(event.detail.email_verification);
  });
  window.addEventListener('qsl-account-email-changed',()=>{generation++;busy=false;state=null;code.value='';status.textContent='';void load();});
  send.onclick=()=>submit('send');refresh.onclick=()=>{status.textContent='';void load();};
  form.onsubmit=event=>{event.preventDefault();void submit('confirm');};
  controls();setInterval(controls,1000);
})();
