const accountVerification = {
  data:()=>({verification:null,supported:false,verifying:false,verifyStatus:'',verifyFailed:false,
    seconds:0,retryUntil:0,verifyVersion:0,verifyTimer:null}),
  computed:{
    verifyLabel(){
      if(this.verifying && !this.verification)return '正在读取';
      if(this.verifyFailed)return '验证状态无法读取';
      return this.verification?.verified?'邮箱已验证':'邮箱未验证';
    },
    verifyReason(){
      if(!this.supported && this.loaded)return '当前账号暂不支持邮箱验证。';
      const data=this.verification;
      return data?.verified && data.verified_at?'验证时间：'+this.formatTime(data.verified_at):data?.reason || '';
    }
  },
  methods:{
    setVerification(data){
      if(typeof data?.verified!=='boolean' || typeof data?.pending!=='boolean')throw Error('邮箱验证状态响应无效。');
      this.verification=data; this.verifyFailed=false;
      this.seconds=Math.min(3600,Math.max(0,Number(data.retry_after)||0)); this.retryUntil=Date.now()+this.seconds*1000;
    },
    async refreshVerification(){
      if(!this.supported)return;
      const version=++this.verifyVersion; this.verifying=true; this.verification=null; this.verifyStatus='';
      try {const data=await accountRequest({},false,'email-verification'); if(version===this.verifyVersion)this.setVerification(data);}
      catch(error){if(version===this.verifyVersion){this.verifyStatus=error.message;this.verifyFailed=true;}}
      finally {if(version===this.verifyVersion)this.verifying=false;}
    },
    async verify(){
      if(this.verifying || this.credentialBusy || !this.editable || !this.verification)return;
      if(!this.verification.can_send || this.seconds>0)return;
      this.verifying=true; this.credentialBusy=true; this.verifyStatus='正在发送验证链接';
      try {
        const input={action:'send'};
        this.setVerification(await accountRequest({method:'POST',body:JSON.stringify(input)},false,'email-verification'));
        this.verifyStatus=this.verification.verified?'邮箱已验证。':'请查收验证邮件，打开链接并确认。链接 10 分钟内有效。';
      } catch(error){
        await this.refreshVerification(); this.verifyStatus=error.message;
      } finally {this.verifying=false; this.credentialBusy=false;}
    }
  },
  mounted(){this.verifyTimer=setInterval(()=>{this.seconds=Math.max(0,Math.ceil((this.retryUntil-Date.now())/1000));},1000);},
  beforeUnmount(){clearInterval(this.verifyTimer);}
};
