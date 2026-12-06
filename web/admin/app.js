// NotifyCenter admin panel. Plain ES modules, no build step.
import { t, setLang, lang, LANGS, num, dateTime, relTime } from './i18n.js';

// ---------------------------------------------------------------------------
// DOM helpers
// ---------------------------------------------------------------------------

/** h('div', {class: 'x', onclick: fn}, child, 'text', [more]) */
function h(tag, props, ...kids) {
  const el = document.createElement(tag);
  if (props) {
    for (const [k, v] of Object.entries(props)) {
      if (v == null || v === false) continue;
      if (k === 'class') el.className = v;
      else if (k === 'text') el.textContent = v;
      else if (k === 'html') el.innerHTML = v; // only ever used with our own icon markup
      else if (k.startsWith('on')) el.addEventListener(k.slice(2), v);
      else if (k === 'value') el.value = v;
      else if (k === 'checked') el.checked = !!v;
      else if (k === 'disabled') el.disabled = !!v;
      else if (k === 'selected') el.selected = !!v;
      else el.setAttribute(k, v === true ? '' : v);
    }
  }
  append(el, kids);
  return el;
}
function append(el, kids) {
  for (const k of kids.flat(Infinity)) {
    if (k == null || k === false) continue;
    el.appendChild(k instanceof Node ? k : document.createTextNode(String(k)));
  }
  return el;
}
function clear(el) { while (el.firstChild) el.removeChild(el.firstChild); return el; }

const PATHS = {
  dashboard: '<rect width="7" height="9" x="3" y="3" rx="1"/><rect width="7" height="5" x="14" y="3" rx="1"/><rect width="7" height="9" x="14" y="12" rx="1"/><rect width="7" height="5" x="3" y="16" rx="1"/>',
  bell: '<path d="M6 8a6 6 0 1 1 12 0c0 7 3 9 3 9H3s3-2 3-9"/><path d="M10.3 21a1.94 1.94 0 0 0 3.4 0"/>',
  apps: '<rect width="7" height="7" x="3" y="3" rx="1.5"/><rect width="7" height="7" x="14" y="3" rx="1.5"/><rect width="7" height="7" x="14" y="14" rx="1.5"/><rect width="7" height="7" x="3" y="14" rx="1.5"/>',
  settings: '<path d="M20 7h-9M14 17H5"/><circle cx="17" cy="17" r="3"/><circle cx="7" cy="7" r="3"/>',
  plus: '<path d="M5 12h14M12 5v14"/>',
  back: '<path d="m12 19-7-7 7-7M19 12H5"/>',
  search: '<circle cx="11" cy="11" r="8"/><path d="m21 21-4.3-4.3"/>',
  eye: '<path d="M2.06 12.35a1 1 0 0 1 0-.7 10.75 10.75 0 0 1 19.88 0 1 1 0 0 1 0 .7 10.75 10.75 0 0 1-19.88 0"/><circle cx="12" cy="12" r="3"/>',
  check: '<path d="M20 6 9 17l-5-5"/>',
  click: '<path d="M14 4.1 12 6M5.1 8l-2.9-.8M6 12l-1.9 2M7.2 2.2 8 5.1"/><path d="M9.04 9.75a.5.5 0 0 1 .7-.7l11 4.3a.5.5 0 0 1-.06.94l-4.34 1.13a1 1 0 0 0-.7.7l-1.13 4.34a.5.5 0 0 1-.94.06z"/>',
  x: '<path d="M18 6 6 18M6 6l12 12"/>',
  copy: '<rect width="14" height="14" x="8" y="8" rx="2"/><path d="M4 16c-1.1 0-2-.9-2-2V4c0-1.1.9-2 2-2h10c1.1 0 2 .9 2 2"/>',
  refresh: '<path d="M21 12a9 9 0 1 1-9-9c2.52 0 4.93 1 6.74 2.74L21 8"/><path d="M21 3v5h-5"/>',
  trash: '<path d="M3 6h18M19 6v14c0 1-1 2-2 2H7c-1 0-2-1-2-2V6M8 6V4c0-1 1-2 2-2h4c1 0 2 1 2 2v2"/>',
  edit: '<path d="M21.17 6.81a1 1 0 0 0-3.99-3.99L3.84 16.17a2 2 0 0 0-.5.83l-1.32 4.35a.5.5 0 0 0 .62.62l4.35-1.32a2 2 0 0 0 .83-.5z"/>',
  archive: '<rect width="20" height="5" x="2" y="3" rx="1"/><path d="M4 8v11a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8M10 12h4"/>',
  undo: '<path d="M9 14 4 9l5-5"/><path d="M4 9h10.5a5.5 5.5 0 0 1 0 11H11"/>',
  inbox: '<path d="M22 12h-6l-2 3h-4l-2-3H2"/><path d="M5.45 5.11 2 12v6a2 2 0 0 0 2 2h16a2 2 0 0 0 2-2v-6l-3.45-6.89A2 2 0 0 0 16.76 4H7.24a2 2 0 0 0-1.79 1.11"/>',
  toast: '<path d="M21 15a2 2 0 0 1-2 2H7l-4 4V5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2z"/>',
  banner: '<rect width="18" height="18" x="3" y="3" rx="2"/><path d="M3 9h18"/>',
  modal: '<rect width="18" height="18" x="3" y="3" rx="2"/><rect width="10" height="7" x="7" y="9" rx="1"/>',
  calendar: '<rect width="18" height="18" x="3" y="4" rx="2"/><path d="M16 2v4M8 2v4M3 10h18"/>',
  users: '<path d="M16 21v-2a4 4 0 0 0-4-4H6a4 4 0 0 0-4 4v2"/><circle cx="9" cy="7" r="4"/><path d="M22 21v-2a4 4 0 0 0-3-3.87M16 3.13a4 4 0 0 1 0 7.75"/>',
  key: '<path d="m15.5 7.5 2.3 2.3a1 1 0 0 0 1.4 0l2.1-2.1a1 1 0 0 0 0-1.4L19 4M21 2l-9.6 9.6"/><circle cx="7.5" cy="15.5" r="5.5"/>',
  globe: '<circle cx="12" cy="12" r="10"/><path d="M12 2a14.5 14.5 0 0 0 0 20 14.5 14.5 0 0 0 0-20M2 12h20"/>',
  code: '<path d="m16 18 6-6-6-6M8 6l-6 6 6 6"/>',
  chevron: '<path d="m9 18 6-6-6-6"/>',
  sun: '<circle cx="12" cy="12" r="4"/><path d="M12 2v2M12 20v2M4.93 4.93l1.41 1.41M17.66 17.66l1.41 1.41M2 12h2M20 12h2M6.34 17.66l-1.41 1.41M19.07 4.93l-1.41 1.41"/>',
  moon: '<path d="M12 3a6 6 0 0 0 9 9 9 9 0 1 1-9-9Z"/>',
  logout: '<path d="M9 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h4M16 17l5-5-5-5M21 12H9"/>',
  external: '<path d="M15 3h6v6M10 14 21 3M18 13v6a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h6"/>',
  chart: '<path d="M3 3v16a2 2 0 0 0 2 2h16"/><path d="M18 17V9"/><path d="M13 17V5"/><path d="M8 17v-3"/>',
  send: '<path d="M14.54 21.69a.5.5 0 0 0 .94-.03l6.5-19a.5.5 0 0 0-.64-.64l-19 6.5a.5.5 0 0 0-.03.94l7.93 3.18a2 2 0 0 1 1.11 1.11z"/><path d="m21.85 2.15-10.94 10.93"/>',
  link: '<path d="M10 13a5 5 0 0 0 7.54.54l3-3a5 5 0 0 0-7.07-7.07l-1.72 1.71"/><path d="M14 11a5 5 0 0 0-7.54-.54l-3 3a5 5 0 0 0 7.07 7.07l1.71-1.71"/>',
  phone: '<rect width="14" height="20" x="5" y="2" rx="2"/><path d="M12 18h.01"/>',
  shield: '<path d="M20 13c0 5-3.5 7.5-7.66 8.95a1 1 0 0 1-.67-.01C7.5 20.5 4 18 4 13V6a1 1 0 0 1 1-1c2 0 4.5-1.2 6.24-2.72a1.17 1.17 0 0 1 1.52 0C14.51 3.81 17 5 19 5a1 1 0 0 1 1 1z"/>',
  ring: '<path d="M10.27 21a2 2 0 0 0 3.46 0M22 8c0-2.3-.8-4.3-2-6M3.26 15.33A1 1 0 0 0 4 17h16a1 1 0 0 0 .74-1.67C19.41 13.96 18 12.5 18 8A6 6 0 0 0 6 8c0 4.5-1.41 5.96-2.74 7.33M4 2C2.8 3.7 2 5.7 2 8"/>',
  clock: '<circle cx="12" cy="12" r="10"/><path d="M12 6v6l4 2"/>',
  lock: '<rect width="18" height="11" x="3" y="11" rx="2"/><path d="M7 11V7a5 5 0 0 1 10 0v4"/>',
  info: '<circle cx="12" cy="12" r="10"/><path d="M12 16v-4M12 8h.01"/>',
  success: '<circle cx="12" cy="12" r="10"/><path d="m9 12 2 2 4-4"/>',
  warning: '<path d="m21.73 18-8-14a2 2 0 0 0-3.48 0l-8 14A2 2 0 0 0 4 21h16a2 2 0 0 0 1.73-3"/><path d="M12 9v4M12 17h.01"/>',
  error: '<circle cx="12" cy="12" r="10"/><path d="m15 9-6 6M9 9l6 6"/>',
};

function icon(name, size = 20, cls = '') {
  const span = document.createElement('span');
  span.innerHTML = `<svg xmlns="http://www.w3.org/2000/svg" width="${size}" height="${size}" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" class="${cls}">${PATHS[name] || ''}</svg>`;
  return span.firstChild;
}

const DISPLAY_ICON = { inbox: 'inbox', toast: 'toast', banner: 'banner', modal: 'modal' };

// ---------------------------------------------------------------------------
// State, preferences and API
// ---------------------------------------------------------------------------

const store = {
  get(k, d) { try { return localStorage.getItem(k) ?? d; } catch { return d; } },
  set(k, v) { try { localStorage.setItem(k, v); } catch { /* ignore */ } },
};

const state = {
  session: null,
  apps: null,
  theme: store.get('nc-admin-theme', 'auto'),
};

setLang(document.documentElement.lang || 'en');

function applyTheme() {
  const dark = state.theme === 'dark' || (state.theme === 'auto' && matchMedia('(prefers-color-scheme: dark)').matches);
  document.documentElement.setAttribute('data-theme', dark ? 'dark' : 'light');
}
matchMedia('(prefers-color-scheme: dark)').addEventListener('change', applyTheme);

class ApiError extends Error {
  constructor(status, code, message, fields) {
    super(message);
    this.status = status;
    this.code = code;
    this.fields = fields || [];
  }
}

async function api(method, path, body) {
  let res;
  try {
    res = await fetch(path, {
      method,
      credentials: 'same-origin',
      headers: { 'X-Requested-With': 'NotifyCenter', ...(body !== undefined ? { 'Content-Type': 'application/json' } : {}) },
      body: body !== undefined ? JSON.stringify(body) : undefined,
    });
  } catch {
    throw new ApiError(0, 'network', t('networkError'));
  }
  if (res.status === 204) return null;
  let data = null;
  try { data = await res.json(); } catch { /* empty body */ }
  if (!res.ok) {
    const e = (data && data.error) || {};
    if (res.status === 401 && !path.startsWith('/v1/auth/')) {
      state.session = null;
      route();
    }
    throw new ApiError(res.status, e.code || 'error', e.message || t('errorGeneric'), e.fields);
  }
  return data;
}

async function loadApps(force) {
  if (!state.apps || force) state.apps = (await api('GET', '/v1/apps')).items;
  return state.apps;
}

// ---------------------------------------------------------------------------
// Feedback: snackbars, dialogs, clipboard
// ---------------------------------------------------------------------------

let snackHost;
function snack(message, isError) {
  if (!snackHost) { snackHost = h('div', { class: 'snack', role: 'status', 'aria-live': 'polite' }); document.body.appendChild(snackHost); }
  const node = h('div', { class: isError ? 'err' : '' }, isError ? icon('error', 18) : icon('check', 18), message);
  snackHost.appendChild(node);
  setTimeout(() => node.remove(), isError ? 5000 : 2600);
}

function showError(err) { snack(err && err.message ? err.message : t('errorGeneric'), true); }

/** Opens a dialog. build(close) returns {title, text, body, actions:[{label, cls, onClick}]} */
function dialog(spec) {
  return new Promise((resolve) => {
    const prev = document.activeElement;
    const close = (value) => {
      backdrop.remove();
      document.removeEventListener('keydown', onKey);
      if (prev && prev.focus) prev.focus();
      resolve(value);
    };
    const onKey = (e) => { if (e.key === 'Escape') close(undefined); };
    const s = spec(close);
    const foot = h('div', { class: 'df' }, (s.actions || []).map((a) => h('button', {
      type: a.submit ? 'submit' : 'button', class: 'btn ' + (a.cls || ''), disabled: a.disabled,
      onclick: a.submit ? null : () => a.onClick ? a.onClick(close) : close(a.value),
    }, a.label)));
    const form = h('form', { class: 'dialog', role: 'dialog', 'aria-modal': 'true', onsubmit: (e) => { e.preventDefault(); if (s.onSubmit) s.onSubmit(close); } },
      h('div', { class: 'dh' }, h('h2', { text: s.title }), s.text ? h('p', { text: s.text }) : null),
      s.body ? h('div', { class: 'db' }, s.body) : h('div', { class: 'db', style: 'padding-top:4px' }),
      foot);
    const backdrop = h('div', { class: 'dialog-backdrop', onclick: (e) => { if (e.target === backdrop) close(undefined); } }, form);
    document.body.appendChild(backdrop);
    document.addEventListener('keydown', onKey);
    setTimeout(() => { const f = form.querySelector('input, textarea, .btn.primary, .btn.danger'); if (f) f.focus(); }, 30);
  });
}

function confirmDialog({ title, text, confirm, danger, requireText }) {
  return dialog((close) => {
    let input = null;
    const ok = { label: confirm || t('confirm'), cls: danger ? 'danger solid' : 'primary', submit: true, disabled: !!requireText };
    if (requireText) {
      input = h('input', { class: 'input mono', autocomplete: 'off', spellcheck: 'false', placeholder: requireText, dir: 'ltr',
        oninput: () => { form().querySelector('[type=submit]').disabled = input.value.trim() !== requireText; } });
    }
    const form = () => input.closest('form');
    return {
      title, text, body: input,
      actions: [{ label: t('cancel'), value: false }, ok],
      onSubmit: (c) => { if (!requireText || input.value.trim() === requireText) c(true); },
    };
  });
}

async function copyText(text, btn) {
  try {
    await navigator.clipboard.writeText(text);
  } catch {
    const ta = h('textarea', { style: 'position:fixed;opacity:0' });
    ta.value = text;
    document.body.appendChild(ta);
    ta.select();
    try { document.execCommand('copy'); } catch { /* ignore */ }
    ta.remove();
  }
  snack(t('copied'));
  if (btn) { btn.classList.add('on'); setTimeout(() => btn.classList.remove('on'), 1200); }
}

function copyBtn(getText, label) {
  const b = h('button', { type: 'button', class: label ? 'btn sm' : 'icon-btn sm', title: t('copy'), 'aria-label': t('copy'),
    onclick: (e) => { e.preventDefault(); copyText(typeof getText === 'function' ? getText() : getText, b); } },
  icon('copy', 16), label || null);
  return b;
}

// ---------------------------------------------------------------------------
// Router and layout
// ---------------------------------------------------------------------------

const root = document.getElementById('app');
let shell = null;
let viewToken = 0;

