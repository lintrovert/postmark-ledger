import {computed, ref} from 'vue'
import {zhCN,enUS,jaJP,frFR,ruRU,dateZhCN,dateEnUS,dateJaJP,dateFrFR,dateRuRU} from 'naive-ui'

const locales={zh:zhCN,en:enUS,ja:jaJP,fr:frFR,ru:ruRU}
const dates={zh:dateZhCN,en:dateEnUS,ja:dateJaJP,fr:dateFrFR,ru:dateRuRU}
type Language=keyof typeof locales
const selected=ref<Language>('zh')
export const uiLocale=computed(()=>locales[selected.value])
export const uiDateLocale=computed(()=>dates[selected.value])
const normalize=(lang:string):Language=>{
  const code=String(lang||'').toLowerCase().split(/[-_]/)[0]
  return Object.hasOwn(locales,code)?code as Language:'zh'
}

// 复用旧版公开词表中仍在使用的固定界面文案，按中文、英文、日文、法文、俄文排列。
const phrases: [string,string,string,string,string][]=[
  ["数据库","Database","データベース","Base de données","База данных"],
  ["连接业务数据库","Connect to database","データベースに接続","Connexion à la base","Подключение к базе"],
  ["数据库类型","Database engine","データベースの種類","Moteur","Тип базы данных"],
  ["数据库名","Database name","データベース名","Nom de la base","Имя базы"],
  ["数据库用户名","Database user","ユーザー名","Utilisateur","Пользователь БД"],
  ["数据库密码","Database password","データベースのパスワード","Mot de passe","Пароль БД"],
  ["迁移数据库","Migrate database","データベースを移行","Migrer la base","Перенести базу"],
  ["迁移预检","Preview migration","移行前の確認","Vérifier","Проверить"],
  ["测试并继续","Test and continue","テストして続行","Tester et continuer","Проверить и продолжить"],
  ["复制并切换","Copy and switch","コピーして切替","Copier et basculer","Копировать и переключить"],
  ["查看当前连接","View connection","接続を表示","Afficher la connexion","Показать подключение"],
  ["完成安装","Finish setup","セットアップを完了","Terminer","Завершить установку"],
  ["系统更新","System updates","システム更新","Mises à jour","Обновления"],
  ["更新日志","Release notes","更新履歴","Notes de version","История изменений"],
  ["添加到主屏幕","Add to Home Screen","ホーム画面に追加","Sur l’écran d’accueil","На экран «Домой»"],
  ["知道了","Got it","閉じる","Compris","Понятно"],
  ["稍后","Later","あとで","Plus tard","Позже"],
  ["发现新版本","Update available","新しいバージョン","Mise à jour disponible","Доступно обновление"],
  ["查看更新","View update","更新を確認","Voir la mise à jour","Открыть обновление"],
  ["使用当前地址","Use current address","現在の URL を使用","Utiliser l’adresse actuelle","Текущий адрес"],
  ["IP 或域名，可带端口","Host or IP, optional port","IP またはドメインとポート","IP ou domaine avec port facultatif","IP или домен, порт необязателен"],
  ["检查更新","Check for updates","更新を確認","Rechercher","Проверить"],
  ["当前版本","Current version","現在のバージョン","Version actuelle","Текущая версия"],
  ["当前版本更新日志","Current release notes","このバージョンの変更点","Notes de la version actuelle","Изменения в этой версии"],
  ["更新通道","Update channel","更新チャネル","Canal de diffusion","Канал обновлений"],
  ["更新方式","Update policy","更新方法","Mode de mise à jour","Режим обновлений"],
  ["稳定版","Stable","安定版","Stable","Стабильный"],
  ["手动检查","Manual","手動","Manuel","Вручную"],
  ["定期提醒","Notify me","通知のみ","Notifier","Уведомлять"],
  ["自动更新","Automatic","自動更新","Auto","Автоматически"],
  ["接收更新推送","Receive release notifications","更新通知を受け取る","Recevoir les notifications","Получать уведомления"],
  ["更新中心对接","Update hub","更新センター連携","Centre de mises à jour","Центр обновлений"],
  ["对接更新中心","Pair with update hub","更新センターと連携","Associer au centre","Связать с центром"],
  ["已对接","Paired","連携済み","Associé","Связано"],
  ["未对接","Not paired","未連携","Non associé","Не связано"],
  ["对接","Pair","連携","Associer","Связать"],
  ["重新对接","Pair again","再連携","Associer à nouveau","Связать заново"],
  ["更新中心地址","Hub address","更新センターの URL","Adresse du centre","Адрес центра"],
  ["对接 Key","Pairing key","連携キー","Clé d’association","Ключ связи"],
  ["复制推送地址","Copy notification URL","通知先をコピー","Copier l’URL de notification","Скопировать адрес уведомлений"],
  ["HOTA 更新源","HOTA source","HOTA 配信元","Source HOTA","Источник HOTA"],
  ["程序标识","Application ID","アプリ ID","Identifiant","Идентификатор"],
  ["上次检查","Last checked","前回の確認","Dernière vérification","Последняя проверка"],
  ["尚未检查","Not checked yet","未確認","Jamais","Ещё не проверено"],
  ["暂不更新","Skip version","この版をスキップ","Ignorer","Пропустить"],
  ["立即更新","Update now","今すぐ更新","Installer","Обновить"],
  ["此版本已暂缓","Version skipped","スキップしました","Version ignorée","Версия пропущена"],
  ["确认更新","Confirm update","更新を実行","Confirmer","Подтвердить"],
  ["保存偏好","Save preferences","設定を保存","Enregistrer","Сохранить"],
  ["保存更新偏好","Save update preferences","更新設定を保存","Enregistrer les préférences","Сохранить настройки"],
  ["管理证书","Manage certificate","証明書を管理","Gérer le certificat","Сертификат"],
  ["启用内置 SSL","Enable built-in SSL","内蔵 SSL を有効化","Activer SSL intégré","Включить SSL"],
  ["关闭内置 SSL","Disable built-in SSL","内蔵 SSL を無効化","Désactiver SSL intégré","Отключить SSL"],
  ["更换证书","Replace certificate","証明書を交換","Remplacer le certificat","Заменить сертификат"],
  ["立即续期","Renew now","今すぐ更新","Renouveler","Продлить"],
  ["证书来源","Certificate source","証明書の取得元","Source du certificat","Источник сертификата"],
  ["上传证书","Upload certificate","証明書をアップロード","Importer","Загрузить"],
  ["免费自动申请","Automatic (free)","無料で自動取得","Automatique (gratuit)","Автоматически"],
  ["已锁定地址。请先关闭内置 SSL 再修改。","Turn off built-in SSL to change this address.","変更するには内蔵 SSL をオフにしてください。","Désactivez SSL intégré pour modifier l’adresse.","Чтобы изменить адрес, отключите встроенный SSL."],
  ["主屏幕入口和找回密码链接优先使用此地址。留空时跟随当前访问地址。","This address is used for the Home Screen and password recovery. Leave blank to use the current site.","ホーム画面とパスワード再設定用の URL。空欄なら現在のサイトを使います。","Adresse pour l’accueil et la récupération du mot de passe. Laissez vide pour utiliser le site actuel.","Адрес для запуска и сброса пароля. Оставьте пустым для текущего сайта."],
  ["在 Safari 轻点「共享」。也可以从页面菜单找到它。","In Safari, tap Share. You can also find it in the page menu.","Safari で「共有」をタップします。ページメニューからも選べます。","Dans Safari, touchez Partager dans le menu de la page.","В Safari нажмите «Поделиться» в меню страницы."],
  ["选择「添加到主屏幕」。如果未显示，请在「编辑操作」中添加。","Choose Add to Home Screen. If missing, add it in Edit Actions.","「ホーム画面に追加」を選びます。表示されない場合は「アクションを編集」で追加します。","Choisissez Sur l’écran d’accueil. Si besoin, ajoutez cette option via Modifier les actions.","Выберите «На экран Домой». Если пункта нет, добавьте его через «Править действия»."],
  ["如有「作为网页 App 打开」选项，请保持开启，再点「添加」。","If Open as Web App appears, keep it on, then tap Add.","「Web アプリとして開く」が表示されたらオンのまま「追加」をタップします。","Activez Ouvrir comme app web si proposé, puis touchez Ajouter.","Включите «Открыть как веб-приложение», если доступно, и нажмите «Добавить»."],
  ["打开站点地址","Open site","サイトを開く","Ouvrir le site","Открыть сайт"],
  ["签收","Received","受領","Reçu","Получено"],
  ["登记状态","Record status","状態を登録","Enregistrer le statut","Зарегистрировать статус"],
  ["参与人签收","Participant receipt","参加者の受領","Réception par le participant","Получение участником"],
  ["（已撤销）"," (revoked)","（取消済み）"," (annulé)"," (отменено)"],
  ["撤销登记","Revoke entry","登録を取り消す","Annuler l’enregistrement","Отменить запись"],
  ["登记","Record","登録","Enregistrer","Регистрация"],
  ["修改","Edit","変更","Modifier","Изменение"],
  ["撤销","Revoke","取消","Annuler","Отмена"],
  ["待寄回","Awaiting return","返送待ち","En attente de retour","Ожидает возврата"],
  ["单号","Tracking number","追跡番号","Numéro de suivi","Трек-номер"],
  ["待核收","Awaiting check-in","受領確認待ち","À réceptionner","Ожидает приёмки"],
  ["遗失","Lost","紛失","Perdu","Утеряно"],
  ["损坏","Damaged","破損","Endommagé","Повреждено"],
  ["补寄","Replacement","再送","Remplacement","Досылка"],
  ["已寄回","Mailed back","返送済み","Réexpédié","Отправлено обратно"],
  ["重置密码","Reset password","パスワードを再設定","Réinitialiser le mot de passe","Сбросить пароль"],
  ["待补充","Not provided","未登録","Non renseigné","Не указано"],
  ["已启用","Enabled","有効","Activé","Включено"],
  ["明信片主题","Postcard subject","はがきのテーマ","Sujet de la carte","Тема открытки"],
  ["返回登录","Back to login","ログインに戻る","Retour à la connexion","К входу"],
  ["显示名称","Display name","表示名","Nom affiché","Отображаемое имя"],
  ["初始密码","Initial password","初期パスワード","Mot de passe initial","Начальный пароль"],
  ["审核并开通","Approve and activate","承認して有効化","Approuver et activer","Одобрить и активировать"],
  ["邀请码","Invitation codes","招待コード","Codes d’invitation","Коды приглашения"],
  ["生成邀请码","Generate invitation code","招待コードを生成","Générer un code","Создать код приглашения"],
  ["废弃","Revoke","無効化","Révoquer","Отозвать"],
  ["操作类型","Action type","操作の種類","Type d’opération","Тип действия"],
  ["全部操作","All actions","すべての操作","Toutes les opérations","Все действия"],
  ["系统管理员","System administrator","システム管理者","Administrateur système","Администратор"],
  ["网点名称、街道或邮编","Office name, street or postal code","局名・通り・郵便番号","Bureau, rue ou code postal","Отделение, улица или индекс"],
  ["图片图库","Image gallery","画像ギャラリー","Galerie d’images","Галерея"],
  ["求戳信","Postmark request","押印依頼","Demande d’oblitération","Запрос гашения"],
  ["待寄出","Awaiting dispatch","発送待ち","À expédier","Ожидает отправки"],
  ["已签收","Received","受領済み","Reçu","Получено"],
  ["已回收","Returned","回収済み","Retourné","Возвращено"],
  ["打印","Print","印刷","Imprimer","Печать"],
  ["所求邮戳","Requested postmark","依頼する印","Cachet demandé","Запрошенный штемпель"],
  ["回收日期","Return date","回収日","Date de retour","Дата возврата"],
  ["确认密码","Confirm password","パスワード確認","Confirmer le mot de passe","Подтвердите пароль"],
  ["注册","Register","登録","S’inscrire","Зарегистрироваться"],
  ["寄回总包","Return parcel","返送の包み","Pli de retour","Обратный пакет"],
  ["二维码","QR code","QRコード","Code QR","QR-код"],
  ["正在查询…","Searching…","検索中…","Recherche…","Поиск…"],
  ["验证邮箱","Verify email","メールを認証","Vérifier le courriel","Подтвердить почту"],
  ["扫码核收","Scan to check in","スキャンで受領","Réception par scan","Приёмка сканированием"],
  ["载体","Medium","台紙","Support","Носитель"],
  ["明信片","Postcard","はがき","Carte postale","Открытка"],
  ["戳名","Postmark name","印名","Nom du cachet","Название штемпеля"],
  ["套寄","Enclosed mailing","封入郵送","Sous enveloppe","Во вложении"],
  ["实寄","Direct mailing","直接郵送","Envoi direct","Прямое отправление"],
  ["总件数","Total items","総点数","Nombre total d’objets","Всего предметов"],
  ["参与人姓名","Participant name","参加者名","Nom du participant","Имя участника"],
  ["邮箱","Email","メール","Courriel","Эл. почта"],
  ["回信地址","Reply address","返信先住所","Adresse de réponse","Обратный адрес"],
  ["编码日期","Code date","コードの日付","Date du code","Дата кода"],
  ["邮戳类型","Postmark type","郵便印の種類","Type de cachet","Вид штемпеля"],
  ["微信号","WeChat ID","WeChat ID","ID WeChat","ID WeChat"],
  ["手机号","Mobile number","携帯番号","Numéro de portable","Мобильный телефон"],
  ["联系地址","Contact address","連絡先住所","Adresse de contact","Контактный адрес"],
  ["扫码留言","QR messages","QRからのメッセージ","Messages par QR","Сообщения по QR"],
  ["图片","Images","画像","Images","Изображения"],
  ["寄送与打印","Mailing and printing","発送と印刷","Envois et impression","Отправка и печать"],
  ["忘记密码","Forgot password","パスワードを忘れた","Mot de passe oublié","Забыли пароль"],
  ["注册账号","Register account","アカウント登録","Créer un compte","Регистрация"],
  ["我的参与","My participation","参加履歴","Mes participations","Моё участие"],
  ["参与记录","Participation history","参加記録","Historique des participations","История участия"],
  ["收件人","Recipient","受取人","Destinataire","Получатель"],
  ["求戳信息","Postmark request details","押印依頼の情報","Informations sur la demande","Данные запроса гашения"],
  ["物品明细","Item list","内容明細","Liste des objets","Перечень предметов"],
  ["提交留言","Submit message","メッセージを送信","Envoyer le message","Отправить сообщение"],
  ["账号或已验证邮箱","Username or verified email","アカウント名または認証済みメール","Identifiant ou courriel vérifié","Логин или подтверждённая почта"],
  ["ICP备案号","ICP registration number","ICP登録番号","Numéro ICP","Номер регистрации ICP"],
  ["公安备案号","Public security registration number","公安登録番号","Numéro d’enregistrement de sécurité publique","Номер регистрации общественной безопасности"],
  ["公安备案链接","Public security registration link","公安登録リンク","Lien vers l’enregistrement de sécurité publique","Ссылка на регистрацию общественной безопасности"],
  ["账号安全记录","Account security log","アカウントの安全履歴","Journal de sécurité","Журнал безопасности"],
  ["邮局地址簿","Post office directory","郵便局住所録","Annuaire des bureaux de poste","Справочник отделений"],
  ["查找网点","Find an office","郵便局を検索","Rechercher un bureau","Найти отделение"],
  ["邮编","Postal code","郵便番号","Code postal","Индекс"],
  ["网点名称","Office name","局名","Nom du bureau","Название отделения"],
  ["取消","Cancel","キャンセル","Annuler","Отмена"],
  ["全国","Nationwide","全国","Pays entier","Вся страна"],
  ["城市","City","市","Ville","Город"],
  ["重试","Retry","再試行","Réessayer","Повторить"],
  ["移除","Remove","削除","Retirer","Убрать"],
  ["更新","Update","更新","Mettre à jour","Обновить"],
  ["正在读取…","Loading…","読み込み中…","Chargement…","Загрузка…"],
  ["明信片签收","Postcard receipt","はがきの受領","Réception de carte postale","Получение открытки"],
  ["确认收到明信片","Confirm postcard received","はがきの受領を確認","Confirmer la réception","Подтвердить получение открытки"],
  ["回邮地址","Return address","返送先","Adresse de retour","Обратный адрес"],
  ["全部实物","All items","すべての品","Tous les objets","Все предметы"],
  ["查找","Find","検索","Chercher","Найти"],
  ["参与人","Participant","参加者","Participant","Участник"],
  ["停止","Stop","停止","Arrêter","Остановить"],
  ["选择","Select","選択","Sélectionner","Выбрать"],
  ["寄回批次","Return batches","返送便","Lots de retour","Обратные партии"],
  ["实际寄回日期","Actual mailing date","実際の返送日","Date réelle d’envoi","Фактическая дата отправки"],
  ["登记已寄出","Mark as mailed","発送を登録","Enregistrer l’envoi","Отметить отправку"],
  ["寄送待办","Mailing tasks","郵送のタスク","Envois à traiter","Задачи по отправке"],
  ["补寄关联","Replacement items","再送品の対応","Objets de remplacement","Связи досылок"],
  ["原件编码","Original item code","元の品のコード","Code de l’objet initial","Код исходного предмета"],
  ["补件编码","Replacement item code","再送品のコード","Code du remplacement","Код замены"],
  ["关联补件","Link replacement","再送品を関連付ける","Associer le remplacement","Связать замену"],
  ["已装包","Packed","梱包済み","Mis sous pli","Упаковано"],
  ["保存收藏","Save favorite","お気に入りを保存","Enregistrer le favori","Сохранить в избранном"],
  ["取消收藏","Remove favorite","お気に入りから削除","Retirer des favoris","Убрать из избранного"],
  ["录入及编辑","Create and edit","登録と編集","Créer et modifier","Создание и изменение"],
  ["删除记录","Delete records","記録を削除","Supprimer des fiches","Удаление записей"],
  ["逐件核收","Check in items","個別に受領","Réception par objet","Поштучная приёмка"],
  ["登记寄出","Record dispatch","発送を記録","Enregistrer l’envoi","Регистрация отправки"],
  ["寄送打印","Print mailings","郵送用印刷","Imprimer les envois","Печать отправлений"],
  ["导出记录","Export records","記録を書き出す","Exporter les fiches","Экспорт записей"],
  ["经度","Longitude","経度","Longitude","Долгота"],
  ["纬度","Latitude","緯度","Latitude","Широта"],
  ["邮政编码","Postal code","郵便番号","Code postal","Индекс"],
  ["收藏","Save to favorites","お気に入り","Ajouter aux favoris","В избранное"],
  ["设置","Settings","設定","Paramètres","Настройки"],
  ["在途","In transit","輸送中","En transit","В пути"],
  ["尚未登记寄出","Dispatch has not been recorded","発送日未登録","Expédition non enregistrée","Отправка ещё не зарегистрирована"],
  ["自动查询间隔（分钟）","Check interval (minutes)","自動照会間隔（分）","Intervalle des vérifications (minutes)","Интервал проверки (минуты)"],
  ["预计寄回日期","Expected return mailing date","返送予定日","Date de réexpédition prévue","Плановая дата обратной отправки"],
  ["工作空间","Workspace","ワークスペース","Espace de travail","Рабочая область"],
  ["工作台","Dashboard","ダッシュボード","Tableau de bord","Обзор"],
  ["合寄与寄回","Group mail & returns","共同発送と返送","Envois groupés et retours","Сборные отправления и возврат"],
  ["工具与资料","Tools & resources","ツールと資料","Outils et ressources","Инструменты и материалы"],
  ["找戳与地图","Postmark finder","郵便印検索と地図","Recherche et carte","Поиск штемпелей и карта"],
  ["回收图库","Return gallery","回収画像","Galerie des retours","Галерея возвратов"],
  ["系统管理","Administration","システム管理","Administration","Администрирование"],
  ["个人设置","Preferences","個人設定","Préférences","Настройки"],
  ["个人资料","Profile","プロフィール","Profil","Профиль"],
  ["个人账号","Personal account","個人アカウント","Compte personnel","Личный аккаунт"],
  ["账户菜单","Account menu","アカウントメニュー","Menu du compte","Меню аккаунта"],
  ["退出登录","Sign out","ログアウト","Déconnexion","Выйти"],
  ["返回工作台","Dashboard","ダッシュボードに戻る","Tableau de bord","К обзору"],
  ["切换外观","Switch theme","外観の切り替え","Changer de thème","Сменить тему"],
  ["展开或收起导航","Toggle navigation","ナビを切り替え","Afficher ou masquer le menu","Показать или скрыть меню"],
  ["搜索信件、网点","Search mail or offices","信件・郵便局を検索","Courriers et bureaux","Поиск писем и отделений"],
  ["搜索","Search","検索","Rechercher","Поиск"],
  ["设计预览","Preview","プレビュー","Aperçu","Просмотр"],
  ["输入信件编号、网点或戳名","Letter number, office or postmark","信件番号、郵便局、郵便印","Numéro, bureau ou cachet","Номер, отделение или штемпель"],
  ["登录与安全","Sign-in & security","ログインとセキュリティ","Connexion et sécurité","Вход и безопасность"],
  ["邮箱验证","Verify email","メール認証","Vérifier l’adresse e-mail","Проверка почты"],
  ["外观与语言","Theme & language","外観と言語","Thème et langue","Тема и язык"],
  ["邮件模板","Email templates","メールテンプレート","Modèles d’e-mail","Шаблоны писем"],
  ["站点与页脚","Site & footer","サイトとフッター","Site et pied de page","Сайт и подвал"],
  ["用户与权限","Users & permissions","ユーザーと権限","Utilisateurs et droits","Пользователи и права"],
  ["AI 模型","AI models","AI モデル","Modèles d’IA","Модели ИИ"],
  ["物流服务","Tracking services","配送サービス","Services de suivi","Отслеживание"],
  ["邮戳审核","Review postmarks","郵便印の審査","Modération des cachets","Проверка штемпелей"],
  ["操作日志","Activity log","操作ログ","Journal d’activité","Журнал действий"],
  ["登录工作空间","Sign in to your workspace","ワークスペースにログイン","Connexion à votre espace","Вход в рабочую область"],
  ["登录","Sign in","ログイン","Se connecter","Войти"],
  ["账号","Username","ユーザー名","Identifiant","Логин"],
  ["登录账号","Username","ログイン名","Identifiant","Логин"],
  ["密码","Password","パスワード","Mot de passe","Пароль"],
  ["新密码","New password","新しいパスワード","Nouveau mot de passe","Новый пароль"],
  ["当前密码","Current password","現在のパスワード","Mot de passe actuel","Текущий пароль"],
  ["确认新密码","Confirm new password","新しいパスワードを確認","Confirmer le nouveau mot de passe","Повторите новый пароль"],
  ["输入用户名或邮箱","Username or email","ユーザー名またはメールアドレス","Identifiant ou e-mail","Логин или почта"],
  ["输入密码","Enter password","パスワードを入力","Saisir le mot de passe","Введите пароль"],
  ["再次输入密码","Repeat password","パスワードを再入力","Répéter le mot de passe","Повторите пароль"],
  ["用于验证和找回密码","For verification and password recovery","認証とパスワード再設定用","Pour la vérification et la récupération","Для проверки и восстановления пароля"],
  ["找回密码","Recover password","パスワードの復旧","Récupérer le mot de passe","Восстановление пароля"],
  ["设置新密码","Set new password","新しいパスワードを設定","Nouveau mot de passe","Задать новый пароль"],
  ["保存新密码","Save new password","新しいパスワードを保存","Enregistrer le mot de passe","Сохранить новый пароль"],
  ["发送重置链接","Send reset link","再設定リンクを送信","Envoyer le lien","Отправить ссылку"],
  ["提交注册","Register","登録する","S’inscrire","Зарегистрироваться"],
  ["记住我 30 天","Remember me for 30 days","30 日間ログインを維持","Rester connecté 30 jours","Запомнить на 30 дней"],
  ["忘记密码？","Forgot password?","パスワードをお忘れですか？","Mot de passe oublié ?","Забыли пароль?"],
  ["还没有账号？","New here?","アカウントをお持ちでない方","Pas encore de compte ?","Нет аккаунта?"],
  ["本机演示","Local demo","ローカルデモ","Démo locale","Локальное демо"],
  ["离线预览","Offline preview","オフラインプレビュー","Aperçu hors ligne","Офлайн-режим"],
  ["填入成员账号","Use demo member","メンバーのデモ","Démo membre","Демо участника"],
  ["填入管理员账号","Use demo admin","管理者のデモ","Démo administrateur","Демо администратора"],
  ["输入邀请码","Enter invitation code","招待コードを入力","Code d’invitation","Код приглашения"],
  ["邮箱（选填）","Email (optional)","メール（任意）","E-mail (facultatif)","Почта (необязательно)"],
  ["默认回邮地址","Default return address","既定の返送先","Adresse de retour par défaut","Обратный адрес по умолчанию"],
  ["邮箱地址","Email address","メールアドレス","Adresse e-mail","Электронная почта"],
  ["已验证","Verified","認証済み","Vérifié","Подтверждено"],
  ["未验证","Unverified","未認証","Non vérifié","Не подтверждено"],
  ["保存邮箱","Save email","メールを保存","Enregistrer l’e-mail","Сохранить почту"],
  ["登录设备","Signed-in devices","ログイン中の端末","Appareils connectés","Устройства"],
  ["当前设备","This device","この端末","Cet appareil","Это устройство"],
  ["退出其他设备","Sign out other devices","他の端末からログアウト","Déconnecter les autres appareils","Выйти на других устройствах"],
  ["退出设备","Sign out device","端末からログアウト","Déconnecter","Завершить сеанс"],
  ["修改密码","Change password","パスワードを変更","Modifier le mot de passe","Изменить пароль"],
  ["显示模式","Theme","表示モード","Thème","Тема"],
  ["语言偏好","Language","言語","Langue","Язык"],
  ["保存更改","Save changes","変更を保存","Enregistrer","Сохранить"],
  ["更改已保存。","Changes saved.","変更を保存しました。","Modifications enregistrées.","Изменения сохранены."],
  ["仅用于当前账号，不影响其他成员。","Applies only to your account.","このアカウントにのみ適用されます。","Ce réglage ne concerne que votre compte.","Только для вашего аккаунта."],
  ["仅系统管理员可修改，配置对整个站点生效。","Only administrators can change these site-wide settings.","管理者のみ変更でき、サイト全体に適用されます。","Seuls les administrateurs peuvent modifier ces réglages globaux.","Общие настройки сайта доступны только администраторам."],
  ["站点地址","Site URL","サイト URL","URL du site","Адрес сайта"],
  ["页脚文字","Footer text","フッターのテキスト","Texte du pied de page","Текст внизу страницы"],
  ["模板语言","Template language","テンプレートの言語","Langue du modèle","Язык шаблона"],
  ["通知类型","Notification type","通知の種類","Type de notification","Тип уведомления"],
  ["邮件主题","Email subject","メール件名","Objet de l’e-mail","Тема письма"],
  ["邮件正文","Email body","メール本文","Corps de l’e-mail","Текст письма"],
  ["测试发信","Send test email","テスト送信","Envoyer un test","Проверить отправку"],
  ["寄信助手","Mail assistant","発送アシスタント","Assistant d’envoi","Помощник по отправке"],
  ["新对话","New chat","新しい会話","Nouvelle discussion","Новый чат"],
  ["生成草稿后，由你确认","Review each draft before saving","下書きを確認してから保存","Vérifiez le brouillon avant de valider","Проверьте черновик перед сохранением"],
  ["留言建单","Draft from message","メッセージで作成","Créer un brouillon","Создать из сообщения"],
  ["检查待寄","Check pending","発送待ちを確認","À expédier","К отправке"],
  ["登记回收","Check in","回収登録","Réception","Приёмка"],
  ["找风景戳","Find scenic postmarks","風景印を検索","Chercher un cachet illustré","Поиск видовых штемпелей"],
  ["核对并建单","Review and create","確認して作成","Vérifier et créer","Проверить и создать"],
  ["查看网点和盖戳攻略","Find offices and tips","郵便局と押印情報","Bureaux et conseils","Отделения и рекомендации"],
  ["输入寄信指令","Enter a mailing request","発送の依頼を入力","Saisir une demande d’envoi","Введите запрос на отправку"],
  ["发送指令","Send request","依頼を送信","Envoyer la demande","Отправить запрос"],
  ["正在整理…","Preparing…","整理中…","Préparation…","Подготовка…"],
  ["补充要求，或继续查询…","Add details or ask another question…","追加の依頼や検索…","Précisez la demande ou continuez la recherche…","Уточните запрос или продолжите поиск…"],
  ["想办什么？例如，帮我寄两张明信片去南昌滕王阁，盖风景戳…","What would you like to do? Try sending two postcards for a scenic postmark in Nanchang…","例：南昌の滕王閣の風景印をはがき 2 枚に押してほしい…","Exemple : envoyer deux cartes à Nanchang pour un cachet illustré…","Например, отправить две открытки в Наньчан за видовым штемпелем…"],
  ["指令可能发送给模型。请使用代称，勿输入联系方式或私人地址。","Requests may be sent to the model. Use aliases and omit personal addresses and contact details.","依頼内容はモデルに送信される場合があります。仮名を使い、連絡先や個人の住所は入力しないでください。","Le modèle peut recevoir votre demande. Utilisez des pseudonymes et omettez vos coordonnées et adresses privées.","Запрос может попасть в модель. Используйте псевдонимы, не указывайте личные адреса и контакты."],
  ["全部信件","All mail","すべての信件","Tous les envois","Все письма"],
  ["在途中","In transit","配送中","En transit","В пути"],
  ["有缺件","Missing items","不足あり","Pièces manquantes","Есть недостача"],
  ["近期信件","Recent mail","最近の信件","Envois récents","Недавние письма"],
  ["记录列表","Records","記録一覧","Liste des envois","Записи"],
  ["新建","New ","新規","Créer ","Создать "],
  ["新建求戳信","New request","押印依頼を作成","Nouvelle demande","Новый запрос"],
  ["新建明信片","New postcard","はがきを作成","Nouvelle carte","Новая открытка"],
  ["查看全部","View all","すべて表示","Tout voir","Все записи"],
  ["查看详情","Details","詳細","Détails","Подробнее"],
  ["收件网点","Destination office","宛先の郵便局","Bureau destinataire","Отделение назначения"],
  ["主题","Subject","件名","Objet","Тема"],
  ["件数","Items","点数","Articles","Штук"],
  ["状态","Status","状態","Statut","Статус"],
  ["寄出日期","Sent on","発送日","Date d’envoi","Дата отправки"],
  ["操作","Actions","操作","Actions","Действия"],
  ["暂无符合条件的记录","No matching records","該当する記録はありません","Aucun résultat","Нет подходящих записей"],
  ["搜索编号、邮局或戳名","Number, office or postmark","番号・郵便局・印名","Numéro, bureau ou cachet","Номер, отделение или штемпель"],
  ["上一页","Previous","前へ","Précédent","Назад"],
  ["下一页","Next","次へ","Suivant","Далее"],
  ["收起","Collapse","閉じる","Réduire","Свернуть"],
  ["查看","View","表示","Voir","Открыть"],
  ["关联","Link","関連付け","Associer","Связать"],
  ["查询","Search","検索","Rechercher","Поиск"],
  ["刷新","Refresh","更新","Actualiser","Обновить"],
  ["保存","Save","保存","Enregistrer","Сохранить"],
  ["删除","Delete","削除","Supprimer","Удалить"],
  ["加载更多","Load more","さらに表示","Charger la suite","Ещё"],
  ["信件详情","Letter details","信件の詳細","Détails de l’envoi","Детали письма"],
  ["核对信息","Review","内容を確認","Vérifier","Проверить"],
  ["返回核对","Back to review","確認に戻る","Revoir","Вернуться к проверке"],
  ["邮局或机构","Post office or institution","郵便局・団体","Bureau ou organisme","Отделение или организация"],
  ["收件地址","Delivery address","送付先","Adresse de livraison","Адрес получателя"],
  ["物品与分配","Items & allocation","品物と割り当て","Articles et répartition","Предметы и распределение"],
  ["数量","Quantity","数量","Quantité","Количество"],
  ["添加物品","Add item","品物を追加","Ajouter un article","Добавить предмет"],
  ["留言总件数","Total in message","依頼の合計点数","Total indiqué","Количество в сообщении"],
  ["寄回要求与备注","Return instructions & notes","返送方法と備考","Consignes de retour et notes","Условия возврата и заметки"],
  ["登记日期","Date","登録日","Date","Дата"],
  ["寄出单号","Outbound tracking number","発送追跡番号","Numéro de suivi aller","Трек-номер отправки"],
  ["参与信件","My letters","参加した信件","Mes envois","Мои письма"],
  ["按人装包","Pack by recipient","宛先別の梱包","Grouper par personne","По получателю"],
  ["待装包","Ready to pack","梱包待ち","À emballer","К упаковке"],
  ["缺件","Missing","不足","Manquant","Не хватает"],
  ["实物明细","Contents","内容物","Contenu","Содержимое"],
  ["确认装包","Pack items","梱包を確定","Confirmer le colis","Упаковать"],
  ["取消装包","Unpack","梱包を取消","Annuler le colis","Отменить упаковку"],
  ["登记寄回","Record return shipment","返送登録","Enregistrer le retour","Отметить возврат"],
  ["打印寄回标签","Print return label","返送ラベル印刷","Imprimer l’étiquette de retour","Печать ярлыка возврата"],
  ["物流公司","Carrier","配送業者","Transporteur","Перевозчик"],
  ["物流单号","Tracking number","追跡番号","Numéro de suivi","Трек-номер"],
  ["所在城市","City","都市","Ville","Город"],
  ["地标或戳名","Landmark or postmark","名所・印名","Lieu ou cachet","Место или штемпель"],
  ["查找邮戳","Find postmarks","郵便印を検索","Chercher un cachet","Найти штемпель"],
  ["候选网点","Suggested offices","候補の郵便局","Bureaux proposés","Возможные отделения"],
  ["用此网点建单","Create with this office","この郵便局で作成","Choisir ce bureau","Создать для этого отделения"],
  ["共享图鉴","Shared atlas","共有図鑑","Atlas partagé","Общий каталог"],
  ["我的投稿","My submissions","自分の投稿","Mes contributions","Мои публикации"],
  ["审核历史","Review history","審査履歴","Historique de modération","История проверки"],
  ["导出","Export","エクスポート","Exporter","Экспорт"]
]
const catalog=new Map(phrases.map(([zh,en,ja,fr,ru])=>[zh,{zh,en,ja,fr,ru}]))
const enriched=ref(false)
let extended:Promise<void>|undefined
function loadExtendedLocale(){
 if(!extended)extended=import('./localeWork').then(({workPhrases})=>{
  for(const [zh,en,ja,fr,ru] of workPhrases)catalog.set(zh,{zh,en,ja,fr,ru})
  enriched.value=true
  if(typeof document!=='undefined')refresh(document)
 }).catch(()=>{extended=undefined})
 return extended
}
export function uiCount(n:number,kind:'days'|'selected'|'late'|'total'|'fee'){
  const templates={
    days:['{n} 天','{n} d','{n} 日','{n} j','{n} дн.'],
    selected:['已选 {n} 条','{n} selected','{n} 件選択','{n} sélectionnées','Выбрано {n}'],
    total:['共 {n} 条','{n} records','計 {n} 件','{n} fiches','Всего {n}'],
    late:['寄出满 {n} 天','Sent {n}+ days ago','発送後 {n} 日以上','Depuis {n} j ou plus','От {n} дней'],
    fee:['合计相差 {n} 元','Difference ¥{n}','差額 {n} 元','Écart {n} ¥','Разница {n} юаней']
  }
  return templates[kind][['zh','en','ja','fr','ru'].indexOf(selected.value)].replace('{n}',kind==='fee'?n.toFixed(2):String(n))
}
export function uiText(key:string,lang:string=selected.value){
  void enriched.value
  return catalog.get(key)?.[normalize(lang)]??key
}

