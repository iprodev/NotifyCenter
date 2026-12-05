/*!
 * NotifyCenter push service worker
 * https://github.com/iprodev/NotifyCenter — MIT License
 *
 * Shows the push notifications NotifyCenter sends to this browser and
 * reports clicks. Service workers must come from your own site, so put a
 * small file at the root of your site, for example /nc-sw.js:
 *
 *   self.NC_SERVER = 'https://notify.example.com';
 *   importScripts(self.NC_SERVER + '/sdk/push-sw.js');
 *
 * and pass serviceWorker: '/nc-sw.js' to NotifyCenter.init(). You can also
 * add these two lines to a service worker you already have. Optional
 * settings, set before importScripts:
 *
 *   self.NC_ICON  = '/icon-192.png';   // icon of the notification
 *   self.NC_BADGE = '/badge-72.png';   // small monochrome icon on Android
 */
(function () {
  'use strict';

  var params = new URL(self.location.href).searchParams;
  var SERVER = String(self.NC_SERVER || params.get('server') || self.location.origin).replace(/\/+$/, '');

  function report(data, type) {
    var t = data.track;
    if (!t || !t.key || !t.user || !data.id) return Promise.resolve();
    var body = { user: t.user, id: data.id, type: type };
    if (t.hash) body.userHash = t.hash;
    return fetch(SERVER + '/v1/inbox/events?key=' + encodeURIComponent(t.key), {
      method: 'POST',
      credentials: 'omit',
      keepalive: true,
      headers: { 'Content-Type': 'text/plain' },
      body: JSON.stringify(body)
    }).catch(function () { /* offline: nothing to do */ });
  }

  // reportOpen counts the open in the notification's delivery report.
  function reportOpen(data) {
    if (!data.delivery) return Promise.resolve();
    return fetch(SERVER + '/v1/push/opened', {
      method: 'POST',
      credentials: 'omit',
      keepalive: true,
      headers: { 'Content-Type': 'text/plain' },
      body: JSON.stringify({ delivery: data.delivery })
    }).catch(function () { /* offline: nothing to do */ });
  }

  function resolve(url, base) {
    try { return new URL(url, base).href; } catch (e) { return url; }
  }

  function focusOrOpen(url) {
    return self.clients.matchAll({ type: 'window', includeUncontrolled: true }).then(function (list) {
      for (var i = 0; i < list.length; i++) {
        if (list[i].url === url && 'focus' in list[i]) return list[i].focus();
      }
      return self.clients.openWindow ? self.clients.openWindow(url) : null;
    }).catch(function () { /* the URL could not be opened */ });
  }

  self.addEventListener('push', function (event) {
    var data;
    try { data = event.data ? event.data.json() : null; } catch (e) { data = null; }
    // Leave pushes that are not from NotifyCenter to the site's own code.
    if (!data || data.nc !== 1) return;
    var options = {
      body: data.body || '',
      dir: data.dir === 'rtl' ? 'rtl' : data.dir === 'ltr' ? 'ltr' : 'auto',
      lang: data.lang || '',
      tag: 'nc-' + data.id,
      data: data,
      requireInteraction: data.display === 'modal' || data.level === 'error',
      timestamp: Date.now()
    };
    if (data.image) options.image = data.image;
    if (self.NC_ICON) options.icon = self.NC_ICON;
    if (self.NC_BADGE) options.badge = self.NC_BADGE;
    if (data.actions && data.actions.length) {
      options.actions = data.actions.map(function (a, i) { return { action: 'nc-' + i, title: a.label }; });
    }
    event.waitUntil(self.registration.showNotification(data.title || data.appName || 'Notification', options));
  });

  self.addEventListener('notificationclick', function (event) {
    var data = event.notification.data;
    if (!data || data.nc !== 1) return;
    event.notification.close();
    var url = data.url;
    var m = /^nc-(\d+)$/.exec(event.action || '');
    if (m && data.actions && data.actions[+m[1]] && data.actions[+m[1]].url) url = data.actions[+m[1]].url;
    var target;
    if (url) {
      target = resolve(url, self.location.origin);
    } else if (data.owner) {
      // The admin's own browser: open the notification in the admin panel.
      target = resolve(String(data.id).indexOf('test-') === 0 ? '/admin/' : '/admin/#/n/' + encodeURIComponent(data.id), SERVER);
    } else {
      target = self.registration.scope;
    }
    event.waitUntil(Promise.all([report(data, 'click'), reportOpen(data), focusOrOpen(target)]));
  });
})();
