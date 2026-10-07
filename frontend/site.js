(() => {
  const { createApp, ref, nextTick, watchEffect, onMounted, onUnmounted } = Vue;
  const page = location.pathname.split('/').pop() || 'letters';
  const standalone = ['parcel','return-parcel','install','stamp-map'].includes(page);
  const publicPage = standalone || ['confirm','login','register','password-reset','verify-email'].includes(page);
  const header = document.querySelector('.app-header');
  const pageTitle = document.title;
  const base = (window.QSL_CONFIG?.apiBase || '/api').replace(/\/$/, '');
  const token = () => PostmarkSession.token();
  const groups = [
    [['letters','求戳信记录','LayoutList'], ['postcards','明信片','Mail'], ['shipments','寄送与打印','Send']],
    [['stamp-atlas','邮戳地图','Image'], ['workdesk','寄送工作台','LayoutList'], ['address-book','邮局地址簿','Mail'], ['received','图片图库','Image'], ['notifications','邮件模板','Mail']],
    [['platform','账号平台','Users'], ['dispatch','分类与寄出','Send'], ['my-pool','我的参与','Users']],
    [['account','设置','Settings']]
  ];
  const languages = [['zh','中文'], ['en','English'], ['ja','日本語'], ['fr','Français'], ['ru','Русский']];
  if (!publicPage) {
    PostmarkSession.watch();
    const nav = document.createElement('nav');
    nav.id = 'siteNavigation';
    nav.className = 'site-navigation';
    nav.setAttribute('aria-label', QslI18n.t('主导航'));
    nav.dataset.i18nSkip = '';
    header.after(nav);
    document.body.classList.add('admin-shell');
  }
  document.body.classList.add('has-language-menu');
  header.dataset.i18nSkip = '';

  window.PostmarkPageCover = {
    mixins:[PostmarkLocale],
    setup() { return {heading: header.dataset.heading}; },
    template: '<section class="ledger-cover"><div class="ledger-intro"><h1>{{t(heading)}}</h1><slot></slot></div><div class="postal-art" aria-hidden="true"><i class="postal-back"></i><i class="postal-front"><b></b></i><i class="postal-cancel"></i></div></section>'
  };

  const Brand = {
    props: ['name', 'titleText'],
    template: `<a href="letters" :title="titleText">
      <img src="/assets/vendor/lucide/navigation/Mail.svg" alt="" width="36" height="36" class="qsl-logo">
      <span data-site-name>{{name}}</span></a>`
  };
  const LanguageMenu = {
    props: ['language'],
    setup() {
      const expanded = ref(false), picker = ref(null), toggle = ref(null), menu = ref(null);
      function close(focus = false) {
        expanded.value = false;
        if (focus) toggle.value.focus();
      }
      async function open() {
        expanded.value = true;
        await nextTick();
        menu.value.querySelector('[aria-checked="true"]')?.focus();
      }
      function move(event) {
        if (event.key === 'Escape' && expanded.value) {
          event.stopPropagation();
          event.preventDefault();
          close(true);
          return;
        }
        if (!['ArrowDown','ArrowUp','Home','End'].includes(event.key)) return;
        if (!expanded.value) {
          if (event.key.startsWith('Arrow')) { event.preventDefault(); open(); }
          return;
        }
        event.preventDefault();
        const buttons = Array.from(menu.value.querySelectorAll('button'));
        const next = buttons.indexOf(document.activeElement) + (event.key === 'ArrowDown' ? 1 : -1);
        buttons[event.key === 'Home' ? 0 : event.key === 'End' ? buttons.length - 1 : (next + buttons.length) % buttons.length].focus();
      }
      const outside = event => { if (!picker.value.contains(event.target)) close(); };
      onMounted(() => document.addEventListener('click', outside));
      onUnmounted(() => document.removeEventListener('click', outside));
      function choose(code) { QslI18n.setLanguage(code); close(true); }
      return {languages, expanded, picker, toggle, menu, open, close, choose, move};
    },
    template: `<div ref="picker" class="language-menu" data-i18n-skip @keydown="move" @focusout="!picker.contains($event.relatedTarget) && close()">
      <button ref="toggle" id="languageToggle" type="button" class="icon-button" title="Language" aria-label="Language" aria-haspopup="menu" aria-controls="languageOptions" :aria-expanded="expanded" @click="expanded ? close() : open()">
        <img src="/assets/vendor/lucide/globe.svg" alt="" width="22" height="22"></button>
      <div ref="menu" id="languageOptions" class="language-options" role="menu" aria-label="Language" :hidden="!expanded">
        <button v-for="[code,label] in languages" :key="code" type="button" :lang="code" :data-language="code" role="menuitemradio" tabindex="-1" :aria-checked="code === language" @click="choose(code)">{{label}}</button>
      </div></div>`
  };

  createApp({
    components: {Brand, LanguageMenu},
    setup() {
      const name = ref('求戳信管理系统'), language = ref(QslI18n.language);
      const theme = ref(document.documentElement.dataset.theme);
      const syncTheme = event => { theme.value = event.detail; };
      const accountLogin = ref(false), loggingOut = ref(false), logoutError = ref('');
      const demo = ref(false);
      const navigation = Vue.computed(() => demo.value
        ? groups.map(group => group.filter(([route]) => ['letters','postcards','received','address-book','dispatch','shipments','workdesk'].includes(route))).filter(group => group.length)
        : groups);
      const expanded = ref(false), navToggle = ref(null);
      const desktop = matchMedia('(min-width: 1101px)');
      const translate = source => { return QslI18n.t(source); };
      watchEffect(() => {
        // The catalog reads its language outside Vue.
        void language.value;
        document.title = name.value + ' · ' + translate(pageTitle);
        document.getElementById('siteNavigation')?.setAttribute('aria-label', translate('主导航'));
      });
      watchEffect(() => document.body.classList.toggle('navigation-open', expanded.value));
      const onLanguage = () => { language.value = QslI18n.language; };
      function escape(event) {
        if (event.key === 'Escape' && expanded.value) { expanded.value = false; navToggle.value.focus(); }
      }
      function resize() {
        const focused = document.getElementById('siteNavigation')?.contains(document.activeElement);
        expanded.value = false;
        if (!desktop.matches && focused) navToggle.value.focus();
      }
      async function settings() {
        const tenant = new URLSearchParams(location.search).get('tenant');
        const owner = publicPage ? tenant || 'public' : /^[a-f0-9]{32}\./.test(token()) ? token().slice(0,32) : 'root';
        const key = 'qsl-brand-v1:' + base + ':' + owner;
        try {
          const cached = JSON.parse(sessionStorage.getItem(key));
          if (cached && Date.now()-cached.at < 86400000 && typeof cached.site_name === 'string') {
            name.value = cached.site_name;
            window.QslAppearance?.render(cached.footer);
          }
        } catch {}
        const response = await fetch(base + '/site' + (tenant ? '?tenant='+encodeURIComponent(tenant) : ''),
          {headers: publicPage ? {} : {'X-Admin-Token':token()}});
        if (!response.ok) return;
        const {data} = await response.json();
        window.QSL_FEATURES = data;
        demo.value = data.read_only_demo === true;
        document.body.classList.toggle('demo-view',demo.value);
        name.value = data.site_name || name.value;
        accountLogin.value = !!data.account_login;
        window.QslAppearance?.render(data.footer);
        try { sessionStorage.setItem(key, JSON.stringify({at:Date.now(),site_name:name.value,footer:data.footer})); } catch {}
      }
      async function logout() {
        if (loggingOut.value) return;
        loggingOut.value = true;
        try {
          const result = await fetch(base+'/auth?action=logout', {method:'POST', headers:{'X-Admin-Token':token()}});
          if (!result.ok && result.status !== 401) throw Error(translate('退出失败，请重试'));
          PostmarkSession.clear();
          location.replace('login');
        } catch (error) { logoutError.value = error.message; }
        finally { loggingOut.value = false; }
      }
      onMounted(() => {
        window.addEventListener('qsl-language-change', onLanguage);
        window.addEventListener('qsl-theme-change', syncTheme);
        document.addEventListener('keydown', escape);
        desktop.addEventListener('change', resize);
        if (!standalone) settings().catch(() => {});
      });
      onUnmounted(() => {
        window.removeEventListener('qsl-language-change', onLanguage);
        window.removeEventListener('qsl-theme-change', syncTheme);
        document.removeEventListener('keydown', escape);
        desktop.removeEventListener('change', resize);
      });
      return {name, language, theme, toggleTheme:QslAppearance.toggle, accountLogin, loggingOut, logoutError, logout, expanded, navToggle, publicPage, page,
        hasCover: page==='stamp-map' || groups.some(group => group.some(([route]) => route === page)), heading: header.dataset.heading, groups:navigation, demo, translate, activePage: page === 'recover' ? 'letters' : page};
    },
    template: `
      <button v-if="!publicPage" ref="navToggle" type="button" id="navigationToggle" class="icon-button navigation-toggle" aria-controls="siteNavigation" :aria-expanded="expanded" :aria-label="translate('主导航')" :title="translate('主导航')" @click="expanded = !expanded">
        <img :src="'/assets/vendor/lucide/navigation/'+(expanded?'X':'Menu')+'.svg'" alt="" width="20" height="20"></button>
      <div :class="{'login-brand': !heading}"><Brand class="site-home-link" :name="name" :title-text="translate('返回主页')" /><h1 v-if="heading && !hasCover">{{translate(heading)}}</h1></div>
      <nav class="header-actions"><a v-if="page === 'register'" href="login">{{translate('登录')}}</a>
        <span v-if="demo">{{translate('只读演示')}}</span>
        <button v-if="!publicPage && accountLogin" type="button" class="text-button logout-button" :title="logoutError || translate('退出登录')" :disabled="loggingOut" @click="logout"><img class="logout-icon" src="/assets/vendor/lucide/navigation/LogOut.svg" width="18" height="18" alt=""><span class="logout-label">{{logoutError || translate('退出登录')}}</span></button></nav>
      <div class="site-tools">
        <div class="theme-picker"><button id="themeToggle" class="icon-button theme-choice" type="button" :data-current-theme="theme"
          :title="translate(theme === 'dark' ? '切换到浅色' : '切换到深色')" :aria-label="translate(theme === 'dark' ? '切换到浅色' : '切换到深色')" @click="toggleTheme">
          <img :src="'/assets/vendor/lucide/'+(theme === 'dark' ? 'moon' : 'sun')+'.svg'" alt="" width="21" height="21"></button></div>
        <LanguageMenu :language="language" /></div>
      <Teleport v-if="!publicPage" to="#siteNavigation">
        <Brand class="navigation-brand" :name="name" :title-text="translate('返回主页')" />
        <div class="navigation-group" v-for="group in groups" :key="group[0][0]">
          <a v-for="[href,label,icon] in group" :key="href" :href="href" :aria-current="href === activePage ? 'page' : null">
            <img :src="'/assets/vendor/lucide/navigation/'+icon+'.svg'" alt="" width="18" height="18"><span>{{translate(label)}}</span>
          </a></div></Teleport>`
  }).mount(header);
})();