export function uiFill(key:string,...values:(number|string)[]){
  return uiText(key).replace(/\{(\d+)\}/g,(_,i)=>String(values[Number(i)]??''))
}
export const shortWeek=computed(()=>selected.value==='zh'?['一','二','三','四','五','六','日']:[...Array(7)].map((_,i)=>
  new Intl.DateTimeFormat(selected.value,{weekday:'short',timeZone:'UTC'}).format(Date.UTC(2024,0,1+i))
))

// 仅处理下列控件的直接文本节点，不遍历业务表格、用户输入、模型回答和联系人资料。
const fixedText=[
  '.post-plan>.when','.agenda-stack>small','.agenda-stack>.empty','.agenda-stack>p.muted',
  '.saved-plan>.row>b','.saved-plan .stack>small','.saved-plan>small.danger','.mail-plan .source>b','.mail-plan a','.mail-plan>.danger','.mail-plan>small',
  '.batch-fees summary','.batch-fees .stack>small','.reputation summary','.reputation>small','.edit-batch summary',
  '.schedule summary','.schedule .row','.schedule .stack>small','.schedule .n-checkbox__label','.stamp-book .n-checkbox__label',
  '.book-tabs button','.stamp-book>small','.stamp-book .stack>small','.matrix>div','.notebook summary',
  '.check-pack summary','.pack-body .n-checkbox__label','.by-hint summary','.by-hint .actions>small',
  '.stamp-top strong','.group-options .row>span','.strip-field>span','.choice-strip button',
  '.model-panel h3','.form-panel h3','.form-panel .row:has(>.n-switch)','.mail-plan summary',
  '.print-tools h3','.preview-heading h3','.print-types button','.print-tools .row>span','.print-footer b',
  '.expander summary','.scanner-panel h2','.task-panel>.row>span','.form-panel label','.settings .n-checkbox__label',
  '.db h2','.db-grid dt','.db label','.db .db-title',
  '.setting-path b','.site-access strong','.site-access small','.install-login span','.install-sheet li span','.install-sheet a',
  '.updates strong','.updates small','.updates .notes summary','.updates .details span','.updates .choice-strip button',
  '.cert-form .choice-strip button','.updates .strip-field>span','.cert-form .strip-field>span','.release-message small',
  '.sidebar .brand>b','.navgroup>small','.navgroup>button>span','.navbottom>button:not(.profile)>span',
  '.sidebar .profile small','.topbar>span.crumb','.topbar>b','.topbar .sample','.global-search>span',
  '.page-head>h1','.setting-head>h1','.setting-head>p','.form-panel h3.split','.form-panel .actions>h3',
  '.form-panel .search-result','.form-panel>form>.row:has(>.n-switch)',
  '.auth-card .heading>h1','.auth-card .brand>b','.auth-card .environment','.auth-card .options>button',
  '.auth-card .options .n-checkbox__label','.auth-card .switch','.auth-card .switch>button','.auth-card .samples>button',
  '.agent-head>b','.agent-head>small','.agent .example','.agent .privacy','button.linky','button.row-link',
  '.metric>small','.ledger-head>h2','.ledger>p.empty','.task-panel>.row>h2',
  'table thead th','.badge','.n-button__content','.n-dropdown-option-body__label',
  '.n-drawer-header__main','.n-card-header__main','.n-collapse-item__header-main',
  '.n-input__placeholder','.n-input__placeholder span','.dispatch .switcher>button','.dispatch .subhead>strong',
  'label:not(.row):not(.n-checkbox)','.receipt-head>b','.receipt dt','[data-ui-label]'
].join(',')
const fixedAttrs='input[placeholder],textarea[placeholder],.sidebar button[title],button[aria-label],textarea[aria-label],nav[aria-label]'
const skip='[data-i18n-skip],[translate="no"],[contenteditable],.office-cell,.bubble,.receipt .message,.identity,.log,.n-select,.n-base-select-menu'
type State={key:string,source:string,shown:string}
const textState=new WeakMap<Text,State>()
const attrState=new WeakMap<Element,Map<string,State>>()
function resolve(value:string,prior?:State):State|undefined{
  const source=prior?.shown===value?prior.source:value
  const key=source.trim()
  const translated=catalog.get(key)
  if(!translated)return
  return {key,source,shown:source.replace(key,()=>translated[selected.value])}
}
function update(el:Element){
  if(el.closest(skip))return
  if(el.matches(fixedText)){
    for(const child of el.childNodes){
      if(!(child instanceof Text))continue
      const next=resolve(child.data,textState.get(child))
      if(!next){textState.delete(child);continue}
      textState.set(child,next)
      if(child.data!==next.shown)child.data=next.shown
    }
  }
  if(el.matches(fixedAttrs)){
    const previous=attrState.get(el)??new Map<string,State>()
    for(const name of ['placeholder','aria-label','title']){
      if(name==='title'&&!el.closest('.sidebar'))continue
      const value=el.getAttribute(name)
      const next=value&&resolve(value,previous.get(name))
      if(!next){previous.delete(name);continue}
      previous.set(name,next)
      if(next.shown!==value)el.setAttribute(name,next.shown)
    }
    if(previous.size)attrState.set(el,previous)
  }
}
const selectors=fixedText+','+fixedAttrs
function refresh(root:Document|Element){
  if(root instanceof Element&&root.matches(selectors))update(root)
  root.querySelectorAll(selectors).forEach(update)
}
let observer:MutationObserver|undefined
export function applyLocale(lang:string){
  selected.value=normalize(lang)
  if(selected.value!=='zh')void loadExtendedLocale()
  if(typeof document==='undefined')return
  document.documentElement.lang=selected.value==='zh'?'zh-CN':selected.value
  refresh(document)
  try{localStorage.setItem('postmark_workspace_locale',selected.value)}catch{}
}
export function installLocale(){
  if(observer||typeof document==='undefined')return
  let lang='zh'
  try{lang=localStorage.getItem('postmark_workspace_locale')||lang}catch{}
  applyLocale(lang)
  observer=new MutationObserver(changes=>{
    const changed=new Set<Element>()
    for(const change of changes){
      const el=change.target instanceof Element?change.target:change.target.parentElement
      if(el?.matches(selectors))changed.add(el)
      for(const node of change.addedNodes)if(node instanceof Element&&node.isConnected)refresh(node)
    }
    for(const el of changed)if(el.isConnected)update(el)
  })
  observer.observe(document.documentElement,{subtree:true,childList:true,characterData:true,attributes:true,attributeFilter:['placeholder','title','aria-label']})
}
