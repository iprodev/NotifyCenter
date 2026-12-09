// The client against a real NotifyCenter. Set NC_E2E_SERVER and
// NC_E2E_ADMIN (the admin token); the test makes an app of its own and
// removes it at the end.
import { test, before, after } from 'node:test';
import assert from 'node:assert/strict';
import { NotifyCenter, NotifyCenterError } from '../notifycenter.mjs';

const server = process.env.NC_E2E_SERVER;
const adminToken = process.env.NC_E2E_ADMIN;
const skip = !server || !adminToken ? 'set NC_E2E_SERVER and NC_E2E_ADMIN to run' : false;
const appId = 'node-e2e-' + Math.random().toString(36).slice(2, 8);

let admin;
let nc;

before(async () => {
  if (skip) return;
  admin = new NotifyCenter(server, adminToken, { app: appId });
  const app = await admin.request('POST', '/v1/apps', { body: { id: appId, name: 'Node E2E', requireSignedUsers: false, analytics: { enabled: true } } });
  nc = new NotifyCenter(server, app.secretKey);
});

after(async () => {
  if (admin) await admin.request('DELETE', `/v1/apps/${appId}`);
});

test('publish, read, change and delete a notification', { skip }, async () => {
  const n = await nc.publish({ title: 'Hello', body: 'From **Node**', format: 'markdown', display: 'toast', level: 'success',
    url: 'https://example.com/x', data: { order: 7 }, translations: { fa: { title: 'سلام' } }, ttl: 3600 }, { idempotencyKey: 'node-1' });
  assert.equal(n.title, 'Hello');
  assert.equal(n.app, appId);
  assert.equal(n.status, 'active');
  assert.ok(n.endsAt);
  const again = await nc.publish({ title: 'Hello' }, { idempotencyKey: 'node-1' });
  assert.equal(again.id, n.id, 'the idempotency key returns the first one');

  assert.equal((await nc.get(n.id)).translations.fa.title, 'سلام');
  assert.equal((await nc.update(n.id, { title: 'Hello again', priority: 5 })).title, 'Hello again');
  assert.equal((await nc.archive(n.id)).status, 'archived');
  assert.equal((await nc.unarchive(n.id)).status, 'active');

  const item = await nc.preview({ title: 'Hi {{name|there}}', body: 'x' }, { locale: 'fa' });
  assert.equal(item.title, 'Hi there');

  await nc.send(['1', '2'], 'For two', 'Text');
  await nc.send(3, 'For one');
  const page = await nc.list({ limit: 2 });
  assert.equal(page.items.length, 2);
  assert.ok(page.nextCursor);
  const titles = [];
  for await (const x of nc.all({ limit: 2 })) titles.push(x.title);
  assert.deepEqual(titles.sort(), ['For one', 'For two', 'Hello again']);
  assert.equal((await nc.list({ q: 'two' })).items.length, 1);

  await nc.delete(n.id);
  await assert.rejects(nc.get(n.id), (e) => e instanceof NotifyCenterError && e.notFound && e.code === 'not_found');
  await assert.rejects(nc.publish({ titel: 'typo' }), (e) => e.status === 400 && e.code === 'bad_json');
  await assert.rejects(nc.publish({ title: '' }), (e) => e.status === 422 && e.fields.some((f) => f.field === 'title'));
});

test('one user: notifications, devices, properties and email', { skip }, async () => {
  const n = await nc.sendToUser(42, { title: 'Your order shipped', push: false });
  assert.deepEqual(n.target.users, ['42']);
  assert.equal(n.push, false);
  const pushed = await nc.sendToUser('42', { title: 'With push' }, { idempotencyKey: 'node-user-1' });
  assert.equal(pushed.push, true);

  assert.deepEqual(await nc.devices(42), []);
  assert.equal(await nc.deleteDevices(42), 0);

  assert.deepEqual(await nc.setProperties(42, { name: 'Sara', plan: 'pro', seats: 3, trial: true }), { name: 'Sara', plan: 'pro', seats: 3, trial: true });
  assert.deepEqual(await nc.setProperties(42, { plan: null, trial: null }), { name: 'Sara', seats: 3 });
  assert.deepEqual(await nc.properties(42), { name: 'Sara', seats: 3 });
  assert.equal((await nc.preview({ title: 'Hi {{name|there}}' }, { user: '42' })).title, 'Hi Sara');

  const set = await nc.setEmail(42, 'Sara@Example.com', { locale: 'fa' });
  assert.equal(set.subscribed, true);
  assert.notEqual(set.email, 'sara@example.com', 'the address comes back hidden');
  assert.match((await nc.email(42)).email, /@example\.com$/);
  assert.equal((await nc.devices(42)).filter((d) => d.kind === 'email').length, 1);
  assert.equal(await nc.deleteEmail(42), 1);
  assert.equal((await nc.email(42)).email, '');

  const report = await nc.deliveries(pushed.id, { limit: 10 });
  assert.equal(typeof report.summary.total, 'number');
  assert.ok(Array.isArray(report.items));
});

