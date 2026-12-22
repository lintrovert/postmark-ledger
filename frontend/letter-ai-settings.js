Object.assign(window.QSL_TRANSLATIONS,Object.fromEntries([
  ['AI 模型配置','AI model settings','AI モデル設定','Modèle IA','Модель ИИ'],
  ['启用留言建单','Create drafts from messages','メッセージから下書きを作成','Créer des brouillons à partir des messages','Создавать черновики из сообщений'],
  ['阿里云百炼 · 北京','Alibaba Cloud Model Studio · Beijing','Alibaba Cloud Model Studio · 北京','Alibaba Cloud Model Studio · Pékin','Alibaba Cloud Model Studio · Пекин'],
  ['服务器指定接口','Server endpoint','サーバー指定の接続先','Service défini sur le serveur','Сервис, заданный на сервере'],
  ['本地模拟接口','Local mock service','ローカル模擬サービス','Simulation locale','Локальная имитация'],
  ['请仅使用模拟密钥 demo-key，测试不会访问外部模型。','Use demo-key only. No external model is contacted.','模擬キー demo-key のみ使用してください。外部モデルには接続しません。','Utilisez uniquement demo-key. Aucun modèle externe ne sera contacté.','Используйте только demo-key. Запросов к внешним моделям не будет.'],
  ['全站有录入权限的账号共用此配置。','Shared by all accounts that can create records.','登録権限を持つ全アカウントで共有します。','Configuration partagée par tous les comptes autorisés à créer des enregistrements.','Общая настройка для всех, кто может добавлять записи.'],
  ['获取 API Key','Get an API key','API キーを取得','Obtenir une clé API','Получить ключ API'],
  ['选择模型','Model','モデル選択','Modèle','Модель'],
  ['日常建单推荐','Recommended','おすすめ','Recommandé','Рекомендуется'],
  ['已加密保存，留空沿用','Encrypted key saved. Leave blank to keep it.','暗号化して保存済み。空欄でそのまま使用。','Clé chiffrée enregistrée. Laissez vide pour la conserver.','Ключ сохранён в зашифрованном виде. Оставьте поле пустым, чтобы его сохранить.'],
  ['留空使用服务器环境变量中的密钥','Leave blank to use the server key','空欄でサーバーのキーを使用','Laisser vide pour utiliser la clé du serveur','Оставьте поле пустым для использования ключа сервера'],
  ['本机服务可留空','Optional for local services','ローカルサービスは省略可','Facultatif pour les services locaux','Для локальных сервисов необязательно'],
  ['请输入 API Key','Enter your API key','API キーを入力','Saisissez votre clé API','Введите ключ API'],
  ['请先填写 API Key。','Enter an API key first.','先に API キーを入力してください。','Saisissez d’abord une clé API.','Сначала введите ключ API.'],
  ['密钥在服务器加密保存。更换时直接输入新密钥。','Keys are encrypted on the server. Enter a new key to replace the current one.','キーはサーバーに暗号化して保存されます。変更するには新しいキーを入力してください。','La clé est chiffrée sur le serveur. Saisissez une nouvelle clé pour la remplacer.','Ключ хранится на сервере в зашифрованном виде. Для замены введите новый ключ.'],
  ['移除已保存的密钥','Remove saved key','保存したキーを削除','Supprimer la clé enregistrée','Удалить сохранённый ключ'],
  ['移除已保存的 API Key 并停用留言建单？服务器环境变量不受影响。','Remove the saved key and disable drafts? Server environment variables will remain unchanged.','保存したキーを削除して下書き機能を無効にしますか？サーバーの環境変数は変更されません。','Supprimer la clé enregistrée et désactiver les brouillons ? Les variables du serveur seront conservées.','Удалить ключ и отключить черновики? Переменные окружения сервера не изменятся.'],
  ['测试连接','Test connection','接続テスト','Tester la connexion','Проверить подключение'],
  ['测试中…','Testing…','テスト中…','Test en cours…','Проверка…'],
  ['保存配置','Save settings','設定を保存','Enregistrer','Сохранить настройки'],
  ['测试用当前填写的配置解析一条固定示例，不读取业务记录，也不保存修改。','The test uses the current form to parse a fixed example. It does not read records or save changes.','現在の入力で例文を解析します。記録の読み込みや変更の保存は行いません。','Le test analyse un exemple fixe avec ces paramètres, sans lire vos données ni enregistrer les modifications.','Тест проверит текущие параметры на примере без чтения записей и сохранения изменений.'],
  ['模型服务可能按用量计费。','Usage charges may apply.','利用料が発生する場合があります。','Des frais peuvent s’appliquer.','Провайдер может взимать плату.'],
  ['连接成功，{0} 已返回有效草稿，耗时 {1} 毫秒。','Connected. {0} returned a valid draft in {1} ms.','接続成功。{0} が {1} ミリ秒で有効な下書きを返しました。','Connexion réussie. {0} a renvoyé un brouillon valide en {1} ms.','Подключено. {0} вернула корректный черновик за {1} мс.'],
  ['配置已保存，留言建单已启用。','Saved. Drafts enabled.','保存しました。下書き機能は有効です。','Enregistré. Brouillons activés.','Настройки сохранены. Черновики включены.'],
  ['配置已保存，留言建单已停用。','Saved. Drafts disabled.','保存しました。下書き機能は無効です。','Enregistré. Brouillons désactivés.','Настройки сохранены. Черновики отключены.'],
  ['已移除密钥并停用留言建单。','Key removed. Drafts disabled.','キーを削除し、下書き機能を無効にしました。','Clé supprimée. Brouillons désactivés.','Ключ удалён. Черновики отключены.']
].map(([source,en,ja,fr,ru])=>[source,{en,ja,fr,ru}])));

