Vue.createApp({
  setup() {
    const {ref, computed, nextTick} = Vue;
    const confirming = ref(false), busy = ref(false), done = ref(false), message = ref('');
    const blockedUntil = ref(0), requestUntil = ref(0), now = ref(Date.now());
    const seconds = computed(() => Math.max(0, Math.ceil((Math.max(blockedUntil.value,
      confirming.value ? 0 : requestUntil.value) - now.value) / 1000)));
    const field = id => document.getElementById(id);
    function clearSecrets() { for (const id of ['recoveryCode','recoveryPassword','recoveryPasswordConfirm']) field(id).value = ''; }
    async function switchMode() {
      if (busy.value || done.value) return;
      confirming.value = !confirming.value;
      clearSecrets();
      message.value = '';
      if (confirming.value) { await nextTick(); field('recoveryCode').focus(); }
    }
    let timer;
    Vue.onMounted(() => {
      timer = setInterval(() => { now.value = Date.now(); }, 1000);
      window.addEventListener('pagehide', clearSecrets);
    });
    Vue.onUnmounted(() => { clearInterval(timer); window.removeEventListener('pagehide', clearSecrets); });
    async function submit() {
      if (busy.value || done.value || seconds.value) return;
      const input = {action:confirming.value ? 'confirm' : 'request', identifier:field('recoveryIdentifier').value.trim()};
      const password = field('recoveryPassword'), confirmation = field('recoveryPasswordConfirm');
      if (confirming.value) {
        Object.assign(input, {code:field('recoveryCode').value, new_password:password.value, new_password_confirm:confirmation.value});
        if (!QslPasswordPolicy.valid(input.new_password) || input.new_password !== input.new_password_confirm) {
          message.value = input.new_password === input.new_password_confirm ? QslPasswordPolicy.message :
            QslPasswordPolicy.valid(input.new_password) ? '两次新密码不一致。' : QslPasswordPolicy.message;
          password.value = confirmation.value = '';
          return;
        }
      }
      busy.value = true;
      message.value = '正在提交';
      try {
        const base = (window.QSL_CONFIG?.apiBase || '/api').replace(/\/$/, '');
        const response = await fetch(base+'/password-reset',{method:'POST',credentials:'omit',headers:{'Content-Type':'application/json'},body:JSON.stringify(input)});
        const result = await response.json();
        now.value = Date.now();
        if (!response.ok) {
          if (response.status === 429) blockedUntil.value = now.value + Math.min(900, Math.max(1, Number(response.headers.get('Retry-After')) || 60))*1000;
          throw Error(result.error || '密码找回失败，请稍后重试。');
        }
        if (input.action === 'request') {
          requestUntil.value = now.value + 60000;
          confirming.value = true;
          message.value = result.data?.message || '如所填账号或邮箱符合找回条件，重置邮件将发送至已验证邮箱。';
        } else {
          if (result.data?.reauthenticate !== true) throw Error('密码重置响应无效，请重新登录确认。');
          done.value = true;
          message.value = '密码已重置，所有旧会话已退出，请使用新密码登录。';
          if (typeof result.data.delivery_warning === 'string') message.value += ' '+result.data.delivery_warning;
          await nextTick();
          field('recoveryLogin').focus();
        }
      } catch (err) { message.value = err.message; }
      finally { clearSecrets(); busy.value = false; }
    }
    return {confirming, busy, done, message, seconds, switchMode, submit};
  }
}).mount('.login-content');
