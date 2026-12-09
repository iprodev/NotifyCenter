// The client against a fetch of our own: what it sends, and what it does
// with errors, timeouts and retries.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { createHmac } from 'node:crypto';
import { NotifyCenter, NotifyCenterError, userHash, VERSION } from '../notifycenter.mjs';

/** A fetch that answers from a list and remembers what it was asked. */
function fake(...answers) {
  const calls = [];
  const fn = async (url, init) => {
    calls.push({ url, method: init.method, headers: init.headers, body: init.body ? JSON.parse(init.body) : undefined });
    const a = answers.length > 1 ? answers.shift() : answers[0];
    if (a instanceof Error) throw a;
    if (typeof a === 'function') return a(url, init);
    const { status = 200, body = {}, headers = {} } = a;
    return new Response(status === 204 ? null : typeof body === 'string' ? body : JSON.stringify(body), { status, headers });
  };
  fn.calls = calls;
  return fn;
}

const client = (f, options = {}) => new NotifyCenter('https://nc.test/', 'sk_test', { fetch: f, retries: 2, ...options });

test('sends the key, JSON and the idempotency key', async () => {
  const f = fake({ status: 201, body: { id: 'n1', title: 'Hi' } });
  const n = await client(f).publish({ title: 'Hi' }, { idempotencyKey: 'order-1' });
  assert.equal(n.id, 'n1');
  const c = f.calls[0];
  assert.equal(c.url, 'https://nc.test/v1/notifications');
  assert.equal(c.method, 'POST');
  assert.equal(c.headers.Authorization, 'Bearer sk_test');
  assert.equal(c.headers['Content-Type'], 'application/json');
  assert.equal(c.headers['Idempotency-Key'], 'order-1');
  assert.equal(c.headers['User-Agent'], 'notifycenter-node/' + VERSION);
  assert.deepEqual(c.body, { title: 'Hi' });
});

test('the app option goes where each call wants it', async () => {
  const f = fake({ body: { items: [], nextCursor: '', props: {}, notifications: [] } });
  const nc = client(f, { app: 'shop' });
  await nc.publish({ title: 'a' });
  await nc.publish({ title: 'a', app: 'blog' });
  await nc.list({ status: 'active', limit: 5 });
  await nc.sendToUser('user 1/x', { title: 'a', push: false });
  await nc.setProperties(42, { plan: 'pro' }, { app: 'other' });
  await nc.track(42, 'purchase', { plan: 'pro' }, 29);
  await nc.track(42, [{ name: 'signup' }], { app: 'blog' });
  await nc.segments.list({ count: 1 });
  await nc.funnels.get('f1', { days: 7 });
  await nc.broadcast('all', { title: 'a', app: 'shop' });
  await nc.broadcast(['a', 'b'], { title: 'a' });
  const [p1, p2, list, user, props, t1, t2, segs, funnel, b1, b2] = f.calls;
  assert.deepEqual(p1.body, { title: 'a', app: 'shop' });
  assert.deepEqual(p2.body, { title: 'a', app: 'blog' });
  assert.equal(list.url, 'https://nc.test/v1/notifications?app=shop&status=active&limit=5');
  assert.equal(user.url, 'https://nc.test/v1/users/user%201%2Fx/notifications?app=shop');
  assert.deepEqual(user.body, { title: 'a', push: false });
  assert.equal(props.url, 'https://nc.test/v1/users/42/properties?app=other');
  assert.equal(props.method, 'PUT');
  assert.deepEqual(t1.body, { user: '42', name: 'purchase', props: { plan: 'pro' }, value: 29, app: 'shop' });
  assert.deepEqual(t2.body, { user: '42', events: [{ name: 'signup' }], app: 'blog' });
  assert.equal(segs.url, 'https://nc.test/v1/segments?app=shop&count=1');
  assert.equal(funnel.url, 'https://nc.test/v1/funnels/f1?days=7');
  assert.deepEqual(b1.body, { title: 'a', allApps: true });
  assert.deepEqual(b2.body, { title: 'a', apps: ['a', 'b'] });
});

test('without an app nothing is added', async () => {
  const f = fake({ body: { items: [], nextCursor: '' } });
  const nc = client(f);
  await nc.list();
  await nc.send(7, 'T', 'B', { display: 'toast', target: { platforms: ['web'] } });
  assert.equal(f.calls[0].url, 'https://nc.test/v1/notifications');
  assert.deepEqual(f.calls[1].body, { display: 'toast', title: 'T', body: 'B', target: { platforms: ['web'], users: ['7'] } });
});

test('breakdowns repeat where in the query', async () => {
  const f = fake({ body: { rows: [], props: [{ key: 'lang' }] } });
  const nc = client(f, { app: 'shop' });
  await nc.eventBreakdown('practice: a', { by: 'lang', where: { collection: 'b_colours', level: 2 }, days: 7 });
  const keys = await nc.eventProps('practice');
  await nc.exportCsv('event', { event: 'practice', by: 'lang', where: { lang: 'fa' } });
  assert.equal(f.calls[0].url, 'https://nc.test/v1/analytics/events/practice%3A%20a?app=shop&by=lang&days=7&where=collection%3Ab_colours&where=level%3A2');
  assert.deepEqual(keys, [{ key: 'lang' }]);
  assert.equal(f.calls[1].url, 'https://nc.test/v1/analytics/events/practice/props?app=shop');
  assert.equal(f.calls[2].url, 'https://nc.test/v1/export?app=shop&what=event&event=practice&by=lang&where=lang%3Afa');
});

