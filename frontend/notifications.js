(() => {
  const byId = id => document.getElementById(id), fields = byId('notificationSettingsFields'), status = byId('notificationSettingsStatus');
  const base = (window.QSL_CONFIG?.apiBase || '../backend/api').replace(/\/$/, '');
  const mailTest = byId('notificationMailTest');
  const kindButtons=[...document.querySelectorAll('[data-mail-kind]')];
  let kind=new URLSearchParams(location.search).get('kind')==='postcard'?'postcard':'postmark',dirty=false;
  function showKind(){
    for(const button of kindButtons){const selected=button.dataset.mailKind===kind;button.setAttribute('aria-selected',String(selected));button.tabIndex=selected?0:-1;}
    const title=kind==='postcard'?'明信片':'求戳信';
    byId('notificationTemplateTitle').textContent=title+'通知模板';
    byId('notificationSave').textContent='保存'+title+'模板';
    byId('notificationTemplateHint').textContent=kind==='postcard'?'收件人收到实物后，可扫码签收并选填留言，签收后显示回邮地址。当前本机二维码仅供本地测试。':'求戳信二维码仅供本人回收后登录登记；邮件不得要求收件机构扫码签收。';
    byId('notificationSettingsForm').setAttribute('aria-labelledby',kind+'TemplateTab');
    const url=new URL(location.href);url.searchParams.set('kind',kind);history.replaceState(null,'',url);
  }
  for (const [code, name] of [['ja','日本語'],['fr','Français'],['ru','Русский']]) {
    const section = document.createElement('section'); section.className = 'account-settings-section';
    const heading = document.createElement('h2'); heading.textContent = name; section.append(heading);
    for (const [kind, label] of [['subject','主题'],['body','正文']]) {
      const wrapper = document.createElement('label'); wrapper.append(QslI18n.t(label));
      const input = document.createElement(kind === 'subject' ? 'input' : 'textarea');
      input.id = `${kind}_${code}`; input.required = true; input.maxLength = kind === 'subject' ? 200 : 16000;
      if (kind === 'body') input.rows = 13;
      wrapper.append(input); section.append(wrapper);
    }
    fields.insertBefore(section, document.querySelector('.notification-template-tools'));
  }
  const keys = ['zh','en','ja','fr','ru'].flatMap(code => ['subject_'+code,'body_'+code]); let defaults, target = byId('body_zh');
  let token = window.QSL_CONFIG?.adminToken || sessionStorage.getItem('qsl_admin_token') || '';
  async function api(options = {}, retried = false) {
    const response = await fetch(`${base}/letter-mail-settings.php?kind=${kind}`, {...options, headers: {'Content-Type': 'application/json', 'X-Admin-Token': token}});
    if (response.status === 401 && !retried) {
      const site = await fetch(`${base}/site.php`).then(res => res.json());
      if (site.data?.account_login) { sessionStorage.setItem('qsl_login_return', 'notifications.html?kind='+kind); location.assign('login.html'); throw new Error(QslI18n.t('请先登录')); }
      const input = prompt(QslI18n.t('请输入管理员 Token'));
      if (input) { token = input.trim(); sessionStorage.setItem('qsl_admin_token', token); return api(options, true); }
    }
    const result = await response.json(); if (!response.ok) throw new Error(result.error || QslI18n.t('通知设置不可用')); return result.data;
  }
  function fill(data) { for (const key of keys) byId(key).value = data[key] || ''; byId('notificationEnabled').checked = data.enabled; byId('notificationBilingual').checked = data.bilingual === true; }
  async function load() {
    fields.disabled = true; status.textContent = QslI18n.t('正在读取'); byId('notificationSettingsReload').hidden = true;
    kindButtons.forEach(button=>button.disabled=true);
    if (mailTest) mailTest.disabled = true;
    try { const data = await api(); defaults = data.defaults; fill(data.settings); byId('notificationMailStatus').textContent = data.mail_ready ? QslI18n.t("发件人：{0}", [data.from_address]) : QslI18n.t('邮件服务尚未启用'); if (mailTest) mailTest.disabled = !data.mail_ready; fields.disabled = false; status.textContent = ''; dirty=false;
      const options=[['institution','收件机构 / 收件人'],['letter_no','信件编号'],['postmark','邮戳 / 主题'],['site_name','站点名称']];
      byId('notificationVariable').replaceChildren(...options.map(([value,label])=>new Option(label,value)));
    }
    catch (error) { status.textContent = QslI18n.t(error.message); byId('notificationSettingsReload').hidden = false; }
    finally {kindButtons.forEach(button=>button.disabled=false);}
  }
  byId('notificationSettingsForm').addEventListener('input',()=>dirty=true);
  for(const button of kindButtons){
    button.onclick=()=>{if(button.disabled||button.dataset.mailKind===kind)return;if(dirty&&!confirm('当前模板尚未保存，确认切换并放弃修改？'))return;kind=button.dataset.mailKind;showKind();load();};
    button.onkeydown=event=>{if(!['ArrowLeft','ArrowRight','Home','End'].includes(event.key))return;event.preventDefault();const index=kindButtons.indexOf(button),next=event.key==='Home'?0:event.key==='End'?kindButtons.length-1:(index+(event.key==='ArrowLeft'?-1:1)+kindButtons.length)%kindButtons.length;if(!kindButtons[next].disabled){kindButtons[next].focus();kindButtons[next].click();}};
  }
  for (const key of keys) byId(key).addEventListener('focus', () => {target = byId(key);});
  byId('notificationInsert').onclick = () => {target.setRangeText(`{${byId('notificationVariable').value}}`, target.selectionStart, target.selectionEnd, 'end'); dirty=true; target.focus();};
  byId('notificationDefaults').onclick = () => { if (confirm('恢复当前类型的默认模板草稿？保存后才会生效。')) { const enabled = byId('notificationEnabled').checked; fill({...defaults, enabled}); dirty=true; status.textContent = QslI18n.t('已恢复默认草稿，尚未保存'); } };
  byId('notificationSettingsForm').onsubmit = async event => {
    event.preventDefault(); if (fields.disabled) return;
    const input = {enabled: byId('notificationEnabled').checked, bilingual: byId('notificationBilingual').checked}; for (const key of keys) input[key] = byId(key).value;
    fields.disabled = true; status.textContent = QslI18n.t('正在保存');
    kindButtons.forEach(button=>button.disabled=true);
    try { const data = await api({method: 'PUT', body: JSON.stringify(input)}); fill(data.settings); dirty=false; status.textContent = QslI18n.t('模板已保存'); }
    catch (error) { status.textContent = QslI18n.t(error.message); }
    finally {fields.disabled = false;kindButtons.forEach(button=>button.disabled=false);}
  };
  if (mailTest) mailTest.onclick = async () => {
    if (!confirm(QslI18n.t('向已配置的管理员邮箱发送一封测试邮件？'))) return;
    const button = byId('notificationMailTest'), resultStatus = byId('notificationMailTestStatus');
    button.disabled = true; resultStatus.textContent = QslI18n.t('正在发送');
    try {
      const response = await fetch(`${base}/mail-test.php`, {method:'POST',headers:{'X-Admin-Token':token}});
      const result = await response.json();
      if (!response.ok) throw new Error(result.error || QslI18n.t('测试失败'));
      resultStatus.textContent = QslI18n.t(result.data.message);
    } catch (error) { resultStatus.textContent = QslI18n.t(error.message); }
    finally { button.disabled = false; }
  };
  window.addEventListener('beforeunload',event=>{if(dirty){event.preventDefault();event.returnValue='';}});
  byId('notificationSettingsReload').onclick = load; showKind();load();
})();
