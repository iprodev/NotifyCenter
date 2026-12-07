// The wrapper in a DOM (jsdom) with an SDK of our own: when it starts and
// stops the widget, and what the hooks give.
import { test, beforeEach, afterEach } from 'node:test';
import assert from 'node:assert/strict';
import { JSDOM } from 'jsdom';

const dom = new JSDOM('<!doctype html><html><body><div id="root"></div></body></html>', { url: 'https://site.test/' });
Object.assign(globalThis, { window: dom.window, document: dom.window.document, IS_REACT_ACT_ENVIRONMENT: true });
for (const k of ['navigator', 'HTMLElement', 'Node', 'MutationObserver']) {
  if (!(k in globalThis) || k === 'navigator') Object.defineProperty(globalThis, k, { value: dom.window[k], configurable: true });
}

const React = (await import('react')).default;
const { createRoot } = await import('react-dom/client');
const { act } = React;
const { NotifyCenterProvider, NotificationBell, useNotifications, useNotifyCenter, usePush } = await import('../notifycenter-react.js');
const h = React.createElement;

/** An SDK that records what is asked of it. */
function fakeSdk() {
  const sdk = {
    inits: [],
    live: () => sdk.inits.filter((i) => !i.destroyed),
    init(options) {
      const subs = {};
      const inst = {
        options, destroyed: false, calls: [], items: [], unread: 0, client: { loaded: false }, push: 'off',
        on(e, f) { (subs[e] ||= new Set()).add(f); return inst; },
        off(e, f) { subs[e]?.delete(f); return inst; },
        emit(e, data) { subs[e]?.forEach((f) => f(data)); },
        change(items) {
          inst.items = items;
          inst.unread = items.filter((i) => !i.state.read).length;
          inst.client.loaded = true;
          inst.emit('change', { items: inst.items, unread: inst.unread });
        },
        destroy() { inst.destroyed = true; },
        pushState: async () => inst.push,
        subscribePush: async () => { inst.push = 'on'; return true; },
        unsubscribePush: async () => { inst.push = 'off'; },
        refresh: async () => {},
        markAllRead: async () => { inst.calls.push(['markAllRead']); },
      };
      for (const m of ['markRead', 'markUnread', 'dismiss', 'track', 'setUser', 'setLocale', 'setTags', 'setVersion', 'open', 'close', 'toggle']) {
        inst[m] = (...args) => { inst.calls.push([m, ...args]); };
      }
      sdk.inits.push(inst);
      return inst;
    },
  };
  return sdk;
}

const item = (id, read = false) => ({ id, title: 'T ' + id, state: { read, seen: read, clicked: false, dismissed: false } });
const tick = () => act(async () => { await new Promise((r) => setTimeout(r, 0)); });

let root;
let seen;
beforeEach(() => { root = createRoot(document.getElementById('root')); seen = {}; });
afterEach(async () => { await act(async () => root.unmount()); });

function Probe() {
  seen.n = useNotifications();
  seen.nc = useNotifyCenter();
  seen.push = usePush();
  seen.renders = (seen.renders || 0) + 1;
  return h('p', { id: 'unread' }, seen.n.loaded ? String(seen.n.unread) : '…');
}

const render = (sdk, options, extra) => act(async () => {
  root.render(h(NotifyCenterProvider, { sdk, options, ...extra }, h(Probe), extra?.children));
});

test('starts once, follows changes and stops on unmount', async () => {
  const sdk = fakeSdk();
  await render(sdk, { key: 'pk_1', server: 'https://nc.test', user: '42', theme: 'dark' });
  await tick();
  assert.equal(sdk.inits.length, 1);
  const inst = sdk.inits[0];
  assert.equal(inst.options.key, 'pk_1');
  assert.equal(inst.options.theme, 'dark');
  assert.equal(seen.nc, inst);
  assert.equal(seen.n.loaded, false);
  assert.equal(document.getElementById('unread').textContent, '…');

  await act(async () => inst.change([item('a'), item('b', true)]));
  assert.equal(seen.n.unread, 1);
  assert.deepEqual(seen.n.items.map((i) => i.id), ['a', 'b']);
  assert.equal(document.getElementById('unread').textContent, '1');
  assert.notEqual(seen.n.items, inst.items, 'components get a copy they can keep');

  seen.n.markRead('a');
  seen.n.dismiss('b');
  seen.n.click('a');
  seen.n.open();
  await seen.n.markAllRead();
  assert.deepEqual(inst.calls, [['markRead', 'a'], ['dismiss', 'b'], ['track', 'a', 'click'], ['open'], ['markAllRead']]);

  await act(async () => root.unmount());
  assert.equal(inst.destroyed, true);
  root = createRoot(document.getElementById('root'));
});

