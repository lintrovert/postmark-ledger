(() => {
  const form=document.getElementById('recoveryForm'),fields=document.getElementById('recoveryFields'),extra=document.getElementById('recoveryCodeFields');
  const submit=document.getElementById('recoverySubmit'),toggle=document.getElementById('recoveryMode'),status=document.getElementById('recoveryStatus');
  const code=document.getElementById('recoveryCode'),password=document.getElementById('recoveryPassword'),confirmation=document.getElementById('recoveryPasswordConfirm');
  let mode='request',busy=false,requestUntil=0,blockedUntil=0,done=false;
  function clearSecrets(){code.value=password.value=confirmation.value='';}
  function controls(){
    fields.disabled=busy||done;extra.hidden=mode!=='confirm';extra.disabled=busy||mode!=='confirm';
    const seconds=Math.max(0,Math.ceil((Math.max(blockedUntil,mode==='request'?requestUntil:0)-Date.now())/1000));
    submit.disabled=busy||done||seconds>0;
    submit.textContent=seconds>0?`请等待 ${seconds} 秒`:mode==='request'?'发送重置邮件':'重置密码';
    toggle.textContent=mode==='request'?'已有重置码':'重新发送邮件';
  }
  toggle.onclick=()=>{if(busy||done)return;mode=mode==='request'?'confirm':'request';clearSecrets();status.textContent='';controls();if(mode==='confirm')code.focus();};
  form.onsubmit=async event=>{
    event.preventDefault();if(busy||done||submit.disabled)return;
    const action=mode,input={action,identifier:document.getElementById('recoveryIdentifier').value.trim()};
    if(action==='confirm'){
      input.code=code.value;input.new_password=password.value;input.new_password_confirm=confirmation.value;
      if(!QslPasswordPolicy.valid(input.new_password)){status.textContent=QslPasswordPolicy.message;password.value=confirmation.value='';return;}
      if(input.new_password!==input.new_password_confirm){status.textContent='两次新密码不一致。';password.value=confirmation.value='';return;}
    }
    busy=true;form.setAttribute('aria-busy','true');controls();status.textContent='正在提交';
    try {
      const base=(window.QSL_CONFIG?.apiBase||'../backend/api').replace(/\/$/,'');
      const response=await fetch(`${base}/password-reset.php`,{method:'POST',credentials:'omit',headers:{'Content-Type':'application/json'},body:JSON.stringify(input)});
      const result=await response.json();
      if(!response.ok){
        if(response.status===429)blockedUntil=Date.now()+Math.min(900,Math.max(1,Number(response.headers.get('Retry-After'))||60))*1000;
        throw Error(result.error||'密码找回失败，请稍后重试。');
      }
      if(action==='request'){
        requestUntil=Date.now()+60000;mode='confirm';status.textContent=result.data?.message||'如所填账号或邮箱符合找回条件，重置邮件将发送至已验证邮箱。';
      }else{
        if(result.data?.reauthenticate!==true)throw Error('密码重置响应无效，请重新登录确认。');
        done=true;form.hidden=true;status.textContent='密码已重置，所有旧会话已退出，请使用新密码登录。';
        if(typeof result.data.delivery_warning==='string')status.textContent+=' '+result.data.delivery_warning;
        document.getElementById('recoveryLogin').focus();
      }
    }catch(error){status.textContent=error.message;}
    finally{clearSecrets();busy=false;form.setAttribute('aria-busy','false');controls();}
  };
  window.addEventListener('pagehide',clearSecrets);controls();setInterval(controls,1000);
})();
