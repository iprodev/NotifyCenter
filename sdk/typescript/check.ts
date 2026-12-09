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

// Display settings arrive on items.
function describe(item: NotifyCenter.Item): string {
  const a = item.appearance;
  if (!a) return 'default';
  const pos: string = a.position ?? 'default';
  const secs: number = a.duration ?? 6;
  return `${pos} ${a.size ?? 'medium'} ${secs}s after ${a.delay ?? 0}s`;
}
void describe;

// Site statistics.
const stats = NotifyCenter.init({ key: 'pk_x', analytics: true, trackAnonymous: false, respectDNT: true, hashRoutes: false });
stats.event('purchase', { plan: 'pro' }, 29).pageview('/checkout/done');
stats.identify({ name: 'Sara', plan: 'pro', age: 31, trial: null }).then((props) => (typeof props.name === 'string' ? props.name.toUpperCase() : props.age === 31));
