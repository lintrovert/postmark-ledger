const accountVerification = {
  data:()=>({verification:null,supported:false,verifying:false,verifyCode:'',verifyStatus:'',verifyFailed:false,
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
      if(data.verified || !data.pending)this.verifyCode='';
    },
    async refreshVerification(){
      if(!this.supported)return;
      const version=++this.verifyVersion; this.verifying=true; this.verification=null; this.verifyStatus='';
      try {const data=await accountRequest({},false,'email-verification'); if(version===this.verifyVersion)this.setVerification(data);}
      catch(error){if(version===this.verifyVersion){this.verifyStatus=error.message;this.verifyFailed=true;}}
      finally {if(version===this.verifyVersion)this.verifying=false;}
    },
    async verify(action){
      if(this.verifying || this.credentialBusy || !this.editable || !this.verification)return;
      if(action==='send' && (!this.verification.can_send || this.seconds>0))return;
      if(action==='confirm' && (!this.verification.pending || this.verification.verified))return;
      this.verifying=true; this.credentialBusy=true; this.verifyStatus=action==='send'?'正在发送验证码':'正在验证';
      try {
        const input=action==='send'?{action}:{action,code:this.verifyCode};
        this.setVerification(await accountRequest({method:'POST',body:JSON.stringify(input)},false,'email-verification'));
        this.verifyStatus=action==='confirm'?'邮箱验证成功。':this.verification.verified?'邮箱已验证，无需重新发送。':'验证邮件已提交，请检查已保存的邮箱；验证码 10 分钟内有效。';
      } catch(error){
        await this.refreshVerification(); this.verifyStatus=error.message;
      } finally {this.verifyCode=''; this.verifying=false; this.credentialBusy=false;}
    }
  },
  mounted(){this.verifyTimer=setInterval(()=>{this.seconds=Math.max(0,Math.ceil((this.retryUntil-Date.now())/1000));},1000);},
  beforeUnmount(){clearInterval(this.verifyTimer);}
};
