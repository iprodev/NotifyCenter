// Compile-only check of web/sdk/notifycenter.d.ts:  npx -p typescript tsc --noEmit --strict sdk/typescript/check.ts
import NotifyCenter = require('../../web/sdk/notifycenter');
const nc = NotifyCenter.init({ key: 'pk_x', user: '42', userHash: 'ab', serviceWorker: '/nc-sw.js', telegram: true,
  onOpen: (item) => { console.log(item.url); return false; } });
nc.on('change', (e) => console.log(e.unread));
nc.on('error', (e) => console.log(e.status));
nc.subscribePush().then((ok: boolean) => ok);
nc.pushState().then((s) => s === 'on');
const c = new NotifyCenter.Client({ key: 'pk' });
c.setUser('7', 'hash');
