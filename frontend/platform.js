(() => {
  const base=(window.QSL_CONFIG?.apiBase || '/api').replace(/\/$/,'');
  Vue.createApp({
    mixins:[platformAudit],
    data:()=>({platform:{users:[],invites:[]},loaded:false,loadFailed:false,busy:false,code:'',status:'正在读取',
      inviteEnabled:false,inviteDays:7,states:{pending:'待审核',provisioning:'开通未完成',active:'已启用',disabled:'已停用',banned:'已封禁',deleted:'已删除'}}),
    methods:{
      async api(input,path='platform'){
        const response=await fetch(base+'/'+path,{method:input?'POST':'GET',cache:'no-store',
          headers:{'Content-Type':'application/json','X-Admin-Token':sessionStorage.getItem('qsl_admin_token') || window.QSL_CONFIG?.adminToken || ''},
          body:input?JSON.stringify(input):undefined});
        const result=await response.json();
        if(!response.ok)throw Error(result.error || '操作失败');
        return result.data;
      },
      async refresh(){
        const data=await this.api(); this.platform=data; this.loaded=true; this.loadFailed=false;
        this.inviteEnabled=!!Number(data.invites_enabled); this.inviteDays=data.invite_days;
        if(!data.is_admin)this.auditOpen=false;
        this.reloadAudit();
      },
      async load(){
        if(this.busy)return;
        this.busy=true; this.status='正在读取';
        try {await this.refresh(); this.status='';}
        catch(error){this.status=error.message; this.loadFailed=true;} finally {this.busy=false;}
      },
      async action(input){
        if(this.busy || this.loadFailed)return;
        this.busy=true; this.status='正在处理';
        let result, failure;
        try {result=await this.api(input);} catch(error){failure=error.message;}
        try {await this.refresh();} catch(error){this.loadFailed=true; failure=[failure,error.message].filter(Boolean).join(' · ');}
        this.status=failure || ''; this.busy=false;
        return result;
      },
      toggleSetting(event,previous,input){
        event.target.checked=!!previous;
        return this.action(input);
      },
      confirmed(label,input){if(confirm('确认'+label+'？'))return this.action(input);},
      removeUser(user){
        const value=prompt('删除后无法登录，业务数据保留。请输入账号名称确认：'+user.username);
        if(value!==null)this.action({action:'delete_user',id:user.id,username:user.username,confirm_username:value});
      },
      async createUser(event){
        const form=event.target, input=Object.fromEntries(new FormData(form));
        if(!QslPasswordPolicy.valid(input.password)){this.status=QslPasswordPolicy.message;return;}
        if(await this.action({action:'create',...input}))form.reset();
      },
      async createInvite(){const result=await this.action({action:'invite'}); if(result)this.code=result.code;},
      inviteAction(invite,action,label){return this.confirmed(label,{action,token_hash:invite.token_hash});},
      inviteState(invite){
        if(Number(invite.deleted))return '已删除';
        if(Number(invite.banned))return '已封禁';
        if(Number(invite.revoked))return '已废弃';
        if(invite.used_by)return '已使用';
        if(Date.parse(invite.expires_at.replace(' ','T')+'Z')<Date.now())return '已过期';
        return Number(this.platform.invites_enabled)?'可用':'全局暂停';
      }
    },
    mounted(){this.load();}
  }).mount('#platformApp');
})();
