window.QslI18n = (() => {
  const supported = ['zh', 'en', 'ja', 'fr', 'ru'];
  const normalize = value => String(value || '').toLowerCase().split(/[-_]/)[0];
  let saved = '';
  try { saved = localStorage.getItem('qsl_language') || ''; } catch (_) {}
  let language = supported.includes(saved) ? saved : (navigator.languages || [navigator.language]).map(normalize).find(code => supported.includes(code)) || 'zh';
  const texts = new WeakMap(), attrs = new WeakMap();
  function t(source, values = []) {
    return inLanguage(source,language,values);
  }
  function inLanguage(source,code,values=[]) {
    const translated = window.QSL_TRANSLATIONS?.[source]?.[code] || source;
    return translated.replace(/\{(\d+)\}/g, (match, index) => index < values.length ? String(values[index]) : match);
  }
  function translate(root = document) {
    const walk = document.createTreeWalker(root, NodeFilter.SHOW_TEXT);
    while (walk.nextNode()) {
      const node = walk.currentNode;
      if (node.parentElement?.closest('script,style,textarea,[data-site-name],[data-i18n-skip]')) continue;
      const source = texts.get(node) ?? node.textContent;
      const key = source.trim();
      if (!window.QSL_TRANSLATIONS?.[key]) continue;
      texts.set(node, source);
      node.textContent = source.replace(key, t(key));
    }
    for (const el of root.querySelectorAll('*')) {
      if (el.closest('[data-i18n-skip]')) continue;
      const original = attrs.get(el) || {};
      for (const name of ['title', 'placeholder', 'aria-label', 'alt']) {
        const source = original[name] ?? el.getAttribute(name);
        if (!source || !window.QSL_TRANSLATIONS?.[source]) continue;
        original[name] = source; el.setAttribute(name, t(source));
      }
      attrs.set(el, original);
    }
  }
  function html(source) {
    const template = document.createElement('template'); template.innerHTML = source;
    translate(template.content); return template.innerHTML;
  }
  function setLanguage(value) {
    const code = normalize(value);
    if (!supported.includes(code)) return;
    language = code;
    try { localStorage.setItem('qsl_language', code); } catch (_) {}
    document.documentElement.lang = code === 'zh' ? 'zh-Hans' : code;
    translate(); window.dispatchEvent(new CustomEvent('qsl-language-change', {detail: code}));
  }
  document.documentElement.lang = language === 'zh' ? 'zh-Hans' : language;
  document.addEventListener('DOMContentLoaded', () => translate());
  return {t, inLanguage, html, translate, setLanguage, get language() {return language;}, supported};
})();

window.PostmarkLocale = {
  data:()=>({viewLanguage:QslI18n.language}),
  methods:{
    t(source,values=[]){return QslI18n.inLanguage(source,this.viewLanguage,values);},
    noticeText(value){return Array.isArray(value)?this.t(value[0],value.slice(1)):this.t(value||'');},
    changeViewLanguage(event){this.viewLanguage=event.detail;}
  },
  mounted(){window.addEventListener('qsl-language-change',this.changeViewLanguage);},
  beforeUnmount(){window.removeEventListener('qsl-language-change',this.changeViewLanguage);}
};
