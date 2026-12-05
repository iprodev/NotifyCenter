// UI strings of the admin panel. English is the fallback for missing keys.

export const LANGS = { en: 'English', fa: 'فارسی' };

const en = {
  appName: 'NotifyCenter',
  // auth
  signIn: 'Sign in', signOut: 'Sign out', password: 'Password', signingIn: 'Signing in…',
  signInHint: 'Enter the admin password. It was printed in the server log on first start.',
  wrongPassword: 'The password is wrong.', lockedOut: 'Too many attempts. Try again in a few minutes.',
  // nav
  dashboard: 'Dashboard', notifications: 'Notifications', apps: 'Apps', settings: 'Settings',
  // common
  save: 'Save', saving: 'Saving…', cancel: 'Cancel', close: 'Close', delete: 'Delete', edit: 'Edit',
  duplicate: 'Duplicate', archive: 'Archive', unarchive: 'Restore', copy: 'Copy', copied: 'Copied',
  create: 'Create', back: 'Back', loadMore: 'Load more', search: 'Search', all: 'All', none: 'None',
  loading: 'Loading…', retry: 'Retry', optional: 'optional', confirm: 'Confirm', done: 'Done',
  errorGeneric: 'Something went wrong.', networkError: 'Cannot reach the server.',
  // dashboard
  welcome: 'Welcome', active: 'Active', scheduled: 'Scheduled', drafts: 'Drafts', expired: 'Expired',
  archived: 'Archived', draft: 'Draft', activity: 'Activity', last14: 'last 14 days', users: 'Users reached',
  seen: 'Seen', read: 'Read', clicked: 'Clicked', dismissed: 'Dismissed', recent: 'Recent notifications',
  viewAll: 'View all', getStarted: 'Get started',
  getStartedText: 'Create an app for each of your projects. Every app gets a public key for clients and a secret key for publishing.',
  createFirstApp: 'Create your first app',
  // notifications list
  newNotification: 'New notification', noNotifications: 'No notifications here yet.',
  allApps: 'All apps', searchPlaceholder: 'Search titles and text',
  // display types and levels
  display: 'Display', inbox: 'Inbox', toast: 'Toast', banner: 'Banner', modal: 'Modal',
  inboxDesc: 'Listed under the bell', toastDesc: 'Short popup, shown once', bannerDesc: 'Bar on top until closed', modalDesc: 'Dialog that needs attention',
  level: 'Level', info: 'Info', success: 'Success', warning: 'Warning', error: 'Error',
  // composer
  compose: 'Compose', editNotification: 'Edit notification', app: 'App', chooseApp: 'Choose an app',
  content: 'Content', title: 'Title', body: 'Text', format: 'Format', text: 'Plain text', markdown: 'Markdown',
  markdownHint: '**bold**, *italic*, [link](https://…), - list',
  translations: 'Translations', defaultLang: 'Default', addLanguage: 'Add language', removeLanguage: 'Remove this language',
  translationHint: 'Empty fields fall back to the default text.', customLocale: 'Other (code)',
  image: 'Image URL', buttons: 'Buttons', addButton: 'Add button', buttonLabel: 'Label', buttonUrl: 'Link (optional)',
  buttonId: 'ID', buttonsHint: 'The first button is the primary one. Links can be https://, /path or app deep links.',
  behavior: 'Behaviour', dismissible: 'Users can close it', showInInbox: 'Also keep it in the inbox',
  priority: 'Priority', priorityHint: 'Higher shows first (0–100).',
  schedule: 'Schedule', start: 'Start', end: 'End', now: 'Now', later: 'At a time', never: 'Never',
  endIn: 'Ends', in1h: '1 hour', in1d: '1 day', in7d: '7 days', custom: 'Custom',
  audience: 'Audience', everyone: 'Everyone', specificUsers: 'Specific users',
  usersHint: 'User IDs from your app, separated by commas or new lines.',
  filters: 'Filters', filtersHint: 'Leave empty to reach everyone in the audience.',
  platforms: 'Platforms', locales: 'Languages', tags: 'Tags', minVersion: 'Min version', maxVersion: 'Max version',
  localesHint: 'e.g. fa, ckb, sv', tagsHint: 'e.g. pro, beta',
  data: 'Custom data (JSON)', dataHint: 'Passed to your app as is.', advanced: 'Advanced',
  saveDraft: 'Save draft', publish: 'Publish', scheduleBtn: 'Schedule', saveChanges: 'Save changes',
  preview: 'Preview', previewLocale: 'Language', light: 'Light', dark: 'Dark',
  published: 'Published', savedDraft: 'Draft saved', updated: 'Saved', invalidJson: 'Not valid JSON',
  fixErrors: 'Please fix the highlighted fields.',
  // detail
  details: 'Details', status: 'Status', created: 'Created', starts: 'Starts', ends: 'Ends', target: 'Target',
  stats: 'Stats', ofSeen: 'of seen', deleteConfirm: 'Delete this notification? Users will no longer see it.',
  deleted: 'Deleted', archivedMsg: 'Archived', restoredMsg: 'Restored', allUsers: 'Everyone',
  usersCount: '{n} users', noFilters: 'No filters', id: 'ID',
  // apps
  newApp: 'New app', appId: 'App ID', appIdHint: 'Lowercase letters, digits and dashes. Cannot be changed later.',
  appNameLabel: 'Name', noApps: 'No apps yet.', publicKey: 'Public key', secretKey: 'Secret key',
  publicKeyHint: 'Safe to put in websites and mobile apps. Clients use it to read notifications.',
  secretKeyHint: 'Keep it on your servers only. It can publish and manage this app’s notifications.',
  rotate: 'Rotate', rotateSecret: 'Create a new secret key',
  rotateSecretConfirm: 'Create a new secret key? The current one stops working immediately.',
  rotatePublic: 'Create a new public key',
  rotatePublicConfirm: 'Create a new public key? Websites and apps using the current key stop receiving notifications until you update them.',
  newSecretTitle: 'Your secret key', newSecretText: 'Copy it now. For your security it will not be shown again.',
  allowedOrigins: 'Allowed websites', allowedOriginsHint: 'One origin per line, e.g. https://shop.example. Leave empty to allow any website. Mobile apps are not affected.',
  testPage: 'Open test page', integration: 'Integration', dangerZone: 'Danger zone', deleteApp: 'Delete app',
  deleteAppConfirm: 'This deletes the app, all its notifications and their stats. Type the app ID to confirm.',
  appCreated: 'App created', appDeleted: 'App deleted', notificationsCount: '{n} notifications',
  snippetWeb: 'Website', snippetCurl: 'cURL', snippetPhp: 'PHP', snippetFlutter: 'Flutter',
  // settings
  language: 'Language', theme: 'Theme', themeAuto: 'System', changePassword: 'Change password',
  currentPassword: 'Current password', newPassword: 'New password', passwordChanged: 'Password changed',
  passwordManaged: 'The password is set with NC_ADMIN_PASSWORD on the server.', version: 'Version',
  about: 'About', apiDocs: 'API documentation',
  // links, push, multi-app
  link: 'Link', linkHint: 'Opens when the notification is clicked: https://, /path or an app deep link.',
  sendPush: 'Also send as a push notification',
  pushHint: 'Sent once when it starts, to browsers, phones and Telegram chats that subscribed to this app.',
  severalApps: 'Several apps…', everyApp: 'All apps', chooseApps: 'Apps', chooseAtLeastOne: 'Choose at least one app.',
  publishedToApps: 'Published to {n} apps',
  push: 'Push', pushStat: '{sent} sent · {failed} failed', pushWaiting: 'Waiting to be sent', pushOff: 'Not pushed',
  // signed users
  userSigning: 'Signed users', requireSigned: 'Require signed user IDs',
  requireSignedNew: 'Recommended. Your server signs each user ID (see Signed users on the app page). Turn it off only for a quick test.',
  unsignedWarning: 'Off: anyone who has the public key can read any user’s inbox, mark their notifications as read and register a device under their ID to receive their push messages. Turn this on once your site or app sends userHash.',
  signingHint: 'Clients then send userHash = HMAC-SHA256(signing secret, user ID) next to the user ID, so nobody can read another user’s inbox with the public key. IDs that start with anon- need no hash and only see notifications meant for everyone.',
  signingSecret: 'Signing secret', signingSecretHint: 'Keep it on your server, like the secret key.',
  rotateSigning: 'Create a new signing secret',
  rotateSigningConfirm: 'Create a new signing secret? Hashes made with the current one stop working immediately.',
  snippetNode: 'Node.js', snippetGo: 'Go', snippetPython: 'Python',
  // API keys
  apiKeys: 'API keys', apiKeysHint: 'Separate keys for your services. Each can only publish or manage, can expire and can be revoked on its own.',
  newKey: 'New key', keyName: 'Name', keyNamePlaceholder: 'e.g. Order service', scopes: 'Permissions',
  scopePublish: 'Publish', scopeManage: 'Manage', scopePublishDesc: 'Create notifications', scopeManageDesc: 'List, edit, archive and delete',
  expires: 'Expires', days30: '30 days', days90: '90 days', days365: '1 year',
  lastUsed: 'Last used {t}', neverUsed: 'Never used', revoke: 'Revoke',
  revokeConfirm: 'Revoke this key? Services that use it stop working immediately.', revokedBadge: 'Revoked', expiredBadge: 'Expired',
  noKeys: 'No keys yet. The secret key above can do everything.', newKeyTitle: 'Your new key', keyRevoked: 'Key revoked',
  // push on the app page
  pushTitle: 'Push notifications', pending: 'waiting',
  fcmTitle: 'Firebase (Android and iOS)',
  fcmHint: 'Paste the service account JSON of your Firebase project: Project settings → Service accounts → Generate new private key.',
  fcmConnected: 'Connected to {p}', fcmChoose: 'Choose JSON file', fcmPaste: 'or paste it here', fcmConnect: 'Connect',
  fcmDisconnect: 'Disconnect', fcmDisconnectConfirm: 'Disconnect Firebase? Android and iOS devices stop getting pushes from this app.',
  fcmSaved: 'Firebase connected',
  ownerDevices: 'Your devices and chats', ownerDevicesHint: 'They get every push of this app, whatever its audience.',
  thisBrowser: 'This browser', enablePush: 'Get pushes here', pushOn: 'Pushes arrive in this browser',
  pushBlocked: 'Notifications are blocked for this site in the browser settings.',
  pushUnsupported: 'This browser cannot receive Web Push. On iPhone, add the panel to the home screen first.',
  telegramChat: 'Telegram chat',
  telegramChatHint: 'In your chat, group or channel (add @{bot} first) send /id, then paste the number here.',
  chatId: 'Chat ID', label: 'Label', connect: 'Connect', chatLinked: 'Chat connected',
  telegramNoBot: 'Connect a Telegram bot in Settings to use Telegram.',
  sendTest: 'Send a test', testNothing: 'Connect a browser or a chat first.', testDelivered: 'Delivered', testFailed: 'Failed: {e}',
  subscribers: 'Subscribers', noSubscribers: 'Nobody has subscribed yet.', remove: 'Remove',
  you: 'You', userN: 'User {u}', failuresN: '{n} failures',
  // push settings
  telegramBot: 'Telegram bot',
  telegramBotHint: 'Create a bot with @BotFather and paste its token. Your users connect with a link from your site or app and get their notifications in Telegram. No public address is needed.',
  botToken: 'Bot token', botConnected: 'Connected as @{bot}', botNotSet: 'Not connected', botStarting: 'Connecting…',
  disconnect: 'Disconnect', managedBy: 'Set on the server with {v}.',
  webPushTitle: 'Web Push', webPushContact: 'Contact address',
  webPushContactHint: 'A mailto: or https:// address that push services can use to reach you.',
  vapidKey: 'VAPID public key',
  // delivery report, webhooks, one user
  delivery: 'Delivery', deliveryHint: 'Every device, chat and webhook this notification was pushed to.',
  dTotal: 'Sent to', dDelivered: 'Delivered', dFailed: 'Failed', dPending: 'Waiting', dOpened: 'Opened',
  deliveryPruned: 'The per-device details are kept for {n} days; these are the totals.',
  channel: 'Channel', failures: 'Failures', allDeliveries: 'All deliveries', noDeliveries: 'Nothing was pushed yet.',
  stDelivered: 'Delivered', stFailed: 'Failed', stPending: 'Waiting', stOpened: 'Opened',
  webhooks: 'Webhooks', webhooksHint: 'Post notifications to Discord, Slack or your own endpoint. Pushed notifications go to every webhook.',
  webhookUrl: 'Webhook URL', webhookFormat: 'Format', formatAuto: 'Detect', addWebhook: 'Add webhook', webhookAdded: 'Webhook added',
  webhookAll: 'Also notifications that are not pushed', webhookTargeted: 'Also notifications for specific users',
  webhookLocale: 'Language', webhookSecretTitle: 'Signing secret', webhookSecretText: 'Requests carry X-NotifyCenter-Signature: sha256=HMAC(secret, timestamp + "." + body). Copy the secret now; it is not shown again.',
  findUser: 'Find a user', findUserHint: 'Every browser, phone and Telegram chat a user registered. A notification to the user reaches all of them.',
  userIdPlaceholder: 'User ID', find: 'Find', noDevices: 'This user has no devices.', sendToUser: 'Send to this user',
  removeAllDevices: 'Remove all devices', removeAllConfirm: 'Remove every device and chat of this user? They stop getting pushes until they subscribe again.',
  devicesRemoved: '{n} removed',
  publicUrl: 'Public address', publicUrlHint: 'The address people reach this server at. Links in Telegram and webhooks go through it, so opens are counted. Telegram needs HTTPS.',
  // time
  justNow: 'just now', startsIn: 'starts {t}', endsIn: 'ends {t}', endedAgo: 'ended {t}',
};