window.PostmarkLetterAiSettings = {
  mixins:[window.PostmarkLocale],
  data:()=>({saved:null,model:'',enabled:false,key:'',busy:'',message:'',failed:false}),
  computed:{
    dirty(){return this.saved && (this.model!==this.saved.model || this.enabled!==this.saved.enabled || !!this.key);},
    beijing(){
      return this.saved?.host==='dashscope.aliyuncs.com' || this.saved?.host.endsWith('.cn-beijing.maas.aliyuncs.com');
    },
    keyHint(){
      if (this.saved.key_source==='stored') return '已加密保存，留空沿用';
      if (this.saved.key_source==='environment') return '留空使用服务器环境变量中的密钥';
      return this.saved.local?'本机服务可留空':'请输入 API Key';
    }
  },
  mounted(){this.load();},
  methods:{
    fill(data) {
      this.saved=data;
      this.model=data.model;
      this.enabled=data.enabled;
      this.key='';
    },
    edited(){this.failed=false; this.message='';},
    async load() {
      if (this.busy || (this.dirty && !confirm(this.t('重新读取会放弃未保存的修改，继续吗？')))) return;
      this.busy='load'; this.edited();
      try {this.fill(await accountRequest({},false,'letter-ai-settings'));}
      catch (e) {this.failed=true; this.message=e.message;}
      finally {this.busy='';}
    },
    async submit(action) {
      if (this.busy || !this.saved) return;
      const test=action==='test', clear=action==='clear';
      if (clear && !confirm(this.t('移除已保存的 API Key 并停用留言建单？服务器环境变量不受影响。'))) return;
      if (!clear && (test || this.enabled) && !this.saved.local && this.saved.key_source==='none' && !this.key) {
        this.failed=true; this.message='请先填写 API Key。'; this.$refs.key.focus(); return;
      }
      this.edited(); this.busy=action;
      try {
        const input={revision:this.saved.revision,model:clear?this.saved.model:this.model,
          enabled:clear?false:this.enabled,key:clear?'':this.key,clear_key:clear};
        const data=await accountRequest({method:test?'POST':'PUT',body:JSON.stringify(input)},false,'letter-ai-settings');
        if (test) {
          this.message=['连接成功，{0} 已返回有效草稿，耗时 {1} 毫秒。',data.model,data.elapsed_ms];
        } else {
          this.fill(data);
          this.message=clear ? '已移除密钥并停用留言建单。'
            : this.enabled ? '配置已保存，留言建单已启用。' : '配置已保存，留言建单已停用。';
        }
      } catch (e) {this.failed=true; this.message=e.message;}
      finally {this.busy='';}
    }
  },
  template:`<section class="account-settings-section" id="aiSettings" data-i18n-skip aria-labelledby="aiSettingsTitle">
    <div class="ai-settings-head">
      <h2 id="aiSettingsTitle">{{t('AI 模型配置')}}</h2>
      <label v-if="saved" class="ai-settings-switch">
        <input type="checkbox" role="switch" v-model="enabled" :disabled="!!busy" @change="edited">
        {{t('启用留言建单')}}
      </label>
    </div>
    <form v-if="saved" class="form" autocomplete="off" @submit.prevent="submit('save')">
      <fieldset class="mail-fields" :disabled="!!busy">
        <div class="ai-provider">
          <strong>{{t(saved.mock?'本地模拟接口':beijing?'阿里云百炼 · 北京':'服务器指定接口')}}</strong>
          <small v-if="saved.mock">{{t('请仅使用模拟密钥 demo-key，测试不会访问外部模型。')}}</small>
          <small v-else>{{saved.host}} · {{t('全站有录入权限的账号共用此配置。')}}</small>
          <a v-if="beijing" href="https://help.aliyun.com/zh/model-studio/get-api-key" target="_blank" rel="noopener noreferrer">{{t('获取 API Key')}} ↗</a>
        </div>
        <small v-if="saved.changed" data-error="true">{{t('服务器接口或模型已变更，旧配置已停用。请核对密钥后重新保存。')}}</small>
        <label><span>{{t('选择模型')}}</span>
          <select id="aiModel" v-model="model" @change="edited">
            <option v-for="name in saved.models" :key="name" :value="name">{{name}}{{name==='qwen-flash'?' · '+t('日常建单推荐'):''}}</option>
          </select>
        </label>
        <div class="ai-key-heading">
          <label for="aiKey">API Key</label>
          <button v-if="saved.key_source==='stored'" type="button" class="ai-remove-key" :disabled="dirty" @click="submit('clear')">{{t('移除已保存的密钥')}}</button>
        </div>
        <input id="aiKey" ref="key" type="password" autocomplete="new-password" spellcheck="false" autocapitalize="off"
          v-model.trim="key" maxlength="512" :placeholder="t(keyHint)" @input="edited" aria-describedby="aiKeyHint">
        <small id="aiKeyHint">{{t('密钥在服务器加密保存。更换时直接输入新密钥。')}}</small>
        <div class="form-actions">
          <button id="aiTest" type="button" class="text-button" @click="submit('test')">{{t(busy==='test'?'测试中…':'测试连接')}}</button>
          <button id="aiSave" type="submit" class="primary-button">{{t(busy==='save'?'正在保存…':'保存配置')}}</button>
          <small v-if="dirty">{{t('有未保存的更改')}}</small>
        </div>
      </fieldset>
      <small>{{t('测试用当前填写的配置解析一条固定示例，不读取业务记录，也不保存修改。')}}<template v-if="!saved.mock"> {{t('模型服务可能按用量计费。')}}</template></small>
    </form>
    <p id="aiSettingsStatus" role="status" aria-live="polite" :data-error="failed">
      {{busy==='load'?t('正在读取'):noticeText(message)}}
    </p>
    <button type="button" v-if="failed" class="text-button" :disabled="!!busy" @click="load">{{t('重新读取')}}</button>
  </section>`
};
