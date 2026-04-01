(() => {
 const form=document.getElementById('registerForm'),fields=document.getElementById('registerFields'),status=document.getElementById('registerStatus');
 const base=(window.QSL_CONFIG?.apiBase||'../backend/api').replace(/\/$/,'');
 const label=document.createElement('label');label.textContent='显示名称';const display_name=document.createElement('input');display_name.name='display_name';display_name.required=true;display_name.maxLength=32;label.append(display_name);fields.prepend(label);
 fetch(base+'/register.php').then(r=>r.json()).then(r=>{if(!r.data.registration_open){document.getElementById('registrationInvite').required=true;status.textContent='公开注册未开放，请填写有效邀请码。';}}).catch(()=>status.textContent='无法读取注册设置，请稍后再试。');
 form.onsubmit=async e=>{e.preventDefault();if(fields.disabled)return;const input=Object.fromEntries(new FormData(form));if(!QslPasswordPolicy.valid(input.password)){status.textContent=QslPasswordPolicy.message;return;}if(input.password!==input.confirmation){status.textContent='两次密码不一致。';return;}delete input.confirmation;fields.disabled=true;status.textContent='正在注册';
 
 try{const response=await fetch(base+'/register.php',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(input)});const result=await response.json();if(!response.ok)throw new Error(result.error||'注册失败');status.textContent=result.data.status==='active'?'账号已开通，可以登录。':'注册已提交，等待管理员审核。';form.reset();}catch(e){status.textContent=e.message;}finally{fields.disabled=false;}};
})();