function parseHash() {
  const raw = location.hash.replace(/^#\/?/, '');
  const [path, qs] = raw.split('?');
  const parts = path.split('/').filter(Boolean).map(decodeURIComponent);
  return { parts, query: new URLSearchParams(qs || '') };
}

function go(path) { location.hash = '#/' + path; }

const NAV = [
  { key: 'dashboard', path: '', icon: 'dashboard' },
  { key: 'notifications', path: 'notifications', icon: 'bell' },
  { key: 'analytics', path: 'analytics', icon: 'chart' },
  { key: 'apps', path: 'apps', icon: 'apps' },
  { key: 'settings', path: 'settings', icon: 'settings' },
];

function buildShell() {
  const nav = (cls) => NAV.map((n) => h('a', { href: '#/' + n.path, 'data-nav': n.key, class: cls },
    cls === 'tab' ? h('span', { class: 'pill' }, icon(n.icon, 21)) : icon(n.icon, 19), h('span', { text: t(n.key) })));
  const topTitle = h('h1');
  const topBack = h('span');
  const topActions = h('div', { class: 'actions-row' });
  const main = h('main', { class: 'main', id: 'main' });
  const topbar = h('header', { class: 'topbar' }, topBack, topTitle, topActions);
  const el = h('div', { class: 'shell' },
    h('aside', { class: 'sidebar' },
      h('div', { class: 'brand' }, h('div', { class: 'logo' }, icon('bell', 17)), 'NotifyCenter'),
      h('nav', null, nav('')),
      h('div', { class: 'grow' }),
      h('div', { class: 'foot ltr', text: state.session && state.session.version ? 'v' + state.session.version.replace(/^v/, '') : '' })),
    h('div', null, topbar, main),
    h('nav', { class: 'tabbar' }, nav('tab')));
  window.addEventListener('scroll', () => topbar.classList.toggle('scrolled', window.scrollY > 4), { passive: true });
  return { el, main, topTitle, topBack, topActions, topbar };
}

function setTop({ title, back, actions, nav }) {
  document.title = title ? `${title} · NotifyCenter` : 'NotifyCenter';
  shell.topTitle.textContent = title || '';
  clear(shell.topBack);
  if (back) {
    shell.topBack.appendChild(h('a', { class: 'icon-btn back', href: '#/' + back, 'aria-label': t('back') }, icon('back', 22, 'flip')));
  }
  clear(shell.topActions);
  append(shell.topActions, actions || []);
  shell.el.querySelectorAll('[data-nav]').forEach((a) => a.classList.toggle('on', a.dataset.nav === nav));
}

function loading() { return h('div', { class: 'center' }, h('div', { class: 'spinner' })); }

function errorBox(err, retry) {
  return h('div', { class: 'card empty' },
    h('div', { class: 'ill' }, icon('error', 28)),
    h('h3', { text: err.message || t('errorGeneric') }),
    retry ? h('button', { class: 'btn', onclick: retry }, icon('refresh', 16), t('retry')) : null);
}

async function route() {
  const token = ++viewToken;
  if (!state.session) {
    try {
      const s = await api('GET', '/v1/auth/session');
      if (!s.authenticated) { state.sessionInfo = s; return viewLogin(); }
      state.session = s;
    } catch (err) {
      clear(root).appendChild(h('div', { class: 'login' }, errorBox(err, route)));
      return;
    }
  }
  if (!shell || !root.contains(shell.el)) {
    shell = buildShell();
    clear(root).appendChild(shell.el);
  }
  const { parts, query } = parseHash();
  const main = shell.main;
  clear(main).appendChild(loading());
  window.scrollTo(0, 0);
  const views = {
    '': viewDashboard,
    notifications: viewNotifications,
    compose: viewCompose,
    n: viewDetail,
    apps: viewApps,
    analytics: viewAnalytics,
    settings: viewSettings,
  };
  const view = views[parts[0] || ''] || viewDashboard;
  try {
    const node = await view(parts.slice(1), query);
    if (token !== viewToken) return;
    clear(main);
    if (node) main.appendChild(node);
  } catch (err) {
    if (token !== viewToken) return;
    if (err.status === 401) return;
    clear(main).appendChild(errorBox(err, route));
  }
}

window.addEventListener('hashchange', route);

// ---------------------------------------------------------------------------
// Site statistics
// ---------------------------------------------------------------------------

const AN_PERIODS = [[1, 'today'], [7, 'days7'], [30, 'days30'], [90, 'days90']];

function flag(code) {
  return /^[A-Z]{2}$/.test(code) ? String.fromCodePoint(...[...code].map((c) => 0x1F1A5 + c.charCodeAt(0))) : '🌐';
}

function regionName(code) {
  try { return new Intl.DisplayNames([lang() === 'fa' ? 'fa' : 'en'], { type: 'region' }).of(code); } catch { return code; }
}

function change(now, before) {
  if (!before) return null;
  const p = Math.round(((now - before) / before) * 100);
  return { text: (p > 0 ? '+' : '') + num(p) + '%', up: p >= 0 };
}

/** A card with tabs of top lists, each row with a bar for its share. */
function topCard(title, ic, tabs) {
  let active = 0;
  const body = h('div', { class: 'toplist' });
  const tabsEl = tabs.length > 1 ? h('div', { class: 'tabs', style: 'margin-bottom:8px' }) : null;
  const draw = () => {
    if (tabsEl) {
      clear(tabsEl);
      tabs.forEach((tb, i) => tabsEl.appendChild(h('button', { type: 'button', class: 'chip' + (i === active ? ' on' : ''), onclick: () => { active = i; draw(); } }, tb.label)));
    }
    clear(body);
    const tb = tabs[active];
    if (!tb.rows.length) { body.appendChild(h('div', { class: 'hint', style: 'padding:12px 0', text: t('noData') })); return; }
    const max = Math.max(...tb.rows.map((r) => r[tb.metric] || 0), 1);
    body.appendChild(h('div', { class: 'tl-head' }, h('span', { text: tb.col }), h('span', { text: tb.metricLabel })));
    tb.rows.forEach((r) => body.appendChild(h('div', { class: 'tl-row', title: r.value },
      h('i', { class: 'tl-bar', style: `width:${Math.max(2, (100 * (r[tb.metric] || 0)) / max)}%` }),
      h('span', { class: 'tl-label' + (tb.ltr ? ' ltr' : '') }, tb.label2 ? tb.label2(r) : (r.value || '—')),
      h('b', { text: tb.fmt ? tb.fmt(r) : num(r[tb.metric] || 0) }))));
  };
  draw();
  return h('div', { class: 'card' }, h('div', { class: 'card-head' }, icon(ic, 18), h('h2', { text: title })), h('div', { class: 'card-body' }, tabsEl, body));
}

function analyticsTabs(active) {
  return h('div', { class: 'tabs an-tabs' }, [['', 'statsTab', 'chart'], ['segments', 'segments', 'users'], ['automations', 'automations', 'send']].map(([path, key, ic]) =>
    h('a', { class: 'chip' + (active === path ? ' on' : ''), href: '#/analytics' + (path ? '/' + path : '') }, icon(ic, 14), t(key))));
}

async function viewAnalytics(parts, query) {
  if (parts[0] === 'segments') return viewSegments(parts.slice(1), query);
  if (parts[0] === 'automations') return viewAutomations(parts.slice(1), query);
  const apps = await loadApps();
  setTop({ title: t('analytics'), nav: 'analytics' });
  if (!apps.length) return onboarding();
  let appId = query.get('app') || store.get('nc-admin-last-app') || apps[0].id;
  if (!apps.some((a) => a.id === appId)) appId = apps[0].id;
  let days = Number(store.get('nc-admin-an-days')) || 7;
  const box = h('div', { class: 'stack' });
  const appSel = h('select', { class: 'select', style: 'width:auto;max-width:60vw', 'aria-label': t('app'), onchange: () => { appId = appSel.value; store.set('nc-admin-last-app', appId); load(); } },
    apps.map((a) => h('option', { value: a.id, text: a.name, selected: a.id === appId })));
  const periods = h('div', { class: 'seg' }, AN_PERIODS.map(([d, k]) => h('button', { type: 'button', class: d === days ? 'on' : '',
    onclick: (e) => { days = d; store.set('nc-admin-an-days', String(d)); periods.querySelectorAll('button').forEach((b) => b.classList.toggle('on', b === e.target)); load(); } }, t(k))));
  const head = h('div', { class: 'an-head' }, appSel, periods,
    h('button', { type: 'button', class: 'icon-btn', title: t('refresh'), 'aria-label': t('refresh'), onclick: () => load() }, icon('refresh', 18)));

  async function enable() {
    try { await api('PATCH', '/v1/apps/' + encodeURIComponent(appId), { analytics: { enabled: true } }); state.apps = null; snack(t('updated')); route(); } catch (err) { showError(err); }
  }

  async function load() {
    clear(box).appendChild(loading());
    const app = (await loadApps()).find((a) => a.id === appId) || apps[0];
    let rep;
    try { rep = await api('GET', `/v1/analytics?app=${encodeURIComponent(appId)}&days=${days}`); } catch (err) { clear(box).appendChild(errorBox(err, load)); return; }
    clear(box);
    if (!app.analytics?.enabled) {
      box.appendChild(h('div', { class: 'card empty', style: 'padding:36px 20px' },
        h('div', { class: 'ill' }, icon('chart', 28)),
        h('h3', { text: t('statsOff') }),
        h('p', { text: t('statsOffText') }),
        h('button', { class: 'btn primary', onclick: enable }, t('statsTurnOn'))));
      if (!rep.totals.pageviews) return;
    }
    const tt = rep.totals, pv = rep.previous;
    const tile = (label, value, ic, delta, fmt) => h('div', { class: 'card stat' },
      h('div', { class: 'k' }, icon(ic, 15), label),
      h('div', { class: 'v', text: fmt ? fmt(value) : num(value) }),
      delta ? h('div', { class: 's ' + (delta.up ? 'up' : 'down'), text: delta.text }) : h('div', { class: 's', text: ' ' }));
    const pct = (f) => num(Math.round(f * 100)) + '%';
    box.appendChild(h('div', { class: 'stats an-stats' },
      tile(t('visitors'), tt.visitors, 'users', change(tt.visitors, pv.visitors)),
      tile(t('pageviews'), tt.pageviews, 'eye', change(tt.pageviews, pv.pageviews)),
      tile(t('visits'), tt.sessions, 'link', change(tt.sessions, pv.sessions)),
      tile(t('bounceRate'), tt.bounceRate, 'undo', null, pct),
      tile(t('pagesPerVisit'), tt.pagesPerSession, 'apps', null, (v) => num(v)),
      tile(t('onlineNow'), rep.current, 'ring', null)));
    box.appendChild(h('div', { class: 'card' },
      h('div', { class: 'card-head' }, h('h2', { text: t('visitors') }), h('span', { class: 'sub', text: t(AN_PERIODS.find(([d]) => d === days)[1]) })),
      h('div', { class: 'card-body' },
        chart(rep.days, { a: 'pageviews', b: 'visitors', tip: (d) => `${d.day}: ${t('visitors')} ${num(d.visitors)}, ${t('pageviews')} ${num(d.pageviews)}` }),
        h('div', { class: 'legend', style: 'margin-top:10px' },
          h('span', null, h('i', { style: 'background:color-mix(in srgb, var(--accent) 28%, transparent)' }), t('pageviews')),
          h('span', null, h('i', { style: 'background:var(--accent)' }), t('visitors'))))));
    const L = rep.lists;
    const views = { metric: 'hits', metricLabel: t('pageviews') };
    const visits = { metric: 'sessions', metricLabel: t('visits') };
    box.appendChild(h('div', { class: 'grid two' },
      topCard(t('pages'), 'eye', [
        { label: t('topPages'), rows: L.page, col: t('page'), ltr: true, ...views },
        { label: t('entryPages'), rows: L.entry, col: t('page'), ltr: true, ...visits }]),
      topCard(t('sources'), 'link', [
        { label: t('sources'), rows: L.source, col: t('source'), label2: (r) => r.value || t('direct'), ...visits },
        { label: t('campaigns'), rows: L.campaign, col: t('campaign'), ...visits },
        { label: t('mediums'), rows: L.medium, col: t('medium'), ...visits }]),
      topCard(t('devices'), 'phone', [
        { label: t('deviceTypes'), rows: L.device, col: t('device'), label2: (r) => t('dev-' + r.value) || r.value, ...visits },
        { label: t('browsers'), rows: L.browser, col: t('browser'), ...visits },
        { label: t('systems'), rows: L.os, col: t('system'), ...visits }]),
      topCard(t('countries'), 'globe', [
        { label: t('countries'), rows: L.country, col: t('country'), label2: (r) => r.value ? `${flag(r.value)} ${regionName(r.value)}` : t('unknown'), ...visits }]),
      topCard(t('notificationConversions'), 'bell', [
        { label: t('notificationConversions'), rows: L.conversion || [], col: t('notification'), metric: 'hits', metricLabel: t('conversions'),
          label2: (r) => [h('a', { href: '#/n/' + encodeURIComponent(r.value), text: (rep.titles || {})[r.value] || r.value }),
            r.amount ? h('small', { class: 'tl-sub', text: `${t('value')}: ${num(Math.round(r.amount * 100) / 100)}` }) : null] }]),
      topCard(t('events'), 'click', [
        { label: t('events'), rows: L.event, col: t('event'), metric: 'hits', metricLabel: t('count'),
          label2: (r) => [h('span', { text: r.value }), r.amount ? h('small', { class: 'tl-sub', text: `${t('value')}: ${num(Math.round(r.amount * 100) / 100)}` }) : null] }]),
      h('div', { class: 'card' },
        h('div', { class: 'card-head' }, icon('users', 18), h('h2', { text: t('knownUsers') })),
        h('div', { class: 'card-body' },
          h('div', { class: 'an-users' },
            h('div', null, h('b', { text: num(rep.users.active) }), h('span', { text: t('activeUsers') })),
            h('div', null, h('b', { text: num(rep.users.new) }), h('span', { text: t('newUsers') })),
            h('div', null, h('b', { text: num(rep.users.total) }), h('span', { text: t('totalUsers') }))),
          h('div', { class: 'hint', style: 'margin-top:10px', text: t('knownUsersHint') })))));
  }
  load();
  return h('div', { class: 'stack' }, analyticsTabs(''), head, box);
}

// ---- Segments ----

const COND_TYPES = ['inactive', 'active', 'new', 'visited', 'notVisited', 'did', 'didNot'];

// iso wraps user text (paths, event names) in a first-strong isolate so
// it doesn't reorder the Persian around it.
const iso = (v) => `\u2068${v}\u2069`;

function condText(c) {
  const days = t('inDays', { n: num(c.days) });
  switch (c.type) {
    case 'visited': case 'notVisited': return `${t('cond-' + c.type)} ${iso(c.path + (c.match === 'prefix' ? '*' : ''))} · ${days}`;
    case 'did': return `${t('cond-did')} ${iso(c.event)}${c.min > 1 ? ' ×' + num(c.min) : ''} · ${days}`;
    case 'didNot': return `${t('cond-didNot')} ${iso(c.event)} · ${days}`;
    default: return `${t('cond-' + c.type)} · ${days}`;
  }
}

function appPicker(apps, appId, onChange) {
  return h('select', { class: 'select', style: 'width:auto;max-width:70vw', 'aria-label': t('app'), onchange: (e) => { store.set('nc-admin-last-app', e.target.value); onChange(e.target.value); } },
    apps.map((a) => h('option', { value: a.id, text: a.name, selected: a.id === appId })));
}

function pickApp(apps, query) {
  let id = query.get('app') || store.get('nc-admin-last-app') || apps[0].id;
  if (!apps.some((a) => a.id === id)) id = apps[0].id;
  return id;
}

async function viewSegments(parts, query) {
  const apps = await loadApps();
  if (!apps.length) { setTop({ title: t('segments'), nav: 'analytics' }); return onboarding(); }
  if (parts[0]) return segmentEditor(parts[0], apps, query);
  let appId = pickApp(apps, query);
  setTop({ title: t('segments'), nav: 'analytics', actions: [h('a', { class: 'btn primary sm', href: '#/analytics/segments/new?app=' + encodeURIComponent(appId) }, icon('plus', 16), h('span', { text: t('newSegment') }))] });
  const box = h('div', { class: 'stack' });
  const load = async () => {
    clear(box).appendChild(loading());
    const res = await api('GET', `/v1/segments?app=${encodeURIComponent(appId)}&count=1`);
    clear(box);
    if (!res.items.length) {
      box.appendChild(h('div', { class: 'card empty', style: 'padding:36px 20px' }, h('div', { class: 'ill' }, icon('users', 28)),
        h('h3', { text: t('noSegments') }), h('p', { text: t('segmentsIntro') }),
        h('a', { class: 'btn primary', href: '#/analytics/segments/new?app=' + encodeURIComponent(appId) }, icon('plus', 16), t('newSegment'))));
      return;
    }
    box.appendChild(h('div', { class: 'card' }, h('div', { class: 'list' }, res.items.map((g) => h('div', { class: 'row-item' },
      h('a', { class: 'grow', href: '#/analytics/segments/' + encodeURIComponent(g.id) },
        h('div', { class: 'title', text: g.name }),
        h('div', { class: 'hint', text: g.rules.conditions.map(condText).join(g.rules.match === 'any' ? ` ${t('or')} ` : ` ${t('and')} `) })),
      h('span', { class: 'badge plain', text: t('usersCount', { n: num(g.users ?? 0) }) }),
      h('a', { class: 'btn sm', href: `#/compose?app=${encodeURIComponent(g.app)}&segment=${encodeURIComponent(g.id)}`, title: t('sendToSegment') }, icon('send', 15)))))));
  };
  load();
  return h('div', { class: 'stack' }, analyticsTabs('segments'),
    h('div', { class: 'an-head' }, appPicker(apps, appId, (v) => { appId = v; go('analytics/segments?app=' + encodeURIComponent(v)); })),
    h('div', { class: 'hint', text: t('segmentsHint') }), box);
}

async function segmentEditor(id, apps, query) {
  const isNew = id === 'new';
  let seg = isNew ? { app: pickApp(apps, query), name: '', rules: { match: 'all', conditions: [{ type: 'inactive', days: 7 }] } }
    : (await api('GET', '/v1/segments/' + encodeURIComponent(id))).segment;
  setTop({ title: isNew ? t('newSegment') : seg.name, back: 'analytics/segments?app=' + encodeURIComponent(seg.app), nav: 'analytics' });
  const rules = JSON.parse(JSON.stringify(seg.rules));
  const name = h('input', { class: 'input', value: seg.name, maxlength: 80, dir: 'auto', required: true });
  const condBox = h('div', { class: 'stack', style: 'gap:10px' });
  const countEl = h('div', { class: 'seg-count' });
  const errEl = h('div', { class: 'err-text', hidden: true });
  let timer = null;
  const refreshCount = () => {
    clearTimeout(timer);
    timer = setTimeout(async () => {
      try {
        const r = await api('POST', '/v1/segments/preview', { app: seg.app, rules });
        clear(countEl).appendChild(h('span', null, h('b', { text: num(r.users) }), ' ', t('matchingUsers')));
        if (r.sample.length) countEl.appendChild(h('div', { class: 'hint ltr', text: r.sample.slice(0, 6).join(', ') + (r.users > 6 ? '…' : '') }));
      } catch (err) { clear(countEl).appendChild(h('span', { class: 'err-text', text: fieldErrors(err) })); }
    }, 350);
  };
  const matchSeg = h('div', { class: 'seg' }, [['all', t('matchAll')], ['any', t('matchAny')]].map(([v, label]) => h('button', {
    type: 'button', class: rules.match === v ? 'on' : '',
    onclick: (e) => { rules.match = v; matchSeg.querySelectorAll('button').forEach((b) => b.classList.toggle('on', b === e.target)); refreshCount(); } }, label)));
  const drawConds = () => {
    clear(condBox);
    rules.conditions.forEach((c, i) => {
      const set = (k, v) => { c[k] = v; refreshCount(); };
      const typeSel = h('select', { class: 'select', onchange: (e) => { c.type = e.target.value; drawConds(); refreshCount(); } },
        COND_TYPES.map((k) => h('option', { value: k, text: t('cond-' + k), selected: c.type === k })));
      const days = h('input', { class: 'input', type: 'number', min: 1, max: 400, inputmode: 'numeric', dir: 'ltr', style: 'max-width:90px', value: c.days, oninput: (e) => set('days', Number(e.target.value) || 1) });
      const extra = [];
      if (c.type === 'visited' || c.type === 'notVisited') {
        extra.push(h('input', { class: 'input mono', dir: 'ltr', placeholder: '/pricing', value: c.path || '', oninput: (e) => set('path', e.target.value) }));
        extra.push(sw(t('includeSubpages'), c.match === 'prefix', (v) => set('match', v ? 'prefix' : 'exact')));
      }
      if (c.type === 'did' || c.type === 'didNot') {
        extra.push(h('input', { class: 'input', dir: 'ltr', placeholder: 'purchase', value: c.event || '', oninput: (e) => set('event', e.target.value) }));
        if (c.type === 'did') extra.push(h('label', { class: 'inline-field' }, t('atLeast'), h('input', { class: 'input', type: 'number', min: 1, inputmode: 'numeric', dir: 'ltr', style: 'max-width:80px', value: c.min || 1, oninput: (e) => set('min', Number(e.target.value) || 1) }), t('times')));
      }
      condBox.appendChild(h('div', { class: 'cond' },
        h('div', { class: 'cond-head' }, typeSel,
          rules.conditions.length > 1 ? h('button', { type: 'button', class: 'icon-btn', 'aria-label': t('remove'), onclick: () => { rules.conditions.splice(i, 1); drawConds(); refreshCount(); } }, icon('x', 16)) : null),
        extra,
        h('label', { class: 'inline-field' }, t('inLast'), days, t('daysWord'))));
    });
    if (rules.conditions.length < 10) {
      condBox.appendChild(h('button', { type: 'button', class: 'btn sm', onclick: () => { rules.conditions.push({ type: 'visited', days: 7, path: '/', match: 'exact' }); drawConds(); refreshCount(); } }, icon('plus', 14), t('addCondition')));
    }
  };
  drawConds();
  refreshCount();
  const save = async (e) => {
    e.preventDefault();
    errEl.hidden = true;
    try {
      const body = { name: name.value, rules };
      const saved = isNew ? await api('POST', '/v1/segments', { app: seg.app, ...body }) : await api('PATCH', '/v1/segments/' + encodeURIComponent(id), body);
      snack(t('saved'));
      go('analytics/segments/' + encodeURIComponent(saved.id));
    } catch (ex) { errEl.textContent = fieldErrors(ex); errEl.hidden = false; }
  };
  const del = async () => {
    if (!(await confirmDialog({ title: t('deleteSegment'), text: t('deleteSegmentText'), confirm: t('delete'), danger: true }))) return;
    try { await api('DELETE', '/v1/segments/' + encodeURIComponent(id)); go('analytics/segments?app=' + encodeURIComponent(seg.app)); } catch (err) { showError(err); }
  };
  return h('form', { class: 'stack', onsubmit: save },
    h('div', { class: 'card' }, h('div', { class: 'card-body' },
      h('div', { class: 'field' }, h('label', { class: 'label', text: t('segmentName') }), name),
      h('div', { class: 'field' }, h('span', { class: 'label', text: t('usersWho') }), matchSeg),
      condBox,
      h('div', { class: 'hint', style: 'margin-top:12px', text: t('segmentKnownHint') }))),
    h('div', { class: 'card pad' }, countEl),
    errEl,
    h('div', { class: 'actions-row', style: 'justify-content:space-between' },
      isNew ? h('span') : h('button', { type: 'button', class: 'btn danger sm', onclick: del }, icon('trash', 15), t('delete')),
      h('div', { class: 'actions-row' },
        isNew ? null : h('a', { class: 'btn', href: `#/compose?app=${encodeURIComponent(seg.app)}&segment=${encodeURIComponent(id)}` }, icon('send', 15), t('sendToSegment')),
        h('button', { type: 'submit', class: 'btn primary' }, t('save')))));
}

// ---- Automations ----

function triggerText(a) {
  const tr = a.trigger;
  let s = tr.type === 'event' ? t('trig-event', { e: iso(tr.event) }) : tr.type === 'pageview' ? t('trig-pageview', { p: iso(tr.path + (tr.match === 'prefix' ? '*' : '')) }) : t('trig-inactive', { n: num(tr.days) });
  if (a.delayMinutes) s += ' · ' + t('afterDelay', { d: delayText(a.delayMinutes) });
  if (a.unless) s += ' · ' + t('unlessText', { e: iso(a.unless) });
  return s;
}

function delayText(m) {
  if (m % 1440 === 0) return t('nDays', { n: num(m / 1440) });
  if (m % 60 === 0) return t('nHours', { n: num(m / 60) });
  return t('nMinutes', { n: num(m) });
}

async function viewAutomations(parts, query) {
  const apps = await loadApps();
  if (!apps.length) { setTop({ title: t('automations'), nav: 'analytics' }); return onboarding(); }
  if (parts[0]) return automationEditor(parts[0], apps, query);
  let appId = pickApp(apps, query);
  setTop({ title: t('automations'), nav: 'analytics', actions: [h('a', { class: 'btn primary sm', href: '#/analytics/automations/new?app=' + encodeURIComponent(appId) }, icon('plus', 16), h('span', { text: t('newAutomation') }))] });
  const box = h('div', { class: 'stack' });
  const load = async () => {
    clear(box).appendChild(loading());
    const res = await api('GET', `/v1/automations?app=${encodeURIComponent(appId)}`);
    clear(box);
    if (!res.items.length) {
      box.appendChild(h('div', { class: 'card empty', style: 'padding:36px 20px' }, h('div', { class: 'ill' }, icon('send', 28)),
        h('h3', { text: t('noAutomations') }), h('p', { text: t('automationsIntro') }),
        h('a', { class: 'btn primary', href: '#/analytics/automations/new?app=' + encodeURIComponent(appId) }, icon('plus', 16), t('newAutomation'))));
      return;
    }
    box.appendChild(h('div', { class: 'card' }, h('div', { class: 'list' }, res.items.map((a) => h('div', { class: 'row-item' },
      h('a', { class: 'grow', href: '#/analytics/automations/' + encodeURIComponent(a.id) },
        h('div', { class: 'title', text: a.name }),
        h('div', { class: 'hint', text: triggerText(a) }),
        h('div', { class: 'hint', text: t('sentCount', { n: num(a.sent) }) + (a.pending ? ' · ' + t('waitingCount', { n: num(a.pending) }) : '') })),
      h('label', { class: 'switch only' }, h('input', { type: 'checkbox', role: 'switch', 'aria-label': t('enabled'), checked: a.enabled,
        onchange: async (e) => {
          try { await api('PATCH', '/v1/automations/' + encodeURIComponent(a.id), { enabled: e.target.checked }); snack(t('updated')); } catch (err) { e.target.checked = !e.target.checked; showError(err); }
        } })))))));
  };
  load();
  return h('div', { class: 'stack' }, analyticsTabs('automations'),
    h('div', { class: 'an-head' }, appPicker(apps, appId, (v) => { appId = v; go('analytics/automations?app=' + encodeURIComponent(v)); })),
    h('div', { class: 'hint', text: t('automationsHint') }), box);
}

async function automationEditor(id, apps, query) {
  const isNew = id === 'new';
  const a = isNew ? { app: pickApp(apps, query), name: '', enabled: true, trigger: { type: 'event', event: 'signup' }, delayMinutes: 0, unless: '', cooldownDays: 7,
    notification: { display: 'toast', level: 'info', title: '', body: '', url: '', push: true } }
    : await api('GET', '/v1/automations/' + encodeURIComponent(id));
  setTop({ title: isNew ? t('newAutomation') : a.name, back: 'analytics/automations?app=' + encodeURIComponent(a.app), nav: 'analytics' });
  const tr = { ...a.trigger };
  const n = { display: 'toast', level: 'info', title: '', body: '', url: '', push: false, ...a.notification };
  let unit = a.delayMinutes % 1440 === 0 && a.delayMinutes ? 1440 : a.delayMinutes % 60 === 0 && a.delayMinutes ? 60 : 1;
  const errEl = h('div', { class: 'err-text', hidden: true });
  const input = (obj, key, attrs = {}) => h('input', { class: 'input', value: obj[key] ?? '', ...attrs, oninput: (e) => { obj[key] = attrs.type === 'number' ? Number(e.target.value) : e.target.value; } });
  const name = input(a, 'name', { maxlength: 80, dir: 'auto', required: true });
  const trigBox = h('div');
  const drawTrigger = () => {
    clear(trigBox);
    const typeSel = h('select', { class: 'select', onchange: (e) => { tr.type = e.target.value; drawTrigger(); } },
      ['event', 'pageview', 'inactive'].map((k) => h('option', { value: k, text: t('trigType-' + k), selected: tr.type === k })));
    trigBox.appendChild(h('div', { class: 'field' }, h('span', { class: 'label', text: t('when') }), typeSel));
    if (tr.type === 'event') trigBox.appendChild(h('div', { class: 'field' }, h('label', { class: 'label', text: t('event') }), input(tr, 'event', { dir: 'ltr', placeholder: 'signup' })));
    if (tr.type === 'pageview') trigBox.appendChild(h('div', { class: 'field' }, h('label', { class: 'label', text: t('page') }), input(tr, 'path', { dir: 'ltr', placeholder: '/pricing', class: 'input mono' }),
      sw(t('includeSubpages'), tr.match === 'prefix', (v) => { tr.match = v ? 'prefix' : 'exact'; })));
    if (tr.type === 'inactive') trigBox.appendChild(h('div', { class: 'field' }, h('label', { class: 'inline-field' }, t('notBackFor'), input(tr, 'days', { type: 'number', min: 1, max: 365, dir: 'ltr', style: 'max-width:90px' }), t('daysWord'))));
  };
  drawTrigger();
  const delayVal = { v: a.delayMinutes / unit };
  const delayIn = input(delayVal, 'v', { type: 'number', min: 0, dir: 'ltr', style: 'max-width:100px' });
  const unitSel = h('select', { class: 'select', style: 'width:auto', onchange: (e) => { unit = Number(e.target.value); } },
    [[1, t('minutes')], [60, t('hours')], [1440, t('daysWord')]].map(([v, l]) => h('option', { value: v, text: l, selected: unit === v })));
  const displaySel = h('select', { class: 'select', onchange: (e) => { n.display = e.target.value; } }, ['inbox', 'toast', 'banner', 'modal'].map((d) => h('option', { value: d, text: t(d), selected: n.display === d })));
  const levelSel = h('select', { class: 'select', onchange: (e) => { n.level = e.target.value; } }, ['info', 'success', 'warning', 'error'].map((l) => h('option', { value: l, text: t(l), selected: n.level === l })));
  const body = h('textarea', { class: 'textarea', rows: 3, dir: 'auto', oninput: (e) => { n.body = e.target.value; } });
  body.value = n.body || '';
  const ttl = { days: n.ttl ? Math.round(n.ttl / 864) / 100 : 0 };
  const save = async (e) => {
    e.preventDefault();
    errEl.hidden = true;
    const payload = {
      name: a.name, enabled: a.enabled, trigger: tr, delayMinutes: Math.round((Number(delayVal.v) || 0) * unit), unless: a.unless || '',
      cooldownDays: Number(a.cooldownDays) || 0,
      notification: { ...a.notification, display: n.display, level: n.level, title: n.title, body: n.body, url: (n.url || '').trim(), push: !!n.push,
        ttl: Math.round((Number(ttl.days) || 0) * 86400) },
    };
    try {
      const saved = isNew ? await api('POST', '/v1/automations', { app: a.app, ...payload }) : await api('PATCH', '/v1/automations/' + encodeURIComponent(id), payload);
      snack(t('saved'));
      go('analytics/automations/' + encodeURIComponent(saved.id));
    } catch (ex) { errEl.textContent = fieldErrors(ex); errEl.hidden = false; window.scrollTo(0, document.body.scrollHeight); }
  };
  const del = async () => {
    if (!(await confirmDialog({ title: t('deleteAutomation'), text: t('deleteAutomationText'), confirm: t('delete'), danger: true }))) return;
    try { await api('DELETE', '/v1/automations/' + encodeURIComponent(id)); go('analytics/automations?app=' + encodeURIComponent(a.app)); } catch (err) { showError(err); }
  };
  return h('form', { class: 'stack', onsubmit: save },
    h('div', { class: 'card' }, h('div', { class: 'card-body' },
      h('div', { class: 'field' }, h('label', { class: 'label', text: t('automationName') }), name),
      sw(t('enabled'), a.enabled, (v) => { a.enabled = v; }),
      isNew ? null : h('div', { class: 'hint', style: 'margin-top:6px', text: t('sentCount', { n: num(a.sent) }) + (a.pending ? ' · ' + t('waitingCount', { n: num(a.pending) }) : '') }))),
    h('div', { class: 'card' }, h('div', { class: 'card-head' }, icon('ring', 18), h('h2', { text: t('trigger') })), h('div', { class: 'card-body' },
      trigBox,
      h('div', { class: 'field' }, h('span', { class: 'label', text: t('waitBefore') }), h('div', { class: 'inline-field' }, delayIn, unitSel), h('div', { class: 'hint', text: t('waitHint') })),
      h('div', { class: 'field' }, h('label', { class: 'label', text: t('unlessLabel') }), input(a, 'unless', { dir: 'ltr', placeholder: 'purchase' }), h('div', { class: 'hint', text: t('unlessHint') })),
      h('div', { class: 'field' }, h('label', { class: 'inline-field' }, t('cooldownLabel'), input(a, 'cooldownDays', { type: 'number', min: 0, max: 365, dir: 'ltr', style: 'max-width:90px' }), t('daysWord')),
        h('div', { class: 'hint', text: t('cooldownHint') })))),
    h('div', { class: 'card' }, h('div', { class: 'card-head' }, icon('bell', 18), h('h2', { text: t('whatToSend') })), h('div', { class: 'card-body' },
      h('div', { class: 'row' }, h('div', { class: 'field' }, h('span', { class: 'label', text: t('display') }), displaySel), h('div', { class: 'field' }, h('span', { class: 'label', text: t('level') }), levelSel)),
      h('div', { class: 'field' }, h('label', { class: 'label', text: t('title') }), input(n, 'title', { maxlength: 200, dir: 'auto', required: true })),
      h('div', { class: 'field' }, h('label', { class: 'label', text: t('body') }), body),
      h('div', { class: 'field' }, h('label', { class: 'label', text: t('link') }), input(n, 'url', { dir: 'ltr', inputmode: 'url', placeholder: 'https://…' })),
      h('div', { class: 'field' }, h('label', { class: 'inline-field' }, t('ttlLabel'), input(ttl, 'days', { type: 'number', min: 0, max: 365, step: 'any', dir: 'ltr', style: 'max-width:90px' }), t('ttlAfter')),
        h('div', { class: 'hint', text: t('ttlHint') })),
      sw(t('sendPush'), !!n.push, (v) => { n.push = v; }),
      h('div', { class: 'hint', style: 'margin-top:8px', text: t('automationKnownHint') }))),
    errEl,
    h('div', { class: 'actions-row', style: 'justify-content:space-between' },
      isNew ? h('span') : h('button', { type: 'button', class: 'btn danger sm', onclick: del }, icon('trash', 15), t('delete')),
      h('button', { type: 'submit', class: 'btn primary' }, t('save'))));
}

// ---------------------------------------------------------------------------
// Login
// ---------------------------------------------------------------------------

function viewLogin() {
  shell = null;
  document.title = t('signIn') + ' · NotifyCenter';
  const pw = h('input', { class: 'input', type: 'password', autocomplete: 'current-password', required: true, id: 'pw', dir: 'ltr' });
  const err = h('div', { class: 'err-text', hidden: true });
  const btn = h('button', { class: 'btn primary block', type: 'submit' }, t('signIn'));
  const form = h('form', {
    onsubmit: async (e) => {
      e.preventDefault();
      btn.disabled = true;
      btn.textContent = t('signingIn');
      err.hidden = true;
      try {
        await api('POST', '/v1/auth/login', { password: pw.value });
        state.session = null;
        state.apps = null;
        await route();
      } catch (ex) {
        err.textContent = ex.code === 'wrong_password' ? t('wrongPassword') : ex.code === 'locked' || ex.status === 429 ? t('lockedOut') : ex.message;
        err.hidden = false;
        btn.disabled = false;
        btn.textContent = t('signIn');
        pw.select();
      }
    },
  },
  h('div', { class: 'field' }, h('label', { class: 'label', for: 'pw', text: t('password') }), pw, err),
  h('div', { style: 'margin-top:16px' }, btn));
  const langSwitch = h('div', { class: 'seg' }, Object.entries(LANGS).map(([code, name]) => h('button', {
    type: 'button', class: lang() === code ? 'on' : '', onclick: () => { store.set('nc-admin-lang', code); setLang(code); viewLogin(); },
  }, name)));
  clear(root).appendChild(h('div', { class: 'login' },
    h('div', null,
      h('div', { class: 'card' },
        h('div', { class: 'logo' }, icon('bell', 26)),
        h('h1', { text: 'NotifyCenter' }),
        h('p', { text: t('signInHint') }),
        form),
      h('div', { class: 'foot' }, langSwitch))));
  setTimeout(() => pw.focus(), 50);
}

// ---------------------------------------------------------------------------
// Shared bits for notifications
// ---------------------------------------------------------------------------

function statusBadge(status) {
  const key = { active: 'active', scheduled: 'scheduled', draft: 'draft', expired: 'expired', archived: 'archived' }[status] || status;
  return h('span', { class: 'badge st-' + status, text: t(key) });
}

function kindIcon(n) {
  return h('div', { class: 'kind lv-' + n.level, title: t(n.display) }, icon(DISPLAY_ICON[n.display] || 'bell', 19));
}

function scheduleText(n) {
  if (n.status === 'scheduled') return t('startsIn', { t: relTime(n.startsAt) });
  if (n.status === 'expired' && n.endsAt) return t('endedAgo', { t: relTime(n.endsAt) });
  if (n.status === 'active' && n.endsAt) return t('endsIn', { t: relTime(n.endsAt) });
  return relTime(n.createdAt);
}

function notificationRow(n) {
  const s = n.stats || {};
  return h('a', { class: 'list-item', href: '#/n/' + n.id },
    kindIcon(n),
    h('div', { class: 'grow' },
      h('div', { class: 'ttl', dir: 'auto', text: n.title }),
      h('div', { class: 'meta' },
        statusBadge(n.status),
        h('span', { class: 'm ltr', text: n.app }),
        h('span', { class: 'm' }, icon('clock', 13), scheduleText(n)),
        h('span', { class: 'm', title: t('seen') }, icon('eye', 13), num(s.seen || 0)),
        s.clicked ? h('span', { class: 'm', title: t('clicked') }, icon('click', 13), num(s.clicked)) : null)),
    icon('chevron', 18, 'flip'));
}

async function renderPreview(box, input, opts = {}) {
  const NC = window.NotifyCenter;
  if (!NC) return;
  try {
    const locale = opts.locale || '';
    const item = await api('POST', '/v1/preview' + (locale ? '?locale=' + encodeURIComponent(locale) : ''), input);
    clear(box);
    NC.preview(box, item, { theme: opts.theme || document.documentElement.getAttribute('data-theme'), locale: locale || lang() });
  } catch (err) {
    clear(box).appendChild(h('div', { class: 'hint', style: 'padding:24px;text-align:center', text: err.fields && err.fields.length ? t('fixErrors') : err.message }));
  }
}

function previewPanel(getInput, locales, opts = {}) {
  let theme = document.documentElement.getAttribute('data-theme');
  let locale = '';
  const box = h('div', { class: 'preview-box' + (theme === 'dark' ? ' dark-bg' : '') });
  const themeSeg = h('div', { class: 'seg' });
  const locSel = h('select', { class: 'select', style: 'width:auto;min-height:34px;padding-top:4px;padding-bottom:4px;font-size:13.5px', onchange: () => { locale = locSel.value; refresh(); } });
  const fillLocales = (list) => {
    clear(locSel).appendChild(h('option', { value: '', text: t('defaultLang') }));
    for (const l of list) locSel.appendChild(h('option', { value: l, text: l, selected: l === locale }));
    if (!list.includes(locale)) locale = '';
    locSel.hidden = list.length === 0;
  };
  const drawTheme = () => {
    clear(themeSeg);
    for (const [k, ic] of [['light', 'sun'], ['dark', 'moon']]) {
      themeSeg.appendChild(h('button', { type: 'button', class: theme === k ? 'on' : '', title: t(k), 'aria-label': t(k),
        onclick: () => { theme = k; box.classList.toggle('dark-bg', k === 'dark'); drawTheme(); refresh(); } }, icon(ic, 15)));
    }
  };
  let timer;
  const refresh = () => {
    clearTimeout(timer);
    timer = setTimeout(() => renderPreview(box, getInput(), { theme, locale }), 250);
  };
  drawTheme();
  fillLocales(locales || []);
  const node = h('div', { class: 'card' },
    h('div', { class: 'card-head' }, h('h3', { text: t('preview') }), locSel, themeSeg),
    h('div', { class: 'card-body' }, box));
  refresh();
  return { node, refresh, setLocales: fillLocales };
}

// ---------------------------------------------------------------------------
// Dashboard
// ---------------------------------------------------------------------------

async function viewDashboard() {
  setTop({ title: t('dashboard'), nav: 'dashboard', actions: [h('a', { class: 'btn primary sm', href: '#/compose' }, icon('plus', 16), h('span', { text: t('newNotification') }))] });
  const [overview, apps, recent] = await Promise.all([
    api('GET', '/v1/overview?days=14'),
    loadApps(true),
    api('GET', '/v1/notifications?limit=6'),
  ]);
  if (!apps.length) return onboarding();

  const stat = (label, value, ic, sub) => h('div', { class: 'card stat' },
    h('div', { class: 'k' }, icon(ic, 15), label), h('div', { class: 'v', text: num(value) }), sub ? h('div', { class: 's', text: sub }) : null);
  const p = overview.period;
  const pct = (a, b) => b ? Math.round((a / b) * 100) + '%' : '—';

  return h('div', { class: 'stack' },
    h('div', { class: 'stats' },
      stat(t('active'), overview.active, 'bell'),
      stat(t('scheduled'), overview.scheduled, 'calendar'),
      stat(t('drafts'), overview.draft, 'edit'),
      stat(t('users'), overview.users, 'users', t('last14'))),
    h('div', { class: 'grid two' },
      h('div', { class: 'card' },
        h('div', { class: 'card-head' }, h('h2', { text: t('activity') }), h('span', { class: 'sub', text: t('last14') })),
        h('div', { class: 'card-body' },
          chart(overview.days),
          h('div', { class: 'legend', style: 'margin-top:10px;justify-content:space-between;flex-wrap:wrap' },
            h('div', { class: 'legend' },
              h('span', null, h('i', { style: 'background:color-mix(in srgb, var(--accent) 28%, transparent)' }), `${t('seen')} ${num(p.seen)}`),
              h('span', null, h('i', { style: 'background:var(--accent)' }), `${t('clicked')} ${num(p.clicked)}`)),
            h('span', { text: `${t('read')} ${pct(p.read, p.seen)} · ${t('clicked')} ${pct(p.clicked, p.seen)}` })))),
      h('div', { class: 'card' },
        h('div', { class: 'card-head' }, h('h2', { text: t('recent') }), h('a', { class: 'btn ghost sm', href: '#/notifications' }, t('viewAll'))),
        recent.items.length
          ? h('div', { class: 'list', style: 'margin-top:8px' }, recent.items.map(notificationRow))
          : h('div', { class: 'empty' }, h('p', { text: t('noNotifications') }), h('a', { class: 'btn primary', href: '#/compose' }, icon('plus', 16), t('newNotification'))))),
    h('div', { class: 'card' },
      h('div', { class: 'card-head' }, h('h2', { text: t('apps') }), h('a', { class: 'btn ghost sm', href: '#/apps' }, t('viewAll'))),
      h('div', { class: 'list', style: 'margin-top:8px' }, apps.map(appRow))));
}

function onboarding() {
  return h('div', { class: 'card empty', style: 'padding:48px 20px' },
    h('div', { class: 'ill' }, icon('apps', 30)),
    h('h3', { text: t('getStarted') }),
    h('p', { text: t('getStartedText') }),
    h('button', { class: 'btn primary', onclick: createAppDialog }, icon('plus', 16), t('createFirstApp')));
}

function chart(days, { a = 'seen', b = 'clicked', tip } = {}) {
  const W = 560, H = 170, padB = 22, padT = 8;
  const max = Math.max(1, ...days.map((d) => d[a]));
  const every = Math.max(1, Math.ceil(days.length / 14));
  const bw = W / days.length;
  const ns = 'http://www.w3.org/2000/svg';
  const svg = document.createElementNS(ns, 'svg');
  svg.setAttribute('viewBox', `0 0 ${W} ${H}`);
  svg.setAttribute('class', 'chart');
  svg.setAttribute('role', 'img');
  const add = (tag, attrs, text) => {
    const e = document.createElementNS(ns, tag);
    for (const k in attrs) e.setAttribute(k, attrs[k]);
    if (text != null) e.textContent = text;
    svg.appendChild(e);
    return e;
  };
  for (let i = 1; i <= 3; i++) {
    const y = padT + ((H - padB - padT) * i) / 4;
    add('line', { x1: 0, x2: W, y1: y, y2: y, class: 'grid-line' });
  }
  const rtl = document.documentElement.dir === 'rtl';
  days.forEach((d, i) => {
    const idx = rtl ? days.length - 1 - i : i;
    const x = idx * bw;
    const hs = ((H - padB - padT) * d[a]) / max;
    const hc = ((H - padB - padT) * d[b]) / max;
    const g = add('g', {});
    const bar = (cls, hh) => {
      const r = document.createElementNS(ns, 'rect');
      Object.entries({ x: x + bw * 0.18, y: H - padB - hh, width: bw * 0.64, height: Math.max(hh, d[a] ? 2 : 0), rx: Math.min(4, bw / 5), class: cls }).forEach(([k, v]) => r.setAttribute(k, v));
      g.appendChild(r);
    };
    bar('bar-seen', hs);
    bar('bar-click', hc);
    const title = document.createElementNS(ns, 'title');
    title.textContent = tip ? tip(d) : `${d.day}: ${t('seen')} ${d.seen}, ${t('clicked')} ${d.clicked}`;
    g.appendChild(title);
    if (i % (days.length <= 7 ? 1 : Math.max(2, every)) === 0) {
      const label = new Intl.DateTimeFormat(lang() === 'fa' ? 'fa-IR' : 'en-GB', { day: 'numeric', timeZone: 'UTC' }).format(new Date(d.day + 'T00:00:00Z'));
      add('text', { x: x + bw / 2, y: H - 6, 'text-anchor': 'middle', class: 'axis' }, label);
    }
  });
  return svg;
}

// ---------------------------------------------------------------------------
// Notifications list
// ---------------------------------------------------------------------------

async function viewNotifications(_, query) {
  const apps = await loadApps();
  const filter = { status: query.get('status') || 'all', app: query.get('app') || '', q: query.get('q') || '' };
  const newBtn = () => h('a', { class: 'btn primary sm', href: '#/compose' + (filter.app ? '?app=' + encodeURIComponent(filter.app) : '') }, icon('plus', 16), h('span', { text: t('newNotification') }));
  setTop({ title: t('notifications'), nav: 'notifications', actions: [newBtn()] });

  const tabs = h('div', { class: 'tabs' });
  const drawTabs = () => {
    clear(tabs);
    for (const s of ['all', 'active', 'scheduled', 'draft', 'expired', 'archived']) {
      tabs.appendChild(h('button', { class: 'chip' + (s === filter.status ? ' on' : ''), onclick: () => { filter.status = s; drawTabs(); reload(); } }, t(s === 'draft' ? 'drafts' : s)));
    }
  };
  const search = h('input', { class: 'input', type: 'search', placeholder: t('searchPlaceholder'), value: filter.q, enterkeyhint: 'search', 'aria-label': t('search') });
  let st;
  search.addEventListener('input', () => { clearTimeout(st); st = setTimeout(() => { filter.q = search.value.trim(); reload(); }, 350); });
  const appSel = h('select', { class: 'select', 'aria-label': t('app'), onchange: () => { filter.app = appSel.value; reload(); } },
    h('option', { value: '', text: t('allApps') }), apps.map((a) => h('option', { value: a.id, text: a.name, selected: a.id === filter.app })));

  const body = h('div');
  const more = h('button', { class: 'btn block', hidden: true }, t('loadMore'));
  let listEl, cursor = '', token = 0;
  const load = async (tok) => {
    const p = new URLSearchParams({ limit: '30' });
    if (filter.status !== 'all') p.set('status', filter.status);
    if (filter.app) p.set('app', filter.app);
    if (filter.q) p.set('q', filter.q);
    if (cursor) p.set('cursor', cursor);
    more.disabled = true;
    const res = await api('GET', '/v1/notifications?' + p);
    if (tok !== token) return;
    res.items.forEach((n) => listEl.appendChild(notificationRow(n)));
    cursor = res.nextCursor;
    more.hidden = !cursor;
    more.disabled = false;
    if (!listEl.children.length) {
      clear(body).appendChild(h('div', { class: 'card empty' },
        h('div', { class: 'ill' }, icon('bell', 28)), h('p', { text: t('noNotifications') }), newBtn()));
    }
  };
  const reload = async () => {
    const tok = ++token;
    const p = new URLSearchParams();
    if (filter.status !== 'all') p.set('status', filter.status);
    if (filter.app) p.set('app', filter.app);
    if (filter.q) p.set('q', filter.q);
    history.replaceState(null, '', '#/notifications' + (p.toString() ? '?' + p : ''));
    setTop({ title: t('notifications'), nav: 'notifications', actions: [newBtn()] });
    cursor = '';
    listEl = h('div', { class: 'list' });
    clear(body).appendChild(h('div', { class: 'card' }, listEl));
    more.hidden = true;
    try { await load(tok); } catch (err) { if (tok === token) clear(body).appendChild(errorBox(err, reload)); }
  };
  more.addEventListener('click', () => load(token).catch(showError));
  drawTabs();
  listEl = h('div', { class: 'list' });
  body.appendChild(h('div', { class: 'card' }, listEl));
  await load(token);
  return h('div', null,
    tabs,
    h('div', { class: 'toolbar' }, h('div', { class: 'search' }, icon('search', 17), search), apps.length > 1 ? appSel : null),
    body,
    h('div', { style: 'margin-top:12px' }, more));
}

// ---------------------------------------------------------------------------
// Composer
// ---------------------------------------------------------------------------

const COMMON_LOCALES = ['fa', 'ckb', 'kmr', 'ar', 'en', 'sv', 'de', 'tr'];
const PLATFORMS = ['web', 'android', 'ios', 'windows', 'macos', 'linux'];

// Display settings (appearance) of toasts, banners and modals.
const POSITIONS = {
  toast: ['top-start', 'top-center', 'top-end', 'bottom-start', 'bottom-center', 'bottom-end'],
  banner: ['top', 'bottom'],
  modal: ['center', 'top', 'bottom'],
};
const blankLook = () => ({ position: '', size: '', duration: '', delay: '' });
const lookFrom = (a) => ({ position: a?.position || '', size: a?.size || '', duration: a?.duration ?? '', delay: a?.delay ?? '' });
const lookNum = (v) => (v === '' || v == null ? null : Number(v));
/** All fields, empty ones cleared, for a notification. */
const lookPayload = (l) => ({ position: l.position || '', size: l.size || '', duration: lookNum(l.duration), delay: lookNum(l.delay) });
/** Only the fields that are set, for an app's defaults. */
function lookCompact(l) {
  const out = {};
  if (l.position) out.position = l.position;
  if (l.size) out.size = l.size;
  if (lookNum(l.duration) != null) out.duration = lookNum(l.duration);
  if (lookNum(l.delay) != null) out.delay = lookNum(l.delay);
  return out;
}

/**
 * Inputs for the appearance of one display type. inherited holds what
 * applies when a field is left empty (the app's defaults); inheritLabel
 * names it in the lists.
 */
function lookFields(display, look, onChange, { inherited = {}, inheritLabel, errors = {} } = {}) {
  const posSel = h('select', { class: 'select' + (errors.position ? ' invalid' : ''), onchange: () => { look.position = posSel.value; onChange(); } },
    h('option', { value: '', text: inherited.position ? `${inheritLabel} (${t('pos-' + inherited.position)})` : inheritLabel, selected: !look.position }),
    POSITIONS[display].map((p) => h('option', { value: p, text: t('pos-' + p), selected: look.position === p })));
  const sizes = h('div', { class: 'seg' }, [['', inherited.size ? `${inheritLabel} (${t('size-' + inherited.size)})` : inheritLabel], ['small', t('size-small')], ['medium', t('size-medium')], ['large', t('size-large')]].map(([v, label]) =>
    h('button', { type: 'button', class: look.size === v ? 'on' : '', onclick: (e) => {
      look.size = v;
      e.target.parentNode.querySelectorAll('button').forEach((b) => b.classList.toggle('on', b === e.target));
      onChange();
    } }, label)));
  const numInput = (key, placeholder) => h('input', {
    class: 'input' + (errors[key] ? ' invalid' : ''), type: 'number', min: 0, max: 3600, step: 1, inputmode: 'numeric', dir: 'ltr', style: 'max-width:140px',
    value: look[key], placeholder, oninput: (e) => { look[key] = e.target.value; onChange(); },
  });
  const durDefault = inherited.duration ?? (display === 'toast' ? 6 : null);
  const fieldOf = (label, control, hint, error) => h('div', { class: 'field' }, h('label', { class: 'label', text: label }), control,
    error ? h('div', { class: 'err-text', text: error }) : hint ? h('div', { class: 'hint', text: hint }) : null);
  return [
    fieldOf(t('position'), posSel, display === 'toast' ? t('positionHint') : '', errors.position),
    h('div', { class: 'field' }, h('span', { class: 'label', text: t('size') }), sizes, errors.size ? h('div', { class: 'err-text', text: errors.size }) : null),
    h('div', { class: 'row' },
      fieldOf(t('showFor'), numInput('duration', durDefault == null ? t('untilClosedShort') : String(durDefault)), t(display === 'toast' ? 'showForToastHint' : 'showForHint'), errors.duration),
      fieldOf(t('delay'), numInput('delay', String(inherited.delay ?? 0)), t('delayHint'), errors.delay)),
  ];
}

function toLocalInput(iso) {
  if (!iso) return '';
  const d = new Date(iso);
  const pad = (n) => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

function fromNotification(n, duplicate) {
  return {
    app: n.app, display: n.display, level: n.level, title: n.title, body: n.body, format: n.format,
    translations: JSON.parse(JSON.stringify(n.translations || {})),
    imageUrl: n.imageUrl, url: n.url || '', push: !!n.push, actions: (n.actions || []).map((a) => ({ ...a })),
    data: JSON.stringify(n.data || {}, null, 2), priority: n.priority, dismissible: n.dismissible, inbox: n.inbox,
    startMode: duplicate || new Date(n.startsAt) <= new Date() ? (duplicate ? 'now' : 'keep') : 'later',
    startsAt: toLocalInput(n.startsAt), keepStartsAt: n.startsAt,
    endMode: n.endsAt && !duplicate ? 'custom' : 'never', endsAt: duplicate ? '' : toLocalInput(n.endsAt),
    audience: n.target.segment ? 'segment' : n.target.users.length ? 'users' : 'all', users: n.target.users.join('\n'), segment: n.target.segment || '',
    platforms: [...n.target.platforms], locales: n.target.locales.join(', '), tags: n.target.tags.join(', '),
    minVersion: n.target.minVersion, maxVersion: n.target.maxVersion, draft: n.draft, look: lookFrom(n.appearance),
  };
}

function blankForm(app) {
  return {
    app: app || '', display: 'inbox', level: 'info', title: '', body: '', format: 'text', translations: {},
    imageUrl: '', url: '', push: false, actions: [], data: '{}', priority: 0, dismissible: true, inbox: null,
    appMode: 'one', apps: [], startMode: 'now', startsAt: '', endMode: 'never', endsAt: '', audience: 'all', users: '', segment: '',
    platforms: [], locales: '', tags: '', minVersion: '', maxVersion: '', draft: false, look: blankLook(),
  };
}

const splitList = (s) => String(s || '').split(/[\s,،]+/).map((x) => x.trim()).filter(Boolean);

function buildPayload(f, { forPreview } = {}) {
  let data = {};
  try { data = JSON.parse(f.data || '{}'); } catch { data = forPreview ? {} : undefined; }
  const p = {
    app: f.app || undefined,
    display: f.display, level: f.level, title: f.title, body: f.body, format: f.format,
    translations: {}, imageUrl: f.imageUrl, url: (f.url || '').trim(),
    actions: f.actions.filter((a) => a.label.trim()).map((a) => ({ id: a.id || undefined, label: a.label, url: a.url || undefined })),
    data, priority: Number(f.priority) || 0, dismissible: f.dismissible,
  };
  if (f.display !== 'inbox' && f.inbox != null) p.inbox = f.inbox;
  if (f.display !== 'inbox') p.appearance = lookPayload(f.look);
  for (const [loc, tr] of Object.entries(f.translations)) {
    const actions = (tr.actions || []).slice(0, p.actions.length);
    if (tr.title || tr.body || actions.some(Boolean)) p.translations[loc] = { title: tr.title || undefined, body: tr.body || undefined, actions };
  }
  if (forPreview) return p;
  const now = new Date();
  let start = now;
  if (f.startMode === 'later' && f.startsAt) { start = new Date(f.startsAt); p.startsAt = start.toISOString(); }
  else if (f.startMode === 'keep' && f.keepStartsAt) { start = new Date(f.keepStartsAt); p.startsAt = f.keepStartsAt; }
  else p.startsAt = now.toISOString();
  const durations = { '1h': 3600e3, '1d': 86400e3, '7d': 7 * 86400e3 };
  if (durations[f.endMode]) p.endsAt = new Date(Math.max(start.getTime(), now.getTime()) + durations[f.endMode]).toISOString();
  else if (f.endMode === 'custom' && f.endsAt) p.endsAt = new Date(f.endsAt).toISOString();
  else p.endsAt = null;
  p.target = {
    users: f.audience === 'users' ? splitList(f.users) : [],
    segment: f.audience === 'segment' ? f.segment : '',
    platforms: f.platforms, locales: splitList(f.locales), tags: splitList(f.tags),
    minVersion: f.minVersion.trim(), maxVersion: f.maxVersion.trim(),
  };
  p.draft = !!f.draft;
  p.push = !!f.push;
  return p;
}

const segCache = {};

async function viewCompose(parts, query) {
  const editId = parts[0] || '';
  const fromId = query.get('from');
  const apps = await loadApps();
  if (!apps.length) {
    setTop({ title: t('newNotification'), back: 'notifications', nav: 'notifications' });
    return onboarding();
  }
  let f;
  let original = null;
  if (editId) {
    original = await api('GET', '/v1/notifications/' + encodeURIComponent(editId));
    f = fromNotification(original, false);
  } else if (fromId) {
    f = fromNotification(await api('GET', '/v1/notifications/' + encodeURIComponent(fromId)), true);
    f.draft = false;
  } else {
    f = blankForm(query.get('app') || (apps.length === 1 ? apps[0].id : store.get('nc-admin-last-app', '')));
    if (!apps.some((a) => a.id === f.app)) f.app = apps.length === 1 ? apps[0].id : '';
    if (query.get('user')) { f.audience = 'users'; f.users = query.get('user'); f.push = true; }
    if (query.get('segment')) { f.audience = 'segment'; f.segment = query.get('segment'); }
  }
  setTop({ title: editId ? t('editNotification') : t('newNotification'), back: editId ? 'n/' + editId : 'notifications', nav: 'notifications' });

  let errors = {};
  let activeLoc = '';
  const formEl = h('div', { class: 'stack' });
  const preview = previewPanel(() => buildPayload(f, { forPreview: true }), Object.keys(f.translations));
  const changed = () => preview.refresh();

  // Input bound to a key of an object.
  const bind = (obj, key, attrs = {}, tag = 'input') => {
    const el = h(tag, { class: (tag === 'textarea' ? 'textarea' : 'input') + (attrs.mono ? ' mono' : ''), value: obj[key] ?? '', ...attrs,
      oninput: (e) => { obj[key] = e.target.value; e.target.classList.remove('invalid'); changed(); } });
    if (attrs.mono) el.removeAttribute('mono');
    return el;
  };
  const field = (label, control, { hint, optional, error, id } = {}) => h('div', { class: 'field' },
    h('label', { class: 'label', for: id }, label, optional ? h('span', { class: 'opt', text: '· ' + t('optional') }) : null),
    control,
    error ? h('div', { class: 'err-text', text: error }) : hint ? h('div', { class: 'hint', text: hint }) : null);
  const err = (k) => errors[k];
  const markInvalid = (el, k) => { if (errors[k]) el.classList.add('invalid'); return el; };

  const render = () => {
    const y = window.scrollY;
    clear(formEl);

    // App and display.
    const multi = !editId && apps.length > 1;
    const appSel = h('select', { class: 'select', id: 'f-app', disabled: !!editId, onchange: (e) => {
      const v = e.target.value;
      if (v === '*many' || v === '*all') {
        f.appMode = v === '*many' ? 'many' : 'all';
        if (f.appMode === 'many' && !f.apps.length && f.app) f.apps = [f.app];
      } else {
        f.appMode = 'one'; f.app = v; store.set('nc-admin-last-app', f.app);
      }
      errors = {}; render(); changed();
    } },
      h('option', { value: '', text: t('chooseApp'), disabled: true, selected: f.appMode === 'one' && !f.app }),
      apps.map((a) => h('option', { value: a.id, text: `${a.name} (${a.id})`, selected: f.appMode === 'one' && a.id === f.app })),
      multi ? [h('option', { value: '*many', text: t('severalApps'), selected: f.appMode === 'many' }),
        h('option', { value: '*all', text: t('everyApp'), selected: f.appMode === 'all' })] : null);
    const appChips = f.appMode === 'many' ? h('div', { class: 'chips', style: 'margin-top:10px' }, apps.map((a) => h('button', {
      type: 'button', class: 'chip' + (f.apps.includes(a.id) ? ' on' : ''), 'aria-pressed': f.apps.includes(a.id) ? 'true' : 'false',
      onclick: () => { f.apps = f.apps.includes(a.id) ? f.apps.filter((x) => x !== a.id) : [...f.apps, a.id]; errors = {}; render(); changed(); },
    }, h('span', { dir: 'auto', text: a.name })))) : null;
    const types = h('div', { class: 'types' }, ['inbox', 'toast', 'banner', 'modal'].map((d) => h('button', {
      type: 'button', class: 'type' + (f.display === d ? ' on' : ''), 'aria-pressed': f.display === d ? 'true' : 'false',
      onclick: () => {
        f.display = d; f.inbox = null;
        if (!(POSITIONS[d] || []).includes(f.look.position)) f.look.position = '';
        render(); changed();
      },
    }, h('span', { class: 'ic' }, icon(DISPLAY_ICON[d], 18)), h('b', { text: t(d) }), h('small', { text: t(d + 'Desc') }))));
    const levels = h('div', { class: 'chips' }, ['info', 'success', 'warning', 'error'].map((l) => h('button', {
      type: 'button', class: 'chip' + (f.level === l ? ' on' : ''), onclick: () => { f.level = l; render(); changed(); },
    }, h('span', { class: 'dot', style: `background:var(--${l})` }), t(l))));
    formEl.appendChild(h('div', { class: 'card pad' },
      field(t('app'), h('div', null, markInvalid(appSel, 'app'), appChips), { error: err('app') || err('apps'), id: 'f-app' }),
      h('div', { class: 'field' }, h('span', { class: 'label', text: t('display') }), types),
      h('div', { class: 'field' }, h('span', { class: 'label', text: t('level') }), levels)));

    // Content with translations.
    const locTabs = h('div', { class: 'loc-tabs' },
      h('button', { type: 'button', class: 'loc-tab' + (activeLoc === '' ? ' on' : ''), onclick: () => { activeLoc = ''; render(); } }, t('defaultLang')),
      Object.keys(f.translations).map((l) => h('button', { type: 'button', class: 'loc-tab ltr' + (activeLoc === l ? ' on' : ''), onclick: () => { activeLoc = l; render(); } }, l)),
      (() => {
        const used = new Set(Object.keys(f.translations));
        const sel = h('select', { class: 'select', style: 'width:auto;min-height:32px;padding-top:3px;padding-bottom:3px;font-size:13px', 'aria-label': t('addLanguage'),
          onchange: async () => {
            let code = sel.value;
            if (code === '*') {
              const v = await dialog((close) => {
                const inp = h('input', { class: 'input mono', dir: 'ltr', placeholder: 'e.g. ku-arab, pt-br', autocapitalize: 'off' });
                return { title: t('addLanguage'), body: inp, actions: [{ label: t('cancel') }, { label: t('create'), cls: 'primary', submit: true }], onSubmit: (c) => c(inp.value) };
              });
              code = (v || '').trim().toLowerCase().replace('_', '-');
              if (!/^[a-z]{2,3}(-[a-z0-9]{2,8}){0,2}$/.test(code)) { render(); return; }
            }
            if (code && !f.translations[code]) f.translations[code] = { title: '', body: '', actions: [] };
            if (code) activeLoc = code;
            preview.setLocales(Object.keys(f.translations));
            render();
          } },
        h('option', { value: '', text: '+ ' + t('addLanguage'), selected: true }),
        COMMON_LOCALES.filter((l) => !used.has(l)).map((l) => h('option', { value: l, text: l })),
        h('option', { value: '*', text: t('customLocale') }));
        return sel;
      })());
    let content;
    if (activeLoc === '') {
      content = [
        field(t('title'), markInvalid(bind(f, 'title', { id: 'f-title', maxlength: 200, dir: 'auto', required: true }), 'title'), { error: err('title'), id: 'f-title' }),
        field(t('body'), markInvalid(bind(f, 'body', { id: 'f-body', rows: 4, dir: 'auto' }, 'textarea'), 'body'), {
          optional: true, error: err('body'), id: 'f-body', hint: f.format === 'markdown' ? t('markdownHint') : null }),
        h('div', { class: 'field' }, h('span', { class: 'label', text: t('format') }),
          h('div', null, h('div', { class: 'seg' }, ['text', 'markdown'].map((x) => h('button', { type: 'button', class: f.format === x ? 'on' : '', onclick: () => { f.format = x; render(); changed(); } }, t(x)))))),
      ];
    } else {
      const tr = f.translations[activeLoc];
      tr.actions = tr.actions || [];
      const dir = ['fa', 'ckb', 'ar', 'he', 'ur', 'ps'].includes(activeLoc.split('-')[0]) ? 'rtl' : 'auto';
      content = [
        h('div', { class: 'hint', style: 'margin-bottom:10px', text: t('translationHint') }),
        field(`${t('title')} · ${activeLoc}`, markInvalid(bind(tr, 'title', { dir, placeholder: f.title, maxlength: 200 }), `translations.${activeLoc}.title`), { error: err(`translations.${activeLoc}.title`) }),
        field(`${t('body')} · ${activeLoc}`, bind(tr, 'body', { dir, rows: 4, placeholder: f.body }, 'textarea'), { error: err(`translations.${activeLoc}.body`) }),
        f.actions.length ? h('div', { class: 'field' }, h('span', { class: 'label', text: t('buttons') }),
          f.actions.map((a, i) => h('input', { class: 'input', dir, value: tr.actions[i] || '', placeholder: a.label,
            oninput: (e) => { tr.actions[i] = e.target.value; changed(); } }))) : null,
        h('div', { style: 'margin-top:12px' }, h('button', { type: 'button', class: 'btn danger sm', onclick: () => {
          delete f.translations[activeLoc]; activeLoc = ''; preview.setLocales(Object.keys(f.translations)); render(); changed();
        } }, icon('trash', 15), t('removeLanguage'))),
      ];
    }
    formEl.appendChild(h('div', { class: 'card' },
      h('div', { class: 'card-head' }, h('h2', { text: t('content') })),
      h('div', { class: 'card-body' }, locTabs, content)));

    // Image and buttons.
    const actionRows = f.actions.map((a, i) => h('div', { class: 'action-row' },
      markInvalid(h('input', { class: 'input', value: a.label, placeholder: t('buttonLabel'), dir: 'auto', maxlength: 60,
        oninput: (e) => { a.label = e.target.value; changed(); } }), `actions[${i}].label`),
      markInvalid(h('input', { class: 'input url ltr', value: a.url || '', placeholder: t('buttonUrl'), inputmode: 'url', autocapitalize: 'off', dir: 'ltr',
        oninput: (e) => { a.url = e.target.value; changed(); } }), `actions[${i}].url`),
      h('button', { type: 'button', class: 'icon-btn', 'aria-label': t('delete'), onclick: () => {
        f.actions.splice(i, 1);
        for (const tr of Object.values(f.translations)) if (tr.actions) tr.actions.splice(i, 1);
        render(); changed();
      } }, icon('x', 18))));
    const actionErrors = Object.keys(errors).filter((k) => k.startsWith('actions')).map((k) => h('div', { class: 'err-text', text: `${k}: ${errors[k]}` }));
    formEl.appendChild(h('div', { class: 'card' },
      h('div', { class: 'card-head' }, h('h2', { text: t('buttons') }),
        f.actions.length < 3 ? h('button', { type: 'button', class: 'btn sm', onclick: () => { f.actions.push({ label: '', url: '' }); render(); } }, icon('plus', 15), t('addButton')) : null),
      h('div', { class: 'card-body' },
        actionRows.length ? actionRows : null,
        actionErrors,
        h('div', { class: 'hint', style: 'margin-top:8px', text: t('buttonsHint') }),
        h('div', { style: 'margin-top:14px' }, field(t('link'), markInvalid(bind(f, 'url', { inputmode: 'url', dir: 'ltr', placeholder: 'https://…', autocapitalize: 'off', maxlength: 2048 }), 'url'), { optional: true, error: err('url'), hint: t('linkHint') })),
        h('div', { style: 'margin-top:14px' }, field(t('image'), markInvalid(bind(f, 'imageUrl', { type: 'url', inputmode: 'url', dir: 'ltr', placeholder: 'https://…', autocapitalize: 'off' }), 'imageUrl'), { optional: true, error: err('imageUrl') })))));

    // Behaviour.
    const toggle = (label, checked, onchange, disabled) => sw(label, checked, (v) => { onchange(v); changed(); }, disabled);
    const inboxDefault = f.display === 'inbox' || f.display === 'toast';
    formEl.appendChild(h('div', { class: 'card' },
      h('div', { class: 'card-head' }, h('h2', { text: t('behavior') })),
      h('div', { class: 'card-body' },
        toggle(t('sendPush'), !!f.push, (v) => { f.push = v; }),
        h('div', { class: 'hint', style: 'margin:-2px 0 10px', text: t('pushHint') }),
        toggle(t('dismissible'), f.dismissible, (v) => { f.dismissible = v; }),
        toggle(t('showInInbox'), f.display === 'inbox' ? true : (f.inbox ?? inboxDefault), (v) => { f.inbox = v; }, f.display === 'inbox'),
        h('div', { style: 'margin-top:10px' }, field(t('priority'), markInvalid(bind(f, 'priority', { type: 'number', min: 0, max: 100, step: 1, inputmode: 'numeric', style: 'max-width:140px' }), 'priority'), { hint: t('priorityHint'), error: err('priority') })))));

    // Appearance: position, size, duration and delay.
    if (f.display !== 'inbox') {
      const appDefaults = (apps.find((a) => a.id === f.app)?.appearance || {})[f.display] || {};
      const lookErrors = { position: err('appearance.position'), size: err('appearance.size'), duration: err('appearance.duration'), delay: err('appearance.delay') };
      formEl.appendChild(h('div', { class: 'card' },
        h('div', { class: 'card-head' }, icon('eye', 18), h('h2', { text: t('appearance') })),
        h('div', { class: 'card-body' },
          lookFields(f.display, f.look, changed, { inherited: appDefaults, inheritLabel: t('appDefault'), errors: lookErrors }),
          h('div', { class: 'hint', text: t('appearanceHint') }))));
    }

    // Schedule.
    const startSeg = h('div', { class: 'seg' }, [['now', t('now')], ...(f.keepStartsAt && editId ? [['keep', dateTime(f.keepStartsAt)]] : []), ['later', t('later')]].map(([k, label]) =>
      h('button', { type: 'button', class: f.startMode === k ? 'on' : '', onclick: () => { f.startMode = k; render(); changed(); } }, label)));
    const endSeg = h('div', { class: 'seg', style: 'flex-wrap:wrap' }, [['never', t('never')], ['1h', t('in1h')], ['1d', t('in1d')], ['7d', t('in7d')], ['custom', t('custom')]].map(([k, label]) =>
      h('button', { type: 'button', class: f.endMode === k ? 'on' : '', onclick: () => { f.endMode = k; render(); } }, label)));
    formEl.appendChild(h('div', { class: 'card' },
      h('div', { class: 'card-head' }, h('h2', { text: t('schedule') })),
      h('div', { class: 'card-body' },
        h('div', { class: 'field' }, h('span', { class: 'label', text: t('start') }), h('div', null, startSeg),
          f.startMode === 'later' ? markInvalid(bind(f, 'startsAt', { type: 'datetime-local' }), 'startsAt') : null),
        h('div', { class: 'field' }, h('span', { class: 'label', text: t('endIn') }), h('div', null, endSeg),
          f.endMode === 'custom' ? markInvalid(bind(f, 'endsAt', { type: 'datetime-local' }), 'endsAt') : null,
          err('endsAt') ? h('div', { class: 'err-text', text: err('endsAt') }) : null))));

    // Audience.
    const audOptions = [['all', t('everyone')], ['users', t('specificUsers')]];
    if (f.appMode === 'one' && f.app) audOptions.push(['segment', t('segment')]);
    if (f.audience === 'segment' && f.appMode !== 'one') f.audience = 'all';
    const audSeg = h('div', { class: 'seg' }, audOptions.map(([k, label]) =>
      h('button', { type: 'button', class: f.audience === k ? 'on' : '', onclick: () => { f.audience = k; render(); } }, label)));
    let segPick = null;
    if (f.audience === 'segment') {
      const list = segCache[f.app];
      if (!list) {
        segPick = h('div', { style: 'margin-top:12px' }, loading());
        api('GET', `/v1/segments?app=${encodeURIComponent(f.app)}&count=1`).then((r) => { segCache[f.app] = r.items; render(); }).catch(showError);
      } else if (!list.length) {
        segPick = h('div', { class: 'hint', style: 'margin-top:12px' }, t('noSegments'), ' ', h('a', { href: '#/analytics/segments/new?app=' + encodeURIComponent(f.app), text: t('newSegment') }));
      } else {
        if (!list.some((g) => g.id === f.segment)) f.segment = list[0].id;
        segPick = h('div', { style: 'margin-top:12px' }, field(t('segment'), markInvalid(h('select', { class: 'select', onchange: (e) => { f.segment = e.target.value; } },
          list.map((g) => h('option', { value: g.id, text: `${g.name} (${t('usersCount', { n: num(g.users ?? 0) })})`, selected: g.id === f.segment }))), 'target.segment'),
        { hint: t('segmentSendHint'), error: err('target.segment') }));
      }
    }
    const platformChips = h('div', { class: 'chips' }, [...new Set([...PLATFORMS, ...f.platforms])].map((p) => h('button', {
      type: 'button', class: 'chip ltr' + (f.platforms.includes(p) ? ' on' : ''),
      onclick: () => { f.platforms = f.platforms.includes(p) ? f.platforms.filter((x) => x !== p) : [...f.platforms, p]; render(); },
    }, p)));
    const hasFilters = f.platforms.length || f.locales || f.tags || f.minVersion || f.maxVersion;
    const targetErrors = Object.keys(errors).filter((k) => k.startsWith('target.'));
    formEl.appendChild(h('div', { class: 'card' },
      h('div', { class: 'card-head' }, h('h2', { text: t('audience') })),
      h('div', { class: 'card-body' },
        audSeg,
        segPick,
        f.audience === 'users' ? h('div', { style: 'margin-top:12px' }, field(t('specificUsers'), markInvalid(bind(f, 'users', { rows: 3, dir: 'ltr', placeholder: '42, 1337, user@example.com', autocapitalize: 'off' }, 'textarea'), 'target.users'), { hint: t('usersHint'), error: err('target.users') })) : null,
        h('details', { class: 'more', open: hasFilters || targetErrors.length ? true : null },
          h('summary', null, icon('chevron', 16), t('filters')),
          h('div', null,
            h('div', { class: 'hint', style: 'margin-bottom:10px', text: t('filtersHint') }),
            h('div', { class: 'field' }, h('span', { class: 'label', text: t('platforms') }), platformChips),
            h('div', { class: 'row stack-sm', style: 'margin-top:14px' },
              field(t('locales'), markInvalid(bind(f, 'locales', { dir: 'ltr', placeholder: t('localesHint'), autocapitalize: 'off' }), 'target.locales'), { error: err('target.locales') }),
              field(t('tags'), markInvalid(bind(f, 'tags', { dir: 'ltr', placeholder: t('tagsHint'), autocapitalize: 'off' }), 'target.tags'), { error: err('target.tags') })),
            h('div', { class: 'row', style: 'margin-top:14px' },
              field(t('minVersion'), markInvalid(bind(f, 'minVersion', { dir: 'ltr', placeholder: '1.0.0', inputmode: 'decimal' }), 'target.minVersion'), { error: err('target.minVersion') }),
              field(t('maxVersion'), markInvalid(bind(f, 'maxVersion', { dir: 'ltr', placeholder: '2.9.9', inputmode: 'decimal' }), 'target.maxVersion'), { error: err('target.maxVersion') })))),
        h('details', { class: 'more', open: errors.data ? true : null },
          h('summary', null, icon('chevron', 16), t('advanced')),
          h('div', null, field(t('data'), markInvalid(bind(f, 'data', { rows: 4, dir: 'ltr', spellcheck: 'false', mono: true }, 'textarea'), 'data'), { hint: t('dataHint'), error: err('data') }))))));

    // Save bar.
    const startsLater = f.startMode === 'later' && f.startsAt && new Date(f.startsAt) > new Date();
    const primaryLabel = editId && !original.draft ? t('saveChanges') : startsLater ? t('scheduleBtn') : t('publish');
    formEl.appendChild(h('div', { class: 'savebar' },
      h('div', { class: 'grow' }),
      !editId || original.draft ? h('button', { type: 'button', class: 'btn', onclick: () => save(true) }, t('saveDraft')) : null,
      h('button', { type: 'button', class: 'btn primary', onclick: () => save(false) }, icon(startsLater ? 'calendar' : 'send', 16), primaryLabel)));
    window.scrollTo(0, y);
  };

  const save = async (asDraft) => {
    try { JSON.parse(f.data || '{}'); } catch { errors = { data: t('invalidJson') }; render(); return; }
    if (f.appMode === 'one' && !f.app) { errors = { app: t('chooseApp') }; render(); window.scrollTo(0, 0); return; }
    if (f.appMode === 'many' && !f.apps.length) { errors = { app: t('chooseAtLeastOne') }; render(); window.scrollTo(0, 0); return; }
    const wasDraft = f.draft;
    f.draft = asDraft;
    const payload = buildPayload(f);
    const buttons = formEl.querySelectorAll('.savebar .btn');
    buttons.forEach((b) => { b.disabled = true; });
    try {
      let n;
      if (editId) {
        delete payload.app;
        n = await api('PATCH', '/v1/notifications/' + encodeURIComponent(editId), payload);
      } else if (f.appMode !== 'one') {
        delete payload.app;
        if (f.appMode === 'all') payload.allApps = true; else payload.apps = f.apps;
        const res = await api('POST', '/v1/notifications/broadcast', payload);
        snack(t('publishedToApps', { n: num(res.notifications.length) }));
        state.apps = null;
        if (res.notifications.length === 1) go('n/' + res.notifications[0].id); else go('notifications');
        return;
      } else {
        n = await api('POST', '/v1/notifications', payload);
      }
      store.set('nc-admin-last-app', f.app);
      snack(asDraft ? t('savedDraft') : editId ? t('updated') : t('published'));
      state.apps = null;
      go('n/' + n.id);
    } catch (ex) {
      f.draft = wasDraft;
      buttons.forEach((b) => { b.disabled = false; });
      if (ex.fields && ex.fields.length) {
        errors = {};
        for (const fe of ex.fields) errors[fe.field] = fe.message;
        const trErr = Object.keys(errors).find((k) => k.startsWith('translations.'));
        if (trErr && !errors.title) activeLoc = trErr.split('.')[1] || '';
        render();
        snack(t('fixErrors'), true);
        const first = formEl.querySelector('.invalid, .err-text');
        if (first) first.scrollIntoView({ block: 'center', behavior: 'smooth' });
      } else {
        showError(ex);
      }
    }
  };

  render();
  return h('div', { class: 'composer' }, formEl, h('div', { class: 'preview-col' }, preview.node));
}

// ---------------------------------------------------------------------------
// Notification detail
// ---------------------------------------------------------------------------

function previewInput(n) {
  return {
    app: n.app, display: n.display, level: n.level, title: n.title, body: n.body, format: n.format,
    translations: n.translations, imageUrl: n.imageUrl, url: n.url, actions: n.actions, data: n.data,
    priority: n.priority, dismissible: n.dismissible, inbox: n.inbox, appearance: n.appearance,
  };
}

async function viewDetail(parts) {
  const id = parts[0];
  const n = await api('GET', '/v1/notifications/' + encodeURIComponent(id));
  const archived = n.status === 'archived';
  const doArchive = async () => {
    try {
      await api('POST', `/v1/notifications/${encodeURIComponent(id)}/${archived ? 'unarchive' : 'archive'}`);
      snack(archived ? t('restoredMsg') : t('archivedMsg'));
      route();
    } catch (err) { showError(err); }
  };
  const doDelete = async () => {
    if (!(await confirmDialog({ title: t('delete'), text: t('deleteConfirm'), confirm: t('delete'), danger: true }))) return;
    try {
      await api('DELETE', '/v1/notifications/' + encodeURIComponent(id));
      snack(t('deleted'));
      go('notifications');
    } catch (err) { showError(err); }
  };
  setTop({ title: t('details'), back: 'notifications', nav: 'notifications', actions: [
    h('a', { class: 'btn sm', href: '#/compose/' + encodeURIComponent(id) }, icon('edit', 15), h('span', { text: t('edit') })),
  ] });

  const s = n.stats || { seen: 0, read: 0, clicked: 0, dismissed: 0 };
  const statBox = (label, value, ic, base) => h('div', { class: 'card stat' },
    h('div', { class: 'k' }, icon(ic, 15), label),
    h('div', { class: 'v', text: num(value) }),
    base != null ? h('div', null,
      h('div', { class: 's', text: base ? `${Math.round((value / base) * 100)}% ${t('ofSeen')}` : '—' }),
      h('div', { class: 'meter' }, h('i', { style: `width:${base ? Math.min(100, (value / base) * 100) : 0}%` }))) : null);

  const tg = n.target;
  const targetBits = [];
  if (tg.users.length) targetBits.push(t('usersCount', { n: num(tg.users.length) }));
  if (tg.platforms.length) targetBits.push(tg.platforms.join(', '));
  if (tg.locales.length) targetBits.push(tg.locales.join(', '));
  if (tg.tags.length) targetBits.push('#' + tg.tags.join(' #'));
  if (tg.minVersion || tg.maxVersion) targetBits.push(`${tg.minVersion || '…'} – ${tg.maxVersion || '…'}`);

  const preview = previewPanel(() => previewInput(n), Object.keys(n.translations));
  return h('div', { class: 'grid two' },
    h('div', { class: 'stack' },
      h('div', { class: 'card pad' },
        h('div', { style: 'display:flex;gap:12px;align-items:flex-start' },
          kindIcon(n),
          h('div', { style: 'flex:1;min-width:0' },
            h('h2', { dir: 'auto', style: 'font-size:18px;font-weight:750;overflow-wrap:anywhere', text: n.title }),
            h('div', { class: 'meta', style: 'display:flex;gap:8px;flex-wrap:wrap;margin-top:6px;align-items:center' },
              statusBadge(n.status), h('span', { class: 'badge plain ltr', text: n.app }), h('span', { class: 'badge plain', text: `${t(n.display)} · ${t(n.level)}` })))),
        h('div', { class: 'actions-row', style: 'margin-top:16px' },
          h('a', { class: 'btn sm', href: '#/compose?from=' + encodeURIComponent(id) }, icon('copy', 15), t('duplicate')),
          h('button', { class: 'btn sm', onclick: doArchive }, icon(archived ? 'undo' : 'archive', 15), archived ? t('unarchive') : t('archive')),
          h('button', { class: 'btn sm danger', onclick: doDelete }, icon('trash', 15), t('delete')))),
      h('div', { class: 'stats' },
        statBox(t('seen'), s.seen, 'eye'),
        statBox(t('read'), s.read, 'check', s.seen),
        statBox(t('clicked'), s.clicked, 'click', s.seen),
        statBox(t('dismissed'), s.dismissed, 'x', s.seen)),
      n.push || n.pushedAt ? deliveryCard(n) : null,
      conversionsCard(n),
      h('div', { class: 'card pad' },
        h('dl', { class: 'kv' },
          h('dt', { text: t('id') }), h('dd', null, h('code', { class: 'ltr', text: n.id }), ' ', copyBtn(n.id)),
          h('dt', { text: t('created') }), h('dd', { text: dateTime(n.createdAt) }),
          h('dt', { text: t('starts') }), h('dd', { text: dateTime(n.startsAt) }),
          h('dt', { text: t('ends') }), h('dd', { text: n.endsAt ? dateTime(n.endsAt) : t('never') }),
          h('dt', { text: t('audience') }), h('dd', { text: tg.users.length ? t('usersCount', { n: num(tg.users.length) }) : t('allUsers') }),
          h('dt', { text: t('filters') }), h('dd', { dir: 'auto', text: targetBits.filter((b, i) => !(i === 0 && tg.users.length)).join(' · ') || t('noFilters') }),
          h('dt', { text: t('priority') }), h('dd', { text: num(n.priority) }),
          n.url ? [h('dt', { text: t('link') }), h('dd', { class: 'ltr', style: 'text-align:start;overflow-wrap:anywhere' },
            /^https?:\/\//.test(n.url) ? h('a', { href: n.url, target: '_blank', rel: 'noopener noreferrer', text: n.url }) : h('code', { text: n.url }))] : null,
          h('dt', { text: t('push') }), h('dd', { text: !n.push ? t('pushOff') : n.pushedAt
            ? t('pushStat', { sent: num(s.pushSent || 0), failed: num(s.pushFailed || 0) }) : t('pushWaiting') }),
          Object.keys(n.translations).length ? [h('dt', { text: t('translations') }), h('dd', { dir: 'ltr', style: 'text-align:start', text: Object.keys(n.translations).join(', ') })] : null))),
    h('div', { class: 'preview-col' }, preview.node));
}

const KIND_LABEL = { webpush: 'Web Push', fcm: 'FCM', telegram: 'Telegram', webhook: 'Webhook' };

function deliveryRow(d) {
  const st = d.openedAt ? 'stOpened' : d.status === 'delivered' ? 'stDelivered' : d.status === 'failed' ? 'stFailed' : 'stPending';
  const cls = d.openedAt || d.status === 'delivered' ? 'st-active' : d.status === 'failed' ? 'st-expired' : 'st-scheduled';
  return h('div', { class: 'list-item static' },
    h('div', { class: 'grow' },
      h('div', { class: 'ttl', dir: 'auto', text: d.owner ? (d.label || t('you')) : t('userN', { u: d.user || '—' }) }),
      h('div', { class: 'meta' },
        h('span', { class: 'badge plain', text: KIND_LABEL[d.kind] || d.kind }),
        h('span', { class: 'badge ' + cls, text: t(st) }),
        d.platform ? h('span', { class: 'm ltr', text: d.platform }) : null,
        h('span', { class: 'm', text: relTime(d.openedAt || d.deliveredAt || d.createdAt) })),
      d.error && d.status !== 'delivered' ? h('div', { class: 'hint ltr', style: 'text-align:start;overflow-wrap:anywhere;margin-top:4px', text: d.error }) : null));
}

/** Delivery report of a pushed notification. */
/** Events credited to the notification: what it brought in. */
function conversionsCard(n) {
  const body = h('div', { class: 'card-body' }, loading());
  const card = h('div', { class: 'card' }, h('div', { class: 'card-head' }, icon('chart', 18), h('h2', { text: t('conversions') })), body);
  (async () => {
    let c;
    try { c = await api('GET', `/v1/notifications/${encodeURIComponent(n.id)}/conversions`); } catch (err) { clear(body).appendChild(errorBox(err)); return; }
    clear(body);
    if (!c.enabled && !c.conversions) {
      body.appendChild(h('div', { class: 'hint' }, t('conversionsOff'), ' ',
        h('a', { href: '#/apps/' + encodeURIComponent(n.app), text: t('openApp') })));
      return;
    }
    const money = (v) => num(Math.round(v * 100) / 100);
    body.appendChild(h('div', { class: 'an-users' },
      h('div', null, h('b', { text: num(c.conversions) }), h('span', { text: t('conversions') })),
      h('div', null, h('b', { text: c.clicked ? num(Math.round(c.rate * 100)) + '%' : '—' }), h('span', { text: t('conversionRate') })),
      h('div', null, h('b', { text: money(c.amount) }), h('span', { text: t('value') }))));
    if (c.events.length) {
      body.appendChild(h('div', { class: 'toplist', style: 'margin-top:14px' },
        h('div', { class: 'tl-head' }, h('span', { text: t('event') }), h('span', { text: t('count') })),
        c.events.map((ev) => h('div', { class: 'tl-row' },
          h('span', { class: 'tl-label' }, h('span', { text: ev.name }), ev.amount ? h('small', { class: 'tl-sub', text: `${t('value')}: ${money(ev.amount)}` }) : null),
          h('b', { text: num(ev.count) })))));
    }
    body.appendChild(h('div', { class: 'hint', style: 'margin-top:10px', text: t('conversionsHint', { h: num(c.attributionHours) }) }));
  })();
  return card;
}

function deliveryCard(n) {
  const body = h('div', { class: 'card-body' }, loading());
  const path = `/v1/notifications/${encodeURIComponent(n.id)}/deliveries`;
  const load = async () => {
    let rep;
    try { rep = await api('GET', path + '?limit=20'); } catch (err) { clear(body).appendChild(errorBox(err, load)); return; }
    const s = rep.summary;
    clear(body);
    if (!s.total) { body.appendChild(h('div', { class: 'hint', text: n.pushedAt ? t('noDeliveries') : t('pushWaiting') })); return; }
    const pct = s.delivered ? Math.round((s.opened / s.delivered) * 100) : 0;
    const cell = (v, cls) => h('td', { class: 'num' + (cls ? ' ' + cls : ''), text: num(v) });
    const kinds = Object.keys(rep.byKind).sort();
    if (rep.pruned) {
      append(body, [
        h('div', { class: 'chips', style: 'margin-bottom:10px' },
          h('span', { class: 'badge st-active', text: `${t('dDelivered')} ${num(s.delivered)}` }),
          s.failed ? h('span', { class: 'badge st-expired', text: `${t('dFailed')} ${num(s.failed)}` }) : null,
          h('span', { class: 'badge plain', text: `${t('dOpened')} ${num(s.opened)} (${num(pct)}%)` })),
        h('div', { class: 'hint', text: t('deliveryPruned', { n: num(rep.detailsDays) }) }),
      ]);
      return;
    }
    append(body, [
      h('div', { class: 'chips', style: 'margin-bottom:12px' },
        h('span', { class: 'badge plain', text: `${t('dTotal')} ${num(s.total)}` }),
        h('span', { class: 'badge st-active', text: `${t('dDelivered')} ${num(s.delivered)}` }),
        s.failed ? h('span', { class: 'badge st-expired', text: `${t('dFailed')} ${num(s.failed)}` }) : null,
        s.pending ? h('span', { class: 'badge st-scheduled', text: `${t('dPending')} ${num(s.pending)}` }) : null,
        h('span', { class: 'badge plain', text: `${t('dOpened')} ${num(s.opened)} (${num(pct)}%)` })),
      h('div', { class: 'table-wrap' }, h('table', { class: 'table' },
        h('thead', null, h('tr', null, [t('channel'), t('dTotal'), t('dDelivered'), t('dFailed'), t('dPending'), t('dOpened')].map((x) => h('th', { text: x })))),
        h('tbody', null, kinds.map((k) => {
          const c = rep.byKind[k];
          return h('tr', null, h('td', { text: KIND_LABEL[k] || k }), cell(c.total), cell(c.delivered), cell(c.failed, c.failed ? 'bad' : ''), cell(c.pending), cell(c.opened));
        })))),
    ]);
    const listBox = h('div', { class: 'list flush' });
    let next = '';
    let status = s.failed ? 'failed' : '';
    const more = h('button', { type: 'button', class: 'btn sm', hidden: true, onclick: () => page(false) }, t('loadMore'));
    const page = async (reset) => {
      const q = new URLSearchParams({ limit: '30' });
      if (status) q.set('status', status);
      if (!reset && next) q.set('cursor', next);
      try {
        const res = await api('GET', path + '?' + q);
        if (reset) clear(listBox);
        res.items.forEach((d) => listBox.appendChild(deliveryRow(d)));
        next = res.nextCursor;
        more.hidden = !next;
      } catch (err) { showError(err); }
    };
    const tabs = h('div', { class: 'chips', style: 'margin-top:16px' }, [['failed', t('failures')], ['', t('allDeliveries')], ['opened', t('stOpened')]].map(([k, label]) =>
      h('button', { type: 'button', class: 'chip' + (status === k ? ' on' : ''), onclick: (e) => {
        status = k;
        tabs.querySelectorAll('.chip').forEach((c) => c.classList.remove('on'));
        e.currentTarget.classList.add('on');
        page(true);
      } }, label)));
    append(body, [tabs, listBox, h('div', { style: 'margin-top:10px' }, more)]);
    page(true);
  };
  load();
  return h('div', { class: 'card' },
    h('div', { class: 'card-head' }, icon('ring', 18), h('h2', { text: t('delivery') }),
      h('button', { type: 'button', class: 'icon-btn', title: t('retry'), 'aria-label': t('retry'), onclick: load }, icon('refresh', 16))),
    body);
}

// ---------------------------------------------------------------------------
// Apps
// ---------------------------------------------------------------------------

function appRow(a) {
  return h('a', { class: 'list-item', href: '#/apps/' + encodeURIComponent(a.id) },
    h('div', { class: 'kind', style: 'background:var(--accent-soft);color:var(--accent);font-weight:800' }, a.name.slice(0, 1).toUpperCase()),
    h('div', { class: 'grow' },
      h('div', { class: 'ttl', dir: 'auto', text: a.name }),
      h('div', { class: 'meta' },
        h('span', { class: 'm ltr', text: a.id }),
        h('span', { class: 'badge st-active', text: `${num(a.counts.active)} ${t('active')}` }),
        a.counts.scheduled ? h('span', { class: 'badge st-scheduled', text: `${num(a.counts.scheduled)} ${t('scheduled')}` }) : null,
        h('span', { class: 'm', text: t('notificationsCount', { n: num(a.counts.total) }) }))),
    icon('chevron', 18, 'flip'));
}

async function createAppDialog() {
  const name = h('input', { class: 'input', required: true, maxlength: 80, dir: 'auto', autocomplete: 'off' });
  const id = h('input', { class: 'input mono', required: true, dir: 'ltr', autocapitalize: 'off', spellcheck: 'false', autocomplete: 'off' });
  const errEl = h('div', { class: 'err-text', hidden: true });
  let signed = true;
  let touched = false;
  const slug = (s) => s.toLowerCase().normalize('NFKD').replace(/[^a-z0-9]+/g, '-').replace(/^-+|-+$/g, '').slice(0, 40);
  name.addEventListener('input', () => { if (!touched) id.value = slug(name.value); });
  id.addEventListener('input', () => { touched = true; });
  const created = await dialog((close) => ({
    title: t('newApp'),
    body: h('div', null,
      h('div', { class: 'field' }, h('label', { class: 'label', text: t('appNameLabel') }), name),
      h('div', { class: 'field' }, h('label', { class: 'label', text: t('appId') }), id, h('div', { class: 'hint', text: t('appIdHint') })),
      h('div', { class: 'field' }, sw(t('requireSigned'), true, (v) => { signed = v; }),
        h('div', { class: 'hint', text: t('requireSignedNew') })),
      errEl),
    actions: [{ label: t('cancel') }, { label: t('create'), cls: 'primary', submit: true }],
    onSubmit: async (c) => {
      try {
        const app = await api('POST', '/v1/apps', { id: id.value.trim(), name: name.value.trim() || id.value.trim(), allowedOrigins: [], requireSignedUsers: signed });
        c(app);
      } catch (ex) {
        errEl.textContent = ex.fields && ex.fields.length ? ex.fields.map((f) => f.message).join(' ') : ex.message;
        errEl.hidden = false;
      }
    },
  }));
  if (!created) return;
  state.apps = null;
  snack(t('appCreated'));
  await showSecret(created.secretKey);
  go('apps/' + encodeURIComponent(created.id));
}

function showSecret(secret) {
  return dialog(() => ({
    title: t('newSecretTitle'), text: t('newSecretText'),
    body: h('div', { class: 'keybox' }, h('code', { text: secret }), copyBtn(secret)),
    actions: [{ label: t('done'), cls: 'primary', value: true }],
  }));
}

async function viewApps(parts) {
  if (parts[0]) return viewApp(parts[0]);
  setTop({ title: t('apps'), nav: 'apps', actions: [h('button', { class: 'btn primary sm', onclick: createAppDialog }, icon('plus', 16), h('span', { text: t('newApp') }))] });
  const apps = await loadApps(true);
  if (!apps.length) return onboarding();
  return h('div', { class: 'card' }, h('div', { class: 'list' }, apps.map(appRow)));
}

function snippets(app) {
  const origin = location.origin;
  const signed = app.requireSignedUsers;
  return {
    snippetWeb: `<script src="${origin}/sdk/notifycenter.js"></script>
<script>
  NotifyCenter.init({
    key: '${app.publicKey}',
    user: 'USER_ID',            // your signed-in user's ID (optional)
${signed ? "    userHash: 'USER_HASH',      // made on your server, see Signed users\n" : ''}    locale: 'fa',               // optional, defaults to <html lang>
    serviceWorker: '/nc-sw.js', // optional, turns on push notifications
  });
</script>

<!-- For push, put a file named nc-sw.js at the root of your site: -->
<!-- self.NC_SERVER = '${origin}'; importScripts(self.NC_SERVER + '/sdk/push-sw.js'); -->`,
    snippetCurl: `curl -X POST ${origin}/v1/notifications \\
  -H "Authorization: Bearer $NOTIFYCENTER_SECRET" \\
  -H "Content-Type: application/json" \\
  -d '{"display": "toast", "title": "Hello", "body": "It works!", "url": "https://example.com", "push": true}'`,
    snippetPhp: `<?php
require 'NotifyCenter.php'; // sdk/php in the repository

$nc = new NotifyCenter\\Client('${origin}', getenv('NOTIFYCENTER_SECRET'));
$nc->publish([
    'display' => 'inbox',
    'title'   => 'New order',
    'body'    => "Order #$orderId was placed",
    'url'     => "https://shop.example/orders/$orderId",
    'push'    => true,
    'target'  => ['users' => [(string) $userId]],
], idempotencyKey: "order-$orderId");`,
    snippetFlutter: `final notifications = NotifyCenterClient(
  server: Uri.parse('${origin}'),
  publicKey: '${app.publicKey}',
  user: currentUser.id,${signed ? '\n  userHash: currentUser.notifyHash, // from your backend' : ''}
  locale: 'fa',
);`,
  };
}

function signingSnippets() {
  return {
    snippetPhp: `$userHash = hash_hmac('sha256', (string) $userId, getenv('NOTIFYCENTER_SIGNING_SECRET'));`,
    snippetNode: `const crypto = require('node:crypto');
const userHash = crypto.createHmac('sha256', process.env.NOTIFYCENTER_SIGNING_SECRET)
  .update(String(userId)).digest('hex');`,
    snippetGo: `mac := hmac.New(sha256.New, []byte(os.Getenv("NOTIFYCENTER_SIGNING_SECRET")))
mac.Write([]byte(userID))
userHash := hex.EncodeToString(mac.Sum(nil))`,
    snippetPython: `import hashlib, hmac, os
user_hash = hmac.new(os.environ["NOTIFYCENTER_SIGNING_SECRET"].encode(),
                     str(user_id).encode(), hashlib.sha256).hexdigest()`,
  };
}

/** Tabs of code samples with a copy button. */
function codeTabs(snip) {
  let active = Object.keys(snip)[0];
  const codeEl = h('pre', { class: 'code' });
  const tabs = h('div', { class: 'tabs', style: 'margin-bottom:10px' });
  const draw = () => {
    codeEl.textContent = snip[active];
    clear(tabs);
    Object.keys(snip).forEach((k) => tabs.appendChild(h('button', { type: 'button', class: 'chip' + (k === active ? ' on' : ''), onclick: () => { active = k; draw(); } }, t(k))));
  };
  draw();
  return h('div', null, tabs, h('div', { class: 'code-wrap' }, codeEl,
    h('button', { type: 'button', class: 'btn sm copy', onclick: () => copyText(snip[active]) }, icon('copy', 14), t('copy'))));
}

const sw = (label, checked, onchange, disabled) => h('label', { class: 'switch' }, h('span', { text: label }),
  h('input', { type: 'checkbox', role: 'switch', checked, disabled, onchange: (e) => onchange(e.target.checked, e.target) }));

const fieldErrors = (ex) => (ex.fields && ex.fields.length ? ex.fields.map((f) => f.message).join(' ') : ex.message);

/** Site statistics settings of an app. */
function statsCard(app, onChange) {
  const an = app.analytics || { enabled: false, attributionHours: 24 };
  const path = '/v1/apps/' + encodeURIComponent(app.id);
  return h('div', { class: 'card' },
    h('div', { class: 'card-head' }, icon('chart', 18), h('h2', { text: t('analytics') }),
      h('a', { class: 'btn ghost sm', href: '#/analytics?app=' + encodeURIComponent(app.id) }, t('viewStats'))),
    h('div', { class: 'card-body' },
      sw(t('statsCollect'), an.enabled, async (v, el) => {
        el.disabled = true;
        try { onChange(await api('PATCH', path, { analytics: { ...an, enabled: v } })); snack(t('updated')); } catch (err) { el.checked = !v; showError(err); }
        el.disabled = false;
      }),
      h('div', { class: 'hint', style: 'margin-top:4px', text: t('statsCollectHint') }),
      (() => {
        const hours = h('input', { class: 'input', type: 'number', min: 1, max: 720, step: 1, inputmode: 'numeric', dir: 'ltr', style: 'max-width:120px', value: an.attributionHours });
        const save = async () => {
          const v = Number(hours.value);
          if (!v || v === an.attributionHours) return;
          try { onChange(await api('PATCH', path, { analytics: { ...an, attributionHours: v } })); snack(t('updated')); } catch (err) { showError(err); }
        };
        hours.addEventListener('change', save);
        return h('div', { class: 'field', style: 'margin-top:12px' }, h('label', { class: 'label', text: t('attributionHours') }), hours,
          h('div', { class: 'hint', text: t('attributionHint') }));
      })()));
}

/** The app's default appearance per display type. */
function lookCard(app, onChange) {
  const looks = { toast: lookFrom(app.appearance?.toast), banner: lookFrom(app.appearance?.banner), modal: lookFrom(app.appearance?.modal) };
  let active = 'toast';
  const body = h('div');
  const errEl = h('div', { class: 'err-text', hidden: true });
  const tabs = h('div', { class: 'tabs', style: 'margin-bottom:12px' });
  const draw = () => {
    clear(tabs);
    ['toast', 'banner', 'modal'].forEach((d) => tabs.appendChild(h('button', { type: 'button', class: 'chip' + (d === active ? ' on' : ''), onclick: () => { active = d; draw(); } },
      icon(DISPLAY_ICON[d], 14), t(d))));
    clear(body);
    lookFields(active, looks[active], () => {}, { inheritLabel: t('sdkDefault') }).forEach((n) => body.appendChild(n));
  };
  draw();
  const save = async (e) => {
    e.preventDefault();
    errEl.hidden = true;
    const appearance = {};
    for (const d of Object.keys(looks)) {
      const c = lookCompact(looks[d]);
      if (Object.keys(c).length) appearance[d] = c;
    }
    try {
      onChange(await api('PATCH', '/v1/apps/' + encodeURIComponent(app.id), { appearance }));
      snack(t('updated'));
    } catch (ex) { errEl.textContent = fieldErrors(ex); errEl.hidden = false; }
  };
  return h('form', { class: 'card', onsubmit: save },
    h('div', { class: 'card-head' }, icon('eye', 18), h('h2', { text: t('lookDefaults') })),
    h('div', { class: 'card-body' },
      h('div', { class: 'hint', style: 'margin:-2px 0 12px', text: t('lookDefaultsHint') }),
      tabs, body, errEl,
      h('div', { style: 'margin-top:14px;display:flex;justify-content:flex-end' }, h('button', { class: 'btn primary', type: 'submit' }, t('save')))));
}

function signingCard(app, onChange) {
  const appPath = `/v1/apps/${encodeURIComponent(app.id)}`;
  const rotate = async () => {
    if (!(await confirmDialog({ title: t('rotateSigning'), text: t('rotateSigningConfirm'), confirm: t('rotate'), danger: true }))) return;
    try { onChange(await api('POST', appPath + '/rotate-signing-secret')); snack(t('updated')); } catch (err) { showError(err); }
  };
  return h('div', { class: 'card' },
    h('div', { class: 'card-head' }, icon('shield', 18), h('h2', { text: t('userSigning') })),
    h('div', { class: 'card-body' },
      sw(t('requireSigned'), app.requireSignedUsers, async (v, el) => {
        el.disabled = true;
        try { onChange(await api('PATCH', appPath, { requireSignedUsers: v })); snack(t('updated')); } catch (err) { el.checked = !v; showError(err); }
        el.disabled = false;
      }),
      app.requireSignedUsers ? null : h('div', { class: 'warnbox', role: 'alert' }, icon('shield', 16), h('span', { text: t('unsignedWarning') })),
      h('div', { class: 'hint', style: 'margin:4px 0 14px', text: t('signingHint') }),
      h('div', { class: 'field' }, h('span', { class: 'label', text: t('signingSecret') }),
        h('div', { class: 'keybox' }, h('code', { text: app.signingSecret }), copyBtn(app.signingSecret),
          h('button', { type: 'button', class: 'btn sm', onclick: rotate }, icon('refresh', 14), t('rotate'))),
        h('div', { class: 'hint', text: t('signingSecretHint') })),
      codeTabs(signingSnippets())));
}

function keyBadges(k) {
  const now = Date.now();
  if (k.revokedAt) return h('span', { class: 'badge st-archived', text: t('revokedBadge') });
  if (k.expiresAt && new Date(k.expiresAt).getTime() <= now) return h('span', { class: 'badge st-expired', text: t('expiredBadge') });
  return null;
}

function keysCard(app) {
  const path = `/v1/apps/${encodeURIComponent(app.id)}/keys`;
  const body = h('div', { class: 'card-body' }, loading());
  const draw = (items) => {
    clear(body);
    body.appendChild(h('div', { class: 'hint', style: 'margin-bottom:10px', text: t('apiKeysHint') }));
    if (!items.length) { body.appendChild(h('div', { class: 'hint', text: t('noKeys') })); return; }
    body.appendChild(h('div', { class: 'list flush' }, items.map((k) => {
      const active = !k.revokedAt && !(k.expiresAt && new Date(k.expiresAt) <= new Date());
      return h('div', { class: 'list-item static' + (active ? '' : ' dim') },
        h('div', { class: 'grow' },
          h('div', { class: 'ttl', dir: 'auto', text: k.name }),
          h('div', { class: 'meta' },
            k.scopes.map((sc) => h('span', { class: 'badge plain', text: t(sc === 'publish' ? 'scopePublish' : 'scopeManage') })),
            keyBadges(k),
            h('span', { class: 'm', text: k.lastUsedAt ? t('lastUsed', { t: relTime(k.lastUsedAt) }) : t('neverUsed') }),
            k.expiresAt && active ? h('span', { class: 'm', text: `${t('expires')} ${dateTime(k.expiresAt)}` }) : null)),
        active ? h('button', { type: 'button', class: 'btn sm danger', onclick: () => revoke(k) }, t('revoke')) : null);
    })));
  };
  const load = async () => {
    try { draw((await api('GET', path)).items); } catch (err) { clear(body).appendChild(errorBox(err, load)); }
  };
  const revoke = async (k) => {
    if (!(await confirmDialog({ title: `${t('revoke')} · ${k.name}`, text: t('revokeConfirm'), confirm: t('revoke'), danger: true }))) return;
    try { await api('DELETE', `${path}/${encodeURIComponent(k.id)}`); snack(t('keyRevoked')); load(); } catch (err) { showError(err); }
  };
  const create = async () => {
    const name = h('input', { class: 'input', required: true, maxlength: 80, dir: 'auto', placeholder: t('keyNamePlaceholder'), autocomplete: 'off' });
    const scopes = { publish: true, manage: false };
    const scopeBoxes = h('div', { class: 'stack', style: 'gap:6px' }, ['publish', 'manage'].map((sc) => h('label', { class: 'check' },
      h('input', { type: 'checkbox', checked: scopes[sc], onchange: (e) => { scopes[sc] = e.target.checked; } }),
      h('span', null, h('b', { text: t(sc === 'publish' ? 'scopePublish' : 'scopeManage') }), ' · ', t(sc === 'publish' ? 'scopePublishDesc' : 'scopeManageDesc')))));
    const expiry = h('select', { class: 'select' }, [[0, t('never')], [30, t('days30')], [90, t('days90')], [365, t('days365')]].map(([v, l]) => h('option', { value: v, text: l })));
    const errEl = h('div', { class: 'err-text', hidden: true });
    const res = await dialog(() => ({
      title: t('newKey'),
      body: h('div', null,
        h('div', { class: 'field' }, h('label', { class: 'label', text: t('keyName') }), name),
        h('div', { class: 'field' }, h('span', { class: 'label', text: t('scopes') }), scopeBoxes),
        h('div', { class: 'field' }, h('label', { class: 'label', text: t('expires') }), expiry),
        errEl),
      actions: [{ label: t('cancel') }, { label: t('create'), cls: 'primary', submit: true }],
      onSubmit: async (c) => {
        try {
          c(await api('POST', path, { name: name.value.trim(), scopes: Object.keys(scopes).filter((k) => scopes[k]), expiresInDays: Number(expiry.value) }));
        } catch (ex) { errEl.textContent = fieldErrors(ex); errEl.hidden = false; }
      },
    }));
    if (!res) return;
    await dialog(() => ({
      title: t('newKeyTitle'), text: t('newSecretText'),
      body: h('div', { class: 'keybox' }, h('code', { text: res.token }), copyBtn(res.token)),
      actions: [{ label: t('done'), cls: 'primary', value: true }],
    }));
    load();
  };
  load();
  return h('div', { class: 'card' },
    h('div', { class: 'card-head' }, icon('key', 18), h('h2', { text: t('apiKeys') }),
      h('button', { type: 'button', class: 'btn sm', onclick: create }, icon('plus', 15), t('newKey'))),
    body);
}

// --- Web Push in the admin's own browser ----------------------------------

function b64urlBytes(s) {
  const raw = atob(s.replace(/-/g, '+').replace(/_/g, '/') + '='.repeat((4 - (s.length % 4)) % 4));
  return Uint8Array.from(raw, (c) => c.charCodeAt(0));
}

function browserPushSupported() {
  return window.isSecureContext && 'serviceWorker' in navigator && 'PushManager' in window && 'Notification' in window;
}

async function browserSubscription() {
  if (!browserPushSupported()) return null;
  const reg = await navigator.serviceWorker.getRegistration('/admin/');
  return reg ? reg.pushManager.getSubscription() : null;
}

async function browserSubscribe(vapidKey) {
  // Ask first, while the click still counts as a user gesture.
  const permission = await Notification.requestPermission();
  if (permission !== 'granted') throw new Error(t('pushBlocked'));
  await navigator.serviceWorker.register('/admin/sw.js', { scope: '/admin/' });
  const reg = await navigator.serviceWorker.ready;
  const key = b64urlBytes(vapidKey);
  let sub = await reg.pushManager.getSubscription();
  if (sub) {
    const cur = sub.options && sub.options.applicationServerKey ? new Uint8Array(sub.options.applicationServerKey) : null;
    if (cur && (cur.length !== key.length || cur.some((b, i) => b !== key[i]))) { await sub.unsubscribe(); sub = null; }
  }
  if (!sub) sub = await reg.pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: key });
  return sub.toJSON();
}

const ownerPushKey = 'nc-admin-push';
const ownerPushMap = () => { try { return JSON.parse(store.get(ownerPushKey, '{}')) || {}; } catch { return {}; } };

function deviceLabel() {
  const ua = navigator.userAgent;
  const browser = /Edg\//.test(ua) ? 'Edge' : /Firefox\//.test(ua) ? 'Firefox' : /Chrome\//.test(ua) ? 'Chrome' : /Safari\//.test(ua) ? 'Safari' : 'Browser';
  const os = /Android/.test(ua) ? 'Android' : /iPhone|iPad/.test(ua) ? 'iOS' : /Mac OS/.test(ua) ? 'macOS' : /Windows/.test(ua) ? 'Windows' : /Linux/.test(ua) ? 'Linux' : '';
  return os ? `${browser} · ${os}` : browser;
}

const KIND_ICON = { webpush: 'globe', fcm: 'phone', telegram: 'send', webhook: 'link' };
const KIND_NAME = KIND_LABEL;

function pushCard(app) {
  const appPath = `/v1/apps/${encodeURIComponent(app.id)}`;
  const body = h('div', { class: 'card-body' }, loading());
  let info; let settings;

  const load = async () => {
    try {
      [info, settings] = await Promise.all([api('GET', appPath + '/push'), api('GET', '/v1/push/settings')]);
      await draw();
    } catch (err) { clear(body).appendChild(errorBox(err, load)); }
  };

  const removeSub = async (sub) => {
    try {
      await api('DELETE', `${appPath}/push/subscriptions/${encodeURIComponent(sub.id)}`);
      const m = ownerPushMap();
      if (m[app.id] === sub.id) { delete m[app.id]; store.set(ownerPushKey, JSON.stringify(m)); }
      load();
    } catch (err) { showError(err); }
  };

  const subRow = (sub) => h('div', { class: 'list-item static' },
    h('div', { class: 'kind', style: 'background:var(--accent-soft);color:var(--accent)' }, icon(KIND_ICON[sub.kind] || 'bell', 18)),
    h('div', { class: 'grow' },
      h('div', { class: 'ttl', dir: 'auto', text: sub.owner ? (sub.label || t('you')) : t('userN', { u: sub.user || '—' }) }),
      h('div', { class: 'meta' },
        h('span', { class: 'badge plain', text: KIND_NAME[sub.kind] || sub.kind }),
        sub.platform ? h('span', { class: 'm ltr', text: sub.platform }) : null,
        sub.allNotifications ? h('span', { class: 'm', text: t('everyone') }) : null,
        sub.locale ? h('span', { class: 'm ltr', text: sub.locale }) : null,
        sub.failures ? h('span', { class: 'badge st-expired', title: sub.lastError, text: t('failuresN', { n: num(sub.failures) }) }) : null)),
    h('button', { type: 'button', class: 'icon-btn', title: t('remove'), 'aria-label': t('remove'), onclick: () => removeSub(sub) }, icon('trash', 16)));

  const draw = async () => {
    const c = info.counts;
    const owners = info.subscriptions.filter((x) => x.owner && x.kind !== 'webhook');
    const hooks = info.subscriptions.filter((x) => x.kind === 'webhook');
    const users = info.subscriptions.filter((x) => !x.owner);
    const bot = settings.telegram.bot;

    // This browser.
    const mine = ownerPushMap()[app.id];
    const current = await browserSubscription().catch(() => null);
    const isOn = !!(current && mine && owners.some((x) => x.id === mine));
    let browserRow;
    if (!browserPushSupported()) browserRow = h('div', { class: 'hint', text: t('pushUnsupported') });
    else if (Notification.permission === 'denied') browserRow = h('div', { class: 'hint', text: t('pushBlocked') });
    else if (isOn) browserRow = h('div', { class: 'hint', style: 'display:flex;gap:6px;align-items:center' }, icon('check', 16), t('pushOn'));
    else {
      browserRow = h('button', { type: 'button', class: 'btn sm', onclick: async (e) => {
        e.currentTarget.disabled = true;
        try {
          const subscription = await browserSubscribe(settings.webPush.publicKey);
          const saved = await api('POST', appPath + '/push/owner', { subscription, label: deviceLabel() });
          const m = ownerPushMap(); m[app.id] = saved.id; store.set(ownerPushKey, JSON.stringify(m));
          snack(t('pushOn'));
          load();
        } catch (err) { showError(err); load(); }
      } }, icon('ring', 15), t('enablePush'));
    }

    // Telegram owner chat.
    let tgBox;
    if (!bot) {
      tgBox = h('div', { class: 'hint' }, t('telegramNoBot'), ' ', h('a', { href: '#/settings', text: t('settings') }));
    } else {
      const chat = h('input', { class: 'input mono', dir: 'ltr', placeholder: '-1001234567890', autocomplete: 'off', inputmode: 'text' });
      const label = h('input', { class: 'input', dir: 'auto', maxlength: 80, placeholder: t('label') });
      const errEl = h('div', { class: 'err-text', hidden: true });
      tgBox = h('form', { onsubmit: async (e) => {
        e.preventDefault();
        errEl.hidden = true;
        const btn = e.currentTarget.querySelector('[type=submit]');
        btn.disabled = true;
        try { await api('POST', appPath + '/push/telegram', { chatId: chat.value.trim(), label: label.value.trim() }); snack(t('chatLinked')); load(); }
        catch (ex) { errEl.textContent = fieldErrors(ex); errEl.hidden = false; btn.disabled = false; }
      } },
      h('div', { class: 'hint', style: 'margin-bottom:8px' }, t('telegramChatHint', { bot }), ' ',
        h('a', { href: `https://t.me/${bot}`, target: '_blank', rel: 'noopener', class: 'ltr', text: '@' + bot })),
      h('div', { class: 'row stack-sm' }, chat, label, h('button', { type: 'submit', class: 'btn sm' }, t('connect'))),
      errEl);
    }

    // Test.
    const testOut = h('div', { class: 'stack', style: 'gap:4px;margin-top:8px' });
    const test = async (e) => {
      const btn = e.currentTarget;
      btn.disabled = true;
      clear(testOut);
      try {
        const res = await api('POST', appPath + '/push/test');
        if (!res.results.length) testOut.appendChild(h('div', { class: 'hint', text: t('testNothing') }));
        for (const r of res.results) {
          const ok = r.result === 'delivered';
          testOut.appendChild(h('div', { class: ok ? 'hint' : 'err-text', style: 'display:flex;gap:6px;align-items:center' },
            icon(ok ? 'check' : 'error', 15), `${r.label || KIND_NAME[r.kind]}: `, ok ? t('testDelivered') : t('testFailed', { e: r.error || r.result })));
        }
        if (res.results.some((r) => r.result === 'gone')) load();
      } catch (err) { showError(err); }
      btn.disabled = false;
    };

    // Firebase.
    let fcmBox;
    if (info.fcm.configured) {
      fcmBox = h('div', null,
        h('div', { style: 'display:flex;gap:8px;align-items:center;flex-wrap:wrap' }, icon('check', 16),
          h('span', { text: t('fcmConnected', { p: '' }) }), h('code', { class: 'ltr', text: info.fcm.projectId })),
        h('div', { class: 'hint ltr', style: 'text-align:start;margin-top:4px', text: info.fcm.clientEmail }),
        h('button', { type: 'button', class: 'btn sm danger', style: 'margin-top:10px', onclick: async () => {
          if (!(await confirmDialog({ title: t('fcmDisconnect'), text: t('fcmDisconnectConfirm'), confirm: t('fcmDisconnect'), danger: true }))) return;
          try { await api('DELETE', appPath + '/push/fcm'); load(); } catch (err) { showError(err); }
        } }, t('fcmDisconnect')));
    } else {
      const ta = h('textarea', { class: 'textarea mono', rows: 4, dir: 'ltr', spellcheck: 'false', placeholder: '{ "type": "service_account", … }' });
      const file = h('input', { type: 'file', accept: '.json,application/json', hidden: true, onchange: async () => {
        if (file.files[0]) ta.value = await file.files[0].text();
      } });
      const errEl = h('div', { class: 'err-text', hidden: true });
      fcmBox = h('form', { onsubmit: async (e) => {
        e.preventDefault();
        errEl.hidden = true;
        const btn = e.currentTarget.querySelector('[type=submit]');
        btn.disabled = true;
        try { await api('PUT', appPath + '/push/fcm', { credentials: ta.value.trim() }); snack(t('fcmSaved')); load(); }
        catch (ex) { errEl.textContent = fieldErrors(ex); errEl.hidden = false; btn.disabled = false; }
      } },
      h('div', { class: 'hint', style: 'margin-bottom:8px', text: t('fcmHint') }),
      file,
      h('button', { type: 'button', class: 'btn sm', onclick: () => file.click() }, icon('plus', 14), t('fcmChoose')),
      h('div', { class: 'hint', style: 'margin:8px 0 4px', text: t('fcmPaste') }), ta, errEl,
      h('div', { style: 'margin-top:10px;display:flex;justify-content:flex-end' }, h('button', { type: 'submit', class: 'btn primary sm' }, t('fcmConnect'))));
    }

    // Webhooks.
    const hookUrl = h('input', { class: 'input mono', dir: 'ltr', type: 'url', inputmode: 'url', autocapitalize: 'off', spellcheck: 'false', placeholder: 'https://discord.com/api/webhooks/…' });
    const hookFormat = h('select', { class: 'select' }, [['', t('formatAuto')], ['discord', 'Discord'], ['slack', 'Slack'], ['json', 'JSON']].map(([v, l]) => h('option', { value: v, text: l })));
    const hookLabel = h('input', { class: 'input', dir: 'auto', maxlength: 80, placeholder: t('label') });
    const hookLocale = h('input', { class: 'input mono', dir: 'ltr', maxlength: 20, placeholder: 'fa', autocapitalize: 'off' });
    const hookAll = h('input', { type: 'checkbox' });
    const hookTargeted = h('input', { type: 'checkbox' });
    const hookErr = h('div', { class: 'err-text', hidden: true });
    const hookForm = h('form', { onsubmit: async (e) => {
      e.preventDefault();
      hookErr.hidden = true;
      const btn = e.currentTarget.querySelector('[type=submit]');
      btn.disabled = true;
      try {
        const res = await api('POST', appPath + '/push/webhooks', { url: hookUrl.value.trim(), format: hookFormat.value, label: hookLabel.value.trim(),
          locale: hookLocale.value.trim(), allNotifications: hookAll.checked, targeted: hookTargeted.checked });
        snack(t('webhookAdded'));
        if (res.secret) {
          await dialog(() => ({ title: t('webhookSecretTitle'), text: t('webhookSecretText'),
            body: h('div', { class: 'keybox' }, h('code', { text: res.secret }), copyBtn(res.secret)), actions: [{ label: t('done'), cls: 'primary', value: true }] }));
        }
        load();
      } catch (ex) { hookErr.textContent = fieldErrors(ex); hookErr.hidden = false; btn.disabled = false; }
    } },
    h('div', { class: 'field' }, h('label', { class: 'label', text: t('webhookUrl') }), hookUrl),
    h('div', { class: 'row stack-sm' },
      h('div', { class: 'field' }, h('label', { class: 'label', text: t('webhookFormat') }), hookFormat),
      h('div', { class: 'field' }, h('label', { class: 'label', text: t('webhookLocale') }), hookLocale)),
    h('div', { class: 'field' }, h('label', { class: 'label', text: t('label') }), hookLabel),
    h('label', { class: 'check', style: 'margin-top:10px' }, hookAll, h('span', { text: t('webhookAll') })),
    h('label', { class: 'check', style: 'margin-top:6px' }, hookTargeted, h('span', { text: t('webhookTargeted') })),
    hookErr,
    h('div', { style: 'margin-top:10px;display:flex;justify-content:flex-end' }, h('button', { type: 'submit', class: 'btn sm' }, icon('plus', 14), t('addWebhook'))));

    // One user.
    const userInput = h('input', { class: 'input mono', dir: 'ltr', autocapitalize: 'off', spellcheck: 'false', placeholder: t('userIdPlaceholder') });
    const userOut = h('div');
    const findUser = async (e) => {
      if (e) e.preventDefault();
      const user = userInput.value.trim();
      if (!user) return;
      clear(userOut).appendChild(loading());
      try {
        const res = await api('GET', `/v1/users/${encodeURIComponent(user)}/devices?app=${encodeURIComponent(app.id)}`);
        clear(userOut);
        append(userOut, [
          res.items.length ? h('div', { class: 'list flush' }, res.items.map(subRow)) : h('div', { class: 'hint', style: 'margin-top:8px', text: t('noDevices') }),
          h('div', { class: 'actions-row', style: 'margin-top:10px' },
            h('a', { class: 'btn sm primary', href: `#/compose?app=${encodeURIComponent(app.id)}&user=${encodeURIComponent(user)}` }, icon('send', 14), t('sendToUser')),
            res.items.length ? h('button', { type: 'button', class: 'btn sm danger', onclick: async () => {
              if (!(await confirmDialog({ title: t('removeAllDevices'), text: t('removeAllConfirm'), confirm: t('remove'), danger: true }))) return;
              try {
                const r = await api('DELETE', `/v1/users/${encodeURIComponent(user)}/devices?app=${encodeURIComponent(app.id)}`);
                snack(t('devicesRemoved', { n: num(r.removed) }));
                load();
              } catch (err) { showError(err); }
            } }, icon('trash', 14), t('removeAllDevices')) : null),
        ]);
      } catch (err) { clear(userOut); showError(err); }
    };

    clear(body);
    append(body, [
      h('div', { class: 'chips' },
        h('span', { class: 'badge plain' }, icon('globe', 13), ` Web Push ${num(c.webpush)}`),
        h('span', { class: 'badge plain' }, icon('phone', 13), ` FCM ${num(c.fcm)}`),
        h('span', { class: 'badge plain' }, icon('send', 13), ` Telegram ${num(c.telegram)}`),
        c.webhook ? h('span', { class: 'badge plain' }, icon('link', 13), ` Webhook ${num(c.webhook)}`) : null,
        c.pending ? h('span', { class: 'badge st-scheduled', text: `${num(c.pending)} ${t('pending')}` }) : null),
      h('h3', { class: 'sub-h', text: t('ownerDevices') }),
      h('div', { class: 'hint', style: 'margin-bottom:10px', text: t('ownerDevicesHint') }),
      h('div', { class: 'field' }, h('span', { class: 'label' }, icon('globe', 15), t('thisBrowser')), browserRow),
      h('div', { class: 'field' }, h('span', { class: 'label' }, icon('send', 15), t('telegramChat')), tgBox),
      owners.length ? h('div', { class: 'list flush' }, owners.map(subRow)) : null,
      h('div', { style: 'margin-top:10px' }, h('button', { type: 'button', class: 'btn sm', onclick: test }, icon('send', 15), t('sendTest')), testOut),
      h('h3', { class: 'sub-h' }, icon('link', 16), t('webhooks')),
      h('div', { class: 'hint', style: 'margin-bottom:10px', text: t('webhooksHint') }),
      hooks.length ? h('div', { class: 'list flush', style: 'margin-bottom:12px' }, hooks.map(subRow)) : null,
      h('details', { class: 'more', open: hooks.length ? null : true }, h('summary', null, icon('chevron', 16), t('addWebhook')), h('div', null, hookForm)),
      h('h3', { class: 'sub-h' }, icon('phone', 16), t('fcmTitle')),
      fcmBox,
      h('h3', { class: 'sub-h' }, icon('users', 16), t('findUser')),
      h('div', { class: 'hint', style: 'margin-bottom:8px', text: t('findUserHint') }),
      h('form', { class: 'row stack-sm', onsubmit: findUser }, userInput, h('button', { type: 'submit', class: 'btn sm' }, icon('search', 14), t('find'))),
      userOut,
      h('details', { class: 'more' },
        h('summary', null, icon('chevron', 16), `${t('subscribers')} (${num(c.users)})`),
        h('div', null, users.length ? h('div', { class: 'list flush' }, users.map(subRow)) : h('div', { class: 'hint', text: t('noSubscribers') }))),
    ]);
  };

  load();
  return h('div', { class: 'card' }, h('div', { class: 'card-head' }, icon('ring', 18), h('h2', { text: t('pushTitle') })), body);
}

async function viewApp(id) {
  let app = await api('GET', '/v1/apps/' + encodeURIComponent(id));
  const top = () => setTop({ title: app.name, back: 'apps', nav: 'apps', actions: [h('a', { class: 'btn primary sm', href: '#/compose?app=' + encodeURIComponent(app.id) }, icon('plus', 16), h('span', { text: t('newNotification') }))] });
  top();

  const rotateSecret = async () => {
    if (!(await confirmDialog({ title: t('rotateSecret'), text: t('rotateSecretConfirm'), confirm: t('rotate'), danger: true }))) return;
    try {
      const res = await api('POST', `/v1/apps/${encodeURIComponent(app.id)}/rotate-secret`);
      await showSecret(res.secretKey);
      route();
    } catch (err) { showError(err); }
  };
  const rotatePublic = async () => {
    if (!(await confirmDialog({ title: t('rotatePublic'), text: t('rotatePublicConfirm'), confirm: t('rotate'), danger: true }))) return;
    try { await api('POST', `/v1/apps/${encodeURIComponent(app.id)}/rotate-public-key`); route(); } catch (err) { showError(err); }
  };
  const del = async () => {
    if (!(await confirmDialog({ title: t('deleteApp'), text: t('deleteAppConfirm'), confirm: t('delete'), danger: true, requireText: app.id }))) return;
    try { await api('DELETE', '/v1/apps/' + encodeURIComponent(app.id)); state.apps = null; snack(t('appDeleted')); go('apps'); } catch (err) { showError(err); }
  };

  const nameInput = h('input', { class: 'input', value: app.name, dir: 'auto', maxlength: 80 });
  const origins = h('textarea', { class: 'textarea mono', rows: 3, dir: 'ltr', placeholder: 'https://shop.example', spellcheck: 'false', autocapitalize: 'off' });
  origins.value = app.allowedOrigins.join('\n');
  const settingsErr = h('div', { class: 'err-text', hidden: true });
  const saveSettings = async (e) => {
    e.preventDefault();
    settingsErr.hidden = true;
    try {
      app = await api('PATCH', '/v1/apps/' + encodeURIComponent(app.id), { name: nameInput.value, allowedOrigins: origins.value.split(/\s+/).filter(Boolean) });
      state.apps = null;
      origins.value = app.allowedOrigins.join('\n');
      top();
      snack(t('updated'));
    } catch (ex) {
      settingsErr.textContent = fieldErrors(ex);
      settingsErr.hidden = false;
    }
  };

  // Parts that change with the app's signing settings.
  const signingSlot = h('div');
  const integrationSlot = h('div', { class: 'card-body' });
  const drawSigning = () => {
    clear(signingSlot).appendChild(signingCard(app, (updated) => { app = updated; state.apps = null; drawSigning(); }));
    clear(integrationSlot).appendChild(codeTabs(snippets(app)));
  };
  drawSigning();

  return h('div', { class: 'grid two' },
    h('div', { class: 'stack' },
      h('div', { class: 'card' },
        h('div', { class: 'card-head' }, icon('key', 18), h('h2', { text: t('publicKey') })),
        h('div', { class: 'card-body' },
          h('div', { class: 'keybox' }, h('code', { text: app.publicKey }), copyBtn(app.publicKey)),
          h('div', { class: 'hint', style: 'margin-top:8px', text: t('publicKeyHint') }),
          h('a', { class: 'btn sm', style: 'margin-top:12px', target: '_blank', rel: 'noopener',
            href: '/sdk/demo.html#' + new URLSearchParams({ key: app.publicKey, user: 'test-user', locale: lang() }) }, icon('external', 14), t('testPage')))),
      h('div', { class: 'card' },
        h('div', { class: 'card-head' }, icon('lock', 18), h('h2', { text: t('secretKey') })),
        h('div', { class: 'card-body' },
          h('div', { class: 'keybox' }, h('code', { text: 'sk_' + '•'.repeat(20) + app.secretHint }), h('button', { class: 'btn sm', onclick: rotateSecret }, icon('refresh', 14), t('rotate'))),
          h('div', { class: 'hint', style: 'margin-top:8px', text: t('secretKeyHint') }))),
      keysCard(app),
      signingSlot,
      h('div', { class: 'card' },
        h('div', { class: 'card-head' }, icon('code', 18), h('h2', { text: t('integration') })),
        integrationSlot)),
    h('div', { class: 'stack' },
      h('form', { class: 'card', onsubmit: saveSettings },
        h('div', { class: 'card-head' }, icon('settings', 18), h('h2', { text: t('settings') })),
        h('div', { class: 'card-body' },
          h('div', { class: 'field' }, h('label', { class: 'label', text: t('appNameLabel') }), nameInput),
          h('div', { class: 'field' }, h('label', { class: 'label' }, icon('globe', 15), t('allowedOrigins')), origins, h('div', { class: 'hint', text: t('allowedOriginsHint') })),
          settingsErr,
          h('div', { style: 'margin-top:14px;display:flex;justify-content:flex-end' }, h('button', { class: 'btn primary', type: 'submit' }, t('save'))))),
      statsCard(app, (updated) => { app = updated; state.apps = null; }),
      lookCard(app, (updated) => { app = updated; state.apps = null; }),
      pushCard(app),
      h('div', { class: 'card' },
        h('div', { class: 'card-head' }, h('h2', { text: `${t('notifications')}` }), h('a', { class: 'btn ghost sm', href: '#/notifications?app=' + encodeURIComponent(app.id) }, t('viewAll'))),
        h('div', { class: 'card-body' }, h('div', { class: 'chips' },
          h('span', { class: 'badge st-active', text: `${num(app.counts.active)} ${t('active')}` }),
          h('span', { class: 'badge st-scheduled', text: `${num(app.counts.scheduled)} ${t('scheduled')}` }),
          h('span', { class: 'badge st-draft', text: `${num(app.counts.draft)} ${t('drafts')}` }),
          h('span', { class: 'badge plain', text: t('notificationsCount', { n: num(app.counts.total) }) })))),
      h('div', { class: 'card', style: 'border-color:color-mix(in srgb, var(--error) 35%, var(--border))' },
        h('div', { class: 'card-head' }, h('h2', { style: 'color:var(--error)', text: t('dangerZone') })),
        h('div', { class: 'card-body actions-row' },
          h('button', { class: 'btn danger sm', onclick: rotatePublic }, icon('refresh', 14), t('rotatePublic')),
          h('button', { class: 'btn danger sm', onclick: del }, icon('trash', 14), t('deleteApp'))))));
}

// ---------------------------------------------------------------------------
// Settings
// ---------------------------------------------------------------------------

function pushSettingsCards() {
  const tgBody = h('div', { class: 'card-body' }, loading());
  const wpBody = h('div', { class: 'card-body' }, loading());
  const urlBody = h('div', { class: 'card-body' }, loading());
  const save = async (patch, errEl, btn) => {
    errEl.hidden = true;
    if (btn) btn.disabled = true;
    try { draw(await api('PATCH', '/v1/push/settings', patch)); snack(t('updated')); }
    catch (ex) { errEl.textContent = fieldErrors(ex); errEl.hidden = false; if (btn) btn.disabled = false; }
  };
  const draw = (st) => {
    const pu = st.publicUrl || { value: '', managed: false };
    const puErr = h('div', { class: 'err-text', hidden: true });
    const puInput = h('input', { class: 'input mono', dir: 'ltr', type: 'url', value: pu.value, disabled: pu.managed, placeholder: 'https://notify.example.com', autocapitalize: 'off' });
    clear(urlBody);
    append(urlBody, [
      h('form', { onsubmit: (e) => { e.preventDefault(); save({ publicUrl: puInput.value.trim() }, puErr, e.currentTarget.querySelector('[type=submit]')); } },
        h('div', { class: 'field' }, puInput, h('div', { class: 'hint', text: pu.managed ? t('managedBy', { v: 'NC_PUBLIC_URL' }) : t('publicUrlHint') })),
        puErr,
        pu.managed ? null : h('div', { style: 'margin-top:12px;display:flex;justify-content:flex-end' }, h('button', { type: 'submit', class: 'btn primary' }, t('save')))),
    ]);
    const tg = st.telegram;
    const status = tg.bot
      ? h('div', { style: 'display:flex;gap:6px;align-items:center' }, icon('check', 16), t('botConnected', { bot: tg.bot }), ' ',
        h('a', { href: `https://t.me/${tg.bot}`, target: '_blank', rel: 'noopener' }, icon('external', 14)))
      : tg.error ? h('div', { class: 'err-text', text: tg.error })
        : h('div', { class: 'hint', text: tg.configured ? t('botStarting') : t('botNotSet') });
    const tgErr = h('div', { class: 'err-text', hidden: true });
    const token = h('input', { class: 'input mono', type: 'password', dir: 'ltr', autocomplete: 'off', spellcheck: 'false', placeholder: '123456789:AA…' });
    clear(tgBody);
    append(tgBody, [
      h('div', { class: 'hint', style: 'margin-bottom:12px', text: t('telegramBotHint') }),
      status,
      tg.managed ? h('div', { class: 'hint', style: 'margin-top:10px', text: t('managedBy', { v: 'NC_TELEGRAM_BOT_TOKEN' }) })
        : h('form', { style: 'margin-top:12px', onsubmit: (e) => { e.preventDefault(); save({ telegramBotToken: token.value.trim() }, tgErr, e.currentTarget.querySelector('[type=submit]')); } },
          h('div', { class: 'field' }, h('label', { class: 'label', text: t('botToken') }), token),
          tgErr,
          h('div', { style: 'margin-top:12px;display:flex;gap:8px;justify-content:flex-end' },
            tg.configured ? h('button', { type: 'button', class: 'btn danger', onclick: (e) => save({ telegramBotToken: '' }, tgErr, e.currentTarget) }, t('disconnect')) : null,
            h('button', { type: 'submit', class: 'btn primary' }, t('save')))),
    ]);
    const wp = st.webPush;
    const wpErr = h('div', { class: 'err-text', hidden: true });
    const contact = h('input', { class: 'input mono', dir: 'ltr', value: wp.contact, disabled: wp.managed, placeholder: 'mailto:you@example.com', autocapitalize: 'off' });
    clear(wpBody);
    append(wpBody, [
      h('div', { class: 'field' }, h('span', { class: 'label', text: t('vapidKey') }), h('div', { class: 'keybox' }, h('code', { text: wp.publicKey }), copyBtn(wp.publicKey))),
      h('form', { onsubmit: (e) => { e.preventDefault(); save({ webPushContact: contact.value.trim() }, wpErr, e.currentTarget.querySelector('[type=submit]')); } },
        h('div', { class: 'field' }, h('label', { class: 'label', text: t('webPushContact') }), contact,
          h('div', { class: 'hint', text: wp.managed ? t('managedBy', { v: 'NC_WEBPUSH_CONTACT' }) : t('webPushContactHint') })),
        wpErr,
        wp.managed ? null : h('div', { style: 'margin-top:12px;display:flex;justify-content:flex-end' }, h('button', { type: 'submit', class: 'btn primary' }, t('save')))),
    ]);
  };
  const load = async () => {
    try { draw(await api('GET', '/v1/push/settings')); }
    catch (err) { clear(tgBody).appendChild(errorBox(err, load)); clear(wpBody); clear(urlBody); }
  };
  load();
  return [
    h('div', { class: 'card' }, h('div', { class: 'card-head' }, icon('globe', 18), h('h2', { text: t('publicUrl') })), urlBody),
    h('div', { class: 'card' }, h('div', { class: 'card-head' }, icon('send', 18), h('h2', { text: t('telegramBot') })), tgBody),
    h('div', { class: 'card' }, h('div', { class: 'card-head' }, icon('ring', 18), h('h2', { text: t('webPushTitle') })), wpBody),
  ];
}

async function viewSettings() {
  setTop({ title: t('settings'), nav: 'settings' });
  const session = await api('GET', '/v1/auth/session');
  const seg = (items, current, onPick) => h('div', { class: 'seg' }, items.map(([k, label, ic]) =>
    h('button', { type: 'button', class: current === k ? 'on' : '', onclick: () => onPick(k) }, ic ? icon(ic, 15) : null, label)));

  const cur = h('input', { class: 'input', type: 'password', autocomplete: 'current-password', dir: 'ltr', required: true });
  const nw = h('input', { class: 'input', type: 'password', autocomplete: 'new-password', minlength: 8, dir: 'ltr', required: true });
  const pwErr = h('div', { class: 'err-text', hidden: true });
  const pwForm = h('form', {
    class: 'card',
    onsubmit: async (e) => {
      e.preventDefault();
      pwErr.hidden = true;
      try {
        await api('POST', '/v1/auth/password', { current: cur.value, new: nw.value });
        cur.value = nw.value = '';
        snack(t('passwordChanged'));
      } catch (ex) {
        pwErr.textContent = ex.code === 'wrong_password' ? t('wrongPassword') : ex.fields && ex.fields.length ? ex.fields[0].message : ex.message;
        pwErr.hidden = false;
      }
    },
  },
  h('div', { class: 'card-head' }, icon('lock', 18), h('h2', { text: t('changePassword') })),
  h('div', { class: 'card-body' },
    session.passwordManaged
      ? h('div', { class: 'hint', text: t('passwordManaged') })
      : [
        h('div', { class: 'field' }, h('label', { class: 'label', text: t('currentPassword') }), cur),
        h('div', { class: 'field' }, h('label', { class: 'label', text: t('newPassword') }), nw),
        pwErr,
        h('div', { style: 'margin-top:14px;display:flex;justify-content:flex-end' }, h('button', { class: 'btn primary', type: 'submit' }, t('save'))),
      ]));

  const logout = async () => {
    try { await api('POST', '/v1/auth/logout'); } catch { /* ignore */ }
    state.session = null;
    state.apps = null;
    location.hash = '#/';
    route();
  };

  return h('div', { class: 'stack', style: 'max-width:640px' },
    h('div', { class: 'card' },
      h('div', { class: 'card-head' }, icon('globe', 18), h('h2', { text: t('language') })),
      h('div', { class: 'card-body' }, seg(Object.entries(LANGS), lang(), (k) => { store.set('nc-admin-lang', k); setLang(k); shell = null; route(); }))),
    h('div', { class: 'card' },
      h('div', { class: 'card-head' }, icon('sun', 18), h('h2', { text: t('theme') })),
      h('div', { class: 'card-body' }, seg([['auto', t('themeAuto')], ['light', t('light'), 'sun'], ['dark', t('dark'), 'moon']], state.theme, (k) => {
        state.theme = k; store.set('nc-admin-theme', k); applyTheme(); route();
      }))),
    pushSettingsCards(),
    pwForm,
    h('div', { class: 'card' },
      h('div', { class: 'card-head' }, icon('info', 18), h('h2', { text: t('about') })),
      h('div', { class: 'card-body' },
        h('dl', { class: 'kv' }, h('dt', { text: t('version') }), h('dd', { class: 'ltr', style: 'text-align:start', text: session.version })),
        h('div', { class: 'actions-row', style: 'margin-top:14px' },
          h('a', { class: 'btn sm', href: '/docs', target: '_blank', rel: 'noopener' }, icon('external', 14), t('apiDocs')),
          h('button', { class: 'btn sm danger', onclick: logout }, icon('logout', 14, 'flip'), t('signOut'))))));
}

// ---------------------------------------------------------------------------

applyTheme();
route();
