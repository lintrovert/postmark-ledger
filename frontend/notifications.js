(() => {
  const base = (window.QSL_CONFIG?.apiBase || '/api').replace(/\/$/, '');
  let token = window.QSL_CONFIG?.adminToken || sessionStorage.getItem('qsl_admin_token') || '';
  async function api(kind, options = {}, retried = false) {
    const response = await fetch(`${base}/letter-mail-settings?kind=${kind}`, {...options, headers: {'Content-Type': 'application/json', 'X-Admin-Token': token}});
    if (response.status === 401 && !retried) {
      const site = await fetch(`${base}/site`).then(res => res.json());
      if (site.data?.account_login) { sessionStorage.setItem('qsl_login_return', 'notifications?kind='+kind); location.assign('login'); throw new Error(QslI18n.t('请先登录')); }
      const input = prompt(QslI18n.t('请输入管理员 Token'));
      if (input) { token = input.trim(); sessionStorage.setItem('qsl_admin_token', token); return api(kind, options, true); }
    }
    const result = await response.json(); if (!response.ok) throw new Error(result.error || QslI18n.t('通知设置不可用')); return result.data;
  }

  const languages = [['zh','中文模板'],['en','English'],['ja','日本語'],['fr','Français'],['ru','Русский']];
  const tabs = [{id:'pool_return',label:'参与人回收及回寄模板'}, {id:'postcard',label:'明信片模板'}];
  function draftOf(source = {}) {
    const draft = {enabled:!!source.enabled, bilingual:source.bilingual === true};
    for (const [code] of languages) for (const field of ['subject_', 'body_']) draft[field+code] = source[field+code] || '';
    return draft;
  }
  Vue.createApp({
    data() {
      return {languages, tabs, kind:new URLSearchParams(location.search).get('kind')==='postcard'?'postcard':'pool_return',
        draft:draftOf(), defaults:{}, target:'body_zh', variable:'', dirty:false, busy:false, retry:false,
        status:'', mailStatus:'', mailReady:false, testing:false, testStatus:''};
    },
    computed:{
      title(){return this.kind==='postcard'?'明信片寄送':'参与人回收及回寄';},
      hint(){return this.kind==='postcard'?'收件人收到实物后，可扫码签收并选填留言，签收后显示回邮地址。当前本机二维码仅供本地测试。':'求戳信不向收件机构发信。核收后由管理端预览，手动通知参与人已收到或缺失的件，以及预计寄回日期。';},
      variables(){return this.kind==='pool_return'?[['participant','参与人'],['letter_no','信件编号'],['items','逐件编码与核收状态'],['returned_date','回收日期'],['expected_send_date','预计寄回日期'],['return_address','参与人回信地址'],['site_name','站点名称']]:[['institution','收件人'],['letter_no','信件编号'],['postmark','主题'],['site_name','站点名称']];}
    },
    methods:{
      async load(){
        if(this.busy)return;
        this.busy=true; this.retry=false; this.mailReady=false; this.status=QslI18n.t('正在读取');
        try {
          const data=await api(this.kind);
          this.defaults=data.defaults; this.draft=draftOf(data.settings); this.dirty=false;
          this.variable=this.variables[0][0]; this.mailReady=data.mail_ready;
          this.mailStatus=this.mailReady?QslI18n.t('发件人：{0}',[data.from_address]):QslI18n.t('邮件服务尚未启用');
          this.status='';
        } catch(error){this.retry=true; this.status=error.message;} finally {this.busy=false;}
      },
      async switchKind(kind){
        if(this.busy || kind===this.kind || (this.dirty && !confirm('当前模板尚未保存，确认切换并放弃修改？')))return;
        this.kind=kind; this.draft=draftOf(); this.dirty=false; this.mailStatus='';
        const url=new URL(location.href); url.searchParams.set('kind',kind); history.replaceState(null,'',url);
        await this.load();
      },
      async navigate(event,kind){
        const other=this.tabs.find(tab=>tab.id!==kind).id;
        const next={Home:this.tabs[0].id,End:this.tabs[1].id,ArrowLeft:other,ArrowRight:other}[event.key];
        if(!next)return;
        event.preventDefault(); await this.switchKind(next); await this.$nextTick(); document.getElementById(this.kind+'TemplateTab').focus();
      },
      insert(){
        const field=document.getElementById(this.target);
        field.setRangeText('{'+this.variable+'}',field.selectionStart,field.selectionEnd,'end');
        this.draft[this.target]=field.value; this.dirty=true; field.focus();
      },
      restore(){
        if(!confirm('恢复当前类型的默认模板草稿？保存后才会生效。'))return;
        this.draft=draftOf({...this.defaults,enabled:this.draft.enabled}); this.dirty=true; this.status=QslI18n.t('已恢复默认草稿，尚未保存');
      },
      async save(){
        if(this.busy || this.retry)return;
        this.busy=true; this.status=QslI18n.t('正在保存');
        try {const data=await api(this.kind,{method:'PUT',body:JSON.stringify(this.draft)}); this.draft=draftOf(data.settings); this.dirty=false; this.status=QslI18n.t('模板已保存');}
        catch(error){this.status=error.message;} finally {this.busy=false;}
      },
      async testMail(){
        if(this.testing || !this.mailReady || !confirm(QslI18n.t('向已配置的管理员邮箱发送一封测试邮件？')))return;
        this.testing=true; this.testStatus=QslI18n.t('正在发送');
        try {const response=await fetch(base+'/mail-test',{method:'POST',headers:{'X-Admin-Token':token}});
          const result=await response.json(); if(!response.ok)throw Error(result.error || QslI18n.t('测试失败'));
          this.testStatus=QslI18n.t(result.data.message);
        } catch(error){this.testStatus=error.message;} finally {this.testing=false;}
      },
      beforeLeave(event){if(this.dirty){event.preventDefault();event.returnValue='';}}
    },
    mounted(){window.addEventListener('beforeunload',this.beforeLeave); this.load();},
    beforeUnmount(){window.removeEventListener('beforeunload',this.beforeLeave);}
  }).mount('#notificationApp');
})();
