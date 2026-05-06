const platformAudit = (() => {
 const names={root:'系统管理员',system:'系统'};
 const fields={status:'状态',until:'封禁截止（UTC）',enabled:'启用',days:'有效天数',permissions:'功能权限',method:'注册方式',expires_at:'到期时间（UTC）'};
 const values={active:'已启用',pending:'待开通',banned:'已封禁',deleted:'已删除',admin:'管理员创建',public:'公开注册',invite:'邀请码注册'};
 const features={cards:'寄送记录',gallery:'图片图库',notifications:'寄信邮件通知',address:'回邮地址设置'};
 function textValue(value){return value===null?'长期':typeof value==='boolean'?(value?'是':'否'):(values[value]||String(value));}
 function person(row,prefix){return names[row[prefix]]||[row[prefix+'_name'],row[prefix+'_display_name']].filter(Boolean).join(' · ')||row[prefix];}

  return {
    data:()=>({auditOpen:false,auditBusy:false,auditPage:0,auditCursors:[''],auditNext:null,
      auditAction:'',auditUser:'',auditActions:{},auditStatus:'',auditRows:[],auditVersion:0}),
    methods:{
      person,
      auditTarget(row){return row.target==='platform'?'全平台':row.target?.length===64?'邀请码 '+row.target.slice(0,12):person(row,'target');},
      auditDetails(details){
        return Object.entries(details).map(([key,value])=>{
          if(key==='permissions')return '功能权限：'+Object.entries(value).map(([name,on])=>(features[name]||name)+' '+textValue(on)).join('、');
          return (fields[key]||key)+'：'+textValue(value);
        }).join(' · ');
      },
      reloadAudit(){this.auditPage=0; this.auditCursors=['']; this.fetchAudit();},
      async fetchAudit(){
        const version=++this.auditVersion; this.auditRows=[]; this.auditNext=null;
        if(!this.auditOpen || !this.platform.is_admin)return;
        this.auditBusy=true; this.auditStatus='正在读取操作记录';
        const query=new URLSearchParams({action:this.auditAction,user:this.auditUser,before:this.auditCursors[this.auditPage]});
        try {
          const data=await this.api(undefined,'platform-audit?'+query);
          if(version!==this.auditVersion)return;
          this.auditActions=data.actions; this.auditRows=data.items; this.auditNext=data.next_before;
          this.auditStatus=data.items.length?'':'暂无操作记录';
        } catch(error){if(version===this.auditVersion)this.auditStatus=error.message;}
        finally {if(version===this.auditVersion)this.auditBusy=false;}
      }
    }
  };
})();
