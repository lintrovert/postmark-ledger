Vue.createApp({
  mixins:[PostmarkLocale],
  setup() {
    const busy = Vue.ref(false), error = Vue.ref('');
    const changed = sessionStorage.getItem('qsl_password_changed') === '1';
    if (changed) sessionStorage.removeItem('qsl_password_changed');
    async function login(event) {
      if (busy.value) return;
      busy.value = true;
      error.value = '';
      try {
        const form = event.currentTarget;
        const base = (window.QSL_CONFIG?.apiBase || '/api').replace(/\/$/, '');
        const response = await fetch(base+'/auth', {method:'POST', headers:{'Content-Type':'application/json'},
          body:JSON.stringify({username:form.querySelector('#username').value.trim(),password:form.querySelector('#password').value,remember_browser:form.querySelector('#rememberBrowser').checked})});
        const result = await response.json();
        if (!response.ok) throw Error(result.error || '登录失败');
        PostmarkSession.save(result.data);
        const next = new URLSearchParams(location.search).get('return') || sessionStorage.getItem('qsl_login_return');
        sessionStorage.removeItem('qsl_login_return');
        const requestReturn = typeof next==='string' && /^(?:recover|my-pool)\?token=[a-f0-9]{32}(?:&tenant=[a-f0-9]{32})?$/.test(next);
        const receiptReturn = typeof next==='string' && /^(?:letters|postcards)\?letter=[1-9][0-9]*$/.test(next);
        const mailReturn = typeof next === 'string' && /^notifications\?kind=(?:pool_return|postcard)$/.test(next);
        // The atlas accepts filter and pagination parameters on this single internal path.
        const atlasReturn=typeof next==='string' && next.length<=8192 && /^stamp-atlas\?[^#\s]*$/.test(next);
        window.location.replace(atlasReturn || requestReturn || receiptReturn || mailReturn || typeof next==='string'&&/^shipments\?(?:units|batch)=[1-9][0-9]*$/.test(next) || ['received', 'account', 'shipments', 'notifications', 'postcards', 'my-pool', 'dispatch', 'stamp-atlas', 'workdesk', 'address-book', 'platform'].includes(next) ? next : 'letters');
      } catch (err) { error.value = err.message; }
      finally { busy.value = false; }
    }
    return {changed, busy, error, login};
  }
}).mount('.login-content');
