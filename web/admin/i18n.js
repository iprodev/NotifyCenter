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
