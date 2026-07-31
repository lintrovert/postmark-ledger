const fixturePassword = require('./fixture-password.cjs');
const assert = require('node:assert/strict');
const path = require('node:path');
const {execFileSync} = require('node:child_process');
const {chromium} = require(path.join(process.env.QSL_NODE_MODULES,'playwright'));
const base = 'http://127.0.0.1:8090';
const languages = ['zh','en','ja','fr','ru'];
const template = Object.fromEntries(languages.flatMap(code => [['subject_'+code,'主题'],['body_'+code,'正文']]));
const installPreview = execFileSync(process.env.QSL_PHP || 'D:/xampp/php/php.exe',['-r',
  '$_SERVER["REQUEST_METHOD"]="GET"; $_SESSION=["csrf"=>"fixture"]; $_POST=["cors_origins"=>"{{2+2}}"]; $success=$locked=false; $error="{{2+2}}"; $permissionIssues=[]; require "frontend/install-view.php";'
],{cwd:path.resolve(__dirname,'..'),encoding:'utf8'});

(async()=>{
  const browser=await chromium.launch({channel:'chrome',headless:true});
  try {
    for(const width of [1440,320]){
      const page=await browser.newPage({viewport:{width,height:900},locale:'zh-CN',colorScheme:width===320?'dark':'light'});
      const errors=[], writes=[];
      page.on('pageerror',e=>errors.push(e.message));
      page.on('console',m=>{if(m.type()==='error' && !m.text().includes('Failed to load resource'))errors.push(m.text());});
      let dialogAccepted=true;
      page.on('dialog',dialog=>dialogAccepted?dialog.accept():dialog.dismiss());
      let account={username:'示例',email:'local@example.test',return_address:'初始地址',credentials_editable:true,
        email_verification:{verified:false,pending:true,can_send:true}};
      let settings={...template,enabled:true,bilingual:false}, rejectSave=true, rejectRegistration=true;
      let platform={is_admin:true,can_invite:true,registration_open:0,invites_enabled:1,invite_days:7,features:{address:'回邮地址设置'},
        users:[{id:'member',username:'示例成员',status:'active',permissions:{address:true},can_invite:0}],
        invites:[{token_hash:'a'.repeat(64),expires_at:'2030-01-01 10:00:00'}]};
      await page.route('**/api/**',async route=>{
        const req=route.request(),url=new URL(req.url()),key=url.pathname.slice(5);
        const body=req.method()==='GET'?null:req.postDataJSON();
        if(req.method()!=='GET')writes.push({key,body});
        let data;
        switch(key){
          case 'site':data={site_name:'求戳信管理系统',account_login:true};break;
          case 'account':if(body)Object.assign(account,body);data=account;break;
          case 'account-security':if(body.action==='email')account.email=body.email;data={email:account.email,revoked_sessions:1};break;
          case 'tracking-settings':data=body || {provider:'',auto_enabled:false,participant_refresh:false,plain_prefixes:'7000,7120',interval_minutes:360};break;
          case 'appearance':data=body || {site_url:base};break;
          case 'password-reset':data=body.action==='confirm'?{reauthenticate:true}:{message:'请查收邮件'};break;
          case 'email-verification':if(body?.action==='confirm')account.email_verification={verified:true,pending:false,can_send:false};data=account.email_verification;break;
          case 'account-sessions':data={sessions:[{id:'other',current:false,user_agent:'浏览器',expires_at:'2030-01-01'}]};break;
          case 'security-events':data={events:[{event:'login_success',created_at:'2026-01-01'}],next_cursor:null};break;
          case 'platform':
            if(body?.action==='registration' && rejectRegistration){rejectRegistration=false;return route.fulfill({status:409,json:{error:'设置未保存'}});}
            if(body?.action==='registration')platform.registration_open=Number(body.enabled);
            if(body?.action==='invite_policy')platform.invite_days=body.days;
            data=body?{ok:true}:platform;break;
          case 'platform-audit':data={items:[],actions:{registration:'注册设置'},next_before:null};break;
          case 'letter-mail-settings':
            if(body && rejectSave){rejectSave=false;return route.fulfill({status:409,json:{error:'模板未保存'}});}
            if(body)settings=body;
            data={settings,defaults:template,mail_ready:false};break;
          default:throw Error('Unexpected mock '+key);
        }
        await route.fulfill({json:{data}});
      });
      const noOverflow=async()=>assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1),page.url()+' '+width);
      await page.goto(base+'/account'); await page.getByText('示例',{exact:true}).waitFor();
      await page.locator('.settings-submenu a[href$="=tracking"]').click();
      await page.getByRole('button',{name:'保存物流设置'}).waitFor();
      for(const [lang,label] of [['en','Save tracking settings'],['ja','追跡設定を保存'],['fr','Enregistrer les paramètres de suivi'],['ru','Сохранить настройки отслеживания'],['zh','保存物流设置']]){
        await page.evaluate(code=>QslI18n.setLanguage(code),lang);
        await page.getByRole('button',{name:label,exact:true}).waitFor();
      }
      await page.locator('.settings-submenu a[href$="=website"]').click();
      await page.getByLabel('网站 URL').fill('https://mail.example.test');await page.getByRole('button',{name:'保存网站地址'}).click();
      await page.getByText('网站 URL 已保存').waitFor();
      await page.locator('.settings-submenu a[href$="=profile"]').click();
      await page.locator('#returnAddressInput').fill('新的回邮地址'); await page.locator('#accountForm button').click();
      await page.getByText('回邮地址已保存').waitFor();assert.equal(account.return_address,'新的回邮地址');
      await page.locator('.settings-submenu a[href$="=email"]').click();
      await page.locator('.email-address').waitFor();
      assert(await page.locator('#emailVerificationSend').isVisible());
      assert(await page.locator('#adminEmailInput').isHidden());
      await page.locator('.email-editor summary').click();
      await page.locator('#adminEmailInput').fill('updated@example.test');
      await page.locator('#emailCurrentPassword').fill(fixturePassword('current-account'));await page.locator('#accountEmailForm button').click();
      await page.getByText('管理员邮箱已更新').waitFor();assert.equal(await page.locator('#emailCurrentPassword').inputValue(),'');
      await page.locator('#emailVerificationSend').click();await page.getByText(/请查收验证邮件/).waitFor();
      assert.equal(await page.locator('#emailVerificationCode').count(),0);
      account.email_verification={verified:true,pending:false,can_send:false};
      await page.locator('#emailVerificationRefresh').click();await page.getByText('邮箱已验证',{exact:true}).waitFor();
      await page.locator('.settings-submenu a[href$="=security"]').click();await page.locator('#sessionDetails summary').click();await page.getByText('其他登录',{exact:true}).waitFor();
      await page.locator('#sessionsCurrentPassword').fill(fixturePassword('current-account'));await page.getByRole('button',{name:'退出此登录'}).click();
      await page.locator('#accountSessionsStatus').getByText(/已退出 1/).waitFor();
      await page.locator('#securityEventsDetails summary').click();await page.getByText('登录成功',{exact:true}).waitFor();
      await noOverflow();

      await page.goto(base+'/platform');await page.getByText('示例成员 · 已启用').waitFor();
      await page.locator('#registrationOpen').click();await page.getByText('设置未保存').waitFor();
      assert.equal(await page.locator('#registrationOpen').isChecked(),false);
      await page.locator('#registrationOpen').click();await page.waitForFunction(()=>document.querySelector('#registrationOpen').checked);
      await page.locator('#inviteDays').fill('17');await page.getByRole('button',{name:'保存策略'}).click();
      await page.waitForFunction(()=>!document.querySelector('#inviteDays').matches(':disabled'));assert.equal(platform.invite_days,17);
      await page.locator('#platformAudit summary').click();await page.getByText('暂无操作记录').waitFor();await noOverflow();
      assert(await page.locator('.audit-results .workspace-empty').isVisible());
      assert(await page.locator('#auditNext').isHidden());
      platform={...platform,is_admin:false,can_invite:false,users:[],invites:[]};await page.reload();await page.getByText('尚未获得邀请权限。').waitFor();
      assert(await page.locator('#platformAdmin').isHidden());assert.equal(await page.locator('#platformAudit').count(),0);

      await page.goto(base+'/notifications');await page.locator('#body_zh').fill('草稿');
      await page.locator('#notificationInsert').click();assert.equal(await page.locator('#body_zh').inputValue(),'草稿{participant}');
      dialogAccepted=false;await page.locator('#postcardTemplateTab').click();dialogAccepted=true;
      assert.equal(await page.locator('#pool_returnTemplateTab').getAttribute('aria-selected'),'true');
      await page.locator('#notificationSave').click();await page.getByText('模板未保存',{exact:true}).waitFor();
      assert.equal(await page.locator('#body_zh').inputValue(),'草稿{participant}');
      await page.locator('#notificationSave').click();await page.getByText('模板已保存',{exact:true}).waitFor();
      await page.locator('#notificationSave + #notificationSettingsStatus').waitFor();
      await page.locator('#notificationSettingsStatus').waitFor({state:'hidden',timeout:6500});
      await page.locator('#pool_returnTemplateTab').press('ArrowRight');await page.waitForFunction(()=>document.activeElement.id==='postcardTemplateTab');
      assert.equal(await page.locator('#notificationMailTest').isDisabled(),true);await noOverflow();

      let sent=writes.length;
      await page.goto(base+'/verify-email#token='+'a'.repeat(64));
      await page.locator('.login-content[data-v-app]').waitFor();
      assert.equal(writes.length,sent);assert(!page.url().includes('#'));
      await page.getByRole('button',{name:'确认验证邮箱'}).click();await page.getByText('邮箱已验证，可以返回账号设置。').waitFor();
      assert.equal(writes.at(-1).body.token.length,64);
      await page.goto(base+'/password-reset#token='+'B'.repeat(32)+'&account=fixture');
      await page.locator('#recoveryPassword').fill(fixturePassword('reset-account'));
      assert.equal(await page.locator('#recoveryCode').count(),0);assert(!page.url().includes('#'));
      await page.locator('#recoveryPasswordConfirm').fill(fixturePassword('reset-account'));await page.locator('#recoverySubmit').click();
      await page.getByText(/密码已重置，所有旧会话/).waitFor();
      assert.equal(writes.at(-1).body.identifier,'fixture');
      assert.equal((await page.goto(base+'/install')).status(),403);
      await page.getByText('安装入口已锁定').waitFor();assert.equal(await page.locator('form').count(),0);
      await page.route(base+'/install',route=>route.fulfill({contentType:'text/html; charset=utf-8',body:installPreview}));
      await page.reload();await page.locator('#installApp[data-v-app]').waitFor();
      assert.equal(await page.locator('[role=alert]').textContent(),'{{2+2}}');
      assert.equal(await page.locator('[name=cors_origins]').inputValue(),'{{2+2}}');
      assert(await page.locator('#mailTransport').isDisabled());await page.locator('#mailEnabled').check();
      await page.locator('#mailTransport').selectOption('mail');assert(await page.locator('#smtpFields').isHidden());
      await page.locator('#mailTransport').selectOption('smtp');await page.locator('#smtpAuth').uncheck();
      assert(await page.locator('[name=smtp_username]').isDisabled());
      assert(!await page.locator('[name=smtp_host]').isDisabled());await noOverflow();
      assert.deepEqual(errors,[]);assert(!writes.some(w=>w.key==='mail-test'));
      await page.close();
    }
    console.log('PASS: account, permissions, audit, template drafts and installer controls on desktop and mobile. Mock APIs and isolated install view.');
  } finally {await browser.close();}
})().catch(error=>{console.error(error); process.exitCode=1;});
