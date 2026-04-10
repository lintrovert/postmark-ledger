const qslPublicPage = /\/(confirm|parcel|return-parcel|login|register|password-reset)\.html$/.test(location.pathname);
const qslDefaultSiteName = '求戳信管理系统';
const postmarkMode=window.QSL_CONFIG?.product==='postmark';
const qslPageTitle = location.pathname.endsWith('/index.html') ? '求戳信记录' : document.title;
function qslBrandMark() {
  const mark=document.createElement('img');mark.src='vendor/lucide/navigation/Mail.svg';mark.className='qsl-logo';mark.alt='';mark.width=mark.height=36;return mark;
}
function updateSiteTitle() {
  document.title = `${window.QSL_FEATURES?.site_name || qslDefaultSiteName} · ${QslI18n.t(qslPageTitle)}`;
}
window.addEventListener('qsl-language-change',updateSiteTitle);
function mountSiteNavigation(authenticated = !qslPublicPage) {
  const page = location.pathname.split('/').pop() || 'index.html';
  let header = document.querySelector('.app-header');
  if (!header) {
    header = document.createElement('header');
    header.className = 'app-header public-header';
    document.body.prepend(header);
  }
  if (!header.querySelector('[data-site-name]')) {
    const title=header.querySelector('h1');
    const group=title?.parentElement===header?document.createElement('div'):title?.parentElement||header;
    if(title&&group.parentElement!==header&&group!==header){header.insertBefore(group,title);group.append(title);}
    const name=document.createElement('p');name.className='eyebrow';name.dataset.siteName='';
    group.prepend(name);
  }
  header.querySelectorAll('[data-site-name]').forEach(el=>el.textContent=window.QSL_FEATURES?.site_name||qslDefaultSiteName);
  header.querySelectorAll('.login-brand-mark').forEach(el=>el.remove());
  header.querySelectorAll('[data-site-name]').forEach(el=>{
    if(el.closest('.site-home-link'))return;
    const link=document.createElement('a');link.className='site-home-link';link.href='index.html';link.title='返回主页';
    const text=document.createElement('span');text.dataset.siteName='';text.textContent=el.textContent;
    link.append(qslBrandMark(),text);el.replaceWith(link);
  });
  let actions = header.querySelector('.header-actions');
  if (!actions) {
    actions = document.createElement('div');
    actions.className = 'header-actions';
    header.append(actions);
  }
  if (authenticated && !document.getElementById('siteNavigation')) {
    actions.querySelectorAll('a').forEach(link => link.remove());
    const nav = document.createElement('nav');
    nav.id = 'siteNavigation'; nav.className = 'site-navigation'; nav.setAttribute('aria-label', '主导航');
    document.body.classList.add('admin-shell');
    const brand = document.createElement('a'); brand.className = 'navigation-brand';brand.href='index.html';brand.title='返回主页';
    const mark = qslBrandMark();
    const brandText = document.createElement('span'); brandText.textContent = window.QSL_FEATURES?.site_name||qslDefaultSiteName; brandText.dataset.siteName = '';
    brand.append(mark, brandText); nav.append(brand);
    const entries=[['index.html','求戳信记录'],['postcards.html','明信片'],['shipments.html','寄送与打印'],['received.html','图片图库'],['account.html','账号与回邮地址'],['notifications.html','邮件模板'],['platform.html','账号平台']];
    const icons=['LayoutList','Mail','Send','Image','Settings','Mail','Users'];
    let group;
    for (const [index, [href, label, feature]] of entries.entries()) {
      if ([0,3,6].includes(index)) {
        group = document.createElement('div'); group.className = 'navigation-group'; nav.append(group);
      }
      const link = document.createElement('a'); link.href = href;
      const icon = document.createElement('img'); icon.src = 'vendor/lucide/navigation/' + icons[index] + '.svg'; icon.alt = ''; icon.width = icon.height = 18;
      const text = document.createElement('span'); text.textContent = label; link.append(icon, text);
      if (feature) { link.dataset.navFeature = feature; if (!qslPublicPage) link.dataset.requires = feature; }
      if (href === page || (page === 'recover.html' && href === 'index.html')) link.setAttribute('aria-current', 'page');
      group.append(link);
    }
    header.after(nav);
    const toggle = document.createElement('button'); toggle.id = 'navigationToggle'; toggle.className = 'icon-button navigation-toggle'; toggle.type = 'button';
    toggle.setAttribute('aria-controls', 'siteNavigation'); toggle.setAttribute('aria-expanded', 'false'); toggle.setAttribute('aria-label', '主导航'); toggle.title = '主导航';
    const menuIcon = document.createElement('img'); menuIcon.src = 'vendor/lucide/navigation/Menu.svg'; menuIcon.alt = ''; menuIcon.width = menuIcon.height = 20; toggle.append(menuIcon); header.prepend(toggle);
    const close = () => { document.body.classList.remove('navigation-open'); toggle.setAttribute('aria-expanded','false'); menuIcon.src='vendor/lucide/navigation/Menu.svg'; };
    toggle.addEventListener('click', () => {
      const open = document.body.classList.toggle('navigation-open'); toggle.setAttribute('aria-expanded',String(open)); menuIcon.src='vendor/lucide/navigation/'+(open?'X':'Menu')+'.svg';
    });
    document.addEventListener('keydown', event => { if(event.key==='Escape' && document.body.classList.contains('navigation-open')) { close(); toggle.focus(); } });
    const desktop = matchMedia('(min-width: 1101px)');
    desktop.addEventListener('change', () => { const focusInNav=nav.contains(document.activeElement); close(); if(!desktop.matches && focusInNav)toggle.focus(); });
    QslI18n.translate(nav);
  }
  if (!document.getElementById('languageToggle')) {
    document.body.classList.add('has-language-menu');
    const picker = document.createElement('div'); picker.className = 'language-menu'; picker.dataset.i18nSkip = '';
    const toggle = document.createElement('button'); toggle.id = 'languageToggle'; toggle.type = 'button'; toggle.className = 'icon-button';
    toggle.title = 'Language'; toggle.setAttribute('aria-label', 'Language'); toggle.setAttribute('aria-haspopup', 'menu');
    toggle.setAttribute('aria-controls', 'languageOptions'); toggle.setAttribute('aria-expanded', 'false');
    const icon = document.createElement('img'); icon.src = 'vendor/lucide/globe.svg'; icon.alt = ''; icon.width = icon.height = 22; toggle.append(icon);
    const menu = document.createElement('div'); menu.id = 'languageOptions'; menu.className = 'language-options'; menu.hidden = true;
    menu.setAttribute('role', 'menu'); menu.setAttribute('aria-label', 'Language');
    const close = (focus = false) => { menu.hidden = true; toggle.setAttribute('aria-expanded', 'false'); if (focus) toggle.focus(); };
    const sync = () => menu.querySelectorAll('button').forEach(button => button.setAttribute('aria-checked', String(button.dataset.language === QslI18n.language)));
    for (const [value, text] of [['zh','中文'],['en','English'],['ja','日本語'],['fr','Français'],['ru','Русский']]) {
      const button = document.createElement('button'); button.type = 'button'; button.textContent = text; button.lang = value;
      button.dataset.language = value; button.setAttribute('role', 'menuitemradio'); button.tabIndex = -1;
      button.addEventListener('click', () => { QslI18n.setLanguage(value); close(true); }); menu.append(button);
    }
    const open = () => { menu.hidden = false; toggle.setAttribute('aria-expanded', 'true'); menu.querySelector('[aria-checked="true"]').focus(); };
    toggle.addEventListener('click', () => menu.hidden ? open() : close());
    toggle.addEventListener('keydown', event => { if (['ArrowDown','ArrowUp'].includes(event.key)) { event.preventDefault(); open(); } });
    picker.addEventListener('keydown', event => {
      if (event.key === 'Escape') { event.preventDefault(); event.stopPropagation(); close(true); }
      if (menu.hidden || !['ArrowDown','ArrowUp','Home','End'].includes(event.key)) return;
      event.preventDefault();
      const buttons = [...menu.querySelectorAll('button')], index = buttons.indexOf(document.activeElement);
      buttons[event.key === 'Home' ? 0 : event.key === 'End' ? buttons.length - 1 : (index + (event.key === 'ArrowDown' ? 1 : -1) + buttons.length) % buttons.length].focus();
    });
    document.addEventListener('click', event => { if (!picker.contains(event.target)) close(); });
    picker.addEventListener('focusout', event => { if (!picker.contains(event.relatedTarget)) close(); });
    window.addEventListener('qsl-language-change', sync);
    picker.append(toggle, menu); header.append(picker); sync();
  }
}
mountSiteNavigation();
updateSiteTitle();
async function loadSiteSettings() {
  const base = (window.QSL_CONFIG?.apiBase || '../backend/api').replace(/\/$/, '');
  const tenant = new URLSearchParams(location.search).get('tenant');
  const token = sessionStorage.getItem('qsl_admin_token') || window.QSL_CONFIG?.adminToken || '';
  const owner = qslPublicPage ? tenant || 'public' : /^[a-f0-9]{32}\./.test(token) ? token.slice(0,32) : 'root';
  const brandKey = `qsl-brand-v1:${base}:${owner}`;
  try {
    const cached = JSON.parse(sessionStorage.getItem(brandKey) || 'null');
    if (cached && Date.now() - cached.at < 86400000 && typeof cached.site_name === 'string') {
      document.querySelectorAll('[data-site-name]').forEach(el => { el.textContent = cached.site_name; });
      document.title = `${cached.site_name} · ${QslI18n.t(qslPageTitle)}`;
      window.QslAppearance?.render(cached.footer);
    }
  } catch (_) {}
  const response = await fetch(`${base}/site.php${tenant ? '?tenant='+encodeURIComponent(tenant) : ''}`, {headers: qslPublicPage ? {} : {'X-Admin-Token':sessionStorage.getItem('qsl_admin_token') || window.QSL_CONFIG?.adminToken || ''}});
  if (!response.ok) return;
  const {data} = await response.json();
  try { sessionStorage.setItem(brandKey, JSON.stringify({at:Date.now(),site_name:data.site_name,footer:data.footer})); } catch (_) {}
  window.QSL_FEATURES=data;
  window.QslAppearance?.render(data.footer);
  document.querySelectorAll('[data-site-name]').forEach(el => { el.textContent = data.site_name; });
  updateSiteTitle();
  if (!qslPublicPage) mountSiteActions(base, data);
}
function mountSiteActions(base, data, authenticated = !qslPublicPage) {
  const nav = authenticated ? document.querySelector('.header-actions') : null;
  if (data.account_login && nav) {
    const button = document.createElement('button');
    button.className = 'text-button'; button.textContent = '退出登录'; button.type = 'button';
    button.addEventListener('click', async () => {
      button.disabled = true;
      try {
        const result = await fetch(`${base}/auth.php?action=logout`, {method:'POST',headers:{'X-Admin-Token':sessionStorage.getItem('qsl_admin_token') || ''}});
        if (!result.ok && result.status !== 401) throw new Error(QslI18n.t('退出失败，请重试'));
        sessionStorage.removeItem('qsl_admin_token'); window.location.replace('login.html');
      } catch (error) { button.textContent = QslI18n.t(error.message); button.disabled = false; }
    });
    nav.append(button);
  }
  if (nav) QslI18n.translate(nav);
}
loadSiteSettings().catch(() => {});
