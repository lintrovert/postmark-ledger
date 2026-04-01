window.QslAppearance = (() => {
  const assets = new URL('vendor/lucide/', document.currentScript.src);
  const system = matchMedia('(prefers-color-scheme: dark)');
  let preference = 'auto', details = {};
  try { const saved=localStorage.getItem('qsl_theme'); if(['auto','light','dark'].includes(saved))preference=saved; } catch (_) {}
  function apply() {
    document.documentElement.dataset.theme = preference==='auto' ? (system.matches?'dark':'light') : preference;
    const button=document.getElementById('themeToggle');
    if(button) {
      const dark=document.documentElement.dataset.theme==='dark';
      button.dataset.currentTheme=dark?'dark':'light';
      button.title=dark?'切换到浅色':'切换到深色';button.setAttribute('aria-label',button.title);
      button.querySelector('img').src=new URL((dark?'moon':'sun')+'.svg',assets).href;
    }
  }
  apply(); system.addEventListener('change',apply);
  window.addEventListener('storage',event=>{if(event.key==='qsl_theme'){preference=['light','dark'].includes(event.newValue)?event.newValue:'auto';apply();}});
  function render(data = details) {
    details = data || {};
    const content=document.getElementById('footerDetails'); if(!content)return;
    content.replaceChildren();
    const copyright=document.createElement('span');copyright.textContent=typeof details.copyright_text==='string'&&details.copyright_text?details.copyright_text:'© '+new Date().getFullYear()+' '+(window.QSL_FEATURES?.site_name||'求戳信管理系统');content.append(copyright);
    for(const [key,url] of [['icp_number','https://beian.miit.gov.cn/'],['police_number',details.police_url]]){
      if(typeof details[key]!=='string'||!details[key])continue;
      let safe=false;
      try{const parsed=new URL(url);safe=parsed.protocol==='https:'&&!parsed.username&&!parsed.password&&!parsed.port&&['beian.miit.gov.cn','beian.mps.gov.cn','www.beian.gov.cn'].includes(parsed.hostname);}catch(_){}
      const item=document.createElement(safe?'a':'span');item.textContent=details[key];
      if(safe){item.href=url;item.target='_blank';item.rel='noopener noreferrer';}content.append(item);
    }
  }
  document.addEventListener('DOMContentLoaded',()=>{
    const footer=document.createElement('footer');footer.className='site-footer';
    const content=document.createElement('div');content.id='footerDetails';content.className='footer-details';content.dataset.i18nSkip='';
    const credit=document.createElement('span');credit.className='footer-credit';credit.dataset.i18nSkip='';credit.textContent='Powered By ';
    const team=document.createElement('a');team.href='https://www.npcteam.com';team.textContent='NPCTeam';team.target='_blank';team.rel='noopener noreferrer';credit.append(team);
    const picker=document.createElement('div');picker.className='theme-picker';
    const button=document.createElement('button');button.id='themeToggle';button.type='button';button.className='icon-button theme-choice';button.dataset.i18nSkip='';
    const image=document.createElement('img');image.alt='';image.width=image.height=22;button.append(image);
    button.addEventListener('click',()=>{preference=document.documentElement.dataset.theme==='dark'?'light':'dark';try{localStorage.setItem('qsl_theme',preference);}catch(_){}apply();});picker.append(button);
    footer.append(content,credit,picker);document.body.append(footer);apply();render();
  });
  return {render};
})();
