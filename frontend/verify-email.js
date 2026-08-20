Vue.createApp({
  mixins:[PostmarkLocale],
  data:()=>({token:'',tenant:null,busy:false,message:'链接不完整，请从邮件重新打开。',generation:0}),
  created(){this.readLink();},
  mounted(){window.addEventListener('hashchange',this.readLink);},
  beforeUnmount(){this.generation++;window.removeEventListener('hashchange',this.readLink);},
  methods:{
    readLink(){
      if(!location.hash)return;
      const link=new URLSearchParams(location.hash.slice(1));
      history.replaceState(null,'',location.pathname+location.search);
      const token=link.get('token')||'',tenant=link.get('tenant');
      const valid=/^[a-f0-9]{64}$/.test(token)&&(tenant===null||/^[a-f0-9]{32}$/.test(tenant));
      this.generation++;this.busy=false;this.token=valid?token:'';this.tenant=tenant;
      this.message=valid?'请确认将此邮箱绑定到申请账号。':'链接不完整，请从邮件重新打开。';
    },
    async confirm(){
      if(this.busy || !this.token)return;
      const current=this.generation;
      this.busy=true;
      try{
        const response=await fetch('/api/email-verification'+(this.tenant?'?tenant='+this.tenant:''),{method:'POST',credentials:'omit',headers:{'Content-Type':'application/json'},body:JSON.stringify({action:'confirm',token:this.token})});
        const result=await response.json();if(current!==this.generation)return;if(!response.ok)throw Error(result.error || '验证失败，请稍后重试。');
        this.token='';this.message='邮箱已验证，可以返回账号设置。';
      }catch(error){if(current===this.generation)this.message=error.message;}finally{if(current===this.generation)this.busy=false;}
    }
  }
}).mount('.login-content');
