Vue.createApp({
  setup() {
    const busy = Vue.ref(false), inviteRequired = Vue.ref(false), message = Vue.ref('');
    const base = (window.QSL_CONFIG?.apiBase || '/api').replace(/\/$/, '');
    Vue.onMounted(async () => {
      try {
        const response = await fetch(base+'/register');
        const {data} = await response.json();
        inviteRequired.value = !data.registration_open;
        if (inviteRequired.value) message.value = '公开注册未开放，请填写有效邀请码。';
      } catch { message.value = '无法读取注册设置，请稍后再试。'; }
    });
    async function register(event) {
      if (busy.value) return;
      const form = event.currentTarget, input = Object.fromEntries(new FormData(form));
      if (!QslPasswordPolicy.valid(input.password)) { message.value = QslPasswordPolicy.message; return; }
      if (input.password !== input.confirmation) { message.value = '两次密码不一致。'; return; }
      delete input.confirmation;
      busy.value = true;
      message.value = '正在注册';
      try {
        const response = await fetch(base+'/register', {method:'POST', headers:{'Content-Type':'application/json'}, body:JSON.stringify(input)});
        const result = await response.json();
        if (!response.ok) throw Error(result.error || '注册失败');
        message.value = result.data.status === 'active' ? '账号已开通，可以登录。' : '注册已提交，等待管理员审核。';
        form.reset();
      } catch (err) { message.value = err.message; }
      finally { busy.value = false; }
    }
    return {busy, inviteRequired, message, register};
  }
}).mount('main');
