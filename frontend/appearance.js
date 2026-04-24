window.QslAppearance = (() => {
  const system = matchMedia('(prefers-color-scheme: dark)');
  let preference = 'auto', details = {}, footerState;
  try {
    const saved = localStorage.getItem('qsl_theme');
    if (['auto','light','dark'].includes(saved)) preference = saved;
  } catch {}
  function apply() {
    const theme = preference === 'auto' ? (system.matches ? 'dark' : 'light') : preference;
    document.documentElement.dataset.theme = theme;
    window.dispatchEvent(new CustomEvent('qsl-theme-change', {detail:theme}));
  }
  function toggle() {
    preference = document.documentElement.dataset.theme === 'dark' ? 'light' : 'dark';
    try { localStorage.setItem('qsl_theme', preference); } catch {}
    apply();
  }
  apply();
  system.addEventListener('change', apply);
  window.addEventListener('storage', event => {
    if (event.key !== 'qsl_theme' && event.key !== null) return;
    preference = ['light','dark'].includes(event.newValue) ? event.newValue : 'auto';
    apply();
  });
  function render(data = details) {
    details = data || {};
    if (footerState) footerState.value = {...details};
  }
  function safeRegistrationUrl(value) {
    try {
      const url = new URL(value);
      if (url.protocol === 'https:' && !url.username && !url.password && !url.port &&
          ['beian.miit.gov.cn','beian.mps.gov.cn','www.beian.gov.cn'].includes(url.hostname)) return url.href;
    } catch {}
    return null;
  }
  document.addEventListener('DOMContentLoaded', () => {
    const footer = document.createElement('footer');
    footer.className = 'site-footer';
    document.body.append(footer);
    Vue.createApp({
      setup() {
        footerState = Vue.shallowRef(details);
        const copyright = Vue.computed(() => footerState.value.copyright_text || '© '+new Date().getFullYear()+' '+(window.QSL_FEATURES?.site_name || '求戳信管理系统'));
        const links = Vue.computed(() => [
          {key:'icp', text:footerState.value.icp_number, href:'https://beian.miit.gov.cn/'},
          {key:'police', text:footerState.value.police_number, href:safeRegistrationUrl(footerState.value.police_url)}
        ].filter(item => typeof item.text === 'string' && item.text));
        return {copyright, links};
      },
      template: `<div id="footerDetails" class="footer-details" data-i18n-skip><span>{{copyright}}</span>
        <template v-for="item in links" :key="item.key"><a v-if="item.href" :href="item.href" target="_blank" rel="noopener noreferrer">{{item.text}}</a><span v-else>{{item.text}}</span></template></div>
        <span class="footer-credit" data-i18n-skip>Powered By <a href="https://www.npcteam.com" target="_blank" rel="noopener noreferrer">NPCTeam</a></span>`
    }).mount(footer);
  });
  return {render, toggle};
})();
