const verificationLink=new URLSearchParams(location.hash.slice(1));
history.replaceState(null,'',location.pathname);
Vue.createApp({
  data(){
    const token=verificationLink.get('token') || '', tenant=verificationLink.get('tenant');
    const valid=/^[a-f0-9]{64}$/.test(token) && (tenant===null || /^[a-f0-9]{32}$/.test(tenant));
    return {token:valid?token:'',tenant,busy:false,message:valid?'请确认将此邮箱绑定到申请账号。':'链接不完整，请从邮件重新打开。'};
  },
  methods:{async confirm(){
    if(this.busy || !this.token)return;
    this.busy=true;
    try{
      const response=await fetch('/api/email-verification'+(this.tenant?'?tenant='+this.tenant:''),{method:'POST',credentials:'omit',headers:{'Content-Type':'application/json'},body:JSON.stringify({action:'confirm',token:this.token})});
      const result=await response.json();if(!response.ok)throw Error(result.error || '验证失败，请稍后重试。');
      this.token='';this.message='邮箱已验证，可以返回账号设置。';
    }catch(error){this.message=error.message;}finally{this.busy=false;}
  }}
}).mount('.login-content');
