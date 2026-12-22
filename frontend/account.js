const accountBase = (window.QSL_CONFIG?.apiBase || '/api').replace(/\/$/, '');
let accountToken = PostmarkSession.token();
async function accountRequest(options = {}, retried = false, path = 'account') {
  const response = await fetch(`${accountBase}/${path}`, {...options, headers: {'Content-Type': 'application/json', 'X-Admin-Token': accountToken}});
  if (response.status === 401 && !retried) {
    const site = await fetch(`${accountBase}/site`).then(result => result.json());
    if (site.data?.account_login) {
      sessionStorage.setItem('qsl_login_return', 'account'); location.assign('login'); throw new Error(QslI18n.t('请先登录'));
    }
    const token = prompt(QslI18n.t('请输入管理员 Token'));
    if (token) { accountToken = token.trim(); sessionStorage.setItem('qsl_admin_token', accountToken); return accountRequest(options, true, path); }
  }
  const result = await response.json();
  if (!response.ok) throw new Error(result.error || QslI18n.t('账号设置读取失败'));
  return result.data;
}

Vue.createApp({
  mixins:[accountVerification,accountAudit],
  data:()=>({requestedPage:location.hash.startsWith('#email')?'email':(new URLSearchParams(location.search).get('section') || 'profile'),loaded:false,addressBusy:false,retry:false,username:'',email:'',address:'',emailDraft:'',status:'正在读取',
    editable:false,credentialBusy:false,messages:{email:'',password:'',sessions:''},errors:{},
    siteUrl:null,siteUrlStatus:'',appearance:{},appearanceReady:false,appearanceBusy:false,appearanceStatus:'',
    sessions:[],sessionsOpen:false,sessionsBusy:false,sessionVersion:0,sessionStatus:''}),
  computed:{
    pages(){
      const items=[{key:'profile',label:'账号与回邮地址'},{key:'email',label:'邮箱验证'},{key:'security',label:'登录安全'}];
      if(this.siteUrl!==null)items.push({key:'tracking',label:'求戳信物流查询'},{key:'ai',label:'AI 模型配置'});
      items.push({key:'website',label:'网站与页脚'});
      return items;
    },
    section(){
      if(['tracking','ai'].includes(this.requestedPage) && !this.appearanceReady)return this.requestedPage;
      return this.pages.some(item=>item.key===this.requestedPage)?this.requestedPage:'profile';
    }
  },
  methods:{
    t:message=>QslI18n.t(message),
    formatTime(value,fallback='未记录'){
      const date=value?new Date(value):null;
      return date && !Number.isNaN(date.getTime())?date.toLocaleString():fallback;
    },
    fillAccount(data){
      this.username=data.username; this.email=data.email || ''; this.address=data.return_address || '';
      this.supported=!!data.email_verification;
      if(this.supported && !this.verifying)this.setVerification(data.email_verification);
    },
    async load(){
      if(this.addressBusy)return;
      this.addressBusy=true; this.loaded=false; this.retry=false; this.editable=false; this.status=this.t('正在读取');
      try {const data=await accountRequest(); this.fillAccount(data);
        this.emailDraft=this.email; this.editable=data.credentials_editable===true; this.loaded=true; this.status='';
      } catch(error){this.retry=true; this.status=error.message;} finally {this.addressBusy=false;}
    },
    async saveAddress(){
      if(!this.loaded || this.addressBusy)return;
      this.addressBusy=true; this.status=this.t('正在保存');
      try {this.fillAccount(await accountRequest({method:'PUT',body:JSON.stringify({return_address:this.address.trim()})})); this.status='回邮地址已保存';}
      catch(error){this.status=error.message;} finally {this.addressBusy=false;}
    },
    async loadAppearance(){
      try {this.fillAppearance(await accountRequest({},false,'appearance'));this.appearanceReady=true;}
      catch(error){this.appearanceStatus=error.message;}
    },
    fillAppearance(data){
      if(typeof data.site_url==='string')this.siteUrl=data.site_url;
      for(const key of ['copyright_text','icp_number','police_number','police_url'])this.appearance[key]=data[key] || '';
    },
    async saveSiteUrl(){
      if(this.appearanceBusy)return;
      this.appearanceBusy=true;
      try {const data=await accountRequest({method:'PUT',body:JSON.stringify({site_url:this.siteUrl})},false,'appearance');
        this.siteUrl=data.site_url;this.siteUrlStatus='网站 URL 已保存';}
      catch(error){this.siteUrlStatus=error.message;}finally{this.appearanceBusy=false;}
    },
    async saveAppearance(){
      if(this.appearanceBusy || !this.appearanceReady)return;
      this.appearanceBusy=true;
      try {const data=await accountRequest({method:'PUT',body:JSON.stringify(this.appearance)},false,'appearance');
        this.fillAppearance(data); window.QslAppearance?.render(data); this.appearanceStatus='页脚信息已保存';
      } catch(error){this.appearanceStatus=error.message;} finally {this.appearanceBusy=false;}
    },
    async updateCredentials(action,event){
      if(!this.editable || this.credentialBusy)return;
      const sessionAction=action.startsWith('revoke_');
      const key=sessionAction?'sessions':action;
      const fields=event.target.elements;
      const input={action,current_password:fields[key+'CurrentPassword'].value};
      this.errors[key]=true;
      if(action==='revoke_session')input.session_id=event.submitter.dataset.sessionId;
      if(action==='email')input.email=this.emailDraft.trim();
      if(action==='password'){
        input.new_password=fields.newPassword.value; input.new_password_confirm=fields.newPasswordConfirm.value;
        let reason='';
        if(!QslPasswordPolicy.valid(input.new_password))reason=QslPasswordPolicy.message;
        else if(input.new_password!==input.new_password_confirm)reason='两次新密码不一致。';
        else if(input.new_password===input.current_password)reason='新密码不能与当前密码相同。';
        if(reason){this.messages[key]=this.t(reason); return;}
      }
      this.credentialBusy=true; this.errors[key]=false; this.messages[key]=this.t('正在更新');
      if(sessionAction){this.sessionVersion++; this.sessionsBusy=false; this.sessions=[];}
      try {
        const data=await accountRequest({method:'POST',body:JSON.stringify(input)},false,'account-security');
        if(data.reauthenticate){
          this.editable=false; PostmarkSession.clear();
          sessionStorage.setItem('qsl_password_changed','1'); sessionStorage.setItem('qsl_login_return','account'); location.replace('login');
        } else if(sessionAction){this.messages[key]='已退出 '+data.revoked_sessions+' 个其他登录，本次登录已保留。';}
        else {this.email=this.emailDraft=data.email || ''; this.messages[key]=this.t('管理员邮箱已更新'); await this.refreshVerification();}
      } catch(error){this.messages[key]=error.message; this.errors[key]=true;}
      finally {
        for(const field of event.target.closest('main').querySelectorAll('input[type=password]'))field.value='';
        this.credentialBusy=false;
        if(sessionAction && this.sessionsOpen)await this.loadSessions();
      }
    },
    async loadSessions(){
      if(!this.editable || this.sessionsBusy)return;
      const version=++this.sessionVersion; this.sessionsBusy=true; this.sessions=[]; this.sessionStatus='正在读取';
      try {
        const data=await accountRequest({},false,'account-sessions');
        if(version!==this.sessionVersion)return;
        if(!Array.isArray(data.sessions))throw Error('会话列表响应无效。');
        this.sessions=data.sessions; this.sessionStatus=data.has_more?'当前显示最近 100 个有效会话。':this.sessions.length?'':'暂无有效会话。';
      } catch(error){if(version===this.sessionVersion)this.sessionStatus=error.message;}
      finally {if(version===this.sessionVersion)this.sessionsBusy=false;}
    }
  },
  mounted(){this.load();this.loadAppearance();}
}).component('tracking-settings',window.PostmarkTrackingSettings)
  .component('letter-ai-settings',window.PostmarkLetterAiSettings)
  .component('page-cover', window.PostmarkPageCover).mount('#accountApp');
