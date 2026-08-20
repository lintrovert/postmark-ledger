Vue.createApp({
  mixins:[PostmarkLocale],
  setup() {
    const {ref, computed, nextTick} = Vue;
    let token='',identifier='',generation=0;
    const confirming=ref(false),busy=ref(false),done=ref(false),message=ref('');
    const warning=ref('');
    const blockedUntil = ref(0), requestUntil = ref(0), now = ref(Date.now());
    const seconds = computed(() => Math.max(0, Math.ceil((Math.max(blockedUntil.value,
      confirming.value ? 0 : requestUntil.value) - now.value) / 1000)));
    const field = id => document.getElementById(id);
    function clearSecrets() {
      for (const id of ['recoveryPassword','recoveryPasswordConfirm']) {
        const input=field(id);
        if(input)input.value='';
      }
    }
    function readLink(){
      if(!location.hash)return;
      const link=new URLSearchParams(location.hash.slice(1));
      history.replaceState(null,'',location.pathname+location.search);
      generation++;token=link.get('token')||'';identifier=link.get('account')||'';
      confirming.value=token.length<=128 && /^[a-f0-9]{32}$/i.test(token.replace(/[\s-]+/g,'')) && identifier.length>0 && identifier.length<=254;
      clearSecrets();busy.value=false;done.value=false;message.value=confirming.value?'':'链接不完整，请从邮件重新打开。';
      warning.value='';requestUntil.value=blockedUntil.value=0;
    }
    readLink();
    let timer;
    Vue.onMounted(() => {
      window.addEventListener('hashchange',readLink);
      timer = setInterval(() => { now.value = Date.now(); }, 1000);
      window.addEventListener('pagehide', clearSecrets);
    });
    Vue.onUnmounted(() => { generation++;clearInterval(timer);window.removeEventListener('hashchange',readLink); window.removeEventListener('pagehide', clearSecrets); });
    async function submit() {
      if (busy.value || done.value || seconds.value) return;
      const input = {action:confirming.value ? 'confirm' : 'request', identifier:confirming.value?identifier:field('recoveryIdentifier').value.trim()};
      const password = field('recoveryPassword'), confirmation = field('recoveryPasswordConfirm');
      if (confirming.value) {
        Object.assign(input, {token, new_password:password.value, new_password_confirm:confirmation.value});
        const valid = QslPasswordPolicy.valid(input.new_password);
        if (!valid || input.new_password !== input.new_password_confirm) {
          message.value = valid ? '两次新密码不一致。' : QslPasswordPolicy.message;
          password.value = confirmation.value = '';
          return;
        }
      }
      const current=generation;
      busy.value = true;
      message.value = '正在提交';
      try {
        const base = (window.QSL_CONFIG?.apiBase || '/api').replace(/\/$/, '');
        const response = await fetch(base+'/password-reset',{method:'POST',credentials:'omit',headers:{'Content-Type':'application/json'},body:JSON.stringify(input)});
        const result = await response.json();
        if(current!==generation)return;
        now.value = Date.now();
        if (!response.ok) {
          if (response.status === 429) blockedUntil.value = now.value + Math.min(900, Math.max(1, Number(response.headers.get('Retry-After')) || 60))*1000;
          throw Error(result.error || '密码找回失败，请稍后重试。');
        }
        if (input.action === 'request') {
          requestUntil.value = now.value + 60000;
          message.value = result.data?.message || '如所填账号或邮箱符合找回条件，重置邮件将发送至已验证邮箱。';
        } else {
          if (result.data?.reauthenticate !== true) throw Error('密码重置响应无效，请重新登录确认。');
          done.value = true;
          message.value = '密码已重置，所有旧会话已退出，请使用新密码登录。';
          if (typeof result.data.delivery_warning === 'string') warning.value = result.data.delivery_warning;
          await nextTick();
          field('recoveryLogin').focus();
        }
      } catch (err) { if(current===generation)message.value = err.message; }
      finally { if(current===generation){clearSecrets();busy.value=false;} }
    }
    return {warning,confirming, busy, done, message, seconds, submit};
  }
}).mount('.login-content');
