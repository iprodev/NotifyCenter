# NotifyCenter for Node.js

A client for the management API of [NotifyCenter](https://github.com/iprodev/NotifyCenter): publish and manage notifications from your backend, send to one user on all of their devices, record events, and work with segments, automations, funnels and reports.

One file, no dependencies, with TypeScript types. It runs wherever there is `fetch`: Node.js 18+, Deno, Bun and Cloudflare Workers.

## Install

Copy [`notifycenter.mjs`](notifycenter.mjs) (and [`notifycenter.d.mts`](notifycenter.d.mts) for TypeScript) into your project:

```js
import { NotifyCenter } from './notifycenter.mjs';
```

## Use

```js
const nc = new NotifyCenter('https://notify.example.com', process.env.NOTIFYCENTER_SECRET);

// One user: their inbox and, as a push, every browser, phone, chat and address they have
await nc.sendToUser(user.id, {
  title: 'Your order shipped',
  body: 'Order **#1042** arrives on Friday.',
  format: 'markdown',
  url: 'https://shop.example/orders/1042',
}, { idempotencyKey: `order-1042-shipped` });

// Several users, or everyone using the app
await nc.send([42, 43], 'New invoice', 'Your invoice for December is ready.', { display: 'toast', level: 'info' });
await nc.publish({ display: 'banner', level: 'warning', title: 'Maintenance tonight at 23:00', ttl: 6 * 3600 });
```

The key is an app's secret key, a scoped API key (`sk_…`) or the admin token. With the admin token, say which app: `new NotifyCenter(server, token, { app: 'shop' })`.

With an `idempotencyKey`, a repeated call returns the first notification instead of making a second one, so a retried job does not notify twice.

### Notifications

```js
const n = await nc.publish({ title: 'Hi {{name|there}}', push: true, target: { users: ['42'], platforms: ['web'] } });
await nc.get(n.id);                                   // with its stats
await nc.update(n.id, { title: 'Hello', endsAt: null });
await nc.archive(n.id);  await nc.unarchive(n.id);  await nc.delete(n.id);

const page = await nc.list({ status: 'active', q: 'order', limit: 50 });   // { items, nextCursor }
for await (const item of nc.all({ status: 'active' })) { /* every page */ }

await nc.deliveries(n.id, { status: 'failed' });      // per device: what arrived, what failed and why
await nc.conversions(n.id);                           // what it brought in
await nc.preview({ title: 'Hi {{name|there}}' }, { locale: 'fa', user: '42' });
```

An **A/B test** is a notification with `variants`:

```js
const test = await nc.publish({ title: '20% off until Friday', url: '/pricing', variants: [{ title: 'Until Friday only: pay 20% less' }] });
const { items, leader } = await nc.variants(test.id);   // leader is null while it is too early
if (leader !== null) await nc.pickVariant(test.id, leader);
```

### Users

```js
await nc.setProperties(42, { name: 'Sara', plan: 'pro', trial: null });   // for {{name}} and segments; null removes
await nc.properties(42);
await nc.setEmail(42, 'sara@example.com', { locale: 'fa' });               // pushes can go out as email too
await nc.devices(42);                                                      // browsers, app installs, chats, address
await nc.deleteDevices(42);  await nc.deleteAnalytics(42);                 // when the account is deleted
```

For apps that require signed users, give the browser a hash of the user's ID:

```js
import { userHash } from './notifycenter.mjs';
const hash = await userHash(process.env.NOTIFYCENTER_SIGNING_SECRET, user.id);
```

### Events and statistics

```js
await nc.track(42, 'purchase', { plan: 'pro' }, 29);            // counts as a conversion of the notification they clicked
await nc.track(42, [{ name: 'signup' }, { name: 'purchase', value: 29 }]);

await nc.analytics({ days: 30 });
await nc.retention({ weeks: 8 });
// One event per value of one of its properties, e.g. practice by lang.
await nc.eventBreakdown('practice', { by: 'lang', where: { collection: 'b_colours' }, days: 30 });
await nc.eventProps('practice');
const csv = await nc.exportCsv('days', { days: 30 });           // or notifications, page, source, country, event, …
```

### Segments, automations and funnels

Each has `list`, `create`, `get`, `update` and `delete`; segments and funnels also have `preview` for something that is not saved yet.

```js
const buyers = await nc.segments.create({
  name: 'Saw pricing, did not buy',
  rules: { match: 'all', conditions: [{ type: 'visited', path: '/pricing', days: 7 }, { type: 'didNot', event: 'purchase', days: 7 }] },
});
await nc.publish({ title: 'Need help choosing a plan?', target: { segment: buyers.id } });

await nc.automations.create({
  name: 'Welcome',
  trigger: { type: 'event', event: 'signup' },
  notification: { title: 'Welcome {{name|}}', push: true },
  steps: [{ delayMinutes: 1440, notification: { title: 'A tip for your first day' } }],
  unless: 'purchase',
});

const funnel = await nc.funnels.create({ name: 'Buying', steps: [{ type: 'page', path: '/pricing' }, { type: 'event', event: 'purchase' }] });
(await nc.funnels.get(funnel.id, { days: 30 })).result.visitors;   // [964, 148]
```

### Anything else

`nc.request(method, path, { query, body })` calls the API directly, for example `await nc.request('GET', '/v1/apps')` with the admin token. The [API reference](../../docs/API.md) lists everything.

## Errors, timeouts and retries

A failed call throws a `NotifyCenterError` with `status`, `code`, `message` and, for invalid input, `fields`:

```js
import { NotifyCenterError } from './notifycenter.mjs';
try {
  await nc.get(id);
} catch (e) {
  if (e instanceof NotifyCenterError && e.notFound) { /* 404 */ } else throw e;
}
```

`status` is `0` when the server was not reached (`code` is `network`, `timeout` or `aborted`). A request waits 10 seconds (`timeout`, in milliseconds) and is tried up to two more times (`retries`) after a network error or a 429, 502, 503 or 504. A `POST` that creates something is only tried again when it has an `idempotencyKey`. Every method takes a `signal` in its last argument to cancel it.

## Tests

```bash
node --test test/*.test.mjs                       # the client against a fetch of its own
NC_E2E_SERVER=http://127.0.0.1:8080 NC_E2E_ADMIN=<admin token> node --test test/*.test.mjs   # and against a server
```
