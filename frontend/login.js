if (sessionStorage.getItem('qsl_password_changed') === '1') {
  sessionStorage.removeItem('qsl_password_changed');
  const notice = document.createElement('p'); notice.className = 'login-notice'; notice.setAttribute('role', 'status'); notice.textContent = QslI18n.t('密码已更新，旧会话已退出，请使用新密码登录。');
  document.getElementById('loginForm').before(notice);
}
document.getElementById('loginForm').addEventListener('submit', async event => {
  event.preventDefault();
  const button = event.target.querySelector('button[type="submit"]');
  const error = document.getElementById('loginError');
  button.disabled = true;
  event.target.setAttribute('aria-busy', 'true');
  error.textContent = '';
  try {
    const base = (window.QSL_CONFIG?.apiBase || '../backend/api').replace(/\/$/, '');
    const response = await fetch(`${base}/auth.php`, {method:'POST', headers:{'Content-Type':'application/json'}, body:JSON.stringify({username:document.getElementById('username').value.trim(), password:document.getElementById('password').value})});
    const result = await response.json();
    if (!response.ok) throw new Error(result.error || QslI18n.t('登录失败'));
    sessionStorage.setItem('qsl_admin_token', result.data.token);
    const next = new URLSearchParams(location.search).get('return') || sessionStorage.getItem('qsl_login_return');
    sessionStorage.removeItem('qsl_login_return');
    const requestReturn = typeof next==='string' && /^recover\.html\?token=[a-f0-9]{32}(?:&tenant=[a-f0-9]{32})?$/.test(next);
    const receiptReturn = typeof next==='string' && /^(?:index|postcards)\.html\?letter=[1-9][0-9]*$/.test(next);
    const mailReturn = typeof next === 'string' && /^notifications\.html\?kind=(?:postmark|postcard)$/.test(next);
    window.location.replace(requestReturn || receiptReturn || mailReturn || ['received.html', 'account.html', 'shipments.html', 'notifications.html', 'postcards.html'].includes(next) ? next : 'index.html');
  } catch (err) { error.textContent = err.message; }
  finally { button.disabled = false; event.target.setAttribute('aria-busy', 'false'); }
});
