const accountAudit = (() => {
  const names={login_success:'登录成功',login_failed:'登录验证失败',login_limited:'触发登录限流',password_check_failed:'当前密码验证失败',password_check_limited:'触发密码验证限流',password_changed:'登录密码已修改',email_changed:'管理员邮箱已修改',session_revoked:'单条登录会话已退出',sessions_revoked:'其他登录会话已退出'};

  names.email_verification_requested='已发送邮箱验证链接';names.email_verified='邮箱验证成功';
  names.password_reset_requested='已申请密码找回';names.password_reset_completed='登录密码已通过邮箱重置';

  return {
    data:()=>({auditBusy:false,auditEvents:[],auditCursor:null,auditStatus:''}),
    methods:{
      eventLabel(event){
        const label=names[event.event] || '未知安全事件';
        return ['session_revoked','sessions_revoked'].includes(event.event)?label+'（'+event.affected_count+' 个）':label;
      },
      async loadAudit(reset){
        if(this.auditBusy)return;
        this.auditBusy=true; this.auditStatus='正在读取';
        if(reset){this.auditCursor=null;this.auditEvents=[];}
        try {
          const data=await accountRequest({},false,'security-events'+(this.auditCursor?'?before='+encodeURIComponent(this.auditCursor):''));
          if(!Array.isArray(data.events))throw Error('安全记录响应无效。');
          this.auditEvents.push(...data.events); this.auditCursor=data.next_cursor; this.auditStatus=this.auditEvents.length?'':'暂无安全记录。';
        } catch(error){this.auditStatus=error.message;} finally {this.auditBusy=false;}
      }
    }
  };
})();