test('a new user or locale goes to the running widget; other options start it again', async () => {
  const sdk = fakeSdk();
  const base = { key: 'pk_1', server: 'https://nc.test', user: '42', userHash: 'h1', locale: 'en', tags: ['a'] };
  await render(sdk, base);
  await tick();
  const inst = sdk.inits[0];
  assert.deepEqual(inst.calls, [], 'nothing is set again right after the start');

  // The same options in a new object change nothing.
  await render(sdk, { ...base, tags: ['a'] });
  await tick();
  assert.equal(sdk.inits.length, 1);
  assert.deepEqual(inst.calls, []);

  await render(sdk, { ...base, user: '43', userHash: 'h2' });
  await render(sdk, { ...base, user: '43', userHash: 'h2', locale: 'fa', tags: ['a', 'pro'], version: '2.0' });
  await render(sdk, { ...base, user: undefined, userHash: undefined, locale: 'fa', tags: ['a', 'pro'], version: '2.0' });
  await tick();
  assert.equal(sdk.inits.length, 1);
  assert.deepEqual(inst.calls, [['setUser', '43', 'h2'], ['setLocale', 'fa'], ['setTags', ['a', 'pro']], ['setVersion', '2.0'], ['setUser', null, undefined]]);

  await render(sdk, { ...base, theme: 'dark' });
  await tick();
  assert.equal(sdk.inits.length, 2);
  assert.equal(inst.destroyed, true);
  assert.equal(sdk.live().length, 1);
  assert.equal(sdk.live()[0].options.theme, 'dark');
});

test('callbacks may change without a new start, and the newest is called', async () => {
  const sdk = fakeSdk();
  const got = [];
  const base = { key: 'pk_1', server: 'https://nc.test' };
  await render(sdk, { ...base, onOpen: () => { got.push('first'); return false; }, onChange: () => got.push('change 1') });
  await tick();
  await render(sdk, { ...base, onOpen: () => { got.push('second'); return true; } });
  await tick();
  assert.equal(sdk.inits.length, 1);
  const o = sdk.inits[0].options;
  assert.equal(o.onOpen(item('a')), true);
  assert.equal(o.onAction({ label: 'x' }, item('a')), undefined);
  o.onChange({ items: [], unread: 0 });
  assert.deepEqual(got, ['second']);
});

test('the bell element goes to the widget, also when it appears later', async () => {
  const sdk = fakeSdk();
  const options = { key: 'pk_1', server: 'https://nc.test' };
  await render(sdk, options, { children: h(NotificationBell, { className: 'my-bell', key: 'bell' }) });
  await tick();
  assert.equal(sdk.inits.length, 1, 'a bell that is there from the start costs no second start');
  const el = document.querySelector('.my-bell');
  assert.ok(el);
  assert.equal(sdk.inits[0].options.bell, el);

  await render(sdk, options);
  await tick();
  assert.equal(sdk.inits.length, 2);
  assert.equal(sdk.inits[0].destroyed, true);
  assert.equal(sdk.inits[1].options.bell, undefined);

  await render(sdk, options, { children: h(NotificationBell, { id: 'later', key: 'bell' }) });
  await tick();
  assert.equal(sdk.inits.length, 3);
  assert.equal(sdk.inits[2].options.bell, document.getElementById('later'));
  assert.equal(sdk.live().length, 1);
});

test('usePush follows the browser', async () => {
  const sdk = fakeSdk();
  await render(sdk, { key: 'pk_1', server: 'https://nc.test' });
  await tick();
  assert.equal(seen.push.state, 'off');
  let ok;
  await act(async () => { ok = await seen.push.subscribe(); });
  assert.equal(ok, true);
  assert.equal(seen.push.state, 'on');
  await act(async () => { await seen.push.unsubscribe(); });
  assert.equal(seen.push.state, 'off');
});

test('strict mode leaves one widget running', async () => {
  const sdk = fakeSdk();
  await act(async () => {
    root.render(h(React.StrictMode, null, h(NotifyCenterProvider, { sdk, options: { key: 'pk_1', server: 'https://nc.test' } }, h(Probe), h(NotificationBell))));
  });
  await tick();
  assert.equal(sdk.live().length, 1);
  assert.ok(sdk.live()[0].options.bell);
});

test('loading the script fails loudly, and hooks need a provider', async () => {
  const errors = [];
  await act(async () => {
    root.render(h(NotifyCenterProvider, { options: { key: 'pk_1' }, onError: (e) => errors.push(e.message) }, h(Probe)));
  });
  await tick();
  assert.equal(errors.length, 1);
  assert.match(errors[0], /options\.server/);
  assert.match(seen.n.error.message, /options\.server/);
  assert.equal(seen.nc, null);

  const quiet = console.error;
  console.error = () => {};
  try {
    assert.throws(() => act(() => { createRoot(document.createElement('div')).render(h(Probe)); }), /NotifyCenterProvider/);
    assert.throws(() => act(() => { createRoot(document.createElement('div')).render(h(NotifyCenterProvider, { options: {} })); }), /options\.key/);
  } finally { console.error = quiet; }
});
