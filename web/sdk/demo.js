// Test page logic: reads settings from the URL hash, starts the SDK and logs
// what happens. Settings are kept in the hash so the page can be bookmarked.
(function () {
  var $ = function (id) { return document.getElementById(id); };
  var fields = ['key', 'user', 'locale', 'platform', 'version', 'tags'];
  var params = new URLSearchParams(location.hash.slice(1));
  var nc = null;

  function log(msg) {
    var line = new Date().toLocaleTimeString() + '  ' + msg + '\n';
    $('log').textContent = line + $('log').textContent;
  }

  function start() {
    if (nc) nc.destroy();
    var key = $('key').value.trim();
    if (!key) { log('Enter the public key of an app.'); return; }
    document.documentElement.lang = $('locale').value;
    nc = NotifyCenter.init({
      key: key,
      user: $('user').value.trim() || undefined,
      locale: $('locale').value,
      platform: $('platform').value.trim() || 'web',
      version: $('version').value.trim(),
      tags: $('tags').value.split(/[\s,]+/).filter(Boolean),
      bell: '#bell',
      bannerContainer: '#banners',
      onAction: function (action, item) { log('action "' + action.label + '" on ' + item.id); }
    });
    nc.on('change', function (s) { log('inbox: ' + s.items.length + ' live, ' + s.unread + ' unread'); });
    nc.on('notification', function (item) { log('new: ' + item.title); });
    nc.on('error', function (e) { log('error: ' + e.message); });
    log('connected as ' + nc.client.user);
  }

  fields.forEach(function (f) { if (params.get(f)) $(f).value = params.get(f); });
  $('cfg').addEventListener('submit', function (e) {
    e.preventDefault();
    var p = new URLSearchParams();
    fields.forEach(function (f) { if ($(f).value.trim()) p.set(f, $(f).value.trim()); });
    history.replaceState(null, '', '#' + p.toString());
    start();
  });
  if ($('key').value) start();
})();
