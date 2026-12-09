/// Labels the widgets show, in one language.
///
/// Built in: English, Persian, Sorani and Kurmanji Kurdish, Arabic, Swedish,
/// German, Turkish, French, Spanish, Russian, Ukrainian and Chinese
/// (simplified). Pick one with [NotifyCenterStrings.forLocale] or
/// pass your own to `NotifyCenterScope`.
class NotifyCenterStrings {
  const NotifyCenterStrings({
    required this.title,
    required this.markAllRead,
    required this.empty,
    required this.dismiss,
    required this.close,
    required this.markRead,
    required this.markUnread,
    required this.unreadCount,
    required this.now,
    required this.minutesAgo,
    required this.hoursAgo,
    required this.daysAgo,
    required this.weeksAgo,
    this.rtl = false,
    this.digits,
  });

  final String title;
  final String markAllRead;
  final String empty;
  final String dismiss;
  final String close;
  final String markRead;
  final String markUnread;

  /// Uses `{n}`, e.g. "{n} unread".
  final String unreadCount;
  final String now;
  final String minutesAgo;
  final String hoursAgo;
  final String daysAgo;
  final String weeksAgo;

  /// Whether the language is written right to left.
  final bool rtl;

  /// Ten digit characters to use instead of 0–9, or null.
  final String? digits;

  static const en = NotifyCenterStrings(
    title: 'Notifications',
    markAllRead: 'Mark all as read',
    empty: 'You’re all caught up',
    dismiss: 'Dismiss',
    close: 'Close',
    markRead: 'Mark as read',
    markUnread: 'Mark as unread',
    unreadCount: '{n} unread',
    now: 'now',
    minutesAgo: '{n} min ago',
    hoursAgo: '{n} h ago',
    daysAgo: '{n} d ago',
    weeksAgo: '{n} w ago',
  );

  static const fa = NotifyCenterStrings(
    title: 'اعلان‌ها',
    markAllRead: 'خواندن همه',
    empty: 'اعلان تازه‌ای ندارید',
    dismiss: 'حذف',
    close: 'بستن',
    markRead: 'علامت خوانده‌شده',
    markUnread: 'علامت خوانده‌نشده',
    unreadCount: '{n} خوانده‌نشده',
    now: 'اکنون',
    minutesAgo: '{n} دقیقه پیش',
    hoursAgo: '{n} ساعت پیش',
    daysAgo: '{n} روز پیش',
    weeksAgo: '{n} هفته پیش',
    rtl: true,
    digits: '۰۱۲۳۴۵۶۷۸۹',
  );

  static const ckb = NotifyCenterStrings(
    title: 'ئاگادارکردنەوەکان',
    markAllRead: 'هەمووی خوێندراوە',
    empty: 'هیچ ئاگادارکردنەوەیەکی نوێ نییە',
    dismiss: 'لابردن',
    close: 'داخستن',
    markRead: 'وەک خوێندراوە',
    markUnread: 'وەک نەخوێندراوە',
    unreadCount: '{n} نەخوێندراوە',
    now: 'ئێستا',
    minutesAgo: 'پێش {n} خولەک',
    hoursAgo: 'پێش {n} کاتژمێر',
    daysAgo: 'پێش {n} ڕۆژ',
    weeksAgo: 'پێش {n} هەفتە',
    rtl: true,
    digits: '٠١٢٣٤٥٦٧٨٩',
  );

  static const kmr = NotifyCenterStrings(
    title: 'Agahdarî',
    markAllRead: 'Hemûyan xwendî bike',
    empty: 'Agahdariyên nû tune ne',
    dismiss: 'Rake',
    close: 'Bigire',
    markRead: 'Xwendî nîşan bide',
    markUnread: 'Nexwendî nîşan bide',
    unreadCount: '{n} nexwendî',
    now: 'niha',
    minutesAgo: 'berî {n} deqeyan',
    hoursAgo: 'berî {n} saetan',
    daysAgo: 'berî {n} rojan',
    weeksAgo: 'berî {n} hefteyan',
  );

  static const ar = NotifyCenterStrings(
    title: 'الإشعارات',
    markAllRead: 'تعليم الكل كمقروء',
    empty: 'لا توجد إشعارات جديدة',
    dismiss: 'تجاهل',
    close: 'إغلاق',
    markRead: 'تعليم كمقروء',
    markUnread: 'تعليم كغير مقروء',
    unreadCount: '{n} غير مقروءة',
    now: 'الآن',
    minutesAgo: 'منذ {n} دقيقة',
    hoursAgo: 'منذ {n} ساعة',
    daysAgo: 'منذ {n} يوم',
    weeksAgo: 'منذ {n} أسبوع',
    rtl: true,
    digits: '٠١٢٣٤٥٦٧٨٩',
  );

  static const sv = NotifyCenterStrings(
    title: 'Aviseringar',
    markAllRead: 'Markera alla som lästa',
    empty: 'Inga nya aviseringar',
    dismiss: 'Avfärda',
    close: 'Stäng',
    markRead: 'Markera som läst',
    markUnread: 'Markera som oläst',
    unreadCount: '{n} olästa',
    now: 'nu',
    minutesAgo: '{n} min sedan',
    hoursAgo: '{n} tim sedan',
    daysAgo: '{n} d sedan',
    weeksAgo: '{n} v sedan',
  );