const fa = {
  appName: 'NotifyCenter',
  signIn: 'ورود', signOut: 'خروج', password: 'رمز عبور', signingIn: 'در حال ورود…',
  signInHint: 'رمز مدیر را وارد کنید. در اولین اجرا در لاگ سرور چاپ شده است.',
  wrongPassword: 'رمز عبور اشتباه است.', lockedOut: 'تلاش‌های زیاد. چند دقیقه دیگر دوباره امتحان کنید.',
  dashboard: 'داشبورد', notifications: 'اعلان‌ها', apps: 'اپ‌ها', settings: 'تنظیمات',
  save: 'ذخیره', saving: 'در حال ذخیره…', cancel: 'انصراف', close: 'بستن', delete: 'حذف', edit: 'ویرایش',
  duplicate: 'کپی', archive: 'بایگانی', unarchive: 'بازگردانی', copy: 'کپی', copied: 'کپی شد',
  create: 'ساختن', back: 'بازگشت', loadMore: 'بیشتر', search: 'جستجو', all: 'همه', none: 'هیچ',
  loading: 'در حال بارگذاری…', retry: 'تلاش دوباره', optional: 'اختیاری', confirm: 'تأیید', done: 'تمام',
  errorGeneric: 'مشکلی پیش آمد.', networkError: 'اتصال به سرور برقرار نشد.',
  welcome: 'خوش آمدید', active: 'فعال', scheduled: 'زمان‌بندی‌شده', drafts: 'پیش‌نویس‌ها', expired: 'منقضی',
  archived: 'بایگانی‌شده', draft: 'پیش‌نویس', activity: 'فعالیت', last14: '۱۴ روز اخیر', users: 'کاربران',
  seen: 'دیده‌شده', read: 'خوانده‌شده', clicked: 'کلیک', dismissed: 'بسته‌شده', recent: 'اعلان‌های اخیر',
  viewAll: 'همه', getStarted: 'شروع کنید',
  getStartedText: 'برای هر پروژه یک اپ بسازید. هر اپ یک کلید عمومی برای کلاینت‌ها و یک کلید مخفی برای ارسال اعلان دارد.',
  createFirstApp: 'ساخت اولین اپ',
  newNotification: 'اعلان جدید', noNotifications: 'هنوز اعلانی اینجا نیست.',
  allApps: 'همه اپ‌ها', searchPlaceholder: 'جستجو در عنوان و متن',
  display: 'نوع نمایش', inbox: 'صندوق', toast: 'توست', banner: 'بنر', modal: 'مودال',
  inboxDesc: 'در فهرست زنگوله', toastDesc: 'پاپ‌آپ کوتاه، یک‌بار', bannerDesc: 'نوار بالای صفحه تا بستن', modalDesc: 'پنجره‌ی مهم وسط صفحه',
  level: 'سطح', info: 'اطلاع', success: 'موفق', warning: 'هشدار', error: 'خطا',
  compose: 'نوشتن', editNotification: 'ویرایش اعلان', app: 'اپ', chooseApp: 'یک اپ انتخاب کنید',
  content: 'محتوا', title: 'عنوان', body: 'متن', format: 'قالب', text: 'متن ساده', markdown: 'مارک‌داون',
  markdownHint: '**پررنگ**، *کج*، [لینک](https://…)، - فهرست',
  translations: 'ترجمه‌ها', defaultLang: 'پیش‌فرض', addLanguage: 'افزودن زبان', removeLanguage: 'حذف این زبان',
  translationHint: 'فیلدهای خالی از متن پیش‌فرض استفاده می‌کنند.', customLocale: 'دیگر (کد)',
  image: 'آدرس تصویر', buttons: 'دکمه‌ها', addButton: 'افزودن دکمه', buttonLabel: 'برچسب', buttonUrl: 'لینک (اختیاری)',
  buttonId: 'شناسه', buttonsHint: 'دکمه‌ی اول دکمه‌ی اصلی است. لینک می‌تواند https://، ‎/path یا دیپ‌لینک اپ باشد.',
  behavior: 'رفتار', dismissible: 'کاربر می‌تواند ببندد', showInInbox: 'در صندوق اعلان هم بماند',
  priority: 'اولویت', priorityHint: 'عدد بزرگ‌تر زودتر نمایش داده می‌شود (۰ تا ۱۰۰).',
  schedule: 'زمان‌بندی', start: 'شروع', end: 'پایان', now: 'همین حالا', later: 'در زمان مشخص', never: 'هرگز',
  endIn: 'پایان', in1h: '۱ ساعت', in1d: '۱ روز', in7d: '۷ روز', custom: 'دلخواه',
  audience: 'مخاطبان', everyone: 'همه', specificUsers: 'کاربران مشخص',
  usersHint: 'شناسه‌ی کاربران اپ، جدا شده با ویرگول یا خط جدید.',
  filters: 'فیلترها', filtersHint: 'خالی بگذارید تا به همه‌ی مخاطبان برسد.',
  platforms: 'پلتفرم‌ها', locales: 'زبان‌ها', tags: 'برچسب‌ها', minVersion: 'حداقل نسخه', maxVersion: 'حداکثر نسخه',
  localesHint: 'مثلاً fa, ckb, sv', tagsHint: 'مثلاً pro, beta',
  data: 'داده‌ی سفارشی (JSON)', dataHint: 'همان‌طور که هست به اپ شما می‌رسد.', advanced: 'پیشرفته',
  saveDraft: 'ذخیره پیش‌نویس', publish: 'انتشار', scheduleBtn: 'زمان‌بندی', saveChanges: 'ذخیره تغییرات',
  preview: 'پیش‌نمایش', previewLocale: 'زبان', light: 'روشن', dark: 'تیره',
  published: 'منتشر شد', savedDraft: 'پیش‌نویس ذخیره شد', updated: 'ذخیره شد', invalidJson: 'JSON معتبر نیست',
  fixErrors: 'لطفاً فیلدهای مشخص‌شده را اصلاح کنید.',
  details: 'جزئیات', status: 'وضعیت', created: 'ساخته شده', starts: 'شروع', ends: 'پایان', target: 'هدف',
  stats: 'آمار', ofSeen: 'از دیده‌شده‌ها', deleteConfirm: 'این اعلان حذف شود؟ کاربران دیگر آن را نمی‌بینند.',
  deleted: 'حذف شد', archivedMsg: 'بایگانی شد', restoredMsg: 'بازگردانده شد', allUsers: 'همه',
  usersCount: '{n} کاربر', noFilters: 'بدون فیلتر', id: 'شناسه',
  newApp: 'اپ جدید', appId: 'شناسه اپ', appIdHint: 'حروف کوچک انگلیسی، عدد و خط تیره. بعداً قابل تغییر نیست.',
  appNameLabel: 'نام', noApps: 'هنوز اپی ندارید.', publicKey: 'کلید عمومی', secretKey: 'کلید مخفی',
  publicKeyHint: 'قرار دادن آن در سایت و اپ موبایل امن است. کلاینت‌ها با آن اعلان‌ها را می‌خوانند.',
  secretKeyHint: 'فقط روی سرورهای خودتان نگه دارید. با آن می‌توان اعلان‌های این اپ را منتشر و مدیریت کرد.',
  rotate: 'تعویض', rotateSecret: 'ساخت کلید مخفی جدید',
  rotateSecretConfirm: 'کلید مخفی جدید ساخته شود؟ کلید فعلی فوراً از کار می‌افتد.',
  rotatePublic: 'ساخت کلید عمومی جدید',
  rotatePublicConfirm: 'کلید عمومی جدید ساخته شود؟ سایت‌ها و اپ‌هایی که کلید فعلی را دارند تا به‌روزرسانی، اعلانی دریافت نمی‌کنند.',
  newSecretTitle: 'کلید مخفی شما', newSecretText: 'همین حالا کپی کنید. برای امنیت، دوباره نمایش داده نمی‌شود.',
  allowedOrigins: 'سایت‌های مجاز', allowedOriginsHint: 'هر خط یک origin، مثلاً https://shop.example. خالی یعنی هر سایتی مجاز است. روی اپ‌های موبایل اثری ندارد.',
  testPage: 'باز کردن صفحه‌ی آزمایشی', integration: 'اتصال', dangerZone: 'ناحیه خطر', deleteApp: 'حذف اپ',
  deleteAppConfirm: 'اپ، همه‌ی اعلان‌ها و آمارش حذف می‌شود. برای تأیید شناسه‌ی اپ را بنویسید.',
  appCreated: 'اپ ساخته شد', appDeleted: 'اپ حذف شد', notificationsCount: '{n} اعلان',
  snippetWeb: 'وب‌سایت', snippetCurl: 'cURL', snippetPhp: 'PHP', snippetFlutter: 'Flutter',
  language: 'زبان', theme: 'پوسته', themeAuto: 'سیستم', changePassword: 'تغییر رمز عبور',
  currentPassword: 'رمز فعلی', newPassword: 'رمز جدید', passwordChanged: 'رمز عبور تغییر کرد',
  passwordManaged: 'رمز عبور با NC_ADMIN_PASSWORD روی سرور تعیین می‌شود.', version: 'نسخه',
  about: 'درباره', apiDocs: 'مستندات API',
  link: 'لینک', linkHint: 'با کلیک روی اعلان باز می‌شود: https://، ‎/path یا دیپ‌لینک اپ.',
  sendPush: 'به‌صورت پوش نوتیفیکیشن هم ارسال شود',
  pushHint: 'یک‌بار در زمان شروع به مرورگرها، گوشی‌ها و چت‌های تلگرامی که در این اپ عضو شده‌اند فرستاده می‌شود.',
  severalApps: 'چند اپ…', everyApp: 'همه‌ی اپ‌ها', chooseApps: 'اپ‌ها', chooseAtLeastOne: 'دست‌کم یک اپ انتخاب کنید.',
  publishedToApps: 'در {n} اپ منتشر شد',
  push: 'پوش', pushStat: '{sent} ارسال‌شده · {failed} ناموفق', pushWaiting: 'در صف ارسال', pushOff: 'پوش نشده',
  userSigning: 'کاربران امضاشده', requireSigned: 'الزام شناسه‌ی کاربر امضاشده',
  requireSignedNew: 'پیشنهاد می‌شود. سرور شما هر شناسه‌ی کاربر را امضا می‌کند (بخش «کاربران امضاشده» در صفحه‌ی اپ). فقط برای یک آزمایش سریع خاموشش کنید.',
  unsignedWarning: 'خاموش است: هر کسی که کلید عمومی را دارد می‌تواند صندوق اعلان هر کاربری را بخواند، اعلان‌هایش را خوانده علامت بزند و با شناسه‌ی او دستگاه ثبت کند تا پوش‌هایش را بگیرد. وقتی سایت یا اپ شما userHash را فرستاد، این گزینه را روشن کنید.',
  signingHint: 'کلاینت‌ها کنار شناسه‌ی کاربر، userHash = HMAC-SHA256(رمز امضا، شناسه‌ی کاربر) را هم می‌فرستند تا کسی با کلید عمومی نتواند صندوق کاربر دیگری را بخواند. شناسه‌هایی که با anon- شروع می‌شوند هش نمی‌خواهند و فقط اعلان‌های عمومی را می‌بینند.',
  signingSecret: 'رمز امضا', signingSecretHint: 'مثل کلید مخفی، فقط روی سرور خودتان نگه دارید.',
  rotateSigning: 'ساخت رمز امضای جدید',
  rotateSigningConfirm: 'رمز امضای جدید ساخته شود؟ هش‌هایی که با رمز فعلی ساخته شده‌اند فوراً از کار می‌افتند.',
  snippetNode: 'Node.js', snippetGo: 'Go', snippetPython: 'Python',
  apiKeys: 'کلیدهای API', apiKeysHint: 'کلیدهای جدا برای سرویس‌هایتان. هر کلید فقط ارسال یا مدیریت می‌کند، می‌تواند تاریخ انقضا داشته باشد و جداگانه باطل شود.',
  newKey: 'کلید جدید', keyName: 'نام', keyNamePlaceholder: 'مثلاً سرویس سفارش‌ها', scopes: 'دسترسی‌ها',
  scopePublish: 'ارسال', scopeManage: 'مدیریت', scopePublishDesc: 'ساختن اعلان', scopeManageDesc: 'فهرست، ویرایش، بایگانی و حذف',
  expires: 'انقضا', days30: '۳۰ روز', days90: '۹۰ روز', days365: '۱ سال',
  lastUsed: 'آخرین استفاده {t}', neverUsed: 'هنوز استفاده نشده', revoke: 'ابطال',
  revokeConfirm: 'این کلید باطل شود؟ سرویس‌هایی که از آن استفاده می‌کنند فوراً از کار می‌افتند.', revokedBadge: 'باطل‌شده', expiredBadge: 'منقضی',
  noKeys: 'هنوز کلیدی نساخته‌اید. کلید مخفی بالا همه‌ی کارها را انجام می‌دهد.', newKeyTitle: 'کلید جدید شما', keyRevoked: 'کلید باطل شد',
  pushTitle: 'پوش نوتیفیکیشن', pending: 'در صف',
  fcmTitle: 'فایربیس (اندروید و iOS)',
  fcmHint: 'فایل JSON حساب سرویس پروژه‌ی فایربیس را اینجا بگذارید: Project settings ← Service accounts ← Generate new private key.',
  fcmConnected: 'متصل به {p}', fcmChoose: 'انتخاب فایل JSON', fcmPaste: 'یا اینجا بچسبانید', fcmConnect: 'اتصال',
  fcmDisconnect: 'قطع اتصال', fcmDisconnectConfirm: 'اتصال فایربیس قطع شود؟ گوشی‌های اندروید و iOS دیگر پوش این اپ را دریافت نمی‌کنند.',
  fcmSaved: 'فایربیس متصل شد',
  ownerDevices: 'دستگاه‌ها و چت‌های شما', ownerDevicesHint: 'همه‌ی پوش‌های این اپ، با هر مخاطبی، به این‌ها هم می‌رسد.',
  thisBrowser: 'همین مرورگر', enablePush: 'دریافت پوش در اینجا', pushOn: 'پوش‌ها به این مرورگر می‌رسند',
  pushBlocked: 'اعلان‌های این سایت در تنظیمات مرورگر مسدود شده است.',
  pushUnsupported: 'این مرورگر Web Push را پشتیبانی نمی‌کند. در آیفون اول پنل را به صفحه‌ی اصلی اضافه کنید.',
  telegramChat: 'چت تلگرام',
  telegramChatHint: 'در چت، گروه یا کانال خود (اول ‎@{bot} را اضافه کنید) دستور /id را بفرستید و عدد را اینجا بگذارید.',
  chatId: 'شناسه‌ی چت', label: 'برچسب', connect: 'اتصال', chatLinked: 'چت متصل شد',
  telegramNoBot: 'برای استفاده از تلگرام، اول در تنظیمات یک ربات تلگرام وصل کنید.',
  sendTest: 'ارسال آزمایشی', testNothing: 'اول یک مرورگر یا چت وصل کنید.', testDelivered: 'رسید', testFailed: 'ناموفق: {e}',
  subscribers: 'مشترک‌ها', noSubscribers: 'هنوز کسی مشترک نشده است.', remove: 'حذف',
  you: 'شما', userN: 'کاربر {u}', failuresN: '{n} خطا',
  telegramBot: 'ربات تلگرام',
  telegramBotHint: 'با ‎@BotFather یک ربات بسازید و توکنش را اینجا بگذارید. کاربران با لینکی از سایت یا اپ شما وصل می‌شوند و اعلان‌ها را در تلگرام می‌گیرند. به آدرس عمومی نیازی نیست.',
  botToken: 'توکن ربات', botConnected: 'متصل به ‎@{bot}', botNotSet: 'متصل نیست', botStarting: 'در حال اتصال…',
  disconnect: 'قطع اتصال', managedBy: 'روی سرور با {v} تعیین شده است.',
  webPushTitle: 'Web Push', webPushContact: 'آدرس تماس',
  webPushContactHint: 'یک آدرس mailto: یا https:// که سرویس‌های پوش بتوانند با شما تماس بگیرند.',
  vapidKey: 'کلید عمومی VAPID',
  delivery: 'تحویل', deliveryHint: 'همه‌ی دستگاه‌ها، چت‌ها و وب‌هوک‌هایی که این اعلان برایشان پوش شد.',
  dTotal: 'ارسال به', dDelivered: 'رسیده', dFailed: 'ناموفق', dPending: 'در صف', dOpened: 'باز شده',
  deliveryPruned: 'جزئیات هر دستگاه {n} روز نگه داشته می‌شود؛ این‌ها مجموع‌ها هستند.',
  channel: 'کانال', failures: 'خطاها', allDeliveries: 'همه‌ی ارسال‌ها', noDeliveries: 'هنوز چیزی پوش نشده است.',
  stDelivered: 'رسیده', stFailed: 'ناموفق', stPending: 'در صف', stOpened: 'باز شده',
  webhooks: 'وب‌هوک‌ها', webhooksHint: 'اعلان‌ها را به Discord، Slack یا آدرس خودتان بفرستید. اعلان‌های پوش‌شده به همه‌ی وب‌هوک‌ها می‌روند.',
  webhookUrl: 'آدرس وب‌هوک', webhookFormat: 'قالب', formatAuto: 'تشخیص خودکار', addWebhook: 'افزودن وب‌هوک', webhookAdded: 'وب‌هوک اضافه شد',
  webhookAll: 'اعلان‌هایی که پوش نمی‌شوند هم فرستاده شوند', webhookTargeted: 'اعلان‌های کاربران مشخص هم فرستاده شوند',
  webhookLocale: 'زبان', webhookSecretTitle: 'رمز امضا', webhookSecretText: 'درخواست‌ها هدر X-NotifyCenter-Signature: sha256=HMAC(رمز، timestamp + "." + body) دارند. رمز را همین حالا کپی کنید؛ دوباره نمایش داده نمی‌شود.',
  findUser: 'جستجوی کاربر', findUserHint: 'همه‌ی مرورگرها، گوشی‌ها و چت‌های تلگرامی که یک کاربر ثبت کرده است. اعلانی که به آن کاربر بفرستید به همه‌ی این‌ها می‌رسد.',
  userIdPlaceholder: 'شناسه‌ی کاربر', find: 'جستجو', noDevices: 'این کاربر دستگاهی ندارد.', sendToUser: 'ارسال به این کاربر',
  removeAllDevices: 'حذف همه‌ی دستگاه‌ها', removeAllConfirm: 'همه‌ی دستگاه‌ها و چت‌های این کاربر حذف شوند؟ تا دوباره عضو نشود پوشی دریافت نمی‌کند.',
  devicesRemoved: '{n} حذف شد',
  publicUrl: 'آدرس عمومی', publicUrlHint: 'آدرسی که مردم با آن به این سرور می‌رسند. لینک‌های تلگرام و وب‌هوک‌ها از آن عبور می‌کنند تا باز شدن‌ها شمرده شود. تلگرام HTTPS می‌خواهد.',
  justNow: 'همین الان', startsIn: 'شروع {t}', endsIn: 'پایان {t}', endedAgo: 'پایان یافته {t}',
};

