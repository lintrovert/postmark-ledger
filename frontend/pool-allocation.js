window.PostmarkAllocation = {
  mount(edited) {
    let nextKey = 0;
    return Vue.createApp({
      mixins:[window.PostmarkLocale],
      data: () => ({items:[], members:[], preset:'戳卡', stamp:'', locked:true, checked:false}),
      computed: {
        total() { return this.items.reduce((sum,item)=>sum+(Number(item.quantity)||0),0); },
        assigned() {
          const counts = this.items.map(()=>0);
          for (const member of this.members) member.quantities.forEach((n,i)=>{counts[i]+=Number(n)||0;});
          return counts;
        },
        remaining() { return this.items.map((item,i)=>(Number(item.quantity)||0)-this.assigned[i]); }
      },
      methods: {
        edited,
        reset(pool) {
          this.locked=pool.locked;
          this.checked=false;
          this.stamp=pool.letter.requested_postmark || '';
          this.items=pool.items.map(item=>({...item,key:++nextKey}));
          this.members=pool.members.map(member=>{
            const allocations=new Map(member.allocations.map(a=>[String(a.item_id),Number(a.quantity)]));
            return {...member,mail_language:member.mail_language||'zh',key:++nextKey,quantities:this.items.map(item=>allocations.get(String(item.id)) || 0)};
          });
        },
        directCarrier(name) { return /明信片|信封/.test(name); },
        checkMode(item,name) { if(!this.directCarrier(name)) item.mailing_mode='enclosed'; },
        itemLabel(item) {
          const stamp=(item.stamp_name || '邮戳')+(item.stamp_number?'（'+item.stamp_number+'）':'');
          return stamp+' / '+(item.name || '载体')+(item.mailing_mode==='direct'?' · 实寄':'');
        },
        balance(i) { const n=this.remaining[i]; return n<0?'超出总量 '+(-n)+' 件':'自留 '+n+' 件'; },
        async addItem() {
          if (this.locked || this.items.length>=50) return;
          this.items.push({key:++nextKey,id:0,name:this.preset==='自定义'?'':this.preset,
            stamp_name:this.stamp,stamp_number:'',mailing_mode:'enclosed',quantity:1});
          this.members.forEach(member=>member.quantities.push(0));
          edited(); await this.$nextTick();
          const card=document.querySelector('#poolItems article:last-child');
          const input=card.querySelector(this.preset==='自定义'?'label:nth-child(3) input':this.stamp?'input[type=number]':'input');
          input.focus(); input.select();
        },
        async addMember() {
          if (this.locked || this.members.length>=100) return;
          this.members.push({key:++nextKey,display_name:'',email:'',mail_language:'zh',return_address:'',quantities:this.items.map(()=>0)});
          edited(); await this.$nextTick(); document.querySelector('#poolMembers article:last-child input').focus();
        },
        removeItem(i) {
          if (this.locked || !confirm('删除此行及尚未寄出的逐件编码？')) return;
          this.items.splice(i,1); this.members.forEach(member=>member.quantities.splice(i,1)); edited();
        },
        removeMember(i) {
          if (this.locked || !confirm('移除这位参与人并释放其分配数量？')) return;
          this.members.splice(i,1); edited();
        },
        adjust(member,i,amount) {
          if (this.locked) return;
          member.quantities[i]=Math.max(0,(Number(member.quantities[i]) || 0)+amount); edited();
        },
        validate() {
          if (this.locked) return true;
          this.checked=true;
          const field=document.querySelector('#poolContents :is(input,textarea,select):invalid');
          if (field) {
            field.closest('details').open=true;
            field.focus(); field.reportValidity(); return false;
          }
          const empty=this.members.findIndex(member=>!member.quantities.some(n=>n>0));
          if(empty!==-1) {
            const section=document.getElementById('poolMemberSection');section.open=true;
            const card=section.querySelectorAll('article')[empty];
            this.$nextTick(()=>{
              card.querySelector('.pool-member-error').focus();
            });
            return false;
          }
          return true;
        },
        payload() {
          if (this.locked) return {};
          return {
            items:this.items.map(({id,name,stamp_name,stamp_number,mailing_mode,quantity})=>({id,name,stamp_name,stamp_number,mailing_mode,quantity})),
            members:this.members.map(({display_name,email,mail_language,return_address,quantities})=>({
              display_name,email,mail_language,return_address,quantities:quantities.map(n=>Number(n))
            }))
          };
        }
      }
    }).mount('#poolContents');
  }
};
