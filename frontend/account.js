const accountBase = (window.QSL_CONFIG?.apiBase || '../backend/api').replace(/\/$/, '');
let accountToken = window.QSL_CONFIG?.adminToken || sessionStorage.getItem('qsl_admin_token') || '';
const accountFields = document.getElementById('accountFields');
const accountStatus = document.getElementById('accountStatus');
const accountReload = document.getElementById('accountReload');
const emailFields = document.getElementById('accountEmailFields');
const passwordFields = document.getElementById('accountPasswordFields');
const sessionsFields = document.getElementById('accountSessionsFields');
let credentialsEditable = false, credentialsBusy = false;

async function accountRequest(options = {}, retried = false, path = 'account.php') {
  const response = await fetch(`${accountBase}/${path}`, {...options, headers: {'Content-Type': 'application/json', 'X-Admin-Token': accountToken}});
  if (response.status === 401 && !retried) {
    const site = await fetch(`${accountBase}/site.php`).then(result => result.json());
    if (site.data?.account_login) {
      sessionStorage.setItem('qsl_login_return', 'account.html'); location.assign('login.html'); throw new Error(QslI18n.t('请先登录'));
    }
    const token = prompt(QslI18n.t('请输入管理员 Token'));
    if (token) { accountToken = token.trim(); sessionStorage.setItem('qsl_admin_token', accountToken); return accountRequest(options, true, path); }
  }
  const result = await response.json();
  if (!response.ok) throw new Error(result.error || QslI18n.t('账号设置读取失败'));
  return result.data;
}

function fillAccount(data) {
  document.getElementById('accountUsername').textContent = data.username;
  document.getElementById('accountEmail').textContent = data.email || QslI18n.t('未设置');
  document.getElementById('returnAddressInput').value = data.return_address;
  window.dispatchEvent(new CustomEvent('qsl-account-loaded', {detail: data}));
}

