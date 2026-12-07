// Applies the saved theme and language before the page paints, so there is
// no flash of the wrong colours or direction.
(function () {
  var theme = 'auto', lang = '';
  try {
    theme = localStorage.getItem('nc-admin-theme') || 'auto';
    lang = localStorage.getItem('nc-admin-lang') || '';
  } catch (e) { /* storage unavailable */ }
  if (!lang) lang = /^fa\b/i.test(navigator.language || '') ? 'fa' : /^(ckb|ku)\b/i.test(navigator.language || '') ? 'ckb' : 'en';
  var dark = theme === 'dark' || (theme === 'auto' && window.matchMedia && matchMedia('(prefers-color-scheme: dark)').matches);
  var root = document.documentElement;
  root.setAttribute('data-theme', dark ? 'dark' : 'light');
  root.lang = lang;
  root.dir = lang === 'fa' || lang === 'ckb' ? 'rtl' : 'ltr';
})();