  static const de = NotifyCenterStrings(
    title: 'Benachrichtigungen',
    markAllRead: 'Alle als gelesen markieren',
    empty: 'Keine neuen Benachrichtigungen',
    dismiss: 'Verwerfen',
    close: 'Schließen',
    markRead: 'Als gelesen markieren',
    markUnread: 'Als ungelesen markieren',
    unreadCount: '{n} ungelesen',
    now: 'jetzt',
    minutesAgo: 'vor {n} Min.',
    hoursAgo: 'vor {n} Std.',
    daysAgo: 'vor {n} T.',
    weeksAgo: 'vor {n} Wo.',
  );

  static const tr = NotifyCenterStrings(
    title: 'Bildirimler',
    markAllRead: 'Tümünü okundu işaretle',
    empty: 'Yeni bildirim yok',
    dismiss: 'Kaldır',
    close: 'Kapat',
    markRead: 'Okundu işaretle',
    markUnread: 'Okunmadı işaretle',
    unreadCount: '{n} okunmamış',
    now: 'şimdi',
    minutesAgo: '{n} dk önce',
    hoursAgo: '{n} sa önce',
    daysAgo: '{n} gün önce',
    weeksAgo: '{n} hf önce',
  );

  static const fr = NotifyCenterStrings(
    title: 'Notifications',
    markAllRead: 'Tout marquer comme lu',
    empty: 'Aucune nouvelle notification',
    dismiss: 'Ignorer',
    close: 'Fermer',
    markRead: 'Marquer comme lu',
    markUnread: 'Marquer comme non lu',
    unreadCount: '{n} non lues',
    now: 'maintenant',
    minutesAgo: 'il y a {n} min',
    hoursAgo: 'il y a {n} h',
    daysAgo: 'il y a {n} j',
    weeksAgo: 'il y a {n} sem.',
  );

  static const es = NotifyCenterStrings(
    title: 'Notificaciones',
    markAllRead: 'Marcar todo como leído',
    empty: 'No hay notificaciones nuevas',
    dismiss: 'Descartar',
    close: 'Cerrar',
    markRead: 'Marcar como leída',
    markUnread: 'Marcar como no leída',
    unreadCount: '{n} sin leer',
    now: 'ahora',
    minutesAgo: 'hace {n} min',
    hoursAgo: 'hace {n} h',
    daysAgo: 'hace {n} d',
    weeksAgo: 'hace {n} sem.',
  );

  static const ru = NotifyCenterStrings(
    title: 'Уведомления',
    markAllRead: 'Отметить все как прочитанные',
    empty: 'Новых уведомлений нет',
    dismiss: 'Скрыть',
    close: 'Закрыть',
    markRead: 'Отметить как прочитанное',
    markUnread: 'Отметить как непрочитанное',
    unreadCount: 'Непрочитанных: {n}',
    now: 'сейчас',
    minutesAgo: '{n} мин назад',
    hoursAgo: '{n} ч назад',
    daysAgo: '{n} дн. назад',
    weeksAgo: '{n} нед. назад',
  );

  static const uk = NotifyCenterStrings(
    title: 'Сповіщення',
    markAllRead: 'Позначити все як прочитане',
    empty: 'Нових сповіщень немає',
    dismiss: 'Приховати',
    close: 'Закрити',
    markRead: 'Позначити як прочитане',
    markUnread: 'Позначити як непрочитане',
    unreadCount: 'Непрочитаних: {n}',
    now: 'зараз',
    minutesAgo: '{n} хв тому',
    hoursAgo: '{n} год тому',
    daysAgo: '{n} дн. тому',
    weeksAgo: '{n} тиж. тому',
  );

  static const zh = NotifyCenterStrings(
    title: '通知',
    markAllRead: '全部标为已读',
    empty: '没有新通知',
    dismiss: '忽略',
    close: '关闭',
    markRead: '标为已读',
    markUnread: '标为未读',
    unreadCount: '{n} 条未读',
    now: '刚刚',
    minutesAgo: '{n} 分钟前',
    hoursAgo: '{n} 小时前',
    daysAgo: '{n} 天前',
    weeksAgo: '{n} 周前',
  );

  static const Map<String, NotifyCenterStrings> builtIn = {
    'en': en,
    'fa': fa,
    'ckb': ckb,
    'kmr': kmr,
    'ku': kmr,
    'ar': ar,
    'sv': sv,
    'de': de,
    'tr': tr,
    'fr': fr,
    'es': es,
    'ru': ru,
    'uk': uk,
    'zh': zh,
  };

  /// The built-in strings for a locale tag such as "fa-IR", falling back to
  /// English.
  static NotifyCenterStrings forLocale(String? locale) {
    final base = (locale ?? '').toLowerCase().replaceAll('_', '-').split('-').first;
    return builtIn[base] ?? en;
  }

  /// Writes [n] with this language's digits.
  String number(int n) {
    final s = n.toString();
    final d = digits;
    if (d == null || d.length != 10) return s;
    return s.replaceAllMapped(RegExp(r'\d'), (m) => d[int.parse(m[0]!)]);
  }

  String unread(int n) => unreadCount.replaceAll('{n}', number(n));

  /// A short relative time such as "5 min ago".
  String timeAgo(DateTime time, {DateTime? now}) {
    final diff = (now ?? DateTime.now()).difference(time);
    String fmt(String template, int n) => template.replaceAll('{n}', number(n));
    if (diff.inMinutes < 1) return this.now;
    if (diff.inHours < 1) return fmt(minutesAgo, diff.inMinutes);
    if (diff.inDays < 1) return fmt(hoursAgo, diff.inHours);
    if (diff.inDays < 7) return fmt(daysAgo, diff.inDays);
    return fmt(weeksAgo, diff.inDays ~/ 7);
  }
}