test('events, statistics, segments, automations and funnels', { skip }, async () => {
  const one = await nc.track(42, 'purchase', { plan: 'pro' }, 29);
  assert.equal(one.accepted, 1);
  assert.equal((await nc.track(43, [{ name: 'signup' }, { name: 'purchase', value: 10 }])).accepted, 2);

  const rep = await nc.analytics({ days: 7 });
  assert.equal(rep.app, appId);
  assert.ok(Array.isArray(rep.days));
  assert.ok(Array.isArray((await nc.retention({ weeks: 4 })).weeks));
  assert.match(await nc.exportCsv('days', { days: 7 }), /^﻿?day,/i);
  assert.match(await nc.exportCsv('notifications'), /title/i);

  // Events by property.
  await nc.track(44, [{ name: 'practice', props: { lang: 'fa', level: 2 } }, { name: 'practice', props: { lang: 'ar', level: 1 } }, { name: 'practice: b_colours' }]);
  await new Promise((r) => setTimeout(r, 1500)); // statistics are written every second
  const b = await nc.eventBreakdown('practice', { by: 'lang', where: { level: 2 }, days: 7 });
  assert.equal(b.by, 'lang');
  assert.deepEqual(b.rows.map((r) => [r.value, r.hits]), [['fa', 1]]);
  assert.equal(b.days.length, 7);
  assert.equal((await nc.eventBreakdown('practice', { match: 'prefix' })).total.hits, 3);
  assert.deepEqual((await nc.eventProps('practice')).map((k) => k.key).sort(), ['lang', 'level']);
  assert.match(await nc.exportCsv('event', { event: 'practice', by: 'lang' }), /^\uFEFF?lang,count,visitors,value/);
  const learners = await nc.segments.preview({ rules: { match: 'all', conditions: [{ type: 'did', event: 'practice', props: { lang: 'fa' }, days: 7 }] } });
  assert.equal(learners.users, 1);

  const rules = { match: 'all', conditions: [{ type: 'did', event: 'purchase', days: 30 }] };
  const seg = await nc.segments.create({ name: 'Buyers', rules });
  assert.equal(seg.name, 'Buyers');
  assert.equal(typeof (await nc.segments.preview({ rules })).users, 'number');
  assert.equal((await nc.segments.update(seg.id, { name: 'Customers' })).name, 'Customers');
  const got = await nc.segments.get(seg.id, { users: 5 });
  assert.equal(got.segment.id, seg.id);
  assert.ok(Array.isArray(got.users));
  assert.deepEqual((await nc.segments.list({ count: 1 })).map((s) => s.name), ['Customers']);
  await nc.segments.delete(seg.id);
  assert.deepEqual(await nc.segments.list(), []);

  const auto = await nc.automations.create({ name: 'Welcome', trigger: { type: 'event', event: 'signup', props: { plan: 'pro' } }, delayMinutes: 5,
    unless: 'purchase', unlessMatch: 'prefix', unlessProps: { plan: 'pro' },
    notification: { title: 'Welcome {{name|}}' }, steps: [{ delayMinutes: 1440, notification: { title: 'A tip' } }] });
  assert.equal(auto.steps.length, 1);
  assert.deepEqual([auto.trigger.props, auto.unlessMatch, auto.unlessProps], [{ plan: 'pro' }, 'prefix', { plan: 'pro' }]);
  assert.equal((await nc.automations.update(auto.id, { enabled: false })).enabled, false);
  assert.equal((await nc.automations.get(auto.id)).name, 'Welcome');
  assert.equal((await nc.automations.list()).length, 1);
  await nc.automations.delete(auto.id);

  const steps = [{ type: 'page', path: '/pricing' }, { type: 'event', event: 'purchase' }];
  const funnel = await nc.funnels.create({ name: 'Buying', steps });
  assert.deepEqual((await nc.funnels.get(funnel.id, { days: 7 })).result.visitors.length, 2);
  assert.equal((await nc.funnels.preview({ steps }, { days: 7 })).result.visitors.length, 2);
  assert.equal((await nc.funnels.update(funnel.id, { name: 'Checkout', steps })).name, 'Checkout');
  assert.equal((await nc.funnels.list()).length, 1);
  await nc.funnels.delete(funnel.id);
});

test('A/B tests and conversions', { skip }, async () => {
  const n = await nc.publish({ title: 'A title', variants: [{ title: 'B title' }, { title: 'C title' }] });
  const rep = await nc.variants(n.id);
  assert.deepEqual(rep.items.map((v) => v.name), ['A', 'B', 'C']);
  assert.equal(rep.leader, null);
  const picked = await nc.pickVariant(n.id, 1);
  assert.equal(picked.title, 'B title');
  assert.deepEqual(picked.variants ?? [], []);
  const conv = await nc.conversions(n.id);
  assert.equal(conv.conversions, 0);
  assert.equal(conv.enabled, true);
});

test('the admin token works with the app option', { skip }, async () => {
  const n = await admin.publish({ title: 'From the admin' });
  assert.equal(n.app, appId);
  assert.ok((await admin.list({ q: 'From the admin' })).items.some((x) => x.id === n.id));
  assert.equal((await admin.sendToUser(7, { title: 'One user', push: false })).app, appId);
  assert.deepEqual(await admin.setProperties(7, { city: 'Erbil' }), { city: 'Erbil' });
  assert.equal(typeof (await admin.deleteAnalytics(7)), 'number');
  assert.deepEqual(await admin.properties(7), {}, 'the properties went with the statistics');
  const made = await admin.broadcast([appId], { title: 'Everywhere' }, { idempotencyKey: 'node-b-1' });
  assert.equal(made.length, 1);
  assert.equal(made[0].app, appId);
  const apps = await admin.request('GET', '/v1/apps');
  assert.ok(apps.items.some((a) => a.id === appId));
});