const dicts = { en, fa };

let current = 'en';

export function setLang(lang) {
  current = dicts[lang] ? lang : 'en';
  document.documentElement.lang = current;
  document.documentElement.dir = current === 'fa' ? 'rtl' : 'ltr';
}

export function lang() { return current; }

export function t(key, vars) {
  let s = (dicts[current] && dicts[current][key]) ?? en[key] ?? key;
  if (vars) for (const k in vars) s = s.replace('{' + k + '}', vars[k]);
  return s;
}

/** Number formatting with Persian digits in Persian. */
export function num(n) {
  return new Intl.NumberFormat(current === 'fa' ? 'fa-IR' : 'en-US').format(n);
}

export function dateTime(iso) {
  if (!iso) return '';
  return new Intl.DateTimeFormat(current === 'fa' ? 'fa-IR' : 'en-GB', {
    dateStyle: 'medium', timeStyle: 'short',
  }).format(new Date(iso));
}

export function relTime(iso) {
  const diff = (new Date(iso).getTime() - Date.now()) / 1000;
  const units = [['year', 31536000], ['month', 2592000], ['week', 604800], ['day', 86400], ['hour', 3600], ['minute', 60]];
  const rtf = new Intl.RelativeTimeFormat(current === 'fa' ? 'fa' : 'en', { numeric: 'auto' });
  for (const [u, s] of units) if (Math.abs(diff) >= s) return rtf.format(Math.round(diff / s), u);
  return t('justNow');
}
