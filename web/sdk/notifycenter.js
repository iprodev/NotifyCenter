/*!
 * NotifyCenter browser SDK
 * In-app notifications: bell + inbox, toasts, banners and modals.
 * https://github.com/iprodev/NotifyCenter — MIT License
 */
(function (global) {
  'use strict';

  var VERSION = '1.10.0';
  var doc = global.document;

  // ---------------------------------------------------------------------------
  // UI strings
  // ---------------------------------------------------------------------------

  var STRINGS = {
    en: { title: 'Notifications', markAll: 'Mark all as read', empty: 'You’re all caught up', dismiss: 'Dismiss', close: 'Close', open: 'Open notifications', unread: '{n} unread', markRead: 'Mark as read', markUnread: 'Mark as unread', pushOn: 'Turn on notifications', telegram: 'Get them on Telegram' },
    fa: { title: 'اعلان‌ها', markAll: 'خواندن همه', empty: 'اعلان تازه‌ای ندارید', dismiss: 'حذف', close: 'بستن', open: 'باز کردن اعلان‌ها', unread: '{n} خوانده‌نشده', markRead: 'علامت خوانده‌شده', markUnread: 'علامت خوانده‌نشده', pushOn: 'فعال کردن اعلان‌ها', telegram: 'دریافت در تلگرام' },
    ckb: { title: 'ئاگادارکردنەوەکان', markAll: 'هەمووی خوێندراوە', empty: 'هیچ ئاگادارکردنەوەیەکی نوێ نییە', dismiss: 'لابردن', close: 'داخستن', open: 'کردنەوەی ئاگادارکردنەوەکان', unread: '{n} نەخوێندراوە', markRead: 'وەک خوێندراوە', markUnread: 'وەک نەخوێندراوە', pushOn: 'چالاککردنی ئاگادارکردنەوەکان', telegram: 'وەرگرتن لە تێلێگرام' },
    kmr: { title: 'Agahdarî', markAll: 'Hemûyan xwendî bike', empty: 'Agahdariyên nû tune ne', dismiss: 'Rake', close: 'Bigire', open: 'Agahdariyan veke', unread: '{n} nexwendî', markRead: 'Xwendî nîşan bide', markUnread: 'Nexwendî nîşan bide', pushOn: 'Agahdariyan çalak bike', telegram: 'Li Telegramê bistîne' },
    ar: { title: 'الإشعارات', markAll: 'تعليم الكل كمقروء', empty: 'لا توجد إشعارات جديدة', dismiss: 'تجاهل', close: 'إغلاق', open: 'فتح الإشعارات', unread: '{n} غير مقروءة', markRead: 'تعليم كمقروء', markUnread: 'تعليم كغير مقروء', pushOn: 'تفعيل الإشعارات', telegram: 'استلامها على تيليجرام' },
    sv: { title: 'Aviseringar', markAll: 'Markera alla som lästa', empty: 'Inga nya aviseringar', dismiss: 'Avfärda', close: 'Stäng', open: 'Öppna aviseringar', unread: '{n} olästa', markRead: 'Markera som läst', markUnread: 'Markera som oläst', pushOn: 'Slå på aviseringar', telegram: 'Få dem i Telegram' },
    de: { title: 'Benachrichtigungen', markAll: 'Alle als gelesen markieren', empty: 'Keine neuen Benachrichtigungen', dismiss: 'Verwerfen', close: 'Schließen', open: 'Benachrichtigungen öffnen', unread: '{n} ungelesen', markRead: 'Als gelesen markieren', markUnread: 'Als ungelesen markieren', pushOn: 'Benachrichtigungen aktivieren', telegram: 'In Telegram erhalten' },
    tr: { title: 'Bildirimler', markAll: 'Tümünü okundu işaretle', empty: 'Yeni bildirim yok', dismiss: 'Kaldır', close: 'Kapat', open: 'Bildirimleri aç', unread: '{n} okunmamış', markRead: 'Okundu işaretle', markUnread: 'Okunmadı işaretle', pushOn: 'Bildirimleri aç', telegram: 'Telegram\'da al' },
    fr: { title: 'Notifications', markAll: 'Tout marquer comme lu', empty: 'Aucune nouvelle notification', dismiss: 'Ignorer', close: 'Fermer', open: 'Ouvrir les notifications', unread: '{n} non lues', markRead: 'Marquer comme lu', markUnread: 'Marquer comme non lu', pushOn: 'Activer les notifications', telegram: 'Les recevoir sur Telegram' },
    es: { title: 'Notificaciones', markAll: 'Marcar todo como leído', empty: 'No hay notificaciones nuevas', dismiss: 'Descartar', close: 'Cerrar', open: 'Abrir notificaciones', unread: '{n} sin leer', markRead: 'Marcar como leída', markUnread: 'Marcar como no leída', pushOn: 'Activar notificaciones', telegram: 'Recibirlas en Telegram' },
    ru: { title: 'Уведомления', markAll: 'Отметить все как прочитанные', empty: 'Новых уведомлений нет', dismiss: 'Скрыть', close: 'Закрыть', open: 'Открыть уведомления', unread: 'Непрочитанных: {n}', markRead: 'Отметить как прочитанное', markUnread: 'Отметить как непрочитанное', pushOn: 'Включить уведомления', telegram: 'Получать в Telegram' },
    uk: { title: 'Сповіщення', markAll: 'Позначити все як прочитане', empty: 'Нових сповіщень немає', dismiss: 'Приховати', close: 'Закрити', open: 'Відкрити сповіщення', unread: 'Непрочитаних: {n}', markRead: 'Позначити як прочитане', markUnread: 'Позначити як непрочитане', pushOn: 'Увімкнути сповіщення', telegram: 'Отримувати в Telegram' },
    zh: { title: '通知', markAll: '全部标为已读', empty: '没有新通知', dismiss: '忽略', close: '关闭', open: '打开通知', unread: '{n} 条未读', markRead: '标为已读', markUnread: '标为未读', pushOn: '开启通知', telegram: '在 Telegram 上接收' }
  };
  var RTL = { ar: 1, fa: 1, he: 1, ur: 1, ps: 1, ckb: 1, sd: 1, ug: 1, yi: 1, dv: 1 };

  function baseLang(locale) { return String(locale || '').toLowerCase().replace('_', '-').split('-')[0]; }
  function uiStrings(locale, overrides) {
    var s = STRINGS[baseLang(locale)] || STRINGS.en;
    var out = {};
    for (var k in STRINGS.en) out[k] = s[k] || STRINGS.en[k];
    if (overrides) for (var o in overrides) out[o] = overrides[o];
    return out;
  }

  // ---------------------------------------------------------------------------
  // Icons (inline SVG, stroke = currentColor)
  // ---------------------------------------------------------------------------

  var P = {
    bell: '<path d="M6 8a6 6 0 1 1 12 0c0 7 3 9 3 9H3s3-2 3-9"/><path d="M10.3 21a1.94 1.94 0 0 0 3.4 0"/>',
    x: '<path d="M18 6 6 18M6 6l12 12"/>',
    info: '<circle cx="12" cy="12" r="10"/><path d="M12 16v-4M12 8h.01"/>',
    success: '<circle cx="12" cy="12" r="10"/><path d="m9 12 2 2 4-4"/>',
    warning: '<path d="m21.73 18-8-14a2 2 0 0 0-3.48 0l-8 14A2 2 0 0 0 4 21h16a2 2 0 0 0 1.73-3"/><path d="M12 9v4M12 17h.01"/>',
    error: '<circle cx="12" cy="12" r="10"/><path d="m15 9-6 6M9 9l6 6"/>',
    checks: '<path d="M18 6 7 17l-5-5"/><path d="m22 10-7.5 7.5L13 16"/>',
    dot: '<circle cx="12" cy="12" r="4"/>',
    ring: '<path d="M10.27 21a2 2 0 0 0 3.46 0M22 8c0-2.3-.8-4.3-2-6M3.26 15.33A1 1 0 0 0 4 17h16a1 1 0 0 0 .74-1.67C19.41 13.96 18 12.5 18 8A6 6 0 0 0 6 8c0 4.5-1.41 5.96-2.74 7.33M4 2C2.8 3.7 2 5.7 2 8"/>',
    send: '<path d="M14.54 21.69a.5.5 0 0 0 .94-.03l6.5-19a.5.5 0 0 0-.64-.64l-19 6.5a.5.5 0 0 0-.03.94l7.93 3.18a2 2 0 0 1 1.11 1.11z"/><path d="m21.85 2.15-10.94 10.94"/>'
  };
  function icon(name, size) {
    var s = size || 20;
    return '<svg xmlns="http://www.w3.org/2000/svg" width="' + s + '" height="' + s + '" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">' + P[name] + '</svg>';
  }

  // ---------------------------------------------------------------------------
  // Styles
  // ---------------------------------------------------------------------------

  var CSS = [
    '.nc{--a:#5b5bd6;--bg:#fff;--fg:#1c2024;--mu:#60646c;--bd:#e4e4e9;--hv:#f4f4f7;--sh:0 12px 32px -8px rgba(0,0,0,.22),0 2px 6px rgba(0,0,0,.08);',
    '--i:#0b68cb;--ib:#e6f1fd;--s:#18794e;--sb:#e6f6eb;--w:#a35200;--wb:#fff3d6;--e:#cd2b31;--eb:#ffefef;',
    'font-family:var(--nc-font,inherit);font-size:14px;line-height:1.5;font-weight:400;font-style:normal;letter-spacing:normal;text-transform:none;text-align:start;white-space:normal;color:var(--fg);-webkit-font-smoothing:antialiased}',
    '.nc[data-theme=dark]{--bg:#18191b;--fg:#edeef0;--mu:#a0a7b4;--bd:#2e3135;--hv:#222326;--sh:0 12px 32px -8px rgba(0,0,0,.7),0 2px 6px rgba(0,0,0,.4);',
    '--i:#70b8ff;--ib:#0d2847;--s:#4cc38a;--sb:#132d21;--w:#ffca16;--wb:#302008;--e:#ff9592;--eb:#3b1219}',
    '.nc *{box-sizing:border-box;margin:0;padding:0;font:inherit;color:inherit}',
    ':where(.nc) button{cursor:pointer;background:none;border:0;-webkit-tap-highlight-color:transparent}',
    '.nc [hidden]{display:none!important}',
    '.nc :focus-visible{outline:2px solid var(--a);outline-offset:2px;border-radius:6px}',
    '.nc a{color:var(--a);text-decoration:underline;text-underline-offset:2px}',
    '.nc svg{display:block;flex:none}',
    // bell
    '.bell{position:relative;display:inline-flex;align-items:center;justify-content:center;width:40px;height:40px;border-radius:999px;color:var(--fg);transition:background .15s}',
    '.bell:hover{background:var(--hv)}',
    '.bell.floating{position:fixed;width:52px;height:52px;background:var(--bg);box-shadow:var(--sh);border:1px solid var(--bd)}',
    '.bell.floating.bottom-end{bottom:20px;inset-inline-end:20px}.bell.floating.bottom-start{bottom:20px;inset-inline-start:20px}',
    '.bell.floating.top-end{top:20px;inset-inline-end:20px}.bell.floating.top-start{top:20px;inset-inline-start:20px}',
    '.badge{position:absolute;top:2px;inset-inline-end:2px;min-width:18px;height:18px;padding:0 5px;border-radius:999px;background:var(--e);color:#fff;font-size:11px;font-weight:700;line-height:18px;text-align:center;box-shadow:0 0 0 2px var(--bg);font-variant-numeric:tabular-nums}',
    '[data-theme=dark] .badge{background:#e5484d}',
    '.badge[hidden]{display:none}',
    '.bell.ring svg{animation:ring .9s ease}',
    '@keyframes ring{0%,100%{transform:rotate(0)}15%{transform:rotate(14deg)}30%{transform:rotate(-12deg)}45%{transform:rotate(8deg)}60%{transform:rotate(-6deg)}75%{transform:rotate(3deg)}}',
    // panel
    '.panel{position:fixed;width:380px;max-width:calc(100vw - 16px);max-height:min(560px,calc(100vh - 96px));display:flex;flex-direction:column;background:var(--bg);border:1px solid var(--bd);border-radius:16px;box-shadow:var(--sh);overflow:hidden;opacity:0;transform:translateY(-6px) scale(.98);transition:opacity .16s,transform .16s;pointer-events:none}',
    '.panel.open{opacity:1;transform:none;pointer-events:auto}',
    '.panel[hidden]{display:none}',
    '.head{display:flex;align-items:center;gap:8px;padding:14px 16px 10px}',
    '.head h2{flex:1;font-size:16px;font-weight:700}',
    '.head .count{font-size:12px;color:var(--mu);font-weight:500}',
    '.iconbtn{display:inline-flex;align-items:center;justify-content:center;width:32px;height:32px;border-radius:8px;color:var(--mu)}',
    '.iconbtn:hover{background:var(--hv);color:var(--fg)}',
    '.iconbtn[disabled]{opacity:.35;pointer-events:none}',
    '.list{overflow-y:auto;overscroll-behavior:contain;padding:0 6px 6px}',
    '.empty{padding:40px 20px 48px;text-align:center;color:var(--mu)}',
    '.empty .ill{width:56px;height:56px;margin:0 auto 12px;border-radius:999px;display:flex;align-items:center;justify-content:center;background:var(--hv);color:var(--mu)}',
    '.item{position:relative;display:flex;gap:12px;padding:12px 10px;border-radius:12px;cursor:default;transition:background .12s}',
    '.item+.item{margin-top:2px}',
    '.item:hover{background:var(--hv)}',
    '.item .lv{width:34px;height:34px;border-radius:10px;display:flex;align-items:center;justify-content:center}',
    '.item .main{flex:1;min-width:0}',
    '.item .t{font-weight:600;overflow-wrap:anywhere}',
    '.item.unread .t::after{content:"";display:inline-block;width:8px;height:8px;border-radius:9px;background:var(--a);margin-inline-start:8px;vertical-align:middle}',
    '.item .meta{display:flex;align-items:center;gap:6px;margin-top:4px;font-size:12px;color:var(--mu)}',
    '.item .tools{position:absolute;top:8px;inset-inline-end:6px;display:flex;gap:2px;opacity:0;transition:opacity .12s}',
    '.item:hover .tools,.item:focus-within .tools{opacity:1}',
    '@media (hover:none){.item .tools{opacity:1}}',
    '.item .tools .iconbtn{width:28px;height:28px;background:var(--bg)}',
    '.item:not(.unread) .main{opacity:.86}',
    // shared content
    '.body{color:var(--mu);overflow-wrap:anywhere;margin-top:2px}',
    '.body p+p,.body p+ul,.body p+ol,.body ul+p,.body ol+p{margin-top:6px}',
    '.body ul,.body ol{padding-inline-start:20px}',
    '.body code{font-family:ui-monospace,SFMono-Regular,Menlo,Consolas,monospace;font-size:.9em;background:var(--hv);padding:1px 5px;border-radius:5px}',
    '.body strong{color:var(--fg);font-weight:600}',
    '.img{display:block;width:100%;max-height:180px;object-fit:cover;border-radius:10px;margin-top:8px;background:var(--hv)}',
    '.acts{display:flex;flex-wrap:wrap;gap:8px;margin-top:10px}',
    '.btn{display:inline-flex;align-items:center;justify-content:center;min-height:32px;padding:6px 12px;border-radius:9px;font-weight:600;font-size:13px;border:1px solid var(--bd);background:var(--bg);color:var(--fg);text-decoration:none!important;transition:filter .12s,background .12s}',
    '.btn:hover{background:var(--hv)}',
    '.btn.primary{background:var(--a);border-color:var(--a);color:#fff}',
    '.btn.primary:hover{filter:brightness(1.08);background:var(--a)}',
    '.foot{display:flex;flex-wrap:wrap;gap:6px;padding:8px 12px 12px;border-top:1px solid var(--bd)}',
    '.foot .btn{flex:1 1 auto;gap:6px}',
    '.has-url{cursor:pointer}',
    '.lv.info{background:var(--ib);color:var(--i)}.lv.success{background:var(--sb);color:var(--s)}.lv.warning{background:var(--wb);color:var(--w)}.lv.error{background:var(--eb);color:var(--e)}',
    // toasts
    '.toasts{position:fixed;display:flex;flex-direction:column;align-items:flex-end;gap:10px;max-width:calc(100vw - 24px);pointer-events:none}',
    '.toasts.top-end{top:16px;inset-inline-end:16px}.toasts.top-start{top:16px;inset-inline-start:16px;align-items:flex-start}',
    '.toasts.bottom-end{bottom:16px;inset-inline-end:16px;flex-direction:column-reverse}.toasts.bottom-start{bottom:16px;inset-inline-start:16px;flex-direction:column-reverse;align-items:flex-start}',
    '.toasts.top-center{top:16px;left:50%;transform:translateX(-50%);align-items:center}.toasts.bottom-center{bottom:16px;left:50%;transform:translateX(-50%);flex-direction:column-reverse;align-items:center}',
    '.toast{position:relative;display:flex;gap:12px;width:380px;max-width:100%;padding:14px;padding-inline-end:40px;background:var(--bg);border:1px solid var(--bd);border-radius:14px;box-shadow:var(--sh);pointer-events:auto;overflow:hidden;animation:tin .22s cubic-bezier(.2,.9,.3,1.2)}',
    '.toast.sz-small{width:300px;padding:10px;padding-inline-end:36px;gap:10px;font-size:13px}.toast.sz-small .lv{width:28px;height:28px}',
    '.toast.sz-large{width:460px;padding:18px;padding-inline-end:44px;font-size:15px}.toast.sz-large .t{font-size:16px}',
    '.toast.out{animation:tout .18s ease forwards}',
    '.toast .lv{width:34px;height:34px;border-radius:10px;display:flex;align-items:center;justify-content:center}',
    '.toast .main{flex:1;min-width:0}.toast .t{font-weight:600}',
    '.toast .x{position:absolute;top:8px;inset-inline-end:8px}',
    '.toast .bar{position:absolute;bottom:0;inset-inline-start:0;height:3px;width:100%;transform-origin:left;background:currentColor;opacity:.35}',
    '[dir=rtl] .toast .bar,.toast[dir=rtl] .bar{transform-origin:right}',
    '.toast.info .bar{color:var(--i)}.toast.success .bar{color:var(--s)}.toast.warning .bar{color:var(--w)}.toast.error .bar{color:var(--e)}',
    '@keyframes tin{from{opacity:0;transform:translateY(-8px) scale(.97)}}',
    '@keyframes tout{to{opacity:0;transform:scale(.96)}}',
    '@keyframes bar{from{transform:scaleX(1)}to{transform:scaleX(0)}}',
    // banners
    '.banners{position:fixed;top:0;left:0;right:0;display:flex;flex-direction:column}',
    '.banners.inline{position:static}',
    '.banners.bottom{top:auto;bottom:0;flex-direction:column-reverse}.banners.bottom .banner{border-bottom:0;border-top:1px solid var(--bd)}',
    '.banner.sz-small{min-height:36px;padding:5px 14px;font-size:13px}',
    '.banner.sz-large{min-height:64px;padding:16px 20px;font-size:16px}.banner.sz-large .t{font-size:17px}',
    '.banner{display:flex;align-items:center;gap:12px;padding:10px 16px;min-height:48px;border-bottom:1px solid var(--bd);animation:bin .25s ease}',
    '.banner .main{flex:1;min-width:0;display:flex;flex-wrap:wrap;align-items:baseline;column-gap:8px}',
    '.banner .t{font-weight:700}.banner .body{color:inherit;opacity:.9;margin:0}',
    '.banner .body p{display:inline}',
    '.banner .acts{margin:0;flex:none}',
    '.banner.info{background:var(--ib);color:var(--i)}.banner.success{background:var(--sb);color:var(--s)}.banner.warning{background:var(--wb);color:var(--w)}.banner.error{background:var(--eb);color:var(--e)}',
    '.banner .btn{background:transparent;border-color:currentColor;color:inherit}',
    '.banner .btn.primary{background:currentColor;border-color:currentColor}',
    '.banner .btn.primary span{color:var(--bg)}',
    '.banner .iconbtn{color:inherit;opacity:.8}.banner .iconbtn:hover{background:rgba(127,127,127,.15);color:inherit}',
    '@keyframes bin{from{opacity:0;transform:translateY(-100%)}}',
    '@media (max-width:640px){.banner{flex-wrap:wrap;align-items:flex-start}.banner .acts{width:100%;padding-inline-start:32px}}',
    // modal
    '.overlay{position:fixed;inset:0;display:flex;align-items:center;justify-content:center;padding:20px;background:rgba(10,10,14,.5);-webkit-backdrop-filter:blur(3px);backdrop-filter:blur(3px);animation:fade .2s ease}',
    '.overlay.pos-top{align-items:flex-start}.overlay.pos-bottom{align-items:flex-end}',
    '.modal{position:relative;width:100%;max-width:440px;max-height:calc(100vh - 40px);overflow:auto;background:var(--bg);border-radius:20px;box-shadow:var(--sh);animation:pop .24s cubic-bezier(.2,.9,.3,1.15)}',
    '.modal.sz-small{max-width:360px}.modal.sz-large{max-width:600px}',
    '.modal .hero{display:block;width:100%;max-height:220px;object-fit:cover;background:var(--hv)}',
    '.modal .inner{padding:24px}',
    '.modal .lv{width:44px;height:44px;border-radius:14px;display:flex;align-items:center;justify-content:center;margin-bottom:14px}',
    '.modal .t{font-size:19px;font-weight:700;line-height:1.35}',
    '.modal .body{margin-top:8px;font-size:15px}',
    '.modal .acts{margin-top:20px;flex-direction:row-reverse;justify-content:flex-start}',
    '.modal .btn{min-height:40px;padding:8px 18px;font-size:14px;border-radius:11px}',
    '.modal .x{position:absolute;top:12px;inset-inline-end:12px;background:var(--bg);box-shadow:0 0 0 1px var(--bd)}',
    '@media (max-width:480px){.overlay{align-items:flex-end;padding:0}.modal,.modal.sz-small,.modal.sz-large{max-width:none;border-radius:20px 20px 0 0;max-height:90vh}.modal .acts{flex-direction:column-reverse}.modal .btn{width:100%}.overlay.pos-top{align-items:flex-start}.overlay.pos-top .modal{border-radius:0 0 20px 20px}}',
    '@keyframes fade{from{opacity:0}}',
    '@keyframes pop{from{opacity:0;transform:translateY(12px) scale(.97)}}',
    // phones: inbox as bottom sheet
    '@media (max-width:520px){.panel:not(.static){left:0!important;right:0!important;bottom:0!important;top:auto!important;width:100%;max-width:none;max-height:85vh;border-radius:18px 18px 0 0;transform:translateY(16px)}.panel.open{transform:none}.toasts{inset-inline:12px!important;width:auto;transform:none!important;align-items:stretch!important}.toast{width:auto!important}}',
    // static rendering for previews
    '.static{position:relative!important;inset:auto!important;opacity:1!important;transform:none!important;pointer-events:auto!important;animation:none!important;max-width:100%}',
    '.overlay.static{min-height:340px;border-radius:12px}',
    '.banners.static .banner{border-radius:10px;border:1px solid var(--bd)}',
    '@media (prefers-reduced-motion:reduce){.nc *{animation:none!important;transition:none!important}}'
  ].join('\n');

  // ---------------------------------------------------------------------------
  // Helpers
  // ---------------------------------------------------------------------------

  function el(tag, attrs, children) {
    var e = doc.createElement(tag);
    if (attrs) {
      for (var k in attrs) {
        var v = attrs[k];
        if (v == null || v === false) continue;
        if (k === 'class') e.className = v;
        else if (k === 'text') e.textContent = v;
        else if (k === 'html') e.innerHTML = v;
        else if (k.slice(0, 2) === 'on') e.addEventListener(k.slice(2), v);
        else e.setAttribute(k, v === true ? '' : v);
      }
    }
    if (children) for (var i = 0; i < children.length; i++) if (children[i]) e.appendChild(children[i]);
    return e;
  }

  // Bodies arrive as HTML that the server built from escaped text. This
  // whitelist pass is defence in depth: only a few tags and safe links survive.
  var ALLOWED = { P: 1, BR: 1, STRONG: 1, EM: 1, DEL: 1, CODE: 1, A: 1, UL: 1, OL: 1, LI: 1 };
  function safeHref(u) {
    u = String(u || '').trim();
    if (/^[\/#?]/.test(u)) return /^\/\/|\\/.test(u) ? null : u; // //host and /\host lead off-site
    var m = /^([a-z][a-z0-9+.-]*):/i.exec(u);
    if (!m) return null;
    return /^(javascript|data|vbscript|file|blob|about)$/i.test(m[1]) ? null : u;
  }
  function sanitize(html) {
    var tpl = doc.createElement('template');
    tpl.innerHTML = html || '';
    var frag = doc.createDocumentFragment();
    (function walk(src, dst) {
      for (var n = src.firstChild; n; n = n.nextSibling) {
        if (n.nodeType === 3) { dst.appendChild(doc.createTextNode(n.nodeValue)); continue; }
        if (n.nodeType !== 1) continue;
        if (!ALLOWED[n.tagName]) { walk(n, dst); continue; }
        var c = doc.createElement(n.tagName.toLowerCase());
        if (n.tagName === 'A') {
          var href = safeHref(n.getAttribute('href'));
          if (href) {
            c.setAttribute('href', href);
            c.setAttribute('target', '_blank');
            c.setAttribute('rel', 'noopener noreferrer nofollow');
          }
        }
        walk(n, c);
        dst.appendChild(c);
      }
    })(tpl.content, frag);
    return frag;
  }

  function storage() {
    try { var s = global.localStorage; s.setItem('nc:t', '1'); s.removeItem('nc:t'); return s; } catch (e) { return null; }
  }
  function randomId() {
    var a = new Uint8Array(12);
    (global.crypto || global.msCrypto).getRandomValues(a);
    return Array.prototype.map.call(a, function (b) { return ('0' + b.toString(16)).slice(-2); }).join('');
  }
  function anonymousId(key) {
    var s = storage(), k = 'nc:anon:' + key, v = s && s.getItem(k);
    if (!v) { v = 'anon-' + randomId(); if (s) s.setItem(k, v); }
    return v;
  }
  function scriptServer() {
    try {
      var cs = doc && doc.currentScript;
      if (cs && cs.src) return new URL(cs.src).origin;
    } catch (e) { /* ignore */ }
    return '';
  }
  var DEFAULT_SERVER = scriptServer();

  function timeAgo(iso, locale) {
    var d = (new Date(iso).getTime() - Date.now()) / 1000;
    var units = [['year', 31536000], ['month', 2592000], ['week', 604800], ['day', 86400], ['hour', 3600], ['minute', 60]];
    try {
      var rtf = new Intl.RelativeTimeFormat(locale || undefined, { numeric: 'auto', style: 'short' });
      for (var i = 0; i < units.length; i++) {
        if (Math.abs(d) >= units[i][1]) return rtf.format(Math.round(d / units[i][1]), units[i][0]);
      }
      return rtf.format(0, 'second');
    } catch (e) {
      return new Date(iso).toLocaleString();
    }
  }

  function fmtNum(n, locale) {
    try { return new Intl.NumberFormat(locale || undefined).format(n); } catch (e) { return String(n); }
  }

  function prefersDark() {
    return !!(global.matchMedia && global.matchMedia('(prefers-color-scheme: dark)').matches);
  }

  function attachShadow(host) {
    var root = host.attachShadow ? host.attachShadow({ mode: 'open' }) : host;
    var adopted = false;
    try {
      if (root.adoptedStyleSheets !== undefined && global.CSSStyleSheet) {
        var sheet = new CSSStyleSheet();
        sheet.replaceSync(CSS);
        root.adoptedStyleSheets = [sheet];
        adopted = true;
      }
    } catch (e) { /* fall back to a style element */ }
    if (!adopted) root.appendChild(el('style', { text: CSS }));
    return root;
  }

  // ---------------------------------------------------------------------------
  // Client: data, sync and events (usable without UI)
  // ---------------------------------------------------------------------------

  function Client(opts) {
    if (!opts || !opts.key) throw new Error('NotifyCenter: the "key" option (app public key) is required');
    this.server = String(opts.server || DEFAULT_SERVER || '').replace(/\/+$/, '');
    if (!this.server) throw new Error('NotifyCenter: set the "server" option');
    this.key = opts.key;
    this.user = opts.user ? String(opts.user) : anonymousId(opts.key);
    this.userHash = opts.user && opts.userHash ? String(opts.userHash) : '';
    this.serviceWorker = opts.serviceWorker || '';
    this.locale = opts.locale || (doc && doc.documentElement.lang) || (global.navigator && navigator.language) || 'en';
    this.platform = opts.platform || 'web';
    this.version = opts.version || '';
    this.tags = opts.tags || [];
    this.realtime = opts.realtime !== false;
    this.items = [];
    this.unread = 0;
    this.loaded = false;
    this._etag = '';
    this._known = {};
    this._queue = [];
    this._handlers = {};
    this._pollAfter = 60;
    this._timer = null;
    this._flushTimer = null;
    this._es = null;
    this._stopped = true;
    this._fetching = null;
    var self = this;
    this._onVisible = function () { if (doc.visibilityState === 'visible') self.refresh(); };
    this._onOnline = function () { self.refresh(); self._connect(); };
    this._onHide = function () { self._flush(true); self._sendStats(true); };
    // Site statistics: on when the app has them on (the inbox says so),
    // unless the page turns them off or the visitor asks not to be tracked.
    this._stats = {
      on: null, queue: [], timer: null, last: '',
      allowed: opts.analytics !== false && !(opts.respectDNT !== false && doNotTrack()),
      anonymous: opts.trackAnonymous === true, hash: opts.hashRoutes === true
    };
    this._onRoute = function () { self._autoPageview(); };
  }

  function doNotTrack() {
    var n = global.navigator || {};
    return n.doNotTrack === '1' || global.doNotTrack === '1' || n.globalPrivacyControl === true;
  }

  // Single-page apps change the address with the History API; announce it.
  var historyPatched = false;
  function patchHistory() {
    if (historyPatched || !global.history || !global.dispatchEvent) return;
    historyPatched = true;
    ['pushState', 'replaceState'].forEach(function (m) {
      var orig = history[m];
      if (typeof orig !== 'function') return;
      history[m] = function () {
        var r = orig.apply(this, arguments);
        try { global.dispatchEvent(new Event('nc:route')); } catch (e) { /* old browsers */ }
        return r;
      };
    });
  }

  Client.prototype.on = function (ev, fn) { (this._handlers[ev] = this._handlers[ev] || []).push(fn); return this; };
  Client.prototype.off = function (ev, fn) {
    var l = this._handlers[ev];
    if (l) this._handlers[ev] = l.filter(function (f) { return f !== fn; });
    return this;
  };
  Client.prototype._emit = function (ev, data) {
    var l = (this._handlers[ev] || []).slice();
    for (var i = 0; i < l.length; i++) {
      try { l[i](data); } catch (e) { if (global.console) console.error('NotifyCenter handler error', e); }
    }
  };

  Client.prototype._url = function (path, params) {
    var q = ['key=' + encodeURIComponent(this.key)];
    if (params) for (var k in params) if (params[k] !== '' && params[k] != null) q.push(k + '=' + encodeURIComponent(params[k]));
    return this.server + path + '?' + q.join('&');
  };
  Client.prototype._context = function () {
    return { user: this.user, userHash: this.userHash, platform: this.platform, locale: this.locale, version: this.version, tags: this.tags.join(',') };
  };

  Client.prototype.start = function () {
    if (!this._stopped) return this;
    this._stopped = false;
    doc.addEventListener('visibilitychange', this._onVisible);
    global.addEventListener('online', this._onOnline);
    global.addEventListener('pagehide', this._onHide);
    this.refresh();
    this._connect();
    this._syncPush();
    return this;
  };

  Client.prototype.stop = function () {
    this._stopped = true;
    clearTimeout(this._timer);
    this._flush(true);
    if (this._es) { this._es.close(); this._es = null; }
    doc.removeEventListener('visibilitychange', this._onVisible);
    global.removeEventListener('online', this._onOnline);
    global.removeEventListener('pagehide', this._onHide);
    this._sendStats(true);
    global.removeEventListener('nc:route', this._onRoute);
    global.removeEventListener('popstate', this._onRoute);
    global.removeEventListener('hashchange', this._onRoute);
  };

  // ---- Site statistics ----

  Client.prototype._statsReady = function (on) {
    var st = this._stats;
    on = !!on && st.allowed;
    if (st.on === on) return;
    st.on = on;
    if (!on) { st.queue = []; return; }
    patchHistory();
    global.addEventListener('nc:route', this._onRoute);
    global.addEventListener('popstate', this._onRoute);
    if (st.hash) global.addEventListener('hashchange', this._onRoute);
    this._autoPageview(doc.referrer);
    this._sendStats();
  };

  Client.prototype._pageKey = function () {
    var l = global.location;
    return l.pathname + l.search + (this._stats.hash ? l.hash : '');
  };

  Client.prototype._autoPageview = function (referrer) {
    var key = this._pageKey(), st = this._stats;
    if (key === st.last) return;
    var prev = st.lastURL;
    st.last = key;
    st.lastURL = global.location.href;
    var l = global.location;
    var url = this._stats.hash && /^#\//.test(l.hash) ? l.origin + l.hash.slice(1) : l.href;
    this._stat({ type: 'pageview', url: url, referrer: referrer != null ? referrer : prev });
  };

  /** Record a page view by hand, for example of a screen without its own address. */
  Client.prototype.pageview = function (url) {
    this._stat({ type: 'pageview', url: url ? new URL(url, global.location.href).href : global.location.href });
  };

  /** Record an event, such as "signup" or "purchase", with optional props and a value. */
  Client.prototype.event = function (name, props, value) {
    var ev = { type: 'event', name: String(name || '').slice(0, 80), url: global.location ? global.location.href : '' };
    if (props && typeof props === 'object') ev.props = props;
    if (typeof value === 'number' && isFinite(value)) ev.value = value;
    this._stat(ev);
  };

  Client.prototype._stat = function (ev) {
    var st = this._stats, self = this;
    if (st.on === false || !st.allowed) return;
    if (st.queue.length >= 200) st.queue.shift();
    st.queue.push(ev);
    if (st.on && !st.timer) st.timer = setTimeout(function () { self._sendStats(); }, 1500);
  };

  Client.prototype._sendStats = function (beacon) {
    var st = this._stats, self = this;
    clearTimeout(st.timer);
    st.timer = null;
    if (!st.on || !st.queue.length) return;
    while (st.queue.length) {
      var events = st.queue.splice(0, 50);
      fetch(this._url('/v1/collect'), {
        method: 'POST', keepalive: !!beacon, credentials: 'omit',
        headers: { 'Content-Type': 'text/plain' },
        body: JSON.stringify({ user: this.user, userHash: this.userHash || undefined, anonymous: st.anonymous || undefined, events: events })
      }).catch(function (err) { self._emit('error', err); });
    }
  };

  Client.prototype._schedule = function () {
    var self = this;
    clearTimeout(this._timer);
    if (this._stopped) return;
    // With a live stream a slow safety poll is enough.
    var secs = this._es && this._es.readyState === 1 ? Math.max(300, this._pollAfter) : this._pollAfter;
    this._timer = setTimeout(function () {
      if (doc.visibilityState === 'hidden') { self._schedule(); return; }
      self.refresh();
    }, secs * 1000);
  };

  Client.prototype.refresh = function () {
    var self = this;
    if (this._fetching) { this._again = true; return this._fetching; }
    var c = this._context();
    var headers = { 'X-App-Key': this.key };
    if (this._etag) headers['If-None-Match'] = this._etag;
    var url = this.server + '/v1/inbox?' + ['user', 'userHash', 'platform', 'locale', 'version', 'tags']
      .filter(function (k) { return c[k]; })
      .map(function (k) { return k + '=' + encodeURIComponent(c[k]); }).join('&');
    this._fetching = fetch(url, { headers: headers, cache: 'no-store', credentials: 'omit' })
      .then(function (res) {
        if (res.status === 304) return null;
        if (!res.ok) {
          return res.json().catch(function () { return {}; }).then(function (b) {
            var err = new Error((b.error && b.error.message) || ('HTTP ' + res.status));
            err.status = res.status;
            throw err;
          });
        }
        self._etag = res.headers.get('ETag') || '';
        return res.json();
      })
      .then(function (data) {
        if (data) self._apply(data);
      })
      .catch(function (err) { self._emit('error', err); })
      .then(function () {
        self._fetching = null;
        if (self._again) { self._again = false; self.refresh(); return; }
        self._schedule();
      });
    return this._fetching;
  };

  Client.prototype._apply = function (data) {
    var first = !this.loaded;
    this._pollAfter = Math.max(5, data.pollAfter || 60);
    var fresh = [];
    var known = this._known;
    (data.items || []).forEach(function (it) {
      if (!known[it.id]) { known[it.id] = 1; if (!first) fresh.push(it); }
    });
    this.items = data.items || [];
    this.loaded = true;
    this._statsReady(data.analytics);
    this._recount();
    this._emit('change', { items: this.items, unread: this.unread, initial: first });
    for (var i = 0; i < fresh.length; i++) this._emit('notification', fresh[i]);
  };

  Client.prototype._recount = function () {
    this.unread = this.items.filter(function (i) { return i.inbox && !i.state.read && !i.state.dismissed; }).length;
  };

  Client.prototype._connect = function () {
    var self = this;
    if (!this.realtime || this._stopped || typeof global.EventSource !== 'function') return;
    if (this._es && this._es.readyState !== 2) return;
    var es = new EventSource(this._url('/v1/stream', { user: this.user, userHash: this.userHash }));
    this._es = es;
    var again = function () { self.refresh(); };
    es.addEventListener('ready', function () { self._schedule(); });
    es.addEventListener('changed', again);
    es.addEventListener('state', again);
    es.onerror = function () {
      // The browser retries by itself; fall back to normal polling meanwhile.
      if (es.readyState === 2) { self._es = null; setTimeout(function () { self._connect(); }, 30000); }
      self._schedule();
    };
  };

  Client.prototype.find = function (id) {
    for (var i = 0; i < this.items.length; i++) if (this.items[i].id === id) return this.items[i];
    return null;
  };

  // track records an event locally right away and sends events in batches.
  Client.prototype.track = function (id, type) {
    var it = this.find(id);
    if (it) {
      var s = it.state, before = JSON.stringify(s);
      if (type === 'seen') s.seen = true;
      if (type === 'read') { s.seen = s.read = true; }
      if (type === 'click') { s.seen = s.read = s.clicked = true; }
      if (type === 'dismiss') { s.seen = s.dismissed = true; }
      if (type === 'unread') s.read = false;
      if (JSON.stringify(s) === before) return;
      if (type === 'dismiss') this.items = this.items.filter(function (x) { return x !== it; });
      this._recount();
      this._emit('change', { items: this.items, unread: this.unread });
    }
    this._queue.push({ id: id, type: type });
    var self = this;
    clearTimeout(this._flushTimer);
    this._flushTimer = setTimeout(function () { self._flush(); }, 600);
  };

  Client.prototype._flush = function (beacon) {
    clearTimeout(this._flushTimer);
    if (!this._queue.length) return;
    var events = this._queue.splice(0, 100);
    var body = JSON.stringify({ user: this.user, userHash: this.userHash || undefined, events: events });
    var self = this;
    fetch(this._url('/v1/inbox/events'), {
      method: 'POST', body: body, keepalive: !!beacon, credentials: 'omit',
      headers: { 'Content-Type': 'text/plain' } // a simple request: no CORS preflight
    }).catch(function (err) { self._emit('error', err); });
    if (this._queue.length) this._flush(beacon);
  };

  Client.prototype.markRead = function (id) { this.track(id, 'read'); };
  Client.prototype.markUnread = function (id) { this.track(id, 'unread'); };
  Client.prototype.dismiss = function (id) { this.track(id, 'dismiss'); };
  Client.prototype.markSeen = function (id) { this.track(id, 'seen'); };
  Client.prototype.markAllRead = function () {
    var self = this;
    this.items.forEach(function (i) { if (i.inbox && !i.state.read) { i.state.read = i.state.seen = true; } });
    this._recount();
    this._emit('change', { items: this.items, unread: this.unread });
    var c = this._context();
    return fetch(this._url('/v1/inbox/read-all'), {
      method: 'POST', credentials: 'omit', headers: { 'Content-Type': 'text/plain' },
      body: JSON.stringify({ user: c.user, userHash: c.userHash || undefined, platform: c.platform, locale: c.locale, version: c.version, tags: this.tags })
    }).catch(function (err) { self._emit('error', err); });
  };

  Client.prototype.setUser = function (user, userHash) {
    this._flush();
    this.user = user ? String(user) : anonymousId(this.key);
    this.userHash = user && userHash ? String(userHash) : '';
    this._reset();
    this._syncPush();
  };
  /**
   * Tells the server about the user: {name: 'Sara', plan: 'pro'}. Notifications can use
   * these in {{name}} placeholders and segments can filter by them; null removes one.
   * Resolves to all properties of the user.
   */
  Client.prototype.identify = function (props) {
    var self = this;
    return this._post('/v1/identify', { user: this.user, userHash: this.userHash || undefined, props: props || {} })
      .then(function (res) {
        // Placeholders may read differently now.
        self._etag = '';
        if (!self._stopped) self.refresh();
        return res.props || {};
      });
  };
  Client.prototype.setLocale = function (locale) { this.locale = locale; this._reset(); };
  Client.prototype.setTags = function (tags) { this.tags = tags || []; this._reset(); };
  Client.prototype.setVersion = function (v) { this.version = v || ''; this._reset(); };
  Client.prototype._reset = function () {
    this._etag = '';
    this._known = {};
    this.loaded = false;
    if (this._es) { this._es.close(); this._es = null; }
    if (!this._stopped) { this.refresh(); this._connect(); }
  };

  // ---------------------------------------------------------------------------
  // Push: Web Push in this browser and Telegram
  // ---------------------------------------------------------------------------

  Client.prototype._post = function (path, body) {
    // text/plain keeps it a simple request, without a CORS preflight.
    return fetch(this._url(path), {
      method: 'POST', credentials: 'omit', headers: { 'Content-Type': 'text/plain' }, body: JSON.stringify(body)
    }).then(function (res) {
      return res.json().catch(function () { return {}; }).then(function (b) {
        if (!res.ok) {
          var err = new Error((b.error && b.error.message) || ('HTTP ' + res.status));
          err.status = res.status;
          err.code = b.error && b.error.code;
          err.retryAfter = Number(res.headers.get('Retry-After')) || 0;
          throw err;
        }
        return b;
      });
    });
  };

  /** What this server offers: {webPush:{enabled, publicKey}, fcm:{enabled}, telegram:{enabled, bot}}. */
  Client.prototype.pushConfig = function () {
    var self = this;
    if (!this._pushConfig) {
      this._pushConfig = fetch(this._url('/v1/push/config'), { credentials: 'omit', cache: 'no-store' })
        .then(function (res) { if (!res.ok) throw new Error('HTTP ' + res.status); return res.json(); })
        .catch(function (err) { self._pushConfig = null; throw err; });
    }
    return this._pushConfig;
  };

  function pushSupported() {
    return !!(global.isSecureContext && global.navigator && navigator.serviceWorker && global.PushManager && global.Notification);
  }

  function b64urlBytes(str) {
    var raw = atob(str.replace(/-/g, '+').replace(/_/g, '/') + '==='.slice((str.length + 3) % 4));
    var out = new Uint8Array(raw.length);
    for (var i = 0; i < raw.length; i++) out[i] = raw.charCodeAt(i);
    return out;
  }

  // Waits until the registration has an active worker; pushManager needs one.
  function activeRegistration(reg) {
    if (reg.active) return Promise.resolve(reg);
    return new Promise(function (resolve, reject) {
      var w = reg.installing || reg.waiting;
      if (!w) { reject(new Error('NotifyCenter: the service worker did not install')); return; }
      w.addEventListener('statechange', function () {
        if (w.state === 'activated') resolve(reg);
        if (w.state === 'redundant') reject(new Error('NotifyCenter: the service worker failed to install'));
      });
    });
  }

  Client.prototype._registration = function (register) {
    var sw = this.serviceWorker;
    if (!sw || !pushSupported()) return Promise.resolve(null);
    var scope = new URL(sw, global.location.href).href.replace(/[^/]*$/, '');
    return (register ? navigator.serviceWorker.register(sw) : navigator.serviceWorker.getRegistration(scope))
      .then(function (reg) { return reg ? activeRegistration(reg) : null; });
  };

  /**
   * Web Push state of this browser: "unsupported" (no service worker set, or
   * the browser cannot), "denied" (blocked by the user), "on" or "off".
   */
  Client.prototype.pushState = function () {
    if (!this.serviceWorker || !pushSupported()) return Promise.resolve('unsupported');
    if (Notification.permission === 'denied') return Promise.resolve('denied');
    return this._registration(false)
      .then(function (reg) { return reg ? reg.pushManager.getSubscription() : null; })
      .then(function (sub) { return sub && Notification.permission === 'granted' ? 'on' : 'off'; })
      .catch(function () { return 'off'; });
  };

  // A class on one Wi-Fi shares an address and its registration limit, so
  // a 429 is tried again after Retry-After (plus a little, to spread them
  // out), up to three times.
  Client.prototype._sendSubscription = function (sub, tries) {
    var self = this, c = this._context();
    tries = tries || 0;
    return this._post('/v1/push/subscriptions', {
      user: c.user, userHash: c.userHash || undefined, type: 'webpush', subscription: sub.toJSON(),
      platform: c.platform, locale: c.locale, version: c.version, tags: this.tags
    }).catch(function (err) {
      if (err.status !== 429 || tries >= 3) throw err;
      var wait = Math.min(60, Math.max(1, err.retryAfter || 5)) * 1000 + Math.random() * 3000;
      return new Promise(function (resolve) { setTimeout(resolve, wait); }).then(function () { return self._sendSubscription(sub, tries + 1); });
    });
  };

  /**
   * Asks for permission and subscribes this browser to push notifications.
   * Call it from a click: browsers only ask for permission after a user
   * gesture. Resolves to true when push is on.
   */
  Client.prototype.subscribePush = function () {
    var self = this;
    if (!this.serviceWorker) return Promise.reject(new Error('NotifyCenter: set the serviceWorker option to use push'));
    if (!pushSupported()) return Promise.reject(new Error('NotifyCenter: this browser cannot receive push notifications'));
    // Ask first, while the click still counts as a user gesture.
    return Promise.resolve(Notification.requestPermission()).then(function (permission) {
      if (permission !== 'granted') return false;
      return Promise.all([self.pushConfig(), self._registration(true)]).then(function (r) {
        var config = r[0], reg = r[1];
        if (!config.webPush || !config.webPush.enabled) throw new Error('NotifyCenter: Web Push is off on the server');
        var key = b64urlBytes(config.webPush.publicKey);
        return reg.pushManager.getSubscription().then(function (sub) {
          if (sub && sub.options && sub.options.applicationServerKey) {
            var cur = new Uint8Array(sub.options.applicationServerKey), same = cur.length === key.length;
            for (var i = 0; same && i < cur.length; i++) same = cur[i] === key[i];
            if (!same) return sub.unsubscribe().then(function () { return null; });
          }
          return sub;
        }).then(function (sub) {
          return sub || reg.pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: key });
        });
      }).then(function (sub) {
        return self._sendSubscription(sub);
      }).then(function () {
        self._remember();
        self._emit('push', { state: 'on' });
        return true;
      });
    });
  };

  /** Stops push notifications in this browser. */
  Client.prototype.unsubscribePush = function () {
    var self = this;
    return this._registration(false)
      .then(function (reg) { return reg ? reg.pushManager.getSubscription() : null; })
      .then(function (sub) {
        if (!sub) return;
        return self._post('/v1/push/unsubscribe', { type: 'webpush', endpoint: sub.endpoint })
          .catch(function () { /* the server removes it on the next send anyway */ })
          .then(function () { return sub.unsubscribe(); });
      })
      .then(function () {
        var s = storage();
        if (s) s.removeItem('nc:push:' + self.key);
        self._emit('push', { state: 'off' });
      });
  };

  Client.prototype._pushSig = function () {
    return [this.user, this.locale, this.version, this.tags.join(','), new Date().toISOString().slice(0, 10)].join('|');
  };
  Client.prototype._remember = function () {
    var s = storage();
    if (s) s.setItem('nc:push:' + this.key, this._pushSig());
  };

  // _syncPush tells the server about an existing subscription again when the
  // user, language or version changed, and once a day, so a subscription the
  // browser renewed on its own is picked up.
  Client.prototype._syncPush = function () {
    var self = this, s = storage();
    if (!this.serviceWorker || !pushSupported() || Notification.permission !== 'granted') return;
    if (s && s.getItem('nc:push:' + this.key) === this._pushSig()) return;
    this._registration(false)
      .then(function (reg) { return reg ? reg.pushManager.getSubscription() : null; })
      .then(function (sub) { if (sub) return self._sendSubscription(sub).then(function () { self._remember(); }); })
      .catch(function (err) { self._emit('error', err); });
  };

  /**
   * A one-time link that connects the user's Telegram account; it is valid
   * for a few minutes. Resolves to {url, bot, expiresAt}.
   */
  Client.prototype.telegramLink = function () {
    var c = this._context();
    return this._post('/v1/push/telegram/link', { user: c.user, userHash: c.userHash || undefined, locale: c.locale });
  };

  /** Opens Telegram to connect the user. Call it from a click. */
  Client.prototype.openTelegram = function () {
    var self = this;
    // Open the window now, while the click allows pop-ups, and point it at
    // the link once it arrives.
    var win = global.open('', '_blank');
    return this.telegramLink().then(function (link) {
      if (win && !win.closed) win.location.href = link.url; else global.location.href = link.url;
      return link;
    }, function (err) {
      if (win) win.close();
      self._emit('error', err);
      throw err;
    });
  };

  // ---------------------------------------------------------------------------
  // Rendering of single notifications (shared by the widget and previews)
  // ---------------------------------------------------------------------------

  function actionButtons(item, onAction, cls) {
    if (!item.actions || !item.actions.length) return null;
    var wrap = el('div', { class: 'acts' });
    item.actions.forEach(function (a, i) {
      var b = el('button', { type: 'button', class: 'btn' + (i === 0 ? ' primary' : '') + (cls ? ' ' + cls : '') }, [el('span', { text: a.label })]);
      b.addEventListener('click', function (ev) { ev.stopPropagation(); onAction(a, item); });
      wrap.appendChild(b);
    });
    return wrap;
  }

  function levelIcon(item, size) {
    return el('div', { class: 'lv ' + item.level, html: icon(item.level, size || 18) });
  }

  function bodyNode(item) {
    if (!item.html) return null;
    var b = el('div', { class: 'body' });
    b.appendChild(sanitize(item.html));
    return b;
  }

  function imageNode(item, cls) {
    if (!item.imageUrl || !/^https?:\/\//i.test(item.imageUrl)) return null;
    return el('img', { class: cls || 'img', src: item.imageUrl, alt: '', loading: 'lazy', referrerpolicy: 'no-referrer' });
  }

  // appearanceOf returns the item's display settings, or an empty object.
  function appearanceOf(item) { return (item && item.appearance) || {}; }
  function sizeClass(item) {
    var s = appearanceOf(item).size;
    return s === 'small' || s === 'large' ? ' sz-' + s : '';
  }

  function renderToast(item, t, onAction, onClose) {
    var x = el('button', { type: 'button', class: 'iconbtn x', 'aria-label': t.close, html: icon('x', 16) });
    x.addEventListener('click', onClose);
    return el('div', { class: 'toast ' + item.level + sizeClass(item), dir: item.dir, role: item.level === 'error' ? 'alert' : 'status' }, [
      levelIcon(item),
      el('div', { class: 'main' }, [el('div', { class: 't', text: item.title }), bodyNode(item), actionButtons(item, onAction)]),
      x
    ]);
  }

  function renderBanner(item, t, onAction, onClose) {
    var close = null;
    if (item.dismissible) {
      close = el('button', { type: 'button', class: 'iconbtn', 'aria-label': t.dismiss, html: icon('x', 18) });
      close.addEventListener('click', onClose);
    }
    return el('div', { class: 'banner ' + item.level + sizeClass(item), dir: item.dir, role: 'region', 'aria-label': item.title }, [
      el('div', { html: icon(item.level, 20) }),
      el('div', { class: 'main' }, [el('span', { class: 't', text: item.title }), bodyNode(item)]),
      actionButtons(item, onAction),
      close
    ]);
  }

  function renderModal(item, t, onAction, onClose) {
    var hero = imageNode(item, 'hero');
    var close = null;
    if (item.dismissible) {
      close = el('button', { type: 'button', class: 'iconbtn x', 'aria-label': t.close, html: icon('x', 18) });
      close.addEventListener('click', onClose);
    }
    var titleId = 'nc-t-' + item.id;
    var modal = el('div', { class: 'modal' + sizeClass(item), dir: item.dir, role: 'dialog', 'aria-modal': 'true', 'aria-labelledby': titleId }, [
      hero,
      el('div', { class: 'inner' }, [
        hero ? null : levelIcon(item, 22),
        el('h2', { class: 't', id: titleId, text: item.title }),
        bodyNode(item),
        actionButtons(item, onAction)
      ]),
      close
    ]);
    return modal;
  }

  function renderItem(item, t, locale, handlers) {
    var tools = el('div', { class: 'tools' });
    var toggle = el('button', {
      type: 'button', class: 'iconbtn', title: item.state.read ? t.markUnread : t.markRead,
      'aria-label': item.state.read ? t.markUnread : t.markRead, html: icon(item.state.read ? 'dot' : 'checks', 16)
    });
    toggle.addEventListener('click', function (e) { e.stopPropagation(); handlers.toggle(item); });
    tools.appendChild(toggle);
    if (item.dismissible) {
      var x = el('button', { type: 'button', class: 'iconbtn', title: t.dismiss, 'aria-label': t.dismiss, html: icon('x', 16) });
      x.addEventListener('click', function (e) { e.stopPropagation(); handlers.dismiss(item); });
      tools.appendChild(x);
    }
    var row = el('div', { class: 'item' + (item.state.read ? '' : ' unread') + (item.url ? ' has-url' : ''), dir: item.dir, role: 'listitem', tabindex: '0' }, [
      levelIcon(item),
      el('div', { class: 'main' }, [
        el('div', { class: 't', text: item.title }),
        bodyNode(item),
        imageNode(item),
        actionButtons(item, handlers.action),
        el('div', { class: 'meta' }, [el('time', { datetime: item.createdAt, dir: 'auto', text: timeAgo(item.createdAt, locale) })])
      ]),
      tools
    ]);
    row.addEventListener('click', function () { handlers.open(item); });
    row.addEventListener('keydown', function (e) { if (e.key === 'Enter' && e.target === row) handlers.open(item); });
    return row;
  }

  // ---------------------------------------------------------------------------
  // Widget: bell, inbox panel and popups
  // ---------------------------------------------------------------------------

  function Widget(client, opts) {
    this.c = client;
    this.o = opts;
    this.t = uiStrings(opts.uiLocale || client.locale, opts.strings);
    this.uiDir = RTL[baseLang(opts.uiLocale || client.locale)] ? 'rtl' : 'ltr';
    this.isOpen = false;
    this.shownToasts = {};
    this.closedPopups = {};
    this.readyAt = {};     // id -> time a delayed popup may appear
    this.timedShown = {};  // banners and modals with a duration, shown on this page
    this.toastHosts = {};
    this.toastCount = 0;
    this.modalItem = null;
    this._lastFocus = null;
    this._build();
    var self = this;
    this._onChange = function (s) { self.render(s); };
    this._onNew = function () { if (self.bellBtn && !self.isOpen) { self.bellBtn.classList.remove('ring'); void self.bellBtn.offsetWidth; self.bellBtn.classList.add('ring'); } };
    client.on('change', this._onChange);
    client.on('notification', this._onNew);
  }

  Widget.prototype._theme = function () {
    var th = this.o.theme || 'auto';
    return th === 'auto' ? (prefersDark() ? 'dark' : 'light') : th;
  };

  Widget.prototype._root = function (host) {
    var root = attachShadow(host);
    var wrap = el('div', { class: 'nc', dir: this.uiDir, 'data-theme': this._theme() });
    if (this.o.accent) wrap.style.setProperty('--a', this.o.accent);
    if (this.o.font) wrap.style.setProperty('--nc-font', this.o.font);
    root.appendChild(wrap);
    this.wraps.push(wrap);
    return wrap;
  };

  Widget.prototype._build = function () {
    var self = this, o = this.o, t = this.t;
    this.wraps = [];
    this.host = el('div', { 'data-notifycenter': '' });
    this.host.style.setProperty('position', 'relative');
    this.host.style.setProperty('z-index', String(o.zIndex || 2147483000));
    doc.body.appendChild(this.host);
    var w = this._root(this.host);

    // Banners: overlay at the top of the page, or inside bannerContainer.
    var bannerHost = o.bannerContainer ? (typeof o.bannerContainer === 'string' ? doc.querySelector(o.bannerContainer) : o.bannerContainer) : null;
    if (bannerHost) {
      var bh = el('div');
      bannerHost.appendChild(bh);
      this.bannerHost = bh;
      this.banners = el('div', { class: 'banners inline' });
      this._root(bh).appendChild(this.banners);
    } else {
      this.banners = el('div', { class: 'banners' });
      this.bannersBottom = el('div', { class: 'banners bottom' });
      w.appendChild(this.banners);
      w.appendChild(this.bannersBottom);
    }
    this.toastLayer = el('div');
    this.modalLayer = el('div');
    w.appendChild(this.toastLayer);
    w.appendChild(this.modalLayer);

    // Bell and panel.
    if (o.bell !== false) {
      var mount = o.bell === true || o.bell == null ? null : (typeof o.bell === 'string' ? doc.querySelector(o.bell) : o.bell);
      this.bellBtn = el('button', { type: 'button', class: 'bell' + (mount ? '' : ' floating ' + (o.bellPosition || 'bottom-end')), 'aria-label': t.open, 'aria-haspopup': 'dialog', 'aria-expanded': 'false', html: icon('bell', mount ? 22 : 24) });
      this.badge = el('span', { class: 'badge', hidden: true });
      this.bellBtn.appendChild(this.badge);
      this.bellBtn.addEventListener('click', function () { self.toggle(); });
      if (mount) {
        var bellHost = el('span');
        bellHost.style.setProperty('display', 'inline-block');
        mount.appendChild(bellHost);
        this.bellHost = bellHost;
        this._root(bellHost).appendChild(this.bellBtn);
      } else {
        w.appendChild(this.bellBtn);
      }
    }
    this.markAllBtn = el('button', { type: 'button', class: 'iconbtn', title: t.markAll, 'aria-label': t.markAll, html: icon('checks', 18) });
    this.markAllBtn.addEventListener('click', function () { self.c.markAllRead(); });
    var closeBtn = el('button', { type: 'button', class: 'iconbtn', title: t.close, 'aria-label': t.close, html: icon('x', 18) });
    closeBtn.addEventListener('click', function () { self.close(); });
    this.countEl = el('span', { class: 'count' });
    this.list = el('div', { class: 'list', role: 'list' });
    this.pushBtn = el('button', { type: 'button', class: 'btn', hidden: true, html: icon('ring', 16) }, [el('span', { text: t.pushOn })]);
    this.pushBtn.addEventListener('click', function () {
      self.pushBtn.disabled = true;
      self.c.subscribePush().catch(function (err) { self.c._emit('error', err); }).then(function () { self.pushBtn.disabled = false; self._updateFoot(); });
    });
    this.tgBtn = el('button', { type: 'button', class: 'btn', hidden: true, html: icon('send', 16) }, [el('span', { text: t.telegram })]);
    this.tgBtn.addEventListener('click', function () { self.c.openTelegram().catch(function () { /* reported as an error event */ }); });
    this.foot = el('div', { class: 'foot', hidden: true }, [this.pushBtn, this.tgBtn]);
    this.panel = el('div', { class: 'panel', role: 'dialog', 'aria-label': t.title, hidden: true }, [
      el('div', { class: 'head' }, [el('h2', { text: t.title }), this.countEl, this.markAllBtn, closeBtn]),
      this.list,
      this.foot
    ]);
    w.appendChild(this.panel);

    this._onKey = function (e) {
      if (e.key !== 'Escape') return;
      if (self.modalItem && self.modalItem.dismissible) self._closeModal(self.modalItem, true);
      else if (self.isOpen) self.close();
    };
    this._onDocClick = function (e) {
      if (!self.isOpen) return;
      var path = e.composedPath ? e.composedPath() : [];
      if (path.indexOf(self.panel) >= 0 || (self.bellBtn && path.indexOf(self.bellBtn) >= 0)) return;
      self.close();
    };
    this._onResize = function () { if (self.isOpen) self._position(); };
    this._mq = global.matchMedia ? global.matchMedia('(prefers-color-scheme: dark)') : null;
    this._onScheme = function () { self.wraps.forEach(function (x) { x.setAttribute('data-theme', self._theme()); }); };
    doc.addEventListener('keydown', this._onKey);
    doc.addEventListener('click', this._onDocClick, true);
    global.addEventListener('resize', this._onResize);
    if (this._mq && this._mq.addEventListener) this._mq.addEventListener('change', this._onScheme);
  };

  Widget.prototype._position = function () {
    var p = this.panel, gap = 10;
    p.style.top = p.style.bottom = p.style.left = p.style.right = '';
    if (global.innerWidth <= 520) return; // bottom sheet via CSS
    var r = this.bellBtn ? this.bellBtn.getBoundingClientRect() : { top: 16, bottom: 16, left: global.innerWidth - 16, right: global.innerWidth - 16 };
    var below = r.top < global.innerHeight / 2;
    if (below) p.style.top = (r.bottom + gap) + 'px'; else p.style.bottom = (global.innerHeight - r.top + gap) + 'px';
    var alignEnd = this.uiDir === 'rtl' ? r.left < global.innerWidth / 2 : r.right > global.innerWidth / 2;
    if (this.uiDir === 'rtl') {
      if (alignEnd) p.style.left = Math.max(8, r.left) + 'px'; else p.style.right = Math.max(8, global.innerWidth - r.right) + 'px';
    } else {
      if (alignEnd) p.style.right = Math.max(8, global.innerWidth - r.right) + 'px'; else p.style.left = Math.max(8, r.left) + 'px';
    }
  };

  Widget.prototype.open = function () {
    if (this.isOpen) return;
    this.isOpen = true;
    this._lastFocus = doc.activeElement;
    this.panel.hidden = false;
    this._listSig = '';
    this.render();
    this._position();
    var self = this;
    requestAnimationFrame(function () { self.panel.classList.add('open'); });
    if (this.bellBtn) this.bellBtn.setAttribute('aria-expanded', 'true');
    this.c.items.forEach(function (i) { if (i.inbox && !i.state.seen) self.c.markSeen(i.id); });
    this._updateFoot();
    this.c._emit('open');
  };

  // _updateFoot shows the push and Telegram buttons when they can be used.
  Widget.prototype._updateFoot = function () {
    var self = this, o = this.o, c = this.c;
    var wantPush = o.pushButton !== false && !!c.serviceWorker;
    var wantTg = o.telegramButton === true || (o.telegramButton !== false && !!o.telegram);
    if (!wantPush && !wantTg) return;
    Promise.all([
      wantPush ? c.pushState() : 'unsupported',
      c.pushConfig().catch(function () { return {}; })
    ]).then(function (r) {
      var state = r[0], cfg = r[1] || {};
      self.pushBtn.hidden = !(state === 'off' && cfg.webPush && cfg.webPush.enabled);
      self.tgBtn.hidden = !(wantTg && cfg.telegram && cfg.telegram.enabled);
      self.foot.hidden = self.pushBtn.hidden && self.tgBtn.hidden;
    });
  };

  Widget.prototype.close = function () {
    if (!this.isOpen) return;
    this.isOpen = false;
    this.panel.classList.remove('open');
    var p = this.panel;
    setTimeout(function () { if (!p.classList.contains('open')) p.hidden = true; }, 180);
    if (this.bellBtn) this.bellBtn.setAttribute('aria-expanded', 'false');
    this.c._emit('close');
  };

  Widget.prototype.toggle = function () { if (this.isOpen) this.close(); else this.open(); };

  Widget.prototype._action = function (action, item, from) {
    this.c.track(item.id, 'click');
    var handler = this.o.onAction;
    var proceed = handler ? handler(action, item) !== false : true;
    this.c._emit('action', { action: action, item: item });
    if (from === 'toast') this._removeToast(item.id);
    if ((from === 'banner' || from === 'modal') && item.dismissible) {
      this.closedPopups[item.id] = 1;
      if (from === 'modal') this._closeModal(item, false); else this.render();
    }
    if (!proceed || !action.url) return;
    this._go(action.url);
  };

  Widget.prototype._go = function (href) {
    var url = safeHref(href);
    if (!url) return;
    if (/^https?:/i.test(url)) {
      var sameOrigin = false;
      try { sameOrigin = new URL(url, global.location.href).origin === global.location.origin; } catch (e) { /* ignore */ }
      if (sameOrigin) global.location.assign(url); else global.open(url, '_blank', 'noopener');
    } else {
      global.location.assign(url);
    }
  };

  // _open handles a click on the notification itself: it follows its link.
  Widget.prototype._open = function (item, from) {
    if (!item.url) return false;
    this.c.track(item.id, 'click');
    var handler = this.o.onOpen;
    var proceed = handler ? handler(item) !== false : true;
    this.c._emit('click', { item: item });
    if (from === 'toast') this._removeToast(item.id);
    if (from === 'banner' && item.dismissible) { this.closedPopups[item.id] = 1; this.render(); }
    if (proceed) this._go(item.url);
    return true;
  };

  // linkable makes a toast or banner follow the notification's link when it
  // is clicked outside its buttons.
  Widget.prototype._linkable = function (node, item, from) {
    if (!item.url) return node;
    var self = this;
    node.classList.add('has-url');
    node.addEventListener('click', function (e) {
      var t = e.target;
      while (t && t !== node) { if (t.tagName === 'BUTTON' || t.tagName === 'A') return; t = t.parentNode; }
      self._open(item, from);
    });
    return node;
  };

  // render redraws the widget. Rendering marks items as seen, which emits a
  // change and asks for another render; those requests are folded into a
  // loop instead of nesting.
  Widget.prototype.render = function () {
    if (this._rendering) { this._dirty = true; return; }
    this._rendering = true;
    try {
      var guard = 0;
      do { this._dirty = false; this._render(); } while (this._dirty && ++guard < 5);
    } finally {
      this._rendering = false;
    }
  };

  Widget.prototype._render = function () {
    var self = this, c = this.c, t = this.t;
    // Bell and inbox.
    if (this.badge) {
      this.badge.hidden = c.unread === 0;
      this.badge.textContent = c.unread > 99 ? '99+' : String(c.unread);
      this.bellBtn.setAttribute('aria-label', t.open + (c.unread ? ' (' + t.unread.replace('{n}', fmtNum(c.unread, this.o.uiLocale || c.locale)) + ')' : ''));
    }
    this.countEl.textContent = c.unread ? t.unread.replace('{n}', fmtNum(c.unread, this.o.uiLocale || c.locale)) : '';
    this.markAllBtn.disabled = c.unread === 0;
    var inboxItems = c.items.filter(function (i) { return i.inbox; })
      .sort(function (a, b) { return a.createdAt < b.createdAt ? 1 : a.createdAt > b.createdAt ? -1 : 0; });
    var listSig = JSON.stringify([Math.floor(Date.now() / 60000), inboxItems.map(function (i) {
      return [i.id, i.title, i.html, i.state.read, i.actions, i.imageUrl, i.dir, i.level, i.dismissible, i.url];
    })]);
    if (listSig !== this._listSig) {
      this._listSig = listSig;
      this.list.textContent = '';
      if (!inboxItems.length) {
        this.list.appendChild(el('div', { class: 'empty' }, [el('div', { class: 'ill', html: icon('bell', 26) }), el('div', { text: t.empty })]));
      }
      var handlers = {
        open: function (i) { if (!self._open(i, 'inbox') && !i.state.read) c.markRead(i.id); },
        toggle: function (i) { if (i.state.read) c.markUnread(i.id); else c.markRead(i.id); },
        dismiss: function (i) { c.dismiss(i.id); },
        action: function (a, i) { self._action(a, i, 'inbox'); }
      };
      inboxItems.forEach(function (i) { self.list.appendChild(renderItem(i, t, c.locale, handlers)); });
    }
    if (this.isOpen) inboxItems.forEach(function (i) { if (!i.state.seen) c.markSeen(i.id); });

    var o = this.o;
    // Banners: every live, undismissed banner.
    if (o.banners !== false) {
      var banners = c.items.filter(function (i) {
        return i.display === 'banner' && !i.state.dismissed && !self.closedPopups[i.id] && self._timedOK(i) && self._ready(i);
      }).slice(0, 3);
      // Rebuild only when the banners themselves change, so their entry
      // animation does not replay on every update.
      var sig = JSON.stringify(banners.map(function (i) { return [i.id, i.title, i.html, i.level, i.dir, i.actions, i.dismissible, i.url, i.appearance]; }));
      if (sig !== this._bannerSig) {
        this._bannerSig = sig;
        this.banners.textContent = '';
        if (this.bannersBottom) this.bannersBottom.textContent = '';
        banners.forEach(function (i) {
          var host = appearanceOf(i).position === 'bottom' && self.bannersBottom ? self.bannersBottom : self.banners;
          host.appendChild(self._linkable(renderBanner(i, t, function (a) { self._action(a, i, 'banner'); }, function () {
            self.closedPopups[i.id] = 1; c.dismiss(i.id); self.render();
          }), i, 'banner'));
        });
      }
      banners.forEach(function (i) {
        self._startTimed(i, function () { self.closedPopups[i.id] = 1; self.render(); });
        if (!i.state.seen) c.markSeen(i.id);
      });
    }
    // Toasts: unseen ones, at most three at a time.
    if (o.toasts !== false) {
      c.items.filter(function (i) { return i.display === 'toast' && !i.state.seen && !self.shownToasts[i.id] && self._ready(i); })
        .slice(0, Math.max(0, 3 - this.toastCount))
        .forEach(function (i) { self._showToast(i); });
    }
    // Modal: the highest priority one that is still open.
    if (o.modals !== false && !this.modalItem) {
      var m = c.items.filter(function (i) {
        return i.display === 'modal' && !i.state.dismissed && !(i.dismissible && i.state.clicked) && !self.closedPopups[i.id] && self._timedOK(i) && self._ready(i);
      })[0];
      if (m) this._showModal(m);
    }
  };

  // _ready reports whether a popup's delay has passed, and schedules a
  // render for when it does.
  Widget.prototype._ready = function (item) {
    var delay = appearanceOf(item).delay;
    if (!(delay > 0)) return true;
    var now = Date.now(), self = this;
    if (!this.readyAt[item.id]) {
      this.readyAt[item.id] = now + delay * 1000;
      setTimeout(function () { self.render(); }, delay * 1000 + 20);
    }
    return now >= this.readyAt[item.id];
  };

  // _timedOK: a banner or modal with a duration is shown once, like a
  // toast: only while unseen, or while it is already on this page.
  Widget.prototype._timedOK = function (item) {
    return !(appearanceOf(item).duration > 0) || !item.state.seen || !!this.timedShown[item.id];
  };

  // _startTimed starts the close timer of a banner or modal with a duration.
  Widget.prototype._startTimed = function (item, close) {
    var d = appearanceOf(item).duration;
    if (!(d > 0) || this.timedShown[item.id]) return;
    this.timedShown[item.id] = setTimeout(close, d * 1000);
  };

  // _toastHost returns the container for toasts at one position.
  Widget.prototype._toastHost = function (item) {
    var allowed = { 'top-start': 1, 'top-center': 1, 'top-end': 1, 'bottom-start': 1, 'bottom-center': 1, 'bottom-end': 1 };
    var pos = appearanceOf(item).position || this.o.toastPosition || 'top-end';
    if (!allowed[pos]) pos = 'top-end';
    if (!this.toastHosts[pos]) {
      this.toastHosts[pos] = el('div', { class: 'toasts ' + pos, 'aria-live': 'polite' });
      this.toastLayer.appendChild(this.toastHosts[pos]);
    }
    return this.toastHosts[pos];
  };

  Widget.prototype._showToast = function (item) {
    var self = this, t = this.t;
    this.shownToasts[item.id] = 1;
    this.toastCount++;
    this.c.markSeen(item.id);
    var node = this._linkable(renderToast(item, t, function (a) { self._action(a, item, 'toast'); }, function () { self._removeToast(item.id); }), item, 'toast');
    node.setAttribute('data-id', item.id);
    // Duration: the notification's appearance (seconds), else the older
    // data.duration (milliseconds), else the page's toastDuration.
    var dur = this.o.toastDuration == null ? 6000 : this.o.toastDuration;
    var a = appearanceOf(item);
    if (typeof a.duration === 'number') dur = a.duration * 1000;
    else if (item.data && typeof item.data.duration === 'number') dur = item.data.duration;
    if (dur > 0) {
      var bar = el('div', { class: 'bar' });
      bar.style.animation = 'bar ' + dur + 'ms linear forwards';
      node.appendChild(bar);
      var timer = setTimeout(function () { self._removeToast(item.id); }, dur);
      var started = Date.now(), left = dur;
      node.addEventListener('mouseenter', function () { clearTimeout(timer); left -= Date.now() - started; bar.style.animationPlayState = 'paused'; });
      node.addEventListener('mouseleave', function () { started = Date.now(); bar.style.animationPlayState = 'running'; timer = setTimeout(function () { self._removeToast(item.id); }, Math.max(800, left)); });
    }
    this._toastHost(item).appendChild(node);
  };

  Widget.prototype._removeToast = function (id) {
    var node = this.toastLayer.querySelector('[data-id="' + id + '"]');
    if (!node || node.classList.contains('out')) return;
    node.classList.add('out');
    var self = this;
    setTimeout(function () {
      if (node.parentNode) node.parentNode.removeChild(node);
      self.toastCount = Math.max(0, self.toastCount - 1);
      self.render();
    }, 180);
  };

  Widget.prototype._showModal = function (item) {
    var self = this;
    this.modalItem = item;
    this._lastFocus = doc.activeElement;
    this.c.markSeen(item.id);
    var modal = renderModal(item, this.t, function (a) { self._action(a, item, 'modal'); }, function () { self._closeModal(item, true); });
    var pos = appearanceOf(item).position;
    var overlay = el('div', { class: 'overlay' + (pos === 'top' || pos === 'bottom' ? ' pos-' + pos : '') }, [modal]);
    this._startTimed(item, function () { if (self.modalItem && self.modalItem.id === item.id) self._closeModal(item, false); });
    overlay.addEventListener('click', function (e) { if (e.target === overlay && item.dismissible) self._closeModal(item, true); });
    this.modalLayer.appendChild(overlay);
    var focusable = modal.querySelector('.btn, .x');
    if (focusable) setTimeout(function () { focusable.focus(); }, 30);
  };

  Widget.prototype._closeModal = function (item, dismiss) {
    if (dismiss) this.c.dismiss(item.id);
    this.closedPopups[item.id] = 1;
    this.modalItem = null;
    this.modalLayer.textContent = '';
    if (this._lastFocus && this._lastFocus.focus) try { this._lastFocus.focus(); } catch (e) { /* ignore */ }
    this.render();
  };

  Widget.prototype.destroy = function () {
    this.c.off('change', this._onChange);
    this.c.off('notification', this._onNew);
    doc.removeEventListener('keydown', this._onKey);
    doc.removeEventListener('click', this._onDocClick, true);
    global.removeEventListener('resize', this._onResize);
    if (this._mq && this._mq.removeEventListener) this._mq.removeEventListener('change', this._onScheme);
    [this.host, this.bellHost, this.bannerHost].forEach(function (h) { if (h && h.parentNode) h.parentNode.removeChild(h); });
  };

  // ---------------------------------------------------------------------------
  // Public API
  // ---------------------------------------------------------------------------

  /**
   * Start NotifyCenter on this page.
   * @param {object} opts
   * @param {string} opts.key        the app's public key (pk_…)
   * @param {string} [opts.server]   server URL; defaults to where this script was loaded from
   * @param {string} [opts.user]     your user ID; an anonymous device ID is used when omitted
   * @param {string} [opts.userHash] HMAC-SHA256(signing secret, user) from your server, when the app requires signed users
   * @param {string} [opts.serviceWorker] path of your service worker that imports /sdk/push-sw.js; turns on push
   * @param {boolean} [opts.pushButton]   false hides the "Turn on notifications" button in the panel
   * @param {boolean} [opts.telegram]     true shows a "Get them on Telegram" button when the server has a bot
   * @param {string} [opts.locale]   e.g. "fa", "ckb", "sv"; defaults to <html lang> or the browser
   * @param {string} [opts.platform] defaults to "web"
   * @param {string} [opts.version]  your app version, for version targeting
   * @param {string[]} [opts.tags]   tags for tag targeting, e.g. ["pro"]
   * @param {boolean} [opts.ui]      false for data only (no bell or popups)
   * @param {boolean|string|Element} [opts.bell] true: floating bell; selector or element: bell inside it; false: none
   * @param {string} [opts.bellPosition]  bottom-end | bottom-start | top-end | top-start
   * @param {string} [opts.toastPosition] top-end | top-center | top-start | bottom-end | bottom-center | bottom-start; a notification's own position wins
   * @param {number} [opts.toastDuration] milliseconds a toast stays (default 6000, 0 = until closed); a notification's own duration wins
   * @param {string} [opts.theme]    auto | light | dark
   * @param {string} [opts.accent]   CSS colour for buttons and highlights
   * @param {Function} [opts.onAction] called with (action, item); return false to stop navigation
   * @param {Function} [opts.onOpen]   called with (item) when a notification with a link is clicked; return false to stop navigation
   * @param {boolean} [opts.analytics]  false never sends site statistics; by default they follow the app's setting
   * @param {boolean} [opts.trackAnonymous] count signed-out visitors by device ID; only with their consent
   * @param {boolean} [opts.respectDNT]  false ignores Do Not Track and Global Privacy Control
   * @param {boolean} [opts.hashRoutes]  count #/routes as pages
   */
  function init(opts) {
    opts = opts || {};
    var client = new Client(opts);
    var widget = null;
    var api = {
      client: client,
      get items() { return client.items; },
      get unread() { return client.unread; },
      on: function (e, f) { client.on(e, f); return api; },
      off: function (e, f) { client.off(e, f); return api; },
      refresh: function () { return client.refresh(); },
      markRead: function (id) { client.markRead(id); },
      markUnread: function (id) { client.markUnread(id); },
      dismiss: function (id) { client.dismiss(id); },
      markAllRead: function () { return client.markAllRead(); },
      track: function (id, type) { client.track(id, type); },
      event: function (name, props, value) { client.event(name, props, value); return api; },
      pageview: function (url) { client.pageview(url); return api; },
      setUser: function (u, hash) { client.setUser(u, hash); },
      identify: function (props) { return client.identify(props); },
      pushConfig: function () { return client.pushConfig(); },
      pushState: function () { return client.pushState(); },
      subscribePush: function () { return client.subscribePush(); },
      unsubscribePush: function () { return client.unsubscribePush(); },
      telegramLink: function () { return client.telegramLink(); },
      openTelegram: function () { return client.openTelegram(); },
      setLocale: function (l) { client.setLocale(l); },
      setTags: function (t) { client.setTags(t); },
      setVersion: function (v) { client.setVersion(v); },
      open: function () { if (widget) widget.open(); },
      close: function () { if (widget) widget.close(); },
      toggle: function () { if (widget) widget.toggle(); },
      destroy: function () { client.stop(); if (widget) widget.destroy(); }
    };
    if (opts.onChange) client.on('change', opts.onChange);
    var start = function () {
      if (opts.ui !== false) widget = new Widget(client, opts);
      client.start();
    };
    if (doc.body) start(); else doc.addEventListener('DOMContentLoaded', start);
    return api;
  }

  /**
   * Render one item without a server, for previews. Returns a function that
   * removes it.
   */
  function preview(container, item, opts) {
    opts = opts || {};
    item = Object.assign({ id: 'preview', level: 'info', display: 'inbox', title: '', html: '', dir: 'ltr', actions: [], dismissible: true, inbox: true, createdAt: new Date().toISOString(), state: { seen: false, read: false, clicked: false, dismissed: false } }, item);
    var host = el('div');
    container.appendChild(host);
    var root = attachShadow(host);
    var theme = opts.theme && opts.theme !== 'auto' ? opts.theme : (prefersDark() ? 'dark' : 'light');
    var t = uiStrings(opts.locale || item.locale || 'en', opts.strings);
    var wrap = el('div', { class: 'nc', dir: RTL[baseLang(opts.locale || item.locale)] ? 'rtl' : 'ltr', 'data-theme': theme });
    if (opts.accent) wrap.style.setProperty('--a', opts.accent);
    root.appendChild(wrap);
    var noop = function () {};
    var node;
    switch (item.display) {
      case 'toast':
        node = el('div', { class: 'toasts static' }, [renderToast(item, t, noop, noop)]);
        node.style.width = '100%';
        var tp = appearanceOf(item).position || '';
        node.style.alignItems = /-start$/.test(tp) ? 'flex-start' : /-center$/.test(tp) ? 'center' : 'flex-end';
        break;
      case 'banner':
        node = el('div', { class: 'banners static' }, [renderBanner(item, t, noop, noop)]);
        break;
      case 'modal':
        node = el('div', { class: 'overlay static' }, [renderModal(item, t, noop, noop)]);
        node.style.justifyContent = 'center';
        break;
      default:
        var list = el('div', { class: 'list', role: 'list' }, [renderItem(item, t, opts.locale || item.locale, { open: noop, toggle: noop, dismiss: noop, action: noop })]);
        node = el('div', { class: 'panel static open' }, [el('div', { class: 'head' }, [el('h2', { text: t.title }), el('span', { class: 'count', text: t.unread.replace('{n}', fmtNum(1, opts.locale || item.locale)) })]), list]);
        node.style.width = '100%';
    }
    wrap.appendChild(node);
    return function () { if (host.parentNode) host.parentNode.removeChild(host); };
  }

  var NotifyCenter = { init: init, preview: preview, Client: Client, version: VERSION };
  if (typeof module === 'object' && module.exports) module.exports = NotifyCenter;
  global.NotifyCenter = NotifyCenter;
})(typeof window !== 'undefined' ? window : this);