async function loadAccount() {
  accountFields.disabled = true; accountReload.hidden = true; accountStatus.textContent = QslI18n.t('正在读取');
  credentialsEditable = false;
  emailFields.disabled = passwordFields.disabled = sessionsFields.disabled = true;
  try {
    const data = await accountRequest(); fillAccount(data); accountFields.disabled = false; accountStatus.textContent = '';
    credentialsEditable = data.credentials_editable === true;
    emailFields.disabled = passwordFields.disabled = sessionsFields.disabled = !credentialsEditable;
    document.getElementById('adminEmailInput').value = data.email || '';
    document.getElementById('credentialAvailability').textContent = credentialsEditable ? '' : QslI18n.t('当前为 Token 或本地开发模式，尚未安装可修改的管理员账号。');
  }
  catch (error) { accountStatus.textContent = QslI18n.t(error.message); accountReload.hidden = false; }
}
document.getElementById('accountForm').addEventListener('submit', async event => {
  event.preventDefault();
  if (accountFields.disabled) return;
  accountFields.disabled = true; accountStatus.textContent = QslI18n.t('正在保存');
  try {
    fillAccount(await accountRequest({method: 'PUT', body: JSON.stringify({return_address:document.getElementById('returnAddressInput').value.trim()})}));
    accountStatus.textContent = '回邮地址已保存';
  } catch (error) { accountStatus.textContent = QslI18n.t(error.message); }
  finally { accountFields.disabled = false; }
});
accountReload.onclick = loadAccount;
async function updateCredentials(event, action) {
  event.preventDefault();
  if (!credentialsEditable || credentialsBusy) return;
  const sessionAction = action === 'revoke_others' || action === 'revoke_session';
  const status = document.getElementById(sessionAction ? 'accountSessionsStatus' : action === 'email' ? 'accountEmailStatus' : 'accountPasswordStatus');
  const current = document.getElementById(sessionAction ? 'sessionsCurrentPassword' : action === 'email' ? 'emailCurrentPassword' : 'passwordCurrentPassword');
  const input = {action, current_password: current.value};
  if (action === 'revoke_session') input.session_id = event.submitter?.dataset.sessionId || '';
  status.textContent = ''; status.dataset.error = 'true';
  if (action === 'email') input.email = document.getElementById('adminEmailInput').value.trim();
  else if (action === 'password') {
    input.new_password = document.getElementById('newPassword').value;
    input.new_password_confirm = document.getElementById('newPasswordConfirm').value;
    if (!QslPasswordPolicy.valid(input.new_password)) { status.textContent = QslI18n.t(QslPasswordPolicy.message); return; }
    if (input.new_password !== input.new_password_confirm) { status.textContent = QslI18n.t('两次新密码不一致。'); return; }
    if (input.new_password === input.current_password) { status.textContent = QslI18n.t('新密码不能与当前密码相同。'); return; }
  }
  credentialsBusy = true; emailFields.disabled = passwordFields.disabled = sessionsFields.disabled = true; status.textContent = QslI18n.t('正在更新'); status.dataset.error = 'false';
  if (sessionAction) { sessionsGeneration++; sessionsLoading = false; document.getElementById('sessionList').replaceChildren(); }
  try {
    const data = await accountRequest({method: 'POST', body: JSON.stringify(input)}, false, 'account-security.php');
    if (data.reauthenticate) {
      credentialsEditable = false; sessionStorage.removeItem('qsl_admin_token');
      sessionStorage.setItem('qsl_password_changed', '1'); sessionStorage.setItem('qsl_login_return', 'account.html');
      location.replace('login.html');
    } else if (sessionAction) {
      status.textContent = `已退出 ${data.revoked_sessions} 个其他登录，本次登录已保留。`;
    } else {
      document.getElementById('accountEmail').textContent = data.email || QslI18n.t('未设置');
      document.getElementById('adminEmailInput').value = data.email || ''; status.textContent = QslI18n.t('管理员邮箱已更新');
      window.dispatchEvent(new Event('qsl-account-email-changed'));
    }
  } catch (error) { status.textContent = QslI18n.t(error.message); status.dataset.error = 'true'; }
  finally {
    for (const id of ['emailCurrentPassword', 'passwordCurrentPassword', 'newPassword', 'newPasswordConfirm', 'sessionsCurrentPassword']) document.getElementById(id).value = '';
    credentialsBusy = false; emailFields.disabled = passwordFields.disabled = sessionsFields.disabled = !credentialsEditable;
    if (sessionAction && document.getElementById('sessionDetails').open) await loadSessions();
  }
}
document.getElementById('accountEmailForm').addEventListener('submit', event => updateCredentials(event, 'email'));
document.getElementById('accountPasswordForm').addEventListener('submit', event => updateCredentials(event, 'password'));
document.getElementById('accountSessionsForm').addEventListener('submit', event => updateCredentials(event, event.submitter?.dataset.sessionId ? 'revoke_session' : 'revoke_others'));
let sessionsLoading = false, sessionsGeneration = 0;
async function loadSessions() {
  if (!credentialsEditable || sessionsLoading) return;
  sessionsLoading = true;
  const generation = ++sessionsGeneration;
  const list = document.getElementById('sessionList'), status = document.getElementById('sessionListStatus');
  list.replaceChildren(); status.textContent = '正在读取';
  document.getElementById('sessionsRefresh').disabled = true;
  try {
    const data = await accountRequest({}, false, 'account-sessions.php');
    if (generation !== sessionsGeneration) return;
    if (!Array.isArray(data.sessions)) throw new Error('会话列表响应无效。');
    for (const session of data.sessions) {
      const row = document.createElement('div'); row.className = 'account-session-row';
      const info = document.createElement('div'), title = document.createElement('strong'), expiry = document.createElement('div');
      title.textContent = session.current ? '本次登录' : '其他登录';
      const date = new Date(session.expires_at);
      expiry.textContent = `到期时间：${Number.isNaN(date.getTime()) ? '未知' : date.toLocaleString()}`;
      info.append(title);
      for (const [key, label] of [['created_at', '登录时间'], ['last_seen_at', '最近访问']]) {
        const line = document.createElement('div'), value = session[key] ? new Date(session[key]) : null;
        line.textContent = `${label}：${value && !Number.isNaN(value.getTime()) ? value.toLocaleString() : '未记录'}`;
        info.append(line);
      }
      const agent = document.createElement('div'); agent.textContent = `浏览器标识：${session.user_agent || '未记录'}`;
      info.append(expiry, agent); row.append(info);
      if (!session.current) {
        const button = document.createElement('button'); button.type = 'submit'; button.className = 'text-button';
        button.textContent = '退出此登录'; button.dataset.sessionId = session.id; row.append(button);
      }
      list.append(row);
    }
    status.textContent = data.has_more ? '当前显示最近 100 个有效会话。' : data.sessions.length ? '' : '暂无有效会话。';
  } catch (error) { if (generation === sessionsGeneration) { list.replaceChildren(); status.textContent = error.message; } }
  finally { if (generation === sessionsGeneration) { sessionsLoading = false; document.getElementById('sessionsRefresh').disabled = false; } }
}
document.getElementById('sessionsRefresh').onclick = loadSessions;
document.getElementById('sessionDetails').ontoggle = () => { if (document.getElementById('sessionDetails').open) void loadSessions(); };
loadAccount();
const appearanceFields=document.getElementById('appearanceFields'),appearanceStatus=document.getElementById('appearanceStatus');
const appearanceInputs={copyright_text:'copyrightText',icp_number:'icpNumber',police_number:'policeNumber',police_url:'policeUrl'};
function fillAppearance(data){for(const [key,id] of Object.entries(appearanceInputs))document.getElementById(id).value=data[key]||'';}
accountRequest({},false,'appearance.php').then(data=>{fillAppearance(data);appearanceFields.disabled=false;}).catch(e=>appearanceStatus.textContent=e.message);
document.getElementById('appearanceForm').onsubmit=async e=>{
  e.preventDefault();if(appearanceFields.disabled)return;appearanceFields.disabled=true;
  try{const input=Object.fromEntries(Object.entries(appearanceInputs).map(([key,id])=>[key,document.getElementById(id).value]));
    const data=await accountRequest({method:'PUT',body:JSON.stringify(input)},false,'appearance.php');fillAppearance(data);window.QslAppearance?.render(data);appearanceStatus.textContent='页脚信息已保存';
  }catch(error){appearanceStatus.textContent=error.message;}finally{appearanceFields.disabled=false;}
};