test('all() follows the cursor', async () => {
  const f = fake({ body: { items: [{ id: 'a' }, { id: 'b' }], nextCursor: 'c1' } }, { body: { items: [{ id: 'c' }], nextCursor: '' } });
  const ids = [];
  for await (const n of client(f).all({ status: 'active' })) ids.push(n.id);
  assert.deepEqual(ids, ['a', 'b', 'c']);
  assert.equal(f.calls[1].url, 'https://nc.test/v1/notifications?status=active&cursor=c1');
});

test('an error answer becomes a NotifyCenterError', async () => {
  const f = fake({ status: 422, body: { error: { code: 'invalid_input', message: 'Some fields are invalid.', fields: [{ field: 'title', message: 'is required' }] } } });
  await assert.rejects(client(f).publish({}), (e) => {
    assert.ok(e instanceof NotifyCenterError);
    assert.equal(e.status, 422);
    assert.equal(e.code, 'invalid_input');
    assert.deepEqual(e.fields, [{ field: 'title', message: 'is required' }]);
    assert.equal(e.notFound, false);
    return true;
  });
  assert.equal(f.calls.length, 1);
  const nf = fake({ status: 404, body: '<html>nginx</html>' });
  await assert.rejects(client(nf).get('x'), (e) => e.notFound && e.code === '' && e.message.length > 0);
});

test('reads are tried again, a plain POST is not', async () => {
  const busy = { status: 503, body: { error: { code: 'unavailable', message: 'busy' } } };
  const f = fake(busy, busy, { body: { id: 'n1' } });
  assert.equal((await client(f).get('n1')).id, 'n1');
  assert.equal(f.calls.length, 3);

  const g = fake(busy, { body: { id: 'n1' } });
  await assert.rejects(client(g).publish({ title: 'a' }), (e) => e.status === 503);
  assert.equal(g.calls.length, 1, 'a POST that may have worked is not sent twice');

  const h = fake(busy, { status: 201, body: { id: 'n1' } });
  assert.equal((await client(h).publish({ title: 'a' }, { idempotencyKey: 'k' })).id, 'n1');
  assert.equal(h.calls.length, 2);

  const never = fake(busy);
  await assert.rejects(client(never, { retries: 1 }).get('n1'), (e) => e.status === 503);
  assert.equal(never.calls.length, 2);
});

test('network errors and timeouts', async () => {
  const down = fake(new TypeError('fetch failed', { cause: new Error('connect ECONNREFUSED 127.0.0.1:1') }));
  await assert.rejects(client(down, { retries: 0 }).get('n1'), (e) => e.status === 0 && e.code === 'network' && /ECONNREFUSED/.test(e.message));

  const slow = fake((url, init) => new Promise((_, reject) => init.signal.addEventListener('abort', () => reject(new DOMException('aborted', 'AbortError')))));
  await assert.rejects(client(slow, { timeout: 30, retries: 1 }).get('n1'), (e) => e.code === 'timeout');
  assert.equal(slow.calls.length, 2);

  const ctl = new AbortController();
  const waiting = fake((url, init) => new Promise((_, reject) => init.signal.addEventListener('abort', () => reject(new DOMException('aborted', 'AbortError')))));
  const p = client(waiting).get('n1', { signal: ctl.signal });
  ctl.abort();
  await assert.rejects(p, (e) => e.code === 'aborted');
  assert.equal(waiting.calls.length, 1, 'a cancelled request is not tried again');
});

test('a redirect is an error that names the address', async () => {
  const f = fake({ status: 301, body: '', headers: { Location: 'https://notify.example.com/v1/notifications' } });
  await assert.rejects(client(f).list(), (e) => e.code === 'redirect' && e.message.includes('https://notify.example.com'));
  assert.equal(f.calls.length, 1);
});

test('exportCsv returns text, delete returns nothing', async () => {
  const f = fake({ body: '﻿day,visitors\n2026-12-01,5\n', headers: { 'Content-Type': 'text/csv' } }, { status: 204, body: '' });
  const nc = client(f, { app: 'shop' });
  assert.match(await nc.exportCsv('days', { days: 7 }), /day,visitors/);
  assert.equal(f.calls[0].url, 'https://nc.test/v1/export?app=shop&what=days&days=7');
  assert.equal(await nc.delete('n1'), undefined);
});

test('userHash is HMAC-SHA256 in hex', async () => {
  assert.equal(await userHash('signing-secret', 42), createHmac('sha256', 'signing-secret').update('42').digest('hex'));
  assert.equal(await userHash('کلید', 'کاربر'), createHmac('sha256', 'کلید').update('کاربر').digest('hex'));
});

test('the constructor checks its arguments', () => {
  assert.throws(() => new NotifyCenter('', 'k'), TypeError);
  assert.throws(() => new NotifyCenter('https://x', ''), TypeError);
  assert.equal(new NotifyCenter('https://x///', 'k').server, 'https://x');
});
