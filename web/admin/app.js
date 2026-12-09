// NotifyCenter admin panel. Plain ES modules, no build step.
import { t, setLang, lang, LANGS, num, dateTime, relTime, dayLabel, regionName, listSep } from './i18n.js';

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
  database: '<ellipse cx="12" cy="5" rx="9" ry="3"/><path d="M3 5v14a9 3 0 0 0 18 0V5"/><path d="M3 12a9 3 0 0 0 18 0"/>',
  cloud: '<path d="M17.5 19H9a7 7 0 1 1 6.71-9h1.79a4.5 4.5 0 1 1 0 9Z"/>',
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
  chevronDown: '<path d="m6 9 6 6 6-6"/>',
  sun: '<circle cx="12" cy="12" r="4"/><path d="M12 2v2M12 20v2M4.93 4.93l1.41 1.41M17.66 17.66l1.41 1.41M2 12h2M20 12h2M6.34 17.66l-1.41 1.41M19.07 4.93l-1.41 1.41"/>',
  moon: '<path d="M12 3a6 6 0 0 0 9 9 9 9 0 1 1-9-9Z"/>',
  logout: '<path d="M9 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h4M16 17l5-5-5-5M21 12H9"/>',
  external: '<path d="M15 3h6v6M10 14 21 3M18 13v6a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h6"/>',
  chart: '<path d="M3 3v16a2 2 0 0 0 2 2h16"/><path d="M18 17V9"/><path d="M13 17V5"/><path d="M8 17v-3"/>',
  send: '<path d="M14.54 21.69a.5.5 0 0 0 .94-.03l6.5-19a.5.5 0 0 0-.64-.64l-19 6.5a.5.5 0 0 0-.03.94l7.93 3.18a2 2 0 0 1 1.11 1.11z"/><path d="m21.85 2.15-10.94 10.93"/>',
  link: '<path d="M10 13a5 5 0 0 0 7.54.54l3-3a5 5 0 0 0-7.07-7.07l-1.72 1.71"/><path d="M14 11a5 5 0 0 0-7.54-.54l-3 3a5 5 0 0 0 7.07 7.07l1.71-1.71"/>',
  phone: '<rect width="14" height="20" x="5" y="2" rx="2"/><path d="M12 18h.01"/>',
  download: '<path d="M12 15V3"/><path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><path d="m7 10 5 5 5-5"/>',
  funnel: '<path d="M10 20a1 1 0 0 0 .55.9l2 1A1 1 0 0 0 14 21v-7a2 2 0 0 1 .52-1.34L21.74 4.67A1 1 0 0 0 21 3H3a1 1 0 0 0-.74 1.67l7.22 7.99A2 2 0 0 1 10 14z"/>',
  mail: '<rect width="20" height="16" x="2" y="4" rx="2"/><path d="m22 7-8.97 5.7a1.94 1.94 0 0 1-2.06 0L2 7"/>',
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

/** Who is signed in to the panel: the owner, or a member with a role. */
const me = () => (state.session && state.session.user) || { id: 'owner', username: 'admin', role: 'owner', twoFactor: false };
const isAdmin = () => me().role === 'owner' || me().role === 'admin';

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

// The app the panel works on. It is picked once in the top bar (or the
// sidebar) and remembered; every page shows that app.
const LAST_APP = 'nc-admin-last-app';
function currentApp(apps = state.apps) {
  if (!apps || !apps.length) return null;
  const id = store.get(LAST_APP, '');
  return apps.find((a) => a.id === id) || apps[0];
}
function setCurrentApp(id) { store.set(LAST_APP, id); }
const initial = (name) => (Array.from(name.trim())[0] || '?').toUpperCase();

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
  { key: 'settings', path: 'settings', icon: 'settings' },
];

function buildShell() {
  const nav = (cls) => NAV.map((n) => h('a', { href: '#/' + n.path, 'data-nav': n.key, class: cls },
    cls === 'tab' ? h('span', { class: 'pill' }, icon(n.icon, 21)) : icon(n.icon, 19), h('span', { text: t(n.key) })));
  const topTitle = h('h1');
  const topBack = h('span');
  const topSwitch = h('div', { class: 'top-switch' });
  const sideSwitch = h('div', { class: 'side-switch' });
  const topActions = h('div', { class: 'actions-row' });
  const main = h('main', { class: 'main', id: 'main' });
  const topbar = h('header', { class: 'topbar' }, topBack, topSwitch, topTitle, topActions);
  const el = h('div', { class: 'shell' },
    h('aside', { class: 'sidebar' },
      h('div', { class: 'brand' }, h('div', { class: 'logo' }, icon('bell', 17)), 'NotifyCenter'),
      sideSwitch,
      h('nav', null, nav('')),
      h('div', { class: 'grow' }),
      h('div', { class: 'foot ltr', text: state.session && state.session.version ? 'v' + state.session.version.replace(/^v/, '') : '' })),
    h('div', null, topbar, main),
    h('nav', { class: 'tabbar' }, nav('tab')));
  window.addEventListener('scroll', () => topbar.classList.toggle('scrolled', window.scrollY > 4), { passive: true });
  return { el, main, topTitle, topBack, topActions, topbar, topSwitch, sideSwitch };
}

/**
 * Sets the top bar. Pages without back are top-level: on phones the bar
 * shows the app switcher and the page's title goes at the top of the page.
 * appChip names the current app on pages that belong to it: true opens the
 * switcher and reloads the page, a function is called with the picked app
 * instead, 'static' only shows it.
 */
function setTop({ title, back, actions, nav, appChip }) {
  document.title = title ? `${title} · NotifyCenter` : 'NotifyCenter';
  shell.topTitle.textContent = title || '';
  shell.topbar.classList.toggle('top', !back);
  shell.title = back ? '' : title || '';
  clear(shell.topBack);
  if (back) {
    shell.topBack.appendChild(h('a', { class: 'icon-btn back', href: back === 'home' ? '#/' : '#/' + back, 'aria-label': t('back') }, icon('back', 22, 'flip')));
  }
  clear(shell.topActions);
  const app = appChip ? currentApp() : null;
  let chip = null;
  if (app) {
    const inner = [h('span', { class: 'av', text: initial(app.name) }), h('span', { dir: 'auto', text: app.name })];
    chip = appChip === 'static' ? h('span', { class: 'app-chip', title: app.name }, inner)
      : h('button', { type: 'button', class: 'app-chip', 'aria-haspopup': 'dialog', 'aria-label': `${t('switchApp')}: ${app.name}`,
        onclick: () => openSwitcher(typeof appChip === 'function' ? appChip : null) }, inner, icon('chevronDown', 14));
  }
  append(shell.topActions, [chip, ...(actions || [])]);
  shell.el.querySelectorAll('[data-nav]').forEach((a) => a.classList.toggle('on', a.dataset.nav === nav));
}

function switcherButton() {
  const app = currentApp();
  if (!app) return null;
  return h('button', { type: 'button', class: 'switcher', 'aria-haspopup': 'dialog', 'aria-label': `${t('switchApp')}: ${app.name}`, onclick: () => openSwitcher() },
    h('span', { class: 'av', text: initial(app.name) }),
    h('span', { class: 'sw-text' }, h('b', { dir: 'auto', text: app.name }), h('small', { class: 'ltr', text: app.id })),
    icon('chevronDown', 18));
}

function drawSwitcher() {
  if (!shell) return;
  clear(shell.topSwitch).appendChild(switcherButton() || h('span'));
  clear(shell.sideSwitch).appendChild(switcherButton() || h('span'));
}

async function openSwitcher(onPick) {
  let apps;
  try { apps = await loadApps(true); } catch (err) { showError(err); return; }
  const cur = currentApp(apps);
  const pick = await dialog((close) => ({
    title: t('apps'),
    body: h('div', { class: 'app-list' },
      apps.map((a) => h('button', { type: 'button', class: 'app-pick' + (a.id === cur.id ? ' on' : ''), 'aria-current': a.id === cur.id ? 'true' : null, onclick: () => close(a.id) },
        h('span', { class: 'av', text: initial(a.name) }),
        h('span', { class: 'grow' }, h('b', { dir: 'auto', text: a.name }),
          h('small', null, h('span', { class: 'ltr', text: a.id }), ' · ', t('activeCount', { n: num(a.counts.active) }))),
        a.id === cur.id ? icon('check', 18) : null)),
      h('button', { type: 'button', class: 'app-pick new', onclick: () => close('*new') },
        h('span', { class: 'av' }, icon('plus', 18)), h('span', { class: 'grow' }, h('b', { text: t('newApp') })))),
    actions: [{ label: t('close') }],
  }));
  if (pick === '*new') { createAppDialog(); return; }
  if (pick && pick !== cur.id) {
    setCurrentApp(pick);
    if (onPick) { drawSwitcher(); onPick(pick); } else route();
  }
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
  // Styles hide what a viewer cannot use, such as the buttons for new notifications.
  document.documentElement.dataset.role = me().role;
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
    segments: viewSegments,
    automations: viewAutomations,
    settings: viewSettings,
  };
  const view = views[parts[0] || ''] || viewDashboard;
  try {
    const apps = await loadApps();
    const asked = query.get('app');
    if (asked && apps.some((a) => a.id === asked)) setCurrentApp(asked);
    drawSwitcher();
    const node = await view(parts.slice(1), query);
    if (token !== viewToken) return;
    clear(main);
    if (shell.title) main.appendChild(h('h1', { class: 'page-title', text: shell.title }));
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

/** The reports of the statistics tab. */
function analyticsTabs(active) {
  return h('div', { class: 'tabs an-tabs' }, [['', 'overview', 'chart'], ['funnels', 'funnels', 'funnel'], ['retention', 'retention', 'users']].map(([path, key, ic]) =>
    h('a', { class: 'chip' + (active === path ? ' on' : ''), href: '#/analytics' + (path ? '/' + path : '') }, icon(ic, 14), t(key))));
}

/** What an export can hold, with the label of each choice. */
const EXPORTS = [['days', 'expDays'], ['page', 'topPages'], ['entry', 'entryPages'], ['source', 'sources'], ['campaign', 'campaigns'], ['medium', 'mediums'],
  ['device', 'deviceTypes'], ['browser', 'browsers'], ['os', 'systems'], ['country', 'countries'], ['event', 'events'],
  ['conversion', 'notificationConversions'], ['notifications', 'expNotifications']];

/** Asks what to download and starts the download of the CSV file. */
async function exportDialog(appId, days) {
  const what = await dialog((close) => {
    const sel = h('select', { class: 'select' }, EXPORTS.map(([v, k]) => h('option', { value: v, text: t(k) })));
    return { title: t('exportCsv'), text: t('exportText'), body: sel,
      actions: [{ label: t('cancel') }, { label: t('download'), cls: 'primary', submit: true }], onSubmit: (c) => c(sel.value) };
  });
  if (what) window.location.href = `/v1/export?app=${encodeURIComponent(appId)}&what=${encodeURIComponent(what)}&days=${days}`;
}

async function viewAnalytics(parts, query) {
  // Segments and automations used to live here; old links still work.
  if (parts[0] === 'segments' || parts[0] === 'automations') {
    const qs = query.toString();
    go(parts.join('/') + (qs ? '?' + qs : ''));
    return null;
  }
  if (parts[0] === 'funnels') return viewFunnels(parts.slice(1));
  if (parts[0] === 'retention') return viewRetention();
  if (parts[0] === 'event' && parts[1]) return viewEvent(decodeURIComponent(parts.slice(1).join('/')), query);
  setTop({ title: t('analytics'), nav: 'analytics' });
  if (!currentApp()) return onboarding();
  const appId = currentApp().id;
  let days = Number(store.get('nc-admin-an-days')) || 7;
  const box = h('div', { class: 'stack' });
  const periods = h('div', { class: 'seg' }, AN_PERIODS.map(([d, k]) => h('button', { type: 'button', class: d === days ? 'on' : '',
    onclick: (e) => { days = d; store.set('nc-admin-an-days', String(d)); periods.querySelectorAll('button').forEach((b) => b.classList.toggle('on', b === e.target)); load(); } }, t(k))));
  const head = h('div', { class: 'an-head' }, periods,
    h('button', { type: 'button', class: 'icon-btn', title: t('exportCsv'), 'aria-label': t('exportCsv'), onclick: () => exportDialog(appId, days) }, icon('download', 18)),
    h('button', { type: 'button', class: 'icon-btn', title: t('refresh'), 'aria-label': t('refresh'), onclick: () => load() }, icon('refresh', 18)));

  async function enable() {
    try { await api('PATCH', '/v1/apps/' + encodeURIComponent(appId), { analytics: { enabled: true } }); state.apps = null; snack(t('updated')); route(); } catch (err) { showError(err); }
  }

  async function load() {
    clear(box).appendChild(loading());
    const app = (await loadApps()).find((a) => a.id === appId) || currentApp();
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
          label2: (r) => [h('a', { class: 'tl-link', href: '#/analytics/event/' + encodeURIComponent(r.value), text: r.value }),
            r.amount ? h('small', { class: 'tl-sub', text: `${t('value')}: ${num(Math.round(r.amount * 100) / 100)}` }) : null] }]),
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

/**
 * One event: how often it happened over the days, and per value of one of
 * its properties. A value can be opened to break it down further.
 */
async function viewEvent(name, query) {
  setTop({ title: name, back: 'analytics', nav: 'analytics' });
  if (!currentApp()) return onboarding();
  const appId = currentApp().id;
  let days = Number(store.get('nc-admin-an-days')) || 7;
  let by = query.get('by') || '';
  const where = query.getAll('where').filter((w) => w.includes(':'));
  let mode = 'values';
  const box = h('div', { class: 'stack' });
  const qs = (extra = {}) => {
    const p = new URLSearchParams({ app: appId, days: String(days) });
    if (by) p.set('by', by);
    where.forEach((w) => p.append('where', w));
    Object.entries(extra).forEach(([k, v]) => p.set(k, v));
    return p.toString();
  };
  // Keep the choice in the address, so it can be shared and survives a reload.
  const remember = () => {
    const p = new URLSearchParams();
    if (by) p.set('by', by);
    where.forEach((w) => p.append('where', w));
    const next = '#/analytics/event/' + encodeURIComponent(name) + (p.toString() ? '?' + p : '');
    if (location.hash !== next) history.replaceState(null, '', next);
  };
  const periods = h('div', { class: 'seg' }, AN_PERIODS.map(([d, k]) => h('button', { type: 'button', class: d === days ? 'on' : '',
    onclick: (e) => { days = d; store.set('nc-admin-an-days', String(d)); periods.querySelectorAll('button').forEach((b) => b.classList.toggle('on', b === e.target)); load(); } }, t(k))));
  const head = h('div', { class: 'an-head' }, periods,
    h('button', { type: 'button', class: 'icon-btn', title: t('exportCsv'), 'aria-label': t('exportCsv'),
      onclick: () => { window.location.href = '/v1/export?' + qs({ what: 'event', event: name }); } }, icon('download', 18)),
    h('button', { type: 'button', class: 'icon-btn', title: t('refresh'), 'aria-label': t('refresh'), onclick: () => load() }, icon('refresh', 18)));

  const valueText = (v) => (v === null ? t('notSet') : v === '' ? '""' : v);
  async function load() {
    remember();
    clear(box).appendChild(loading());
    let rep, keys;
    try {
      [rep, keys] = await Promise.all([
        api('GET', `/v1/analytics/events/${encodeURIComponent(name)}?${qs()}`),
        api('GET', `/v1/analytics/events/${encodeURIComponent(name)}/props?${qs()}`)]);
    } catch (err) { clear(box).appendChild(errorBox(err, load)); return; }
    clear(box);
    const tot = rep.total;

    // Filters in use, each removable.
    if (where.length) {
      box.appendChild(h('div', { class: 'chips ev-where' }, h('span', { class: 'hint', text: t('onlyWhere') }),
        where.map((w, i) => {
          const [k, ...v] = w.split(':');
          return h('button', { type: 'button', class: 'chip on', title: t('remove'), onclick: () => { where.splice(i, 1); load(); } },
            h('bdi', { text: `${k} = ${v.join(':')}` }), icon('x', 13));
        })));
    }
    box.appendChild(h('div', { class: 'stats an-stats' },
      h('div', { class: 'card stat' }, h('div', { class: 'k' }, icon('click', 15), t('count')), h('div', { class: 'v', text: num(tot.hits) })),
      h('div', { class: 'card stat' }, h('div', { class: 'k' }, icon('users', 15), t('visitors')), h('div', { class: 'v', text: num(tot.visitors) })),
      tot.amount ? h('div', { class: 'card stat' }, h('div', { class: 'k' }, icon('chart', 15), t('value')), h('div', { class: 'v', text: num(tot.amount) })) : null));
    box.appendChild(h('div', { class: 'card' },
      h('div', { class: 'card-head' }, h('h2', { text: t('eventOverDays') }), h('span', { class: 'sub', text: t(AN_PERIODS.find(([d]) => d === days)[1]) })),
      h('div', { class: 'card-body' }, chart(rep.days.map((d, i) => ({ day: d, hits: tot.daily[i], none: 0 })),
        { a: 'hits', b: 'none', tip: (d) => `${d.day}: ${num(d.hits)}` }))));

    // The properties to break down by.
    const usable = keys.props.filter((k) => !where.some((w) => w.split(':')[0] === k.key));
    const card = h('div', { class: 'card' }, h('div', { class: 'card-head' }, icon('apps', 18), h('h2', { text: t('byProp') })));
    const body = h('div', { class: 'card-body' });
    card.appendChild(body);
    box.appendChild(card);
    if (!keys.props.length) {
      body.appendChild(h('div', { class: 'hint', text: t('noEventProps') }));
      return;
    }
    body.appendChild(h('div', { class: 'chips ev-keys' }, usable.map((k) => h('button', { type: 'button', class: 'chip' + (k.key === by ? ' on' : ''),
      onclick: () => { by = k.key === by ? '' : k.key; load(); } }, h('bdi', { text: k.key }), h('small', { text: num(k.values < 0 ? 1000 : k.values) + (k.values < 0 ? '+' : '') })))));
    if (!by || !rep.rows.length) {
      body.appendChild(h('div', { class: 'hint', style: 'margin-top:8px', text: by ? t('noData') : t('byPropHint') }));
      return;
    }
    const modes = h('div', { class: 'seg', style: 'margin:12px 0 8px' }, [['values', t('byValue')], ['days', t('byDay')]].map(([m, l]) => h('button', {
      type: 'button', class: m === mode ? 'on' : '', onclick: () => { mode = m; load(); } }, l)));
    body.appendChild(modes);
    if (mode === 'values') {
      const max = Math.max(...rep.rows.map((r) => r.hits), 1);
      const amounts = rep.rows.some((r) => r.amount);
      body.appendChild(h('div', { class: 'toplist' },
        h('div', { class: 'tl-head' }, h('span', { text: by }), h('span', { class: 'tl-nums' }, h('span', { text: t('count') }), h('span', { class: 'tl-vis', text: t('visitors') }))),
        rep.rows.map((r) => {
          const open = r.value === null ? null : () => { where.push(`${by}:${r.value}`); by = ''; load(); };
          return h(open ? 'button' : 'div', { type: open ? 'button' : undefined, class: 'tl-row' + (open ? ' tl-open' : ''), onclick: open, title: open ? t('openValue') : '' },
            h('i', { class: 'tl-bar', style: `width:${Math.max(2, (100 * r.hits) / max)}%` }),
            h('span', { class: 'tl-label' }, h('bdi', { text: valueText(r.value) }),
              amounts && r.amount ? h('small', { class: 'tl-sub', text: `${t('value')}: ${num(r.amount)}` }) : null),
            h('span', { class: 'tl-nums' }, h('b', { text: num(r.hits) }), h('span', { class: 'tl-vis', text: num(r.visitors) })));
        })));
      body.appendChild(h('div', { class: 'hint', style: 'margin-top:8px', text: (rep.more ? t('moreValues', { n: num(rep.more) }) + ' ' : '') + t('openValueHint') }));
    } else {
      const top = rep.rows.slice(0, 5);
      body.appendChild(h('div', { class: 'table-wrap' }, h('table', { class: 'table' },
        h('thead', null, h('tr', null, h('th', { text: t('day') }), top.map((r) => h('th', null, h('bdi', { text: valueText(r.value) }))), h('th', { text: t('totalWord') }))),
        h('tbody', null, rep.days.map((d, i) => ({ d, i })).reverse().map(({ d, i }) => h('tr', null,
          h('td', { text: dayLabel(d, true) }),
          top.map((r) => h('td', { class: 'num', text: r.daily[i] ? num(r.daily[i]) : '·' })),
          h('td', { class: 'num', text: num(rep.total.daily[i]) })))))));
      if (rep.rows.length > 5) body.appendChild(h('div', { class: 'hint', style: 'margin-top:8px', text: t('topFiveByDay') }));
    }
    if (rep.keptDays && days > rep.keptDays) body.appendChild(h('div', { class: 'hint', style: 'margin-top:8px', text: t('keptOnly', { n: num(rep.keptDays) }) }));
  }
  load();
  return h('div', { class: 'stack' }, head, box);
}

const stepText = (st) => (st.type === 'event' ? eventText(st.event, st.match, st.props) : st.path + (st.match === 'prefix' ? '*' : ''));

/** Funnels: the list, or one funnel with its steps and numbers. */
async function viewFunnels(parts) {
  if (!currentApp()) { setTop({ title: t('analytics'), nav: 'analytics' }); return onboarding(); }
  const appId = currentApp().id;
  if (parts[0]) return funnelPage(parts[0], appId);
  setTop({ title: t('analytics'), nav: 'analytics', actions: [h('a', { class: 'btn primary sm', href: '#/analytics/funnels/new' }, icon('plus', 16), h('span', { text: t('newFunnel') }))] });
  const res = await api('GET', '/v1/funnels?app=' + encodeURIComponent(appId));
  const body = res.items.length
    ? h('div', { class: 'card' }, h('div', { class: 'list' }, res.items.map((f) => h('a', { class: 'list-item', href: '#/analytics/funnels/' + encodeURIComponent(f.id) },
      h('div', { class: 'kind', style: 'background:var(--accent-soft);color:var(--accent)' }, icon('funnel', 18)),
      h('div', { class: 'grow' }, h('div', { class: 'ttl' }, h('bdi', { text: f.name })),
        h('div', { class: 'meta' }, h('span', { class: 'm ltr', text: f.steps.map(stepText).join('  →  ') }))),
      icon('chevron', 18, 'flip')))))
    : h('div', { class: 'card empty', style: 'padding:36px 20px' }, h('div', { class: 'ill' }, icon('funnel', 28)),
      h('h3', { text: t('noFunnels') }), h('p', { text: t('funnelsIntro') }),
      h('a', { class: 'btn primary', href: '#/analytics/funnels/new' }, icon('plus', 16), t('newFunnel')));
  return h('div', { class: 'stack' }, analyticsTabs('funnels'), body);
}

async function funnelPage(id, appId) {
  const isNew = id === 'new';
  const f = isNew ? { app: appId, name: '', steps: [{ type: 'page', path: '/', match: 'exact' }, { type: 'event', event: '' }] }
    : await api('GET', `/v1/funnels/${encodeURIComponent(id)}?days=1`);
  setTop({ title: isNew ? t('newFunnel') : f.name, back: 'analytics/funnels', nav: 'analytics', appChip: isNew ? true : 'static' });
  const steps = f.steps.map((st) => ({ ...st }));
  let days = Number(store.get('nc-admin-fn-days')) || 30;
  const name = h('input', { class: 'input', dir: 'auto', maxlength: 80, required: true, value: f.name, placeholder: t('funnelNamePlaceholder') });
  const stepsBox = h('div', { class: 'stack', style: 'gap:10px' });
  const result = h('div');
  const errEl = h('div', { class: 'err-text', hidden: true });
  const ready = () => steps.length >= 2 && steps.every((st) => (st.type === 'event' ? (st.event || '').trim() : (st.path || '').startsWith('/')));
  const payload = () => steps.map((st) => (st.type === 'event' ? { type: 'event', event: (st.event || '').trim(), match: st.match || 'exact', ...(st.props ? { props: st.props } : {}) }
    : { type: 'page', path: (st.path || '').trim(), match: st.match || 'exact' }));
  let timer; let run = 0;
  const count = () => {
    clearTimeout(timer);
    if (!ready()) { clear(result).appendChild(h('div', { class: 'hint', text: t('funnelFill') })); return; }
    timer = setTimeout(async () => {
      const mine = ++run;
      clear(result).appendChild(loading());
      try {
        const res = await api('POST', `/v1/funnels/preview?days=${days}`, { app: f.app, steps: payload() });
        if (mine !== run) return;
        drawResult(res);
      } catch (ex) { if (mine === run) clear(result).appendChild(h('div', { class: 'err-text', text: fieldErrors(ex) })); }
    }, 450);
  };
  const drawResult = (res) => {
    const v = res.result.visitors;
    const first = v[0] || 0;
    const pctOf = (n, base) => (base ? num(Math.round((n / base) * 1000) / 10) + '%' : '—');
    clear(result);
    append(result, [
      h('div', { class: 'fn' }, res.steps.map((st, i) => h('div', { class: 'fn-step' },
        h('div', { class: 'fn-top' }, h('span', { class: 'ab-letter', text: num(i + 1) }),
          h('span', { class: 'grow ltr fn-name', text: stepText(st) }),
          h('b', { text: num(v[i]) }), h('span', { class: 'fn-pct', text: pctOf(v[i], first) })),
        h('div', { class: 'fn-bar' }, h('i', { style: `width:${first ? Math.max(1.5, (100 * v[i]) / first) : 0}%` })),
        i > 0 ? h('div', { class: 'fn-drop', text: v[i - 1] ? t('funnelDrop', { n: num(v[i - 1] - v[i]), p: pctOf(v[i - 1] - v[i], v[i - 1]) }) : ' ' }) : null))),
      h('div', { class: 'hint', style: 'margin-top:10px', text: t('funnelHint') + (res.keptDays && days > res.keptDays ? ' ' + t('keptOnly', { n: num(res.keptDays) }) : '')
        + (res.result.truncated ? ' ' + t('funnelTruncated') : '') }),
    ]);
  };
  const drawSteps = () => {
    clear(stepsBox);
    steps.forEach((st, i) => {
      const value = st.type === 'event'
        ? h('input', { class: 'input', dir: 'ltr', value: st.event || '', placeholder: 'signup', 'aria-label': t('event'), oninput: (e) => { st.event = e.target.value; count(); } })
        : h('input', { class: 'input mono', dir: 'ltr', value: st.path || '', placeholder: '/pricing', 'aria-label': t('page'), oninput: (e) => { st.path = e.target.value; count(); } });
      stepsBox.appendChild(h('div', { class: 'ab-variant' },
        h('div', { class: 'ab-head' }, h('span', { class: 'ab-letter', text: num(i + 1) }),
          h('select', { class: 'select', style: 'width:auto', 'aria-label': t('stepKind'), onchange: (e) => { st.type = e.target.value; st.match = 'exact'; delete st.props; drawSteps(); count(); } },
            [['page', t('stepPage')], ['event', t('stepEvent')]].map(([k, l]) => h('option', { value: k, text: l, selected: st.type === k }))),
          h('span', { class: 'grow' }),
          steps.length > 2 ? h('button', { type: 'button', class: 'icon-btn', 'aria-label': t('delete'), onclick: () => { steps.splice(i, 1); drawSteps(); count(); } }, icon('x', 18)) : null),
        value,
        st.type === 'page' ? sw(t('includeSubpages'), st.match === 'prefix', (on) => { st.match = on ? 'prefix' : 'exact'; count(); })
          : [prefixSwitch(st, 'match', count), eventPropsEditor(st, 'props', count)]));
    });
    if (steps.length < 6) {
      stepsBox.appendChild(h('button', { type: 'button', class: 'btn sm', style: 'align-self:flex-start', onclick: () => { steps.push({ type: 'event', event: '' }); drawSteps(); count(); } },
        icon('plus', 14), t('addStep')));
    }
  };
  const periods = h('div', { class: 'seg' }, AN_PERIODS.map(([d, k]) => h('button', { type: 'button', class: d === days ? 'on' : '',
    onclick: (e) => { days = d; store.set('nc-admin-fn-days', String(d)); periods.querySelectorAll('button').forEach((b) => b.classList.toggle('on', b === e.target)); count(); } }, t(k))));
  const save = async (e) => {
    e.preventDefault();
    errEl.hidden = true;
    try {
      const body = { name: name.value.trim(), steps: payload() };
      const saved = isNew ? await api('POST', '/v1/funnels', { app: f.app, ...body }) : await api('PATCH', '/v1/funnels/' + encodeURIComponent(id), body);
      snack(t('saved'));
      if (isNew) go('analytics/funnels/' + encodeURIComponent(saved.id)); else setTop({ title: saved.name, back: 'analytics/funnels', nav: 'analytics', appChip: 'static' });
    } catch (ex) { errEl.textContent = fieldErrors(ex); errEl.hidden = false; }
  };
  const del = async () => {
    if (!(await confirmDialog({ title: t('deleteFunnel'), text: t('deleteFunnelText'), confirm: t('delete'), danger: true }))) return;
    try { await api('DELETE', '/v1/funnels/' + encodeURIComponent(id)); go('analytics/funnels'); } catch (err) { showError(err); }
  };
  drawSteps();
  count();
  return h('form', { class: 'stack', onsubmit: save },
    h('div', { class: 'card' }, h('div', { class: 'card-head' }, icon('funnel', 18), h('h2', { text: t('funnelSteps') })),
      h('div', { class: 'card-body' },
        h('div', { class: 'field' }, h('label', { class: 'label', text: t('funnelName') }), name),
        h('div', { class: 'hint', style: 'margin-bottom:10px', text: t('funnelStepsHint') }),
        stepsBox)),
    h('div', { class: 'card' }, h('div', { class: 'card-head' }, icon('chart', 18), h('h2', { text: t('funnelResult') })),
      h('div', { class: 'card-body' }, h('div', { class: 'an-head', style: 'margin-bottom:14px' }, periods), result)),
    errEl,
    h('div', { class: 'actions-row write-only', style: 'justify-content:space-between' },
      isNew ? h('span') : h('button', { type: 'button', class: 'btn danger sm', onclick: del }, icon('trash', 15), t('delete')),
      h('button', { type: 'submit', class: 'btn primary' }, t('save'))));
}

/** Weekly cohorts: of the users who came first in a week, how many came back later. */
async function viewRetention() {
  setTop({ title: t('analytics'), nav: 'analytics' });
  if (!currentApp()) return onboarding();
  const appId = currentApp().id;
  let weeks = Number(store.get('nc-admin-rt-weeks')) || 8;
  const box = h('div');
  const load = async () => {
    clear(box).appendChild(loading());
    try {
      const res = await api('GET', `/v1/analytics/retention?app=${encodeURIComponent(appId)}&weeks=${weeks}`);
      clear(box);
      if (!res.weeks.some((w) => w.users)) {
        box.appendChild(h('div', { class: 'card empty', style: 'padding:36px 20px' }, h('div', { class: 'ill' }, icon('users', 28)),
          h('h3', { text: t('retentionEmpty') }), h('p', { text: t('retentionIntro') })));
        return;
      }
      const day = (d) => dayLabel(d, true);
      const cell = (n, base, i) => {
        if (n == null) return h('td', { class: 'rt-none' });
        const p = base ? n / base : 0;
        // The first week is everyone by definition; the colour starts with the weeks after.
        return h('td', { class: 'rt-cell', title: `${num(n)} / ${num(base)}`,
          style: i === 0 || !base ? '' : `background:color-mix(in srgb, var(--accent) ${Math.round(8 + p * 62)}%, transparent)`,
          text: base ? num(Math.round(p * 100)) + '%' : '—' });
      };
      box.appendChild(h('div', { class: 'card' },
        h('div', { class: 'rt-wrap' }, h('table', { class: 'rt' },
          h('thead', null, h('tr', null, h('th', { text: t('cohortWeek') }), h('th', { text: t('usersCol') }),
            res.weeks.map((_, i) => h('th', { text: i === 0 ? t('weekFirst') : t('weekN', { n: num(i) }) })))),
          h('tbody', null, res.weeks.map((w) => h('tr', null,
            h('th', { class: 'rt-week', text: day(w.start) }), h('td', { class: 'rt-users', text: num(w.users) }),
            res.weeks.map((_, i) => cell(w.returned[i], w.users, i)))))))));
      box.appendChild(h('div', { class: 'hint', style: 'margin:10px 4px 0', text: t('retentionHint') + (res.keptDays && weeks * 7 > res.keptDays ? ' ' + t('keptOnly', { n: num(res.keptDays) }) : '') }));
    } catch (err) { clear(box).appendChild(errorBox(err, load)); }
  };
  const pick = h('div', { class: 'seg' }, [4, 8, 12].map((n) => h('button', { type: 'button', class: n === weeks ? 'on' : '',
    onclick: (e) => { weeks = n; store.set('nc-admin-rt-weeks', String(n)); pick.querySelectorAll('button').forEach((b) => b.classList.toggle('on', b === e.target)); load(); } }, t('weeksN', { n: num(n) }))));
  load();
  return h('div', { class: 'stack' }, analyticsTabs('retention'), h('div', { class: 'an-head' }, pick), box);
}

// ---- Segments ----

const COND_TYPES = ['inactive', 'active', 'new', 'visited', 'notVisited', 'did', 'didNot', 'prop'];
const PROP_OPS = ['is', 'isNot', 'contains', 'gt', 'lt', 'exists', 'notExists'];

// iso wraps user text (paths, event names) in a first-strong isolate so
// it doesn't reorder the Persian around it.
const iso = (v) => `\u2068${v}\u2069`;

/** What an event filter picks, in a line: practice* (lang = fa, level = 2). */
function eventText(event, match, props) {
  const p = Object.entries(props || {}).map(([k, v]) => `${k} = ${v}`).join(', ');
  return iso(event + (match === 'prefix' ? '*' : '') + (p ? ` (${p})` : ''));
}

/**
 * The property values an event filter asks for, edited as rows of a name
 * and a value, up to five: obj[key] becomes { name: value }, or goes away
 * when empty. Values are text; the server compares "2" with 2.
 */
function eventPropsEditor(obj, key, onChange) {
  const rows = Object.entries(obj[key] || {}).map(([k, v]) => ({ k, v: String(v) }));
  const box = h('div', { class: 'ev-props' });
  const sync = () => {
    const out = {};
    rows.forEach((r) => { const k = r.k.trim(); const v = r.v.trim(); if (k && v) out[k] = v; });
    if (Object.keys(out).length) obj[key] = out; else delete obj[key];
    onChange();
  };
  const draw = () => {
    clear(box);
    rows.forEach((r, i) => box.appendChild(h('div', { class: 'ev-prop' },
      h('input', { class: 'input mono', dir: 'ltr', placeholder: 'lang', value: r.k, maxlength: 64, autocapitalize: 'off', spellcheck: 'false', 'aria-label': t('propKey'),
        oninput: (e) => { r.k = e.target.value; sync(); } }),
      h('span', { class: 'ev-eq', text: '=' }),
      h('input', { class: 'input', dir: 'auto', placeholder: 'fa', value: r.v, maxlength: 200, 'aria-label': t('propValue'), oninput: (e) => { r.v = e.target.value; sync(); } }),
      h('button', { type: 'button', class: 'icon-btn', 'aria-label': t('remove'), onclick: () => { rows.splice(i, 1); sync(); draw(); } }, icon('x', 16)))));
    if (rows.length < 5) {
      box.appendChild(h('button', { type: 'button', class: 'btn sm ghost ev-add', onclick: () => { rows.push({ k: '', v: '' }); draw(); box.querySelectorAll('input')[rows.length * 2 - 2]?.focus(); } },
        icon('plus', 14), t(rows.length ? 'addPropFilter' : 'withProps')));
    }
  };
  draw();
  return box;
}

/** The switch for matching every event whose name starts with the one given. */
const prefixSwitch = (obj, key, onChange) => sw(t('eventPrefix'), obj[key] === 'prefix', (on) => { obj[key] = on ? 'prefix' : 'exact'; onChange(); });

function condText(c) {
  const days = t('inDays', { n: num(c.days) });
  switch (c.type) {
    case 'visited': case 'notVisited': return `${t('cond-' + c.type)} ${iso(c.path + (c.match === 'prefix' ? '*' : ''))} · ${days}`;
    case 'did': return `${t('cond-did')} ${eventText(c.event, c.match, c.props)}${c.min > 1 ? ' ×' + num(c.min) : ''} · ${days}`;
    case 'didNot': return `${t('cond-didNot')} ${eventText(c.event, c.match, c.props)} · ${days}`;
    case 'prop': return `${iso(c.key)} ${t('op-' + (c.op || 'is'))}${c.value ? ' ' + iso(c.value) : ''}`;
    default: return `${t('cond-' + c.type)} · ${days}`;
  }
}

function pickApp(apps) { return currentApp(apps).id; }

async function viewSegments(parts, query) {
  const apps = await loadApps();
  if (!apps.length) { setTop({ title: t('segments'), back: 'home', nav: 'dashboard' }); return onboarding(); }
  if (parts[0]) return segmentEditor(parts[0], apps, query);
  const appId = pickApp(apps);
  setTop({ title: t('segments'), back: 'home', nav: 'dashboard', appChip: true, actions: [h('a', { class: 'btn primary sm', href: '#/segments/new' }, icon('plus', 16), h('span', { text: t('newSegment') }))] });
  const box = h('div', { class: 'stack' });
  const load = async () => {
    clear(box).appendChild(loading());
    const res = await api('GET', `/v1/segments?app=${encodeURIComponent(appId)}&count=1`);
    clear(box);
    if (!res.items.length) {
      box.appendChild(h('div', { class: 'card empty', style: 'padding:36px 20px' }, h('div', { class: 'ill' }, icon('users', 28)),
        h('h3', { text: t('noSegments') }), h('p', { text: t('segmentsIntro') }),
        h('a', { class: 'btn primary', href: '#/segments/new' }, icon('plus', 16), t('newSegment'))));
      return;
    }
    box.appendChild(h('div', { class: 'card' }, h('div', { class: 'list' }, res.items.map((g) => h('div', { class: 'row-item' },
      h('a', { class: 'grow', href: '#/segments/' + encodeURIComponent(g.id) },
        h('div', { class: 'title', text: g.name }),
        h('div', { class: 'hint', text: g.rules.conditions.map(condText).join(g.rules.match === 'any' ? ` ${t('or')} ` : ` ${t('and')} `) })),
      h('span', { class: 'badge plain', text: t('usersCount', { n: num(g.users ?? 0) }) }),
      h('a', { class: 'btn sm', href: `#/compose?app=${encodeURIComponent(g.app)}&segment=${encodeURIComponent(g.id)}`, title: t('sendToSegment') }, icon('send', 15)))))));
  };
  load();
  return h('div', { class: 'stack' }, h('div', { class: 'hint', text: t('segmentsHint') }), box);
}

async function segmentEditor(id, apps, query) {
  const isNew = id === 'new';
  let seg = isNew ? { app: pickApp(apps), name: '', rules: { match: 'all', conditions: [{ type: 'inactive', days: 7 }] } }
    : (await api('GET', '/v1/segments/' + encodeURIComponent(id))).segment;
  if (!isNew) setCurrentApp(seg.app);
  setTop({ title: isNew ? t('newSegment') : seg.name, back: 'segments', nav: 'dashboard', appChip: isNew ? true : 'static' });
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
      const typeSel = h('select', { class: 'select', onchange: (e) => {
        c.type = e.target.value;
        if (c.type !== 'did' && c.type !== 'didNot') delete c.props;
        if (c.type === 'prop') { c.op = c.op || 'is'; delete c.days; } else if (!c.days) c.days = 7;
        drawConds(); refreshCount();
      } },
        COND_TYPES.map((k) => h('option', { value: k, text: t('cond-' + k), selected: c.type === k })));
      const days = h('input', { class: 'input', type: 'number', min: 1, max: 400, inputmode: 'numeric', dir: 'ltr', style: 'max-width:90px', value: c.days, oninput: (e) => set('days', Number(e.target.value) || 1) });
      const extra = [];
      if (c.type === 'visited' || c.type === 'notVisited') {
        extra.push(h('input', { class: 'input mono', dir: 'ltr', placeholder: '/pricing', value: c.path || '', oninput: (e) => set('path', e.target.value) }));
        extra.push(sw(t('includeSubpages'), c.match === 'prefix', (v) => set('match', v ? 'prefix' : 'exact')));
      }
      if (c.type === 'did' || c.type === 'didNot') {
        extra.push(h('input', { class: 'input', dir: 'ltr', placeholder: 'purchase', value: c.event || '', oninput: (e) => set('event', e.target.value) }));
        extra.push(prefixSwitch(c, 'match', refreshCount));
        extra.push(eventPropsEditor(c, 'props', refreshCount));
        if (c.type === 'did') extra.push(h('label', { class: 'inline-field' }, t('atLeast'), h('input', { class: 'input', type: 'number', min: 1, inputmode: 'numeric', dir: 'ltr', style: 'max-width:80px', value: c.min || 1, oninput: (e) => set('min', Number(e.target.value) || 1) }), t('times')));
      }
      if (c.type === 'prop') {
        const noValue = c.op === 'exists' || c.op === 'notExists';
        extra.push(h('input', { class: 'input mono', dir: 'ltr', placeholder: 'plan', autocapitalize: 'off', spellcheck: 'false', 'aria-label': t('propKey'), value: c.key || '', oninput: (e) => set('key', e.target.value) }));
        extra.push(h('select', { class: 'select', 'aria-label': t('propOp'), onchange: (e) => { c.op = e.target.value; drawConds(); refreshCount(); } },
          PROP_OPS.map((k) => h('option', { value: k, text: t('op-' + k), selected: (c.op || 'is') === k }))));
        if (!noValue) extra.push(h('input', { class: 'input', dir: 'auto', placeholder: 'pro', 'aria-label': t('propValue'), value: c.value || '', oninput: (e) => set('value', e.target.value) }));
      }
      condBox.appendChild(h('div', { class: 'cond' },
        h('div', { class: 'cond-head' }, typeSel,
          rules.conditions.length > 1 ? h('button', { type: 'button', class: 'icon-btn', 'aria-label': t('remove'), onclick: () => { rules.conditions.splice(i, 1); drawConds(); refreshCount(); } }, icon('x', 16)) : null),
        extra,
        c.type === 'prop' ? null : h('label', { class: 'inline-field' }, t('inLast'), days, t('daysWord'))));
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
      go('segments/' + encodeURIComponent(saved.id));
    } catch (ex) { errEl.textContent = fieldErrors(ex); errEl.hidden = false; }
  };
  const del = async () => {
    if (!(await confirmDialog({ title: t('deleteSegment'), text: t('deleteSegmentText'), confirm: t('delete'), danger: true }))) return;
    try { await api('DELETE', '/v1/segments/' + encodeURIComponent(id)); go('segments'); } catch (err) { showError(err); }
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
  let s = tr.type === 'event' ? t('trig-event', { e: eventText(tr.event, tr.match, tr.props) }) : tr.type === 'pageview' ? t('trig-pageview', { p: iso(tr.path + (tr.match === 'prefix' ? '*' : '')) }) : t('trig-inactive', { n: num(tr.days) });
  if (a.delayMinutes) s += ' · ' + t('afterDelay', { d: delayText(a.delayMinutes) });
  if (a.unless) s += ' · ' + t('unlessText', { e: eventText(a.unless, a.unlessMatch, a.unlessProps) });
  if ((a.steps || []).length) s += ' · ' + t('stepsN', { n: num(a.steps.length + 1) });
  return s;
}

function delayText(m) {
  if (m % 1440 === 0) return t('nDays', { n: num(m / 1440) });
  if (m % 60 === 0) return t('nHours', { n: num(m / 60) });
  return t('nMinutes', { n: num(m) });
}

async function viewAutomations(parts, query) {
  const apps = await loadApps();
  if (!apps.length) { setTop({ title: t('automations'), back: 'home', nav: 'dashboard' }); return onboarding(); }
  if (parts[0]) return automationEditor(parts[0], apps, query);
  const appId = pickApp(apps);
  setTop({ title: t('automations'), back: 'home', nav: 'dashboard', appChip: true, actions: [h('a', { class: 'btn primary sm', href: '#/automations/new' }, icon('plus', 16), h('span', { text: t('newAutomation') }))] });
  const box = h('div', { class: 'stack' });
  const load = async () => {
    clear(box).appendChild(loading());
    const res = await api('GET', `/v1/automations?app=${encodeURIComponent(appId)}`);
    clear(box);
    if (!res.items.length) {
      box.appendChild(h('div', { class: 'card empty', style: 'padding:36px 20px' }, h('div', { class: 'ill' }, icon('send', 28)),
        h('h3', { text: t('noAutomations') }), h('p', { text: t('automationsIntro') }),
        h('a', { class: 'btn primary', href: '#/automations/new' }, icon('plus', 16), t('newAutomation'))));
      return;
    }
    box.appendChild(h('div', { class: 'card' }, h('div', { class: 'list' }, res.items.map((a) => h('div', { class: 'row-item' },
      h('a', { class: 'grow', href: '#/automations/' + encodeURIComponent(a.id) },
        h('div', { class: 'title', text: a.name }),
        h('div', { class: 'hint', text: triggerText(a) }),
        h('div', { class: 'hint', text: t('sentCount', { n: num(a.sent) }) + (a.pending ? ' · ' + t('waitingCount', { n: num(a.pending) }) : '') })),
      h('label', { class: 'switch only' }, h('input', { type: 'checkbox', role: 'switch', 'aria-label': t('enabled'), checked: a.enabled,
        onchange: async (e) => {
          try { await api('PATCH', '/v1/automations/' + encodeURIComponent(a.id), { enabled: e.target.checked }); snack(t('updated')); } catch (err) { e.target.checked = !e.target.checked; showError(err); }
        } })))))));
  };
  load();
  return h('div', { class: 'stack' }, h('div', { class: 'hint', text: t('automationsHint') }), box);
}

/** The form of a notification an automation sends, from its template. */
function fromTemplate(tpl, app) {
  const n = tpl || {};
  return { ...blankForm(app), display: n.display || 'toast', level: n.level || 'info', title: n.title || '', body: n.body || '', format: n.format || 'text',
    translations: JSON.parse(JSON.stringify(n.translations || {})), imageUrl: n.imageUrl || '', url: n.url || '', push: !!n.push, urgent: !!n.urgent,
    actions: (n.actions || []).map((x) => ({ ...x })), data: JSON.stringify(n.data || {}, null, 2), priority: n.priority || 0,
    dismissible: n.dismissible !== false, inbox: n.inbox ?? null, look: lookFrom(n.appearance), ttlDays: n.ttl ? Math.round(n.ttl / 864) / 100 : 0 };
}

/** The template to save for a form: everything the editor shows. Variants set through the API stay as they are. */
function templatePayload(f) {
  const p = buildPayload(f, { forPreview: true });
  delete p.app;
  delete p.variants;
  p.push = !!f.push;
  p.urgent = !!f.push && !!f.urgent;
  p.ttl = Math.round((Number(f.ttlDays) || 0) * 86400);
  return p;
}

async function automationEditor(id, apps, query) {
  const isNew = id === 'new';
  const a = isNew ? { app: pickApp(apps), name: '', enabled: true, trigger: { type: 'event', event: 'signup' }, delayMinutes: 0, unless: '', cooldownDays: 7,
    notification: { display: 'toast', level: 'info', title: '', body: '', url: '', push: true } }
    : await api('GET', '/v1/automations/' + encodeURIComponent(id));
  if (!isNew) setCurrentApp(a.app);
  setTop({ title: isNew ? t('newAutomation') : a.name, back: 'automations', nav: 'dashboard', appChip: isNew ? true : 'static' });
  const tr = { ...a.trigger };
  const unitOf = (m) => (m % 1440 === 0 && m ? 1440 : m % 60 === 0 && m ? 60 : 1);
  let unit = unitOf(a.delayMinutes);
  const errEl = h('div', { class: 'err-text', hidden: true });
  const input = (obj, key, attrs = {}) => h('input', { class: 'input', value: obj[key] ?? '', ...attrs, oninput: (e) => { obj[key] = attrs.type === 'number' ? Number(e.target.value) : e.target.value; } });
  const name = input(a, 'name', { maxlength: 80, dir: 'auto', required: true });
  const trigBox = h('div');
  const drawTrigger = () => {
    clear(trigBox);
    const typeSel = h('select', { class: 'select', onchange: (e) => { tr.type = e.target.value; drawTrigger(); } },
      ['event', 'pageview', 'inactive'].map((k) => h('option', { value: k, text: t('trigType-' + k), selected: tr.type === k })));
    trigBox.appendChild(h('div', { class: 'field' }, h('span', { class: 'label', text: t('when') }), typeSel));
    if (tr.type === 'event') trigBox.appendChild(h('div', { class: 'field' }, h('label', { class: 'label', text: t('event') }), input(tr, 'event', { dir: 'ltr', placeholder: 'signup' }),
      prefixSwitch(tr, 'match', () => {}), eventPropsEditor(tr, 'props', () => {})));
    if (tr.type === 'pageview') trigBox.appendChild(h('div', { class: 'field' }, h('label', { class: 'label', text: t('page') }), input(tr, 'path', { dir: 'ltr', placeholder: '/pricing', class: 'input mono' }),
      sw(t('includeSubpages'), tr.match === 'prefix', (v) => { tr.match = v ? 'prefix' : 'exact'; })));
    if (tr.type === 'inactive') trigBox.appendChild(h('div', { class: 'field' }, h('label', { class: 'inline-field' }, t('notBackFor'), input(tr, 'days', { type: 'number', min: 1, max: 365, dir: 'ltr', style: 'max-width:90px' }), t('daysWord'))));
  };
  drawTrigger();
  const delayVal = { v: a.delayMinutes / unit };
  const delayIn = input(delayVal, 'v', { type: 'number', min: 0, dir: 'ltr', style: 'max-width:100px' });
  const unitOptions = (current) => [[1, t('minutes')], [60, t('hours')], [1440, t('daysWord')]].map(([v, l]) => h('option', { value: v, text: l, selected: current === v }));
  const unitSel = h('select', { class: 'select', style: 'width:auto', onchange: (e) => { unit = Number(e.target.value); } }, unitOptions(unit));

  // What is sent: the first notification and its follow-ups, each a whole notification form with the template it came from.
  const msgs = [{ f: fromTemplate(a.notification, a.app), from: a.notification }];
  for (const st of a.steps || []) {
    msgs.push({ f: fromTemplate(st.notification, a.app), from: st.notification, unit: unitOf(st.delayMinutes), v: st.delayMinutes / unitOf(st.delayMinutes) });
  }
  let active = 0;
  let errors = {};
  let moreOpen = false;
  const loc = { value: '' };
  const prefixOf = (i) => (i === 0 ? 'notification.' : `steps[${i - 1}].notification.`);
  const preview = previewPanel(() => buildPayload(msgs[active].f, { forPreview: true }), Object.keys(msgs[0].f.translations));
  const changed = () => preview.refresh();
  const msgBox = h('div', { class: 'stack' });
  const appLooks = (apps.find((x) => x.id === a.app) || {}).appearance || {};
  const show = (i) => {
    active = i;
    loc.value = '';
    preview.setLocales(Object.keys(msgs[i].f.translations));
    render();
    changed();
  };
  const render = () => {
    const y = window.scrollY;
    const m = msgs[active];
    const f = m.f;
    const kit = formKit(() => errors, changed, prefixOf(active));
    const ui = { render, preview, loc };
    const hasError = (i) => Object.keys(errors).some((k) => k.startsWith(prefixOf(i)) || (i > 0 && k.startsWith(`steps[${i - 1}].`)));
    const steps = h('div', { class: 'step-tabs' },
      msgs.map((x, i) => h('button', { type: 'button', class: 'chip' + (i === active ? ' on' : ''), 'aria-pressed': i === active ? 'true' : 'false', onclick: () => show(i) },
        h('span', { class: 'ab-letter', text: num(i + 1) }), i === 0 ? t('firstMessage') : t('followUpN', { n: num(i) }),
        hasError(i) ? h('span', { class: 'dot', style: 'background:var(--error)' }) : null)),
      msgs.length < 6 ? h('button', { type: 'button', class: 'chip', onclick: () => {
        const first = msgs[0].f;
        const next = fromTemplate({ display: first.display, level: first.level, push: first.push, urgent: first.urgent, dismissible: first.dismissible, inbox: first.inbox,
          appearance: lookPayload(first.look), ttl: Math.round((Number(first.ttlDays) || 0) * 86400) }, a.app);
        msgs.push({ f: next, from: {}, unit: 1440, v: 1 });
        show(msgs.length - 1);
      } }, icon('plus', 14), t('addFollowUp')) : null);
    const wait = active === 0 ? null : h('div', { class: 'field', style: 'margin-bottom:14px' }, h('span', { class: 'label', text: t('waitBefore') }),
      h('div', { class: 'inline-field' },
        input(m, 'v', { type: 'number', min: 1, dir: 'ltr', style: 'max-width:90px', 'aria-label': t('waitBefore') }),
        h('select', { class: 'select', style: 'width:auto', 'aria-label': t('waitBefore'), onchange: (e) => { m.unit = Number(e.target.value); } }, unitOptions(m.unit)),
        t('afterPrevious'),
        h('button', { type: 'button', class: 'btn danger sm', style: 'margin-inline-start:auto', onclick: () => {
          msgs.splice(active, 1); errors = {}; show(Math.min(active, msgs.length - 1));
        } }, icon('trash', 14), t('removeFollowUp'))),
      kit.err('delayMinutes') ? h('div', { class: 'err-text', text: kit.err('delayMinutes') }) : null);
    const more = [
      displaySec(f, kit, ui),
      behaviorSec(f, kit, ui),
      kit.sec(t('lifetime'),
        h('label', { class: 'inline-field' }, t('ttlLabel'), input(f, 'ttlDays', { type: 'number', min: 0, max: 365, step: 'any', dir: 'ltr', style: 'max-width:90px' }), t('ttlAfter')),
        kit.err('ttl') ? h('div', { class: 'err-text', text: kit.err('ttl') }) : h('div', { class: 'hint', text: t('ttlHint') })),
      buttonsSec(f, kit, ui),
      appearanceSec(f, kit, appLooks[f.display] || {}),
      kit.sec(t('data'), kit.markInvalid(kit.bind(f, 'data', { rows: 3, dir: 'ltr', spellcheck: 'false', mono: true, 'aria-label': t('data') }, 'textarea'), 'data'),
        kit.err('data') ? h('div', { class: 'err-text', text: kit.err('data') }) : h('div', { class: 'hint', text: t('dataHint') })),
    ];
    const summary = [t(f.display), t(f.level), f.push ? t('withPush') : t('noPush'),
      Number(f.ttlDays) ? t('endsAfterDays', { n: num(Number(f.ttlDays)) }) : t('noEnd'),
      f.actions.length ? t('buttonsN', { n: num(f.actions.length) }) : null].filter(Boolean).join(' · ');
    clear(msgBox);
    append(msgBox, [
      h('div', { class: 'card' },
        h('div', { class: 'card-head' }, icon('bell', 18), h('h2', { text: t('whatToSend') })),
        h('div', { class: 'card-body' },
          steps,
          active === 0 ? h('div', { class: 'hint', style: 'margin:-4px 0 12px', text: msgs.length > 1 ? t('followUpsHint') : t('automationKnownHint') }) : wait,
          contentFields(f, kit, ui))),
      h('details', { class: 'card fold-card', open: moreOpen ? true : null, ontoggle: (e) => { moreOpen = e.currentTarget.open; } },
        h('summary', { class: 'set-row' },
          h('span', { class: 'set-ic' }, icon('settings', 19)),
          h('span', { class: 'grow' }, h('b', { text: t('moreSettings') }), h('small', { text: summary })),
          icon('chevronDown', 18, 'caret')),
        h('div', { class: 'card-body more-body' }, more)),
    ]);
    window.scrollTo(0, y);
  };
  render();

  const save = async (e) => {
    if (e) e.preventDefault();
    errEl.hidden = true;
    errors = {};
    msgs.forEach((m, i) => { try { JSON.parse(m.f.data || '{}'); } catch { errors[prefixOf(i) + 'data'] = t('invalidJson'); } });
    const bad = msgs.findIndex((m, i) => errors[prefixOf(i) + 'data']);
    if (bad >= 0) { moreOpen = true; show(bad); return; }
    const payload = {
      name: a.name, enabled: a.enabled, trigger: tr, delayMinutes: Math.round((Number(delayVal.v) || 0) * unit), unless: a.unless || '',
      unlessMatch: a.unlessMatch || 'exact', unlessProps: a.unlessProps || null,
      cooldownDays: Number(a.cooldownDays) || 0,
      notification: { ...msgs[0].from, ...templatePayload(msgs[0].f) },
      steps: msgs.slice(1).map((m) => ({ delayMinutes: Math.max(1, Math.round((Number(m.v) || 0) * m.unit)), notification: { ...m.from, ...templatePayload(m.f) } })),
    };
    const buttons = form.querySelectorAll('.savebar .btn');
    buttons.forEach((b) => { b.disabled = true; });
    try {
      const saved = isNew ? await api('POST', '/v1/automations', { app: a.app, ...payload }) : await api('PATCH', '/v1/automations/' + encodeURIComponent(id), payload);
      snack(t('saved'));
      go('automations/' + encodeURIComponent(saved.id));
    } catch (ex) {
      buttons.forEach((b) => { b.disabled = false; });
      for (const fe of ex.fields || []) errors[fe.field] = fe.message;
      // Open the message with the first error, and its folded settings when the error is in them.
      const key = Object.keys(errors).find((k) => k.startsWith('notification.') || k.startsWith('steps['));
      if (key) {
        const at = key.startsWith('steps[') ? Number(key.slice(6, key.indexOf(']'))) + 1 : 0;
        const rest = key.slice(key.indexOf('notification.') + 13);
        if (!['title', 'body', 'url'].includes(rest) && !rest.startsWith('translations.')) moreOpen = true;
        if (rest.startsWith('translations.')) { active = at; loc.value = rest.split('.')[1] || ''; preview.setLocales(Object.keys(msgs[at].f.translations)); render(); } else show(Math.min(at, msgs.length - 1));
      } else render();
      const other = (ex.fields || []).filter((fe) => !fe.field.startsWith('notification.') && !fe.field.startsWith('steps['));
      if (!ex.fields || !ex.fields.length || other.length) {
        errEl.textContent = other.length ? other.map((fe) => `${fe.field}: ${fe.message}`).join('\n') : fieldErrors(ex);
        errEl.hidden = false;
      }
      snack(t('fixErrors'), true);
      const first = form.querySelector('.invalid, .err-text:not([hidden])');
      if (first) first.scrollIntoView({ block: 'center', behavior: 'smooth' });
    }
  };
  const del = async () => {
    if (!(await confirmDialog({ title: t('deleteAutomation'), text: t('deleteAutomationText'), confirm: t('delete'), danger: true }))) return;
    try { await api('DELETE', '/v1/automations/' + encodeURIComponent(id)); go('automations'); } catch (err) { showError(err); }
  };
  const form = h('form', { class: 'stack', onsubmit: save },
    h('div', { class: 'card' }, h('div', { class: 'card-body' },
      h('div', { class: 'field' }, h('label', { class: 'label', text: t('automationName') }), name),
      sw(t('enabled'), a.enabled, (v) => { a.enabled = v; }),
      isNew ? null : h('div', { class: 'hint', style: 'margin-top:6px', text: t('sentCount', { n: num(a.sent) }) + (a.pending ? ' · ' + t('waitingCount', { n: num(a.pending) }) : '') }))),
    h('div', { class: 'card' }, h('div', { class: 'card-head' }, icon('ring', 18), h('h2', { text: t('trigger') })), h('div', { class: 'card-body' },
      trigBox,
      h('div', { class: 'field' }, h('span', { class: 'label', text: t('waitBefore') }), h('div', { class: 'inline-field' }, delayIn, unitSel), h('div', { class: 'hint', text: t('waitHint') })),
      h('div', { class: 'field' }, h('label', { class: 'label', text: t('unlessLabel') }), input(a, 'unless', { dir: 'ltr', placeholder: 'purchase' }), h('div', { class: 'hint', text: t('unlessHint') }),
        prefixSwitch(a, 'unlessMatch', () => {}), eventPropsEditor(a, 'unlessProps', () => {})),
      h('div', { class: 'field' }, h('label', { class: 'inline-field' }, t('cooldownLabel'), input(a, 'cooldownDays', { type: 'number', min: 0, max: 365, dir: 'ltr', style: 'max-width:90px' }), t('daysWord')),
        h('div', { class: 'hint', text: t('cooldownHint') })))),
    msgBox,
    errEl,
    h('div', { class: 'savebar' },
      isNew ? null : h('button', { type: 'button', class: 'btn danger', onclick: del }, icon('trash', 15), t('delete')),
      h('div', { class: 'grow' }),
      h('button', { type: 'button', class: 'btn preview-btn', onclick: () => dialog(() => {
        const p = previewPanel(() => buildPayload(msgs[active].f, { forPreview: true }), Object.keys(msgs[active].f.translations));
        return { title: t('preview'), body: p.node, actions: [{ label: t('close') }] };
      }) }, icon('eye', 16), t('preview')),
      h('button', { type: 'submit', class: 'btn primary' }, icon('check', 16), t('save'))));
  return h('div', { class: 'composer' }, form, h('div', { class: 'preview-col' }, preview.node));
}

// ---------------------------------------------------------------------------
// Login
// ---------------------------------------------------------------------------

function viewLogin() {
  shell = null;
  document.title = t('signIn') + ' · NotifyCenter';
  const user = h('input', { class: 'input', autocomplete: 'username', id: 'user', dir: 'ltr', autocapitalize: 'off', spellcheck: 'false', maxlength: 64,
    placeholder: 'admin', value: store.get('nc-admin-user', '') });
  const pw = h('input', { class: 'input', type: 'password', autocomplete: 'current-password', required: true, id: 'pw', dir: 'ltr' });
  const code = h('input', { class: 'input mono', id: 'code', dir: 'ltr', inputmode: 'numeric', autocomplete: 'one-time-code', maxlength: 20, placeholder: '123 456' });
  const codeField = h('div', { class: 'field', hidden: true }, h('label', { class: 'label', for: 'code', text: t('twoStepCode') }), code,
    h('div', { class: 'hint', text: t('twoStepCodeHint') }));
  const err = h('div', { class: 'err-text', hidden: true });
  const btn = h('button', { class: 'btn primary block', type: 'submit' }, t('signIn'));
  const form = h('form', {
    onsubmit: async (e) => {
      e.preventDefault();
      btn.disabled = true;
      btn.textContent = t('signingIn');
      err.hidden = true;
      const body = { password: pw.value };
      const name = user.value.trim();
      if (name) body.username = name;
      if (!codeField.hidden && code.value.trim()) body.code = code.value.trim();
      try {
        await api('POST', '/v1/auth/login', body);
        store.set('nc-admin-user', name);
        state.session = null;
        state.apps = null;
        await route();
      } catch (ex) {
        btn.disabled = false;
        btn.textContent = t('signIn');
        if (ex.code === 'two_factor_required') {
          // The password was right; now the code of the authenticator app.
          codeField.hidden = false;
          code.required = true;
          code.focus();
          return;
        }
        err.textContent = ex.code === 'wrong_password' ? t('wrongLogin') : ex.code === 'wrong_code' ? t('wrongCode')
          : ex.code === 'locked' || ex.status === 429 ? t('lockedOut') : ex.message;
        err.hidden = false;
        (ex.code === 'wrong_code' ? code : pw).select();
      }
    },
  },
  h('div', { class: 'field' }, h('label', { class: 'label', for: 'user' }, t('username'), h('span', { class: 'opt', text: '· ' + t('optional') })), user,
    h('div', { class: 'hint', text: t('usernameHint') })),
  h('div', { class: 'field' }, h('label', { class: 'label', for: 'pw', text: t('password') }), pw),
  codeField,
  err,
  h('div', { style: 'margin-top:16px' }, btn));
  const langSwitch = h('div', { class: 'seg' }, Object.entries(LANGS).map(([code2, name]) => h('button', {
    type: 'button', class: lang() === code2 ? 'on' : '', onclick: () => { store.set('nc-admin-lang', code2); setLang(code2); viewLogin(); },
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
    const q = new URLSearchParams();
    if (locale) q.set('locale', locale);
    if (opts.variant) q.set('variant', opts.variant);
    const item = await api('POST', '/v1/preview' + (q.size ? '?' + q : ''), input);
    clear(box);
    NC.preview(box, item, { theme: opts.theme || document.documentElement.getAttribute('data-theme'), locale: locale || lang() });
  } catch (err) {
    clear(box).appendChild(h('div', { class: 'hint', style: 'padding:24px;text-align:center', text: err.fields && err.fields.length ? t('fixErrors') : err.message }));
  }
}

function previewPanel(getInput, locales, opts = {}) {
  let theme = document.documentElement.getAttribute('data-theme');
  let locale = '';
  let variant = 0;
  const box = h('div', { class: 'preview-box' + (theme === 'dark' ? ' dark-bg' : '') });
  const themeSeg = h('div', { class: 'seg' });
  // Which content of an A/B test is shown.
  const varSeg = h('div', { class: 'seg', hidden: true });
  const fillVariants = (count) => {
    if (variant > count) variant = 0;
    varSeg.hidden = !count;
    clear(varSeg);
    for (let v = 0; v <= count; v++) {
      varSeg.appendChild(h('button', { type: 'button', class: variant === v ? 'on' : '', 'aria-pressed': variant === v ? 'true' : 'false',
        onclick: () => { variant = v; fillVariants(count); refresh(); } }, 'ABCD'[v]));
    }
  };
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
    timer = setTimeout(() => renderPreview(box, getInput(), { theme, locale, variant }), 250);
  };
  drawTheme();
  fillLocales(locales || []);
  fillVariants(opts.variants || 0);
  const node = h('div', { class: 'card' },
    h('div', { class: 'card-head' }, h('h3', { text: t('preview') }), varSeg, locSel, themeSeg),
    h('div', { class: 'card-body' }, box));
  refresh();
  return { node, refresh, setLocales: fillLocales, setVariants: (count) => { fillVariants(count); refresh(); } };
}

// ---------------------------------------------------------------------------
// Dashboard
// ---------------------------------------------------------------------------

async function viewDashboard() {
  setTop({ title: t('dashboard'), nav: 'dashboard', actions: [h('a', { class: 'btn primary sm', href: '#/compose' }, icon('plus', 16), h('span', { text: t('newNotification') }))] });
  const app = currentApp();
  if (!app) return onboarding();
  const q = 'app=' + encodeURIComponent(app.id);
  const [overview, recent, segments, automations] = await Promise.all([
    api('GET', '/v1/overview?days=14&' + q),
    api('GET', '/v1/notifications?limit=6&' + q),
    api('GET', '/v1/segments?count=1&' + q).then((r) => r.items).catch(() => []),
    api('GET', '/v1/automations?' + q).then((r) => r.items).catch(() => []),
  ]);
  // Segments and automations: the first few, with the way to all of them and to a new one.
  const tools = (title, ic, items, row, path, newLabel, intro) => h('div', { class: 'card' },
    h('div', { class: 'card-head' }, icon(ic, 18), h('h2', { text: title }),
      items.length ? h('a', { class: 'btn ghost sm', href: '#/' + path }, t('viewAll')) : null,
      items.length ? h('a', { class: 'icon-btn', href: `#/${path}/new`, title: newLabel, 'aria-label': newLabel }, icon('plus', 18)) : null),
    items.length
      ? h('div', { class: 'list', style: 'margin-top:8px' }, items.slice(0, 4).map(row))
      : h('div', { class: 'empty' }, h('p', { text: intro }), h('a', { class: 'btn', href: `#/${path}/new` }, icon('plus', 16), newLabel)));
  const segmentRow = (g) => h('div', { class: 'row-item' },
    h('a', { class: 'grow', href: '#/segments/' + encodeURIComponent(g.id) }, h('div', { class: 'title', dir: 'auto', text: g.name })),
    h('span', { class: 'badge plain', text: t('usersCount', { n: num(g.users ?? 0) }) }),
    h('a', { class: 'btn sm', href: `#/compose?app=${encodeURIComponent(g.app)}&segment=${encodeURIComponent(g.id)}`, title: t('sendToSegment'), 'aria-label': t('sendToSegment') }, icon('send', 15)));
  const automationRow = (a) => h('div', { class: 'row-item' },
    h('a', { class: 'grow', href: '#/automations/' + encodeURIComponent(a.id) },
      h('div', { class: 'title', dir: 'auto', text: a.name }), h('div', { class: 'hint', text: triggerText(a) })),
    h('span', { class: 'badge ' + (a.enabled ? 'st-active' : 'plain'), text: a.enabled ? t('enabled') : t('offShort') }));

  const stat = (label, value, ic, sub) => h('div', { class: 'card stat' },
    h('div', { class: 'k' }, icon(ic, 15), label), h('div', { class: 'v', text: num(value) }), sub ? h('div', { class: 's', text: sub }) : null);
  const p = overview.period;
  const pct = (a, b) => b ? num(Math.round((a / b) * 100)) + '%' : '—';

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
    h('div', { class: 'grid two' },
      tools(t('segments'), 'users', segments, segmentRow, 'segments', t('newSegment'), t('segmentsIntro')),
      tools(t('automations'), 'send', automations, automationRow, 'automations', t('newAutomation'), t('automationsIntro'))));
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
      const label = dayLabel(d.day);
      add('text', { x: x + bw / 2, y: H - 6, 'text-anchor': 'middle', class: 'axis' }, label);
    }
  });
  return svg;
}

// ---------------------------------------------------------------------------
// Notifications list
// ---------------------------------------------------------------------------

async function viewNotifications(_, query) {
  const app = currentApp();
  const newBtn = () => h('a', { class: 'btn primary sm', href: '#/compose' }, icon('plus', 16), h('span', { text: t('newNotification') }));
  setTop({ title: t('notifications'), nav: 'notifications', actions: [newBtn()] });
  if (!app) return onboarding();
  const filter = { status: query.get('status') || 'all', app: app.id, q: query.get('q') || '' };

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
    h('div', { class: 'toolbar' }, h('div', { class: 'search' }, icon('search', 17), search)),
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
    platforms: [...n.target.platforms], locales: n.target.locales.join(', '), tags: n.target.tags.join(', '), tagsAll: n.target.tagsMatch === 'all',
    minVersion: n.target.minVersion, maxVersion: n.target.maxVersion, draft: n.draft, look: lookFrom(n.appearance), urgent: !!n.urgent,
    variants: (n.variants || []).map((v) => ({ title: '', body: '', url: '', ...JSON.parse(JSON.stringify(v)) })),
  };
}

function blankForm(app) {
  return {
    app: app || '', display: 'inbox', level: 'info', title: '', body: '', format: 'text', translations: {},
    imageUrl: '', url: '', push: false, actions: [], data: '{}', priority: 0, dismissible: true, inbox: null,
    appMode: 'one', apps: [], startMode: 'now', startsAt: '', endMode: 'never', endsAt: '', audience: 'all', users: '', segment: '',
    platforms: [], locales: '', tags: '', tagsAll: false, minVersion: '', maxVersion: '', draft: false, look: blankLook(), variants: [], urgent: false,
  };
}

/** The variants of an A/B test that say something; fields left empty stay as in the notification. */
function variantsPayload(list) {
  return (list || []).map((v) => ({ title: (v.title || '').trim() || undefined, body: (v.body || '').trim() || undefined,
    url: (v.url || '').trim() || undefined, imageUrl: v.imageUrl || undefined, translations: v.translations || undefined }))
    .filter((v) => v.title || v.body || v.url || v.imageUrl || v.translations);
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
  p.variants = variantsPayload(f.variants);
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
    platforms: f.platforms, locales: splitList(f.locales), tags: splitList(f.tags), tagsMatch: f.tagsAll ? 'all' : 'any',
    minVersion: f.minVersion.trim(), maxVersion: f.maxVersion.trim(),
  };
  p.draft = !!f.draft;
  p.push = !!f.push;
  p.urgent = !!f.push && !!f.urgent;
  return p;
}

const segCache = {};

/** What the sections of a notification form share: inputs bound to the form object, and the errors of the last save.
 *  errors() returns them by field name; prefix is what comes before the names of this form's fields. */
function formKit(errors, changed, prefix = '') {
  const err = (k) => errors()[prefix + k];
  const errsWith = (start) => Object.keys(errors()).filter((k) => k.startsWith(prefix + start)).map((k) => [k.slice(prefix.length), errors()[k]]);
  const markInvalid = (el, k) => { if (err(k)) el.classList.add('invalid'); return el; };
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
  const toggle = (label, checked, onchange, disabled) => sw(label, checked, (v) => { onchange(v); changed(); }, disabled);
  const sec = (title, ...kids) => h('div', { class: 'more-sec' }, h('h3', { class: 'sub-h', text: title }), kids);
  return { err, errsWith, markInvalid, bind, field, toggle, sec, changed };
}

// The sections below build parts of a notification form f. kit is its formKit; ui is { render, preview, loc }:
// redraw the form, the preview panel, and loc.value, the language being edited ('' is the default one).

/** Title, text and link, with a tab per language. */
function contentFields(f, kit, ui) {
  const { bind, field, err, markInvalid, changed } = kit;
  const { render, preview, loc } = ui;
  const locTabs = h('div', { class: 'loc-tabs' },
    h('button', { type: 'button', class: 'loc-tab' + (loc.value === '' ? ' on' : ''), onclick: () => { loc.value = ''; render(); } }, t('defaultLang')),
    Object.keys(f.translations).map((l) => h('button', { type: 'button', class: 'loc-tab ltr' + (loc.value === l ? ' on' : ''), onclick: () => { loc.value = l; render(); } }, l)),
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
          if (code) loc.value = code;
          preview.setLocales(Object.keys(f.translations));
          render();
        } },
      h('option', { value: '', text: '+ ' + t('addLanguage'), selected: true }),
      COMMON_LOCALES.filter((l) => !used.has(l)).map((l) => h('option', { value: l, text: l })),
      h('option', { value: '*', text: t('customLocale') }));
      return sel;
    })());
  let content;
  if (loc.value === '') {
    content = [
      field(t('title'), markInvalid(bind(f, 'title', { id: 'f-title', maxlength: 200, dir: 'auto', required: true }), 'title'), { error: err('title'), id: 'f-title' }),
      field(t('body'), markInvalid(bind(f, 'body', { id: 'f-body', rows: 3, dir: 'auto' }, 'textarea'), 'body'), {
        optional: true, error: err('body'), id: 'f-body', hint: f.format === 'markdown' ? t('markdownHint') : t('placeholderHint') }),
      field(t('link'), markInvalid(bind(f, 'url', { id: 'f-url', inputmode: 'url', dir: 'ltr', placeholder: 'https://…', autocapitalize: 'off', maxlength: 2048 }), 'url'), { optional: true, error: err('url'), id: 'f-url' }),
    ];
  } else {
    const tr = f.translations[loc.value];
    tr.actions = tr.actions || [];
    const dir = ['fa', 'ckb', 'ar', 'he', 'ur', 'ps'].includes(loc.value.split('-')[0]) ? 'rtl' : 'auto';
    content = [
      h('div', { class: 'hint', style: 'margin-bottom:10px', text: t('translationHint') }),
      field(`${t('title')} · ${loc.value}`, markInvalid(bind(tr, 'title', { dir, placeholder: f.title, maxlength: 200 }), `translations.${loc.value}.title`), { error: err(`translations.${loc.value}.title`) }),
      field(`${t('body')} · ${loc.value}`, bind(tr, 'body', { dir, rows: 3, placeholder: f.body }, 'textarea'), { error: err(`translations.${loc.value}.body`) }),
      f.actions.length ? h('div', { class: 'field' }, h('span', { class: 'label', text: t('buttons') }),
        f.actions.map((a, i) => h('input', { class: 'input', dir, value: tr.actions[i] || '', placeholder: a.label,
          oninput: (e) => { tr.actions[i] = e.target.value; changed(); } }))) : null,
      h('div', { style: 'margin-top:12px' }, h('button', { type: 'button', class: 'btn danger sm', onclick: () => {
        delete f.translations[loc.value]; loc.value = ''; preview.setLocales(Object.keys(f.translations)); render(); changed();
      } }, icon('trash', 15), t('removeLanguage'))),
    ];
  }
  return [locTabs, content];
}

/** Display type and level. */
function displaySec(f, kit, ui) {
  const { sec, changed } = kit;
  const { render } = ui;
  const types = h('div', { class: 'types compact' }, ['inbox', 'toast', 'banner', 'modal'].map((d) => h('button', {
    type: 'button', class: 'type' + (f.display === d ? ' on' : ''), 'aria-pressed': f.display === d ? 'true' : 'false', title: t(d + 'Desc'),
    onclick: () => {
      f.display = d; f.inbox = null;
      if (!(POSITIONS[d] || []).includes(f.look.position)) f.look.position = '';
      render(); changed();
    },
  }, h('span', { class: 'ic' }, icon(DISPLAY_ICON[d], 17)), h('b', { text: t(d) }))));
  const levels = h('div', { class: 'chips' }, ['info', 'success', 'warning', 'error'].map((l) => h('button', {
    type: 'button', class: 'chip' + (f.level === l ? ' on' : ''), 'aria-pressed': f.level === l ? 'true' : 'false', onclick: () => { f.level = l; render(); changed(); },
  }, h('span', { class: 'dot', style: `background:var(--${l})` }), t(l))));
  return sec(t('display'), types, h('div', { class: 'hint', style: 'margin-top:6px', text: t(f.display + 'Desc') }),
    h('div', { class: 'field', style: 'margin-top:12px' }, h('span', { class: 'label', text: t('level') }), levels));
}

/** Push, closing, the inbox and the priority. */
function behaviorSec(f, kit, ui) {
  const { sec, toggle, bind, field, err, markInvalid } = kit;
  const { render } = ui;
  const inboxDefault = f.display === 'inbox' || f.display === 'toast';
  return sec(t('behavior'),
    toggle(t('sendPush'), !!f.push, (v) => { f.push = v; render(); }),
    h('div', { class: 'hint', style: 'margin:-2px 0 10px', text: t('pushHint') }),
    f.push ? toggle(t('urgent'), !!f.urgent, (v) => { f.urgent = v; }) : null,
    toggle(t('dismissible'), f.dismissible, (v) => { f.dismissible = v; }),
    toggle(t('showInInbox'), f.display === 'inbox' ? true : (f.inbox ?? inboxDefault), (v) => { f.inbox = v; }, f.display === 'inbox'),
    h('div', { style: 'margin-top:10px' }, field(t('priority'), markInvalid(bind(f, 'priority', { type: 'number', min: 0, max: 100, step: 1, inputmode: 'numeric', style: 'max-width:140px' }), 'priority'), { hint: t('priorityHint'), error: err('priority') })));
}

/** Buttons and the image. */
function buttonsSec(f, kit, ui) {
  const { sec, bind, field, err, errsWith, markInvalid, changed } = kit;
  const { render } = ui;
  const actionRows = f.actions.map((a, i) => h('div', { class: 'action-row' },
    markInvalid(h('input', { class: 'input', value: a.label, placeholder: t('buttonLabel'), dir: 'auto', maxlength: 60, 'aria-label': t('buttonLabel'),
      oninput: (e) => { a.label = e.target.value; changed(); } }), `actions[${i}].label`),
    markInvalid(h('input', { class: 'input url ltr', value: a.url || '', placeholder: t('buttonUrl'), inputmode: 'url', autocapitalize: 'off', dir: 'ltr', 'aria-label': t('buttonUrl'),
      oninput: (e) => { a.url = e.target.value; changed(); } }), `actions[${i}].url`),
    h('button', { type: 'button', class: 'icon-btn', 'aria-label': t('delete'), onclick: () => {
      f.actions.splice(i, 1);
      for (const tr of Object.values(f.translations)) if (tr.actions) tr.actions.splice(i, 1);
      render(); changed();
    } }, icon('x', 18))));
  const actionErrors = errsWith('actions').map(([k, msg]) => h('div', { class: 'err-text', text: `${k}: ${msg}` }));
  return sec(t('buttonsAndImage'),
    actionRows, actionErrors,
    f.actions.length < 3 ? h('button', { type: 'button', class: 'btn sm', style: actionRows.length ? 'margin-top:8px' : '', onclick: () => { f.actions.push({ label: '', url: '' }); render(); } }, icon('plus', 15), t('addButton')) : null,
    h('div', { class: 'hint', style: 'margin-top:8px', text: t('buttonsHint') }),
    h('div', { style: 'margin-top:14px' }, field(t('image'), markInvalid(bind(f, 'imageUrl', { type: 'url', inputmode: 'url', dir: 'ltr', placeholder: 'https://…', autocapitalize: 'off' }), 'imageUrl'), { optional: true, error: err('imageUrl') })));
}

/** A/B test: other contents of the same notification. */
function variantsSec(f, kit, ui) {
  const { sec, err, errsWith, markInvalid } = kit;
  const { render, preview } = ui;
  const variantRows = f.variants.map((v, i) => {
    const upd = (key) => (e) => { v[key] = e.target.value; preview.setVariants(variantsPayload(f.variants).length); };
    const body = h('textarea', { class: 'textarea', rows: 2, dir: 'auto', maxlength: 5000, placeholder: f.body || t('body'), 'aria-label': t('body'), oninput: upd('body') });
    body.value = v.body || '';
    return h('div', { class: 'ab-variant' },
      h('div', { class: 'ab-head' }, h('span', { class: 'ab-letter', text: 'BCD'[i] }), h('b', { class: 'grow', text: t('variantN', { n: 'BCD'[i] }) }),
        h('button', { type: 'button', class: 'icon-btn', 'aria-label': t('delete'), onclick: () => {
          f.variants.splice(i, 1); preview.setVariants(variantsPayload(f.variants).length); render();
        } }, icon('x', 18))),
      markInvalid(h('input', { class: 'input', dir: 'auto', maxlength: 200, value: v.title || '', placeholder: f.title || t('title'), 'aria-label': t('title'), oninput: upd('title') }), `variants[${i}].title`),
      body,
      markInvalid(h('input', { class: 'input ltr', dir: 'ltr', inputmode: 'url', autocapitalize: 'off', maxlength: 2048, value: v.url || '', placeholder: f.url || t('link'), 'aria-label': t('link'), oninput: upd('url') }), `variants[${i}].url`),
      errsWith(`variants[${i}]`).map(([, msg]) => h('div', { class: 'err-text', text: msg })));
  });
  return sec(t('abTest'),
    h('div', { class: 'hint', style: 'margin-bottom:10px', text: t('abHint') }),
    variantRows,
    err('variants') ? h('div', { class: 'err-text', text: err('variants') }) : null,
    f.variants.length < 3 ? h('button', { type: 'button', class: 'btn sm', onclick: () => { f.variants.push({ title: '', body: '', url: '' }); render(); } }, icon('plus', 15), t('addVariant')) : null);
}

/** Position, size and timing of a toast, banner or modal; nothing for the inbox. appDefaults are the app's own. */
function appearanceSec(f, kit, appDefaults) {
  if (f.display === 'inbox') return null;
  const { sec, err, changed } = kit;
  const lookErrors = { position: err('appearance.position'), size: err('appearance.size'), duration: err('appearance.duration'), delay: err('appearance.delay') };
  return sec(t('appearance'),
    lookFields(f.display, f.look, changed, { inherited: appDefaults, inheritLabel: t('appDefault'), errors: lookErrors }),
    h('div', { class: 'hint', style: 'margin-top:8px', text: t('appearanceHint') }));
}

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
    f = blankForm(currentApp(apps).id);
    if (query.get('user')) { f.audience = 'users'; f.users = query.get('user'); f.push = true; }
    if (query.get('segment')) { f.audience = 'segment'; f.segment = query.get('segment'); }
  }
  if (apps.some((a) => a.id === f.app) && f.app !== currentApp(apps).id) { setCurrentApp(f.app); drawSwitcher(); }
  const top = () => setTop({ title: editId ? t('editNotification') : t('newNotification'), back: editId ? 'n/' + editId : 'notifications', nav: 'notifications',
    // Picking another app keeps what was typed.
    appChip: editId ? 'static' : (id) => { f.app = id; f.appMode = 'one'; f.segment = ''; errors = {}; top(); render(); changed(); } });
  top();

  let errors = {};
  const formEl = h('div', { class: 'stack' });
  const preview = previewPanel(() => buildPayload(f, { forPreview: true }), Object.keys(f.translations), { variants: variantsPayload(f.variants).length });
  const changed = () => preview.refresh();

  const kit = formKit(() => errors, changed);
  const { bind, field, err, markInvalid, sec } = kit;
  const loc = { value: '' };

  let moreOpen = false;
  const render = () => {
    const y = window.scrollY;
    clear(formEl);
    const ui = { render, preview, loc };

    formEl.appendChild(h('div', { class: 'card' }, h('div', { class: 'card-body' }, contentFields(f, kit, ui))));

    // Audience.
    const audOptions = [['all', t('everyone')], ['users', t('specificUsers')]];
    if (f.appMode === 'one' && f.app) audOptions.push(['segment', t('segment')]);
    if (f.audience === 'segment' && f.appMode !== 'one') f.audience = 'all';
    const audSeg = h('div', { class: 'seg wide' }, audOptions.map(([k, label]) =>
      h('button', { type: 'button', class: f.audience === k ? 'on' : '', 'aria-pressed': f.audience === k ? 'true' : 'false', onclick: () => { f.audience = k; render(); } }, label)));
    let segPick = null;
    if (f.audience === 'segment') {
      const list = segCache[f.app];
      if (!list) {
        segPick = h('div', { style: 'margin-top:12px' }, loading());
        api('GET', `/v1/segments?app=${encodeURIComponent(f.app)}&count=1`).then((r) => { segCache[f.app] = r.items; render(); }).catch(showError);
      } else if (!list.length) {
        segPick = h('div', { class: 'hint', style: 'margin-top:12px' }, t('noSegments'), ' ', h('a', { href: '#/segments/new', text: t('newSegment') }));
      } else {
        if (!list.some((g) => g.id === f.segment)) f.segment = list[0].id;
        segPick = h('div', { style: 'margin-top:12px' }, field(t('segment'), markInvalid(h('select', { class: 'select', onchange: (e) => { f.segment = e.target.value; } },
          list.map((g) => h('option', { value: g.id, text: `${g.name} (${t('usersCount', { n: num(g.users ?? 0) })})`, selected: g.id === f.segment }))), 'target.segment'),
        { hint: t('segmentSendHint'), error: err('target.segment') }));
      }
    }
    formEl.appendChild(h('div', { class: 'card' },
      h('div', { class: 'card-head' }, h('h2', { text: t('audience') })),
      h('div', { class: 'card-body' },
        audSeg,
        segPick,
        f.audience === 'users' ? h('div', { style: 'margin-top:12px' }, field(t('specificUsers'), markInvalid(bind(f, 'users', { rows: 3, dir: 'ltr', placeholder: '42, 1337, user@example.com', autocapitalize: 'off' }, 'textarea'), 'target.users'), { hint: t('usersHint'), error: err('target.users') })) : null)));

    // More settings, folded, with a one-line summary.
    const parts = [];
    if (!editId && apps.length > 1) {
      const cur = apps.find((a) => a.id === f.app) || currentApp();
      const modeSeg = h('div', { class: 'seg' }, [['one', cur ? cur.name : t('app')], ['many', t('severalApps')], ['all', t('everyApp')]].map(([k, label]) =>
        h('button', { type: 'button', class: f.appMode === k ? 'on' : '', 'aria-pressed': f.appMode === k ? 'true' : 'false', onclick: () => {
          f.appMode = k;
          if (k === 'many' && !f.apps.length && f.app) f.apps = [f.app];
          errors = {}; render(); changed();
        } }, h('span', { dir: 'auto', text: label }))));
      const appChips = f.appMode === 'many' ? h('div', { class: 'chips', style: 'margin-top:10px' }, apps.map((a) => h('button', {
        type: 'button', class: 'chip' + (f.apps.includes(a.id) ? ' on' : ''), 'aria-pressed': f.apps.includes(a.id) ? 'true' : 'false',
        onclick: () => { f.apps = f.apps.includes(a.id) ? f.apps.filter((x) => x !== a.id) : [...f.apps, a.id]; errors = {}; render(); changed(); },
      }, h('span', { dir: 'auto', text: a.name })))) : null;
      parts.push(sec(t('sendTo'), modeSeg, appChips, err('app') || err('apps') ? h('div', { class: 'err-text', text: err('app') || err('apps') }) : null));
    }
    parts.push(displaySec(f, kit, ui));

    const startSeg = h('div', { class: 'seg' }, [['now', t('now')], ...(f.keepStartsAt && editId ? [['keep', dateTime(f.keepStartsAt)]] : []), ['later', t('later')]].map(([k, label]) =>
      h('button', { type: 'button', class: f.startMode === k ? 'on' : '', onclick: () => { f.startMode = k; render(); changed(); } }, label)));
    const endSeg = h('div', { class: 'seg', style: 'flex-wrap:wrap' }, [['never', t('never')], ['1h', t('in1h')], ['1d', t('in1d')], ['7d', t('in7d')], ['custom', t('custom')]].map(([k, label]) =>
      h('button', { type: 'button', class: f.endMode === k ? 'on' : '', onclick: () => { f.endMode = k; render(); } }, label)));
    parts.push(sec(t('schedule'),
      h('div', { class: 'field' }, h('span', { class: 'label', text: t('start') }), h('div', null, startSeg),
        f.startMode === 'later' ? markInvalid(bind(f, 'startsAt', { type: 'datetime-local' }), 'startsAt') : null,
        err('startsAt') ? h('div', { class: 'err-text', text: err('startsAt') }) : null),
      h('div', { class: 'field' }, h('span', { class: 'label', text: t('endIn') }), h('div', null, endSeg),
        f.endMode === 'custom' ? markInvalid(bind(f, 'endsAt', { type: 'datetime-local' }), 'endsAt') : null,
        err('endsAt') ? h('div', { class: 'err-text', text: err('endsAt') }) : null)));

    parts.push(behaviorSec(f, kit, ui));

    parts.push(buttonsSec(f, kit, ui));

    parts.push(variantsSec(f, kit, ui));

    const look = appearanceSec(f, kit, (apps.find((a) => a.id === f.app)?.appearance || {})[f.display] || {});
    if (look) parts.push(look);

    const platformChips = h('div', { class: 'chips' }, [...new Set([...PLATFORMS, ...f.platforms])].map((p) => h('button', {
      type: 'button', class: 'chip ltr' + (f.platforms.includes(p) ? ' on' : ''), 'aria-pressed': f.platforms.includes(p) ? 'true' : 'false',
      onclick: () => { f.platforms = f.platforms.includes(p) ? f.platforms.filter((x) => x !== p) : [...f.platforms, p]; render(); },
    }, p)));
    parts.push(sec(t('filters'),
      h('div', { class: 'hint', style: 'margin-bottom:10px', text: t('filtersHint') }),
      h('div', { class: 'field' }, h('span', { class: 'label', text: t('platforms') }), platformChips),
      h('div', { class: 'row stack-sm', style: 'margin-top:14px' },
        field(t('locales'), markInvalid(bind(f, 'locales', { dir: 'ltr', placeholder: t('localesHint'), autocapitalize: 'off' }), 'target.locales'), { error: err('target.locales') }),
        field(t('tags'), markInvalid(bind(f, 'tags', { dir: 'ltr', placeholder: t('tagsHint'), autocapitalize: 'off' }), 'target.tags'), { error: err('target.tags') })),
      h('label', { class: 'check', style: 'margin-top:10px' },
        h('input', { type: 'checkbox', checked: !!f.tagsAll, onchange: (e) => { f.tagsAll = e.target.checked; } }), h('span', { text: t('tagsAll') })),
      h('div', { class: 'row', style: 'margin-top:14px' },
        field(t('minVersion'), markInvalid(bind(f, 'minVersion', { dir: 'ltr', placeholder: '1.0.0', inputmode: 'decimal' }), 'target.minVersion'), { error: err('target.minVersion') }),
        field(t('maxVersion'), markInvalid(bind(f, 'maxVersion', { dir: 'ltr', placeholder: '2.9.9', inputmode: 'decimal' }), 'target.maxVersion'), { error: err('target.maxVersion') })),
      h('div', { style: 'margin-top:14px' }, field(t('data'), markInvalid(bind(f, 'data', { rows: 3, dir: 'ltr', spellcheck: 'false', mono: true }, 'textarea'), 'data'), { hint: t('dataHint'), error: err('data') }))));

    const ends = { never: t('noEnd'), '1h': t('endsIn1h'), '1d': t('endsIn1d'), '7d': t('endsIn7d'), custom: f.endsAt ? t('endsAt', { t: dateTime(new Date(f.endsAt).toISOString()) }) : t('custom') };
    const starts = f.startMode === 'later' && f.startsAt ? dateTime(new Date(f.startsAt).toISOString()) : f.startMode === 'keep' ? dateTime(f.keepStartsAt) : t('now');
    const summary = [
      f.appMode === 'many' ? t('appsN', { n: num(f.apps.length) }) : f.appMode === 'all' ? t('everyApp') : null,
      t(f.display), t(f.level), starts, ends[f.endMode], f.push ? t('withPush') : t('noPush'),
      f.actions.length ? t('buttonsN', { n: num(f.actions.length) }) : null,
      variantsPayload(f.variants).length ? t('abSummary', { n: num(variantsPayload(f.variants).length + 1) }) : null,
      f.platforms.length || f.locales || f.tags || f.minVersion || f.maxVersion ? t('filtered') : null,
    ].filter(Boolean).join(' · ');
    formEl.appendChild(h('details', { class: 'card fold-card', open: moreOpen ? true : null, ontoggle: (e) => { moreOpen = e.currentTarget.open; } },
      h('summary', { class: 'set-row' },
        h('span', { class: 'set-ic' }, icon('settings', 19)),
        h('span', { class: 'grow' }, h('b', { text: t('moreSettings') }), h('small', { text: summary })),
        icon('chevronDown', 18, 'caret')),
      h('div', { class: 'card-body more-body' }, parts)));

    // Save bar.
    const startsLater = f.startMode === 'later' && f.startsAt && new Date(f.startsAt) > new Date();
    const primaryLabel = editId && !original.draft ? t('saveChanges') : startsLater ? t('scheduleBtn') : t('publish');
    formEl.appendChild(h('div', { class: 'savebar' },
      h('div', { class: 'grow' }),
      !editId || original.draft ? h('button', { type: 'button', class: 'btn ghost', onclick: () => save(true) }, t('saveDraft')) : null,
      h('button', { type: 'button', class: 'btn preview-btn', onclick: () => dialog(() => {
        const p = previewPanel(() => buildPayload(f, { forPreview: true }), Object.keys(f.translations), { variants: variantsPayload(f.variants).length });
        return { title: t('preview'), body: p.node, actions: [{ label: t('close') }] };
      }) }, icon('eye', 16), t('preview')),
      h('button', { type: 'button', class: 'btn primary', onclick: () => save(false) }, icon(startsLater ? 'calendar' : 'send', 16), primaryLabel)));
    window.scrollTo(0, y);
  };

  const save = async (asDraft) => {
    try { JSON.parse(f.data || '{}'); } catch { errors = { data: t('invalidJson') }; moreOpen = true; render(); return; }
    if (f.appMode === 'one' && !f.app) { errors = { app: t('chooseApp') }; moreOpen = true; render(); return; }
    if (f.appMode === 'many' && !f.apps.length) { errors = { app: t('chooseAtLeastOne') }; moreOpen = true; render(); return; }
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
      setCurrentApp(f.app);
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
        if (trErr && !errors.title) loc.value = trErr.split('.')[1] || '';
        const shown = ['title', 'body', 'url', 'target.users', 'target.segment'];
        if (Object.keys(errors).some((k) => !shown.includes(k) && !k.startsWith('translations.'))) moreOpen = true;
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
    priority: n.priority, dismissible: n.dismissible, inbox: n.inbox, appearance: n.appearance, variants: n.variants || [],
  };
}

async function viewDetail(parts) {
  const id = parts[0];
  const n = await api('GET', '/v1/notifications/' + encodeURIComponent(id));
  if ((state.apps || []).some((a) => a.id === n.app) && n.app !== currentApp().id) { setCurrentApp(n.app); drawSwitcher(); }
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
  if (tg.tags.length) targetBits.push('#' + tg.tags.join(tg.tagsMatch === 'all' ? ' + #' : ' #'));
  if (tg.minVersion || tg.maxVersion) targetBits.push(`${tg.minVersion || '…'} – ${tg.maxVersion || '…'}`);

  const preview = previewPanel(() => previewInput(n), Object.keys(n.translations), { variants: (n.variants || []).length });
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
          h('button', { class: 'btn sm write-only', onclick: doArchive }, icon(archived ? 'undo' : 'archive', 15), archived ? t('unarchive') : t('archive')),
          h('button', { class: 'btn sm danger write-only', onclick: doDelete }, icon('trash', 15), t('delete')))),
      h('div', { class: 'stats' },
        statBox(t('seen'), s.seen, 'eye'),
        statBox(t('read'), s.read, 'check', s.seen),
        statBox(t('clicked'), s.clicked, 'click', s.seen),
        statBox(t('dismissed'), s.dismissed, 'x', s.seen)),
      (n.variants || []).length ? variantsCard(n) : null,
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
          h('dt', { text: t('push') }), h('dd', { text: (!n.push ? t('pushOff') : n.pushedAt
            ? t('pushStat', { sent: num(s.pushSent || 0), failed: num(s.pushFailed || 0) }) : t('pushWaiting')) + (n.push && n.urgent ? ' · ' + t('urgentShort') : '') }),
          Object.keys(n.translations).length ? [h('dt', { text: t('translations') }), h('dd', { dir: 'ltr', style: 'text-align:start', text: Object.keys(n.translations).join(', ') })] : null))),
    h('div', { class: 'preview-col' }, preview.node));
}

const KIND_LABEL = { webpush: 'Web Push', fcm: 'FCM', telegram: 'Telegram', webhook: 'Webhook', get email() { return t('email'); } };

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
/** Results of the notification's A/B test, and the button that ends it. */
function variantsCard(n) {
  const body = h('div', { class: 'card-body' }, loading());
  const card = h('div', { class: 'card' }, h('div', { class: 'card-head' }, icon('copy', 18), h('h2', { text: t('abTest') })), body);
  const path = `/v1/notifications/${encodeURIComponent(n.id)}/variants`;
  const pick = async (v) => {
    if (!(await confirmDialog({ title: t('useForEveryone'), text: t('pickConfirm', { n: v.name }), confirm: t('useForEveryone') }))) return;
    try { await api('POST', `${path}/${v.variant}/pick`); snack(t('picked', { n: v.name })); route(); } catch (err) { showError(err); }
  };
  const load = async () => {
    let r;
    try { r = await api('GET', path); } catch (err) { clear(body).appendChild(errorBox(err, load)); return; }
    clear(body);
    const pct = (x) => num(Math.round(x * 1000) / 10) + '%';
    for (const v of r.items) {
      const lead = r.leader === v.variant;
      body.appendChild(h('div', { class: 'ab-result' + (lead ? ' lead' : '') },
        h('div', { class: 'ab-head' }, h('span', { class: 'ab-letter', text: v.name }),
          h('b', { class: 'grow', dir: 'auto', text: v.title }),
          lead ? h('span', { class: 'badge st-active', text: t('leading') }) : null),
        h('div', { class: 'ab-nums' },
          h('span', null, h('b', { text: num(v.stats.seen) }), ' ', t('seen')),
          h('span', null, h('b', { text: v.stats.seen ? pct(v.clickRate) : '—' }), ' ', t('clicked')),
          h('span', null, h('b', { text: num(v.conversions) }), ' ', t('conversions'), v.stats.seen && v.conversions ? ` (${pct(v.conversionRate)})` : '')),
        h('button', { type: 'button', class: 'btn sm', onclick: () => pick(v) }, icon('check', 14), t('useForEveryone'))));
    }
    body.appendChild(h('div', { class: 'hint', style: 'margin-top:10px', text: r.leader == null ? t('abWaiting', { n: num(r.minSeen) }) : t('abLeaderHint') }));
  };
  load();
  return card;
}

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
        h('a', { href: '#/settings/display?app=' + encodeURIComponent(n.app), text: t('openApp') })));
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
  setCurrentApp(created.id);
  snack(t('appCreated'));
  await showSecret(created.secretKey);
  if (location.hash === '#/settings/connect') route(); else go('settings/connect');
}

function showSecret(secret) {
  return dialog(() => ({
    title: t('newSecretTitle'), text: t('newSecretText'),
    body: h('div', { class: 'keybox' }, h('code', { text: secret }), copyBtn(secret)),
    actions: [{ label: t('done'), cls: 'primary', value: true }],
  }));
}

// Old links: #/apps opens settings, #/apps/{id} that app's settings.
async function viewApps(parts) {
  if (parts[0] && (state.apps || []).some((a) => a.id === parts[0])) setCurrentApp(parts[0]);
  history.replaceState(null, '', '#/settings');
  drawSwitcher();
  return viewSettings([]);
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

/** Quiet hours and the daily cap of an app's pushes. */
function limitsCard(app) {
  const d = { quietStart: '', quietEnd: '', timeZone: '', maxPerDay: 0, ...(app.delivery || {}) };
  const local = (() => { try { return Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC'; } catch { return 'UTC'; } })();
  const st = { on: !!d.quietStart, from: d.quietStart || '22:00', to: d.quietEnd || '08:00', zone: d.timeZone || local, max: d.maxPerDay || 0 };
  let zones = [];
  try { zones = Intl.supportedValuesOf('timeZone'); } catch { /* an old browser: only the current choice */ }
  zones = [...new Set(['UTC', st.zone, ...zones])];
  const errEl = h('div', { class: 'err-text', hidden: true });
  const times = h('div', { class: 'row', style: 'margin-top:12px' });
  const drawTimes = () => {
    clear(times);
    times.hidden = !st.on;
    if (!st.on) return;
    const time = (key, label) => h('div', { class: 'field' }, h('label', { class: 'label', text: label }),
      h('input', { class: 'input', type: 'time', dir: 'ltr', value: st[key], required: true, onchange: (e) => { st[key] = e.target.value; } }));
    append(times, [time('from', t('quietFrom')), time('to', t('quietTo'))]);
  };
  const zoneField = h('div', { class: 'field', style: 'margin-top:12px' }, h('label', { class: 'label', text: t('timeZone') }),
    h('select', { class: 'select', dir: 'ltr', onchange: (e) => { st.zone = e.target.value; } }, zones.map((z) => h('option', { value: z, text: z, selected: z === st.zone }))));
  const drawZone = () => { zoneField.hidden = !st.on; };
  drawTimes(); drawZone();
  const save = async (e) => {
    e.preventDefault();
    errEl.hidden = true;
    const btn = e.currentTarget.querySelector('[type=submit]');
    btn.disabled = true;
    try {
      const updated = await api('PATCH', '/v1/apps/' + encodeURIComponent(app.id), { delivery: {
        quietStart: st.on ? st.from : '', quietEnd: st.on ? st.to : '', timeZone: st.on ? st.zone : '', maxPerDay: Number(st.max) || 0,
        email: (app.delivery || {}).email || 'fallback' } });
      app.delivery = updated.delivery;
      state.apps = null;
      snack(t('updated'));
    } catch (ex) { errEl.textContent = fieldErrors(ex); errEl.hidden = false; }
    btn.disabled = false;
  };
  return h('form', { class: 'card', onsubmit: save },
    h('div', { class: 'card-head' }, icon('clock', 18), h('h2', { text: t('limits') })),
    h('div', { class: 'card-body' },
      sw(t('quietHours'), st.on, (v) => { st.on = v; drawTimes(); drawZone(); }),
      h('div', { class: 'hint', style: 'margin-top:4px', text: t('quietHoursHint') }),
      times, zoneField,
      h('div', { class: 'field', style: 'margin-top:14px' }, h('label', { class: 'label', text: t('maxPerDay') }),
        h('input', { class: 'input', type: 'number', min: 0, max: 1000, step: 1, inputmode: 'numeric', dir: 'ltr', style: 'max-width:120px', value: st.max, oninput: (e) => { st.max = e.target.value; } }),
        h('div', { class: 'hint', text: t('maxPerDayHint') })),
      errEl,
      h('div', { style: 'margin-top:14px;display:flex;justify-content:flex-end' }, h('button', { class: 'btn primary', type: 'submit' }, t('save')))));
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

const KIND_ICON = { webpush: 'globe', fcm: 'phone', telegram: 'send', webhook: 'link', email: 'mail' };
const KIND_NAME = KIND_LABEL;

/** A row that opens a settings page. */
function setRow(href, ic, title, sub, badge) {
  return h('a', { class: 'set-row', href: '#/settings/' + href },
    h('span', { class: 'set-ic' }, icon(ic, 19)),
    h('span', { class: 'grow' }, h('b', { text: title }), sub ? h('small', { dir: 'auto', text: sub }) : null),
    badge || null,
    icon('chevron', 18, 'flip'));
}

/** A row that opens in place. open is a Set of the keys of open rows, kept across redraws. */
function foldRow(key, open, ic, title, sub, badge, body) {
  const d = h('details', { class: 'set-fold', open: open.has(key) ? true : null },
    h('summary', { class: 'set-row' },
      h('span', { class: 'set-ic' }, icon(ic, 19)),
      h('span', { class: 'grow' }, h('b', { text: title }), sub ? h('small', { dir: 'auto', text: sub }) : null),
      badge || null,
      icon('chevronDown', 18, 'caret')),
    h('div', { class: 'set-body' }, body));
  d.addEventListener('toggle', () => { if (d.open) open.add(key); else open.delete(key); });
  return d;
}

const okBadge = (text) => h('span', { class: 'badge st-active', text });
const offBadge = (text) => h('span', { class: 'badge plain', text });
const warnBadge = (text) => h('span', { class: 'badge st-expired', text });

function setGroup(label, rows) {
  return h('section', { class: 'set-group' }, h('h2', { class: 'set-label', dir: 'auto', text: label }), h('div', { class: 'card list' }, rows));
}

async function settingsHome() {
  setTop({ title: t('settings'), nav: 'settings' });
  const app = currentApp();
  const admin = isAdmin();
  const [full, push, ps, session, team, bk] = await Promise.all([
    admin && app ? api('GET', '/v1/apps/' + encodeURIComponent(app.id)).catch(() => null) : null,
    admin && app ? api('GET', `/v1/apps/${encodeURIComponent(app.id)}/push`).catch(() => null) : null,
    admin ? api('GET', '/v1/push/settings').catch(() => null) : null,
    api('GET', '/v1/auth/session'),
    admin ? api('GET', '/v1/members').catch(() => null) : null,
    admin ? api('GET', '/v1/backup').catch(() => null) : null,
  ]);
  const out = h('div', { class: 'set-page' });
  if (admin && app && full) {
    const c = push ? push.counts : null;
    const pushSub = c ? [t('subscribersN', { n: num(c.users) }), push.fcm.configured ? t('firebaseOn') : t('firebaseOff')].join(' · ') : '';
    out.appendChild(setGroup(t('thisApp', { app: full.name }), [
      setRow('connect', 'code', t('connectTitle'), t('connectSub')),
      setRow('push', 'ring', t('pushTitle'), pushSub),
      setRow('email', 'mail', t('emailServer'), full.smtp?.configured ? full.smtp.from
        : push?.email?.configured ? t('emailUsesServerShort', { from: push.email.from }) : t('notSetShort')),
      setRow('display', 'eye', t('displayAndStats'), [t(full.analytics?.enabled ? 'statsOnShort' : 'statsOffShort'), lookSummary(full.appearance)].filter(Boolean).join(' · ')),
      setRow('advanced', 'shield', t('advanced'), t('advancedSub'), full.requireSignedUsers ? null : warnBadge(t('signingOffShort'))),
    ]));
  } else if (admin && !app) {
    out.appendChild(onboarding());
  }
  const themeName = { auto: t('themeAuto'), light: t('light'), dark: t('dark') }[state.theme];
  const user = session.user || me();
  const version = session.version ? 'v' + session.version.replace(/^v/, '') : '';
  // Your own account, for everyone.
  out.appendChild(setGroup(t('yourAccount'), [
    setRow('security', 'lock', t('passwordAndTwoStep'), `${user.username} · ${t('role-' + user.role)}`, user.twoFactor ? okBadge(t('twoStepOnShort')) : null),
    setRow('general', 'sun', t('languageAndTheme'), `${LANGS[lang()]} · ${themeName}`),
    admin ? null : setRow('about', 'info', t('about'), version),
  ]));
  if (admin) {
    out.appendChild(setGroup(t('serverGroup'), [
      setRow('team', 'users', t('team'), team ? t('peopleN', { n: num(team.items.length + 1) }) : ''),
      setRow('activity', 'clock', t('activityLog'), t('activityLogSub')),
      setRow('server', 'globe', t('addressAndWebPush'), ps?.publicUrl?.value || t('notSetShort')),
      setRow('telegram', 'send', t('telegramBot'), ps?.telegram?.bot ? '@' + ps.telegram.bot : t('botNotSet')),
      setRow('mail', 'mail', t('emailDefault'), ps?.email?.configured ? ps.email.from : t('notSetShort')),
      setRow('backups', 'archive', t('backups'), !bk || !bk.status.at ? t('backupNeverShort') : t('backupLast', { t: relTime(bk.status.at) }),
        bk && bk.status.at && !bk.status.ok ? warnBadge(t('backupFailedShort')) : bk && bk.settings.enabled ? okBadge(t('backupAutoShort')) : null),
      setRow('about', 'info', t('about'), version),
    ]));
  }
  return out;
}

function lookSummary(appearance) {
  const toast = appearance?.toast;
  return toast?.position ? `${t('toast')} ${t('pos-' + toast.position)}` : '';
}

function subTop(title, appChip) {
  setTop({ title, back: 'settings', nav: 'settings', appChip });
}

function settingsConnect(app) {
  subTop(t('connectTitle'), true);
  const step = (n, title, extra) => h('div', { class: 'card-head' }, h('span', { class: 'step', text: num(n) }), h('h2', { text: title }), extra || null);
  return h('div', { class: 'set-page' },
    h('p', { class: 'hint', style: 'margin:0 4px', text: t('connectIntro') }),
    h('div', { class: 'card' },
      step(1, t('publicKey')),
      h('div', { class: 'card-body' },
        h('div', { class: 'keybox' }, h('code', { text: app.publicKey }), copyBtn(app.publicKey)),
        h('div', { class: 'hint', style: 'margin-top:8px', text: t('publicKeyHint') }))),
    h('div', { class: 'card' },
      step(2, t('installCode')),
      h('div', { class: 'card-body' }, codeTabs(snippets(app)))),
    h('a', { class: 'btn block', target: '_blank', rel: 'noopener',
      href: '/sdk/demo.html#' + new URLSearchParams({ key: app.publicKey, user: 'test-user', locale: lang() }) }, icon('external', 15), t('testPage')),
    app.requireSignedUsers ? null : h('a', { class: 'warnbox link', href: '#/settings/advanced' }, icon('shield', 16), h('span', { class: 'grow', text: t('signingTip') }), icon('chevron', 16, 'flip')));
}

function settingsDisplay(app) {
  subTop(t('displayAndStats'), true);
  const keep = (updated) => { app = updated; state.apps = null; };
  return h('div', { class: 'set-page' }, lookCard(app, keep), statsCard(app, keep));
}

function settingsAdvanced(app) {
  subTop(t('advanced'), true);
  const appPath = '/v1/apps/' + encodeURIComponent(app.id);
  const rotateSecret = async () => {
    if (!(await confirmDialog({ title: t('rotateSecret'), text: t('rotateSecretConfirm'), confirm: t('rotate'), danger: true }))) return;
    try { const res = await api('POST', appPath + '/rotate-secret'); await showSecret(res.secretKey); route(); } catch (err) { showError(err); }
  };
  const rotatePublic = async () => {
    if (!(await confirmDialog({ title: t('rotatePublic'), text: t('rotatePublicConfirm'), confirm: t('rotate'), danger: true }))) return;
    try { await api('POST', appPath + '/rotate-public-key'); route(); } catch (err) { showError(err); }
  };
  const del = async () => {
    if (!(await confirmDialog({ title: t('deleteApp'), text: t('deleteAppConfirm'), confirm: t('delete'), danger: true, requireText: app.id }))) return;
    try { await api('DELETE', appPath); state.apps = null; snack(t('appDeleted')); go('settings'); } catch (err) { showError(err); }
  };
  const nameInput = h('input', { class: 'input', value: app.name, dir: 'auto', maxlength: 80 });
  const origins = h('textarea', { class: 'textarea mono', rows: 3, dir: 'ltr', placeholder: 'https://shop.example', spellcheck: 'false', autocapitalize: 'off' });
  origins.value = app.allowedOrigins.join('\n');
  const settingsErr = h('div', { class: 'err-text', hidden: true });
  const saveSettings = async (e) => {
    e.preventDefault();
    settingsErr.hidden = true;
    try {
      app = await api('PATCH', appPath, { name: nameInput.value, allowedOrigins: origins.value.split(/\s+/).filter(Boolean) });
      state.apps = null;
      await loadApps();
      origins.value = app.allowedOrigins.join('\n');
      drawSwitcher();
      subTop(t('advanced'), true);
      snack(t('updated'));
    } catch (ex) { settingsErr.textContent = fieldErrors(ex); settingsErr.hidden = false; }
  };
  const signingSlot = h('div');
  const drawSigning = () => { clear(signingSlot).appendChild(signingCard(app, (updated) => { app = updated; state.apps = null; drawSigning(); })); };
  drawSigning();
  return h('div', { class: 'set-page' },
    h('form', { class: 'card', onsubmit: saveSettings },
      h('div', { class: 'card-head' }, icon('settings', 18), h('h2', { text: t('appSettings') })),
      h('div', { class: 'card-body' },
        h('div', { class: 'field' }, h('label', { class: 'label', text: t('appNameLabel') }), nameInput),
        h('div', { class: 'field' }, h('label', { class: 'label' }, icon('globe', 15), t('allowedOrigins')), origins, h('div', { class: 'hint', text: t('allowedOriginsHint') })),
        settingsErr,
        h('div', { style: 'margin-top:14px;display:flex;justify-content:flex-end' }, h('button', { class: 'btn primary', type: 'submit' }, t('save'))))),
    h('div', { class: 'card' },
      h('div', { class: 'card-head' }, icon('lock', 18), h('h2', { text: t('secretKey') })),
      h('div', { class: 'card-body' },
        h('div', { class: 'keybox' }, h('code', { text: 'sk_' + '•'.repeat(20) + app.secretHint }), h('button', { class: 'btn sm', onclick: rotateSecret }, icon('refresh', 14), t('rotate'))),
        h('div', { class: 'hint', style: 'margin-top:8px', text: t('secretKeyHint') }))),
    keysCard(app),
    signingSlot,
    h('div', { class: 'card', style: 'border-color:color-mix(in srgb, var(--error) 35%, var(--border))' },
      h('div', { class: 'card-head' }, h('h2', { style: 'color:var(--error)', text: t('dangerZone') })),
      h('div', { class: 'card-body actions-row' },
        h('button', { class: 'btn danger sm', onclick: rotatePublic }, icon('refresh', 14), t('rotatePublic')),
        h('button', { class: 'btn danger sm', onclick: del }, icon('trash', 14), t('deleteApp')))));
}

function settingsPush(app) {
  subTop(t('pushTitle'), true);
  const appPath = `/v1/apps/${encodeURIComponent(app.id)}`;
  const box = h('div', { class: 'set-page' }, loading());
  const open = new Set();
  let info; let settings;

  const load = async () => {
    try {
      [info, settings] = await Promise.all([api('GET', appPath + '/push'), api('GET', '/v1/push/settings')]);
      await draw();
    } catch (err) { clear(box).appendChild(errorBox(err, load)); }
  };

  const removeSub = async (sub) => {
    try {
      await api('DELETE', `${appPath}/push/subscriptions/${encodeURIComponent(sub.id)}`);
      const m = ownerPushMap();
      if (m[app.id] === sub.id) { delete m[app.id]; store.set(ownerPushKey, JSON.stringify(m)); }
      load();
    } catch (err) { showError(err); }
  };

  // What one of your own devices or chats gets: what the app says, or its own choice.
  const receivesSel = (sub) => {
    const appMode = (app.delivery || {}).ownerDevices || 'all';
    return h('select', { class: 'select sm', 'aria-label': t('ownerGetsOne'), onchange: async (e) => {
      try {
        await api('PATCH', `${appPath}/push/subscriptions/${encodeURIComponent(sub.id)}`, { receives: e.target.value });
        snack(t('updated'));
      } catch (err) { showError(err); }
      load();
    } }, ['', 'everyone', 'all', 'tests'].map((v) => h('option', { value: v, selected: (sub.receives || '') === v,
      text: v ? t('ownerShort-' + v) : t('ownerAsApp', { v: t('ownerShort-' + appMode) }) })));
  };

  const subRow = (sub) => h('div', { class: 'list-item static' },
    h('div', { class: 'kind', style: 'background:var(--accent-soft);color:var(--accent)' }, icon(KIND_ICON[sub.kind] || 'bell', 18)),
    h('div', { class: 'grow' },
      h('div', { class: 'ttl', dir: 'auto', text: sub.owner ? (sub.label || t('you')) : t('userN', { u: sub.user || '—' }) }),
      sub.owner && sub.kind !== 'webhook' ? receivesSel(sub) : null,
      h('div', { class: 'meta' },
        h('span', { class: 'badge plain', text: KIND_NAME[sub.kind] || sub.kind }),
        sub.platform ? h('span', { class: 'm ltr', text: sub.platform }) : null,
        sub.allNotifications ? h('span', { class: 'm', text: t('everyone') }) : null,
        sub.locale ? h('span', { class: 'm ltr', text: sub.locale }) : null,
        sub.failures ? h('span', { class: 'badge st-expired', title: sub.lastError, text: t('failuresN', { n: num(sub.failures) }) }) : null)),
    h('button', { type: 'button', class: 'icon-btn', title: t('remove'), 'aria-label': t('remove'), onclick: () => removeSub(sub) }, icon('trash', 16)));

  const submitting = (fn) => async (e) => {
    e.preventDefault();
    const btn = e.currentTarget.querySelector('[type=submit]');
    btn.disabled = true;
    try { await fn(); } finally { btn.disabled = false; }
  };

  const draw = async () => {
    const c = info.counts;
    const owners = info.subscriptions.filter((x) => x.owner && x.kind !== 'webhook');
    const hooks = info.subscriptions.filter((x) => x.kind === 'webhook');
    const users = info.subscriptions.filter((x) => !x.owner);
    const bot = settings.telegram.bot;

    // Firebase.
    let fcmBody;
    if (info.fcm.configured) {
      fcmBody = h('div', null,
        h('div', { style: 'display:flex;gap:8px;align-items:center;flex-wrap:wrap' }, icon('check', 16),
          h('span', { text: t('fcmConnected', { p: '' }) }), h('code', { class: 'ltr', text: info.fcm.projectId })),
        h('div', { class: 'hint ltr', style: 'text-align:start;margin-top:4px', text: info.fcm.clientEmail }),
        h('button', { type: 'button', class: 'btn sm danger', style: 'margin-top:10px', onclick: async () => {
          if (!(await confirmDialog({ title: t('fcmDisconnect'), text: t('fcmDisconnectConfirm'), confirm: t('fcmDisconnect'), danger: true }))) return;
          try { await api('DELETE', appPath + '/push/fcm'); load(); } catch (err) { showError(err); }
        } }, t('fcmDisconnect')));
    } else {
      const ta = h('textarea', { class: 'textarea mono', rows: 4, dir: 'ltr', spellcheck: 'false', placeholder: '{ "type": "service_account", … }' });
      const errEl = h('div', { class: 'err-text', hidden: true });
      const file = h('input', { type: 'file', accept: '.json,application/json', hidden: true, onchange: async () => {
        if (file.files[0]) { ta.value = await file.files[0].text(); pasted.open = true; }
      } });
      const pasted = h('details', { class: 'more' }, h('summary', null, icon('chevron', 16), t('fcmPaste')), h('div', null, ta));
      fcmBody = h('form', { onsubmit: submitting(async () => {
        errEl.hidden = true;
        try { await api('PUT', appPath + '/push/fcm', { credentials: ta.value.trim() }); snack(t('fcmSaved')); load(); }
        catch (ex) { errEl.textContent = fieldErrors(ex); errEl.hidden = false; pasted.open = true; }
      }) },
      h('div', { class: 'hint', style: 'margin-bottom:10px', text: t('fcmHint') }),
      file,
      h('div', { class: 'actions-row' },
        h('button', { type: 'button', class: 'btn sm', onclick: () => file.click() }, icon('plus', 14), t('fcmChoose')),
        h('button', { type: 'submit', class: 'btn primary sm' }, t('fcmConnect'))),
      pasted, errEl);
    }

    // Webhooks.
    const hookUrl = h('input', { class: 'input mono', dir: 'ltr', type: 'url', inputmode: 'url', autocapitalize: 'off', spellcheck: 'false', placeholder: 'https://discord.com/api/webhooks/…', required: true });
    const hookFormat = h('select', { class: 'select' }, [['', t('formatAuto')], ['discord', 'Discord'], ['slack', 'Slack'], ['json', 'JSON']].map(([v, l]) => h('option', { value: v, text: l })));
    const hookLabel = h('input', { class: 'input', dir: 'auto', maxlength: 80, placeholder: t('label') });
    const hookLocale = h('input', { class: 'input mono', dir: 'ltr', maxlength: 20, placeholder: 'fa', autocapitalize: 'off' });
    const hookAll = h('input', { type: 'checkbox' });
    const hookTargeted = h('input', { type: 'checkbox' });
    const hookErr = h('div', { class: 'err-text', hidden: true });
    const hookForm = h('form', { onsubmit: submitting(async () => {
      hookErr.hidden = true;
      try {
        const res = await api('POST', appPath + '/push/webhooks', { url: hookUrl.value.trim(), format: hookFormat.value, label: hookLabel.value.trim(),
          locale: hookLocale.value.trim(), allNotifications: hookAll.checked, targeted: hookTargeted.checked });
        snack(t('webhookAdded'));
        if (res.secret) {
          await dialog(() => ({ title: t('webhookSecretTitle'), text: t('webhookSecretText'),
            body: h('div', { class: 'keybox' }, h('code', { text: res.secret }), copyBtn(res.secret)), actions: [{ label: t('done'), cls: 'primary', value: true }] }));
        }
        load();
      } catch (ex) { hookErr.textContent = fieldErrors(ex); hookErr.hidden = false; }
    }) },
    h('div', { class: 'field' }, h('label', { class: 'label', text: t('webhookUrl') }), hookUrl),
    h('div', { class: 'row stack-sm' },
      h('div', { class: 'field' }, h('label', { class: 'label', text: t('webhookFormat') }), hookFormat),
      h('div', { class: 'field' }, h('label', { class: 'label', text: t('webhookLocale') }), hookLocale)),
    h('div', { class: 'field' }, h('label', { class: 'label', text: t('label') }), hookLabel),
    h('label', { class: 'check', style: 'margin-top:10px' }, hookAll, h('span', { text: t('webhookAll') })),
    h('label', { class: 'check', style: 'margin-top:6px' }, hookTargeted, h('span', { text: t('webhookTargeted') })),
    hookErr,
    h('div', { style: 'margin-top:10px;display:flex;justify-content:flex-end' }, h('button', { type: 'submit', class: 'btn sm' }, icon('plus', 14), t('addWebhook'))));

    // Email.
    const em = info.email || { configured: false };
    const emailMode = (app.delivery || {}).email || 'fallback';
    const modeErr = h('div', { class: 'err-text', hidden: true });
    const modeSel = h('select', { class: 'select', onchange: async (e) => {
      modeErr.hidden = true;
      try {
        const updated = await api('PATCH', appPath, { delivery: { ...(app.delivery || {}), email: e.target.value } });
        app.delivery = updated.delivery;
        state.apps = null;
        snack(t('updated'));
        draw();
      } catch (ex) { modeErr.textContent = fieldErrors(ex); modeErr.hidden = false; }
    } }, ['fallback', 'always', 'off'].map((m) => h('option', { value: m, text: t('emailMode-' + m), selected: m === emailMode })));
    const emailSnippet = `curl -X PUT ${location.origin}/v1/users/USER_ID/email \\\n  -H "Authorization: Bearer sk_…" \\\n  -d '{"email": "user@example.com", "locale": "${lang()}"}'`;
    const noAddress = em.configured && !(settings.publicUrl && settings.publicUrl.value);
    const emailBody = h('div', null,
      h('div', { class: 'hint', style: 'margin-bottom:10px' },
        !em.configured ? t('emailNoServer') : em.source === 'app' ? t('emailSentFrom', { from: em.from }) : t('emailUsesServer', { from: em.from }),
        ' ', h('a', { href: '#/settings/email', text: t('emailServer') })),
      noAddress ? h('div', { class: 'err-text', style: 'margin-bottom:10px' }, t('emailNeedsAddress'), ' ', h('a', { href: '#/settings/server', text: t('addressAndWebPush') })) : null,
      h('div', { class: 'field' }, h('label', { class: 'label', text: t('emailWho') }), modeSel, h('div', { class: 'hint', text: t('emailWhoHint') })),
      modeErr,
      h('div', { class: 'hint', style: 'margin:12px 0 8px', text: t('emailAddressesHint') }),
      h('div', { class: 'code-wrap' }, h('pre', { class: 'code', text: emailSnippet }),
        h('button', { type: 'button', class: 'btn sm copy', onclick: () => copyText(emailSnippet) }, icon('copy', 14), t('copy'))));

    const channels = [
      foldRow('webpush', open, 'globe', t('chBrowsers'), `Web Push · ${t('subscribersN', { n: num(c.webpush) })}`,
        c.webpush ? okBadge(t('activeShort')) : offBadge(t('noneYet')),
        h('div', null, h('span', { class: 'hint', text: t('chBrowsersHint') }), ' ', h('a', { class: 'hint', href: '#/settings/connect', text: t('connectTitle') }))),
      foldRow('fcm', open, 'phone', t('chMobile'), info.fcm.configured ? `Firebase · ${info.fcm.projectId}` : 'Firebase',
        info.fcm.configured ? okBadge(t('connectedShort')) : offBadge(t('notConnectedShort')), fcmBody),
      foldRow('telegram', open, 'send', 'Telegram', bot ? `@${bot} · ${t('chatsN', { n: num(c.telegram) })}` : t('telegramNoBotShort'),
        bot ? (c.telegram ? okBadge(t('activeShort')) : offBadge(t('noneYet'))) : offBadge(t('notConnectedShort')),
        bot ? h('div', { class: 'hint', text: t('chTelegramHint') })
          : h('div', { class: 'hint' }, t('telegramNoBot'), ' ', h('a', { href: '#/settings/telegram', text: t('telegramBot') }))),
      foldRow('email', open, 'mail', t('email'), em.configured ? `${em.from} · ${t('addressesN', { n: num(c.email || 0) })}` : t('emailNoServerShort'),
        !em.configured ? offBadge(t('notConnectedShort')) : noAddress ? warnBadge(t('needsAddressShort'))
          : emailMode === 'off' ? offBadge(t('offShort')) : c.email ? okBadge(t('activeShort')) : offBadge(t('noneYet')),
        emailBody),
      foldRow('hooks', open, 'link', t('webhooks'), hooks.length ? hooks.map((x) => x.label || KIND_NAME.webhook).join(listSep()) : t('webhooksShort'),
        hooks.length ? okBadge(num(hooks.length)) : offBadge(t('noneYet')),
        h('div', null,
          h('div', { class: 'hint', style: 'margin-bottom:10px', text: t('webhooksHint') }),
          hooks.length ? h('div', { class: 'list flush', style: 'margin-bottom:12px' }, hooks.map(subRow)) : null,
          hooks.length ? h('details', { class: 'more' }, h('summary', null, icon('chevron', 16), t('addWebhook')), h('div', null, hookForm)) : hookForm)),
    ];

    // What the owner's devices get.
    const ownerMode = (app.delivery || {}).ownerDevices || 'all';
    const ownerErr = h('div', { class: 'err-text', hidden: true });
    const ownerSel = h('select', { class: 'select', onchange: async (e) => {
      ownerErr.hidden = true;
      try {
        const updated = await api('PATCH', appPath, { delivery: { ...(app.delivery || {}), ownerDevices: e.target.value } });
        app.delivery = updated.delivery;
        state.apps = null;
        snack(t('updated'));
        draw();
      } catch (ex) { ownerErr.textContent = fieldErrors(ex); ownerErr.hidden = false; }
    } }, ['everyone', 'all', 'tests'].map((m) => h('option', { value: m, text: t('owner-' + m), selected: m === ownerMode })));

    // This browser and the owner's Telegram chat.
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
    let tgBox = null;
    if (bot) {
      const chat = h('input', { class: 'input mono', dir: 'ltr', placeholder: '-1001234567890', autocomplete: 'off', required: true });
      const label = h('input', { class: 'input', dir: 'auto', maxlength: 80, placeholder: t('label') });
      const errEl = h('div', { class: 'err-text', hidden: true });
      tgBox = h('details', { class: 'more' }, h('summary', null, icon('chevron', 16), t('linkTelegramChat')),
        h('form', { onsubmit: submitting(async () => {
          errEl.hidden = true;
          try { await api('POST', appPath + '/push/telegram', { chatId: chat.value.trim(), label: label.value.trim() }); snack(t('chatLinked')); load(); }
          catch (ex) { errEl.textContent = fieldErrors(ex); errEl.hidden = false; }
        }) },
        h('div', { class: 'hint', style: 'margin-bottom:8px' }, t('telegramChatHint', { bot }), ' ',
          h('a', { href: `https://t.me/${bot}`, target: '_blank', rel: 'noopener', class: 'ltr', text: '@' + bot })),
        h('div', { class: 'row stack-sm' }, chat, label, h('button', { type: 'submit', class: 'btn sm' }, t('connect'))),
        errEl));
    }
    let mailBox = null;
    if (em.configured) {
      const addr = h('input', { class: 'input mono', dir: 'ltr', type: 'email', placeholder: 'you@example.com', autocomplete: 'email', autocapitalize: 'off', required: true });
      const label = h('input', { class: 'input', dir: 'auto', maxlength: 80, placeholder: t('label') });
      const errEl = h('div', { class: 'err-text', hidden: true });
      mailBox = h('details', { class: 'more' }, h('summary', null, icon('chevron', 16), t('addOwnerEmail')),
        h('form', { onsubmit: submitting(async () => {
          errEl.hidden = true;
          try { await api('POST', appPath + '/push/email', { email: addr.value.trim(), label: label.value.trim(), locale: lang() }); snack(t('ownerEmailAdded')); load(); }
          catch (ex) { errEl.textContent = fieldErrors(ex); errEl.hidden = false; }
        }) },
        h('div', { class: 'hint', style: 'margin-bottom:8px', text: t('ownerEmailHint') }),
        h('div', { class: 'row stack-sm' }, addr, label, h('button', { type: 'submit', class: 'btn sm' }, t('add'))),
        errEl));
    }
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

    // One user.
    const userInput = h('input', { class: 'input mono', dir: 'ltr', autocapitalize: 'off', spellcheck: 'false', placeholder: t('userIdPlaceholder'), required: true });
    const userOut = h('div');
    const findUser = async (e) => {
      e.preventDefault();
      const user = userInput.value.trim();
      if (!user) return;
      clear(userOut).appendChild(loading());
      try {
        const [res, known] = await Promise.all([
          api('GET', `/v1/users/${encodeURIComponent(user)}/devices?app=${encodeURIComponent(app.id)}`),
          api('GET', `/v1/users/${encodeURIComponent(user)}/properties?app=${encodeURIComponent(app.id)}`).catch(() => ({ props: {} })),
        ]);
        const props = Object.entries(known.props || {}).sort();
        clear(userOut);
        append(userOut, [
          props.length ? h('div', { class: 'chips', style: 'margin-top:10px' }, props.map(([k, v]) => h('span', { class: 'badge plain', dir: 'auto' }, h('span', { class: 'ltr', text: k + ': ' }), v))) : null,
          res.items.length ? h('div', { class: 'list flush' }, res.items.map(subRow)) : h('div', { class: 'hint', style: 'margin-top:8px', text: t('noDevices') }),
          h('div', { class: 'actions-row', style: 'margin-top:10px' },
            h('a', { class: 'btn sm primary', href: `#/compose?user=${encodeURIComponent(user)}` }, icon('send', 14), t('sendToUser')),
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

    clear(box);
    append(box, [
      setGroup(t('channels'), channels),
      limitsCard(app),
      h('div', { class: 'card' },
        h('div', { class: 'card-head' }, h('h2', { text: t('ownerDevices') })),
        h('div', { class: 'card-body' },
          h('div', { class: 'hint', style: 'margin:-4px 0 12px', text: t('ownerDevicesHint') }),
          h('div', { class: 'field', style: 'margin-bottom:12px' }, h('label', { class: 'label', text: t('ownerGets') }), ownerSel,
            h('div', { class: 'hint', text: t('ownerGetsHint') })),
          ownerErr,
          h('div', { class: 'actions-row', style: 'align-items:center' }, browserRow,
            h('button', { type: 'button', class: 'btn sm', onclick: test }, icon('send', 15), t('sendTest'))),
          testOut,
          owners.length ? h('div', { class: 'list flush', style: 'margin-top:10px' }, owners.map(subRow)) : null,
          tgBox, mailBox)),
      h('div', { class: 'card list' },
        foldRow('user', open, 'users', t('findUser'), t('findUserShort'), null, h('div', null,
          h('div', { class: 'hint', style: 'margin-bottom:8px', text: t('findUserHint') }),
          h('form', { class: 'row stack-sm', onsubmit: findUser }, userInput, h('button', { type: 'submit', class: 'btn sm' }, icon('search', 14), t('find'))),
          userOut)),
        foldRow('subs', open, 'ring', t('subscribers'), t('subscribersN', { n: num(c.users) }), null,
          users.length ? h('div', { class: 'list flush' }, users.map(subRow)) : h('div', { class: 'hint', text: t('noSubscribers') }))),
    ]);
  };

  load();
  return box;
}

// ---------------------------------------------------------------------------
// Server settings
// ---------------------------------------------------------------------------

/** Public address, Telegram bot and Web Push cards; they share one request. */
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
        h('a', { href: `https://t.me/${tg.bot}`, target: '_blank', rel: 'noopener', 'aria-label': 'Telegram' }, icon('external', 14)))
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
  return {
    url: h('div', { class: 'card' }, h('div', { class: 'card-head' }, icon('globe', 18), h('h2', { text: t('publicUrl') })), urlBody),
    telegram: h('div', { class: 'card' }, h('div', { class: 'card-head' }, icon('send', 18), h('h2', { text: t('telegramBot') })), tgBody),
    webPush: h('div', { class: 'card' }, h('div', { class: 'card-head' }, icon('ring', 18), h('h2', { text: t('webPushTitle') })), wpBody),
  };
}

function settingsGeneral() {
  subTop(t('languageAndTheme'));
  const seg = (items, current, onPick) => h('div', { class: 'seg' }, items.map(([k, label, ic]) =>
    h('button', { type: 'button', class: current === k ? 'on' : '', 'aria-pressed': current === k ? 'true' : 'false', onclick: () => onPick(k) }, ic ? icon(ic, 15) : null, label)));
  return h('div', { class: 'set-page' },
    h('div', { class: 'card' },
      h('div', { class: 'card-head' }, h('h2', { text: t('language') })),
      h('div', { class: 'card-body' }, seg(Object.entries(LANGS), lang(), (k) => { store.set('nc-admin-lang', k); setLang(k); shell = null; route(); }))),
    h('div', { class: 'card' },
      h('div', { class: 'card-head' }, h('h2', { text: t('theme') })),
      h('div', { class: 'card-body' }, seg([['auto', t('themeAuto')], ['light', t('light'), 'sun'], ['dark', t('dark'), 'moon']], state.theme, (k) => {
        state.theme = k; store.set('nc-admin-theme', k); applyTheme(); route();
      }))));
}

function settingsServer() {
  subTop(t('addressAndWebPush'));
  const cards = pushSettingsCards();
  return h('div', { class: 'set-page' }, cards.url, cards.webPush);
}

function settingsTelegram() {
  subTop(t('telegramBot'));
  return h('div', { class: 'set-page' }, pushSettingsCards().telegram);
}

/**
 * The form of a mail server (an SMTP account), for an app or for the
 * server. save(settings) and remove() return a promise; errors of save
 * are shown in the form.
 */
function mailServerForm({ em, ro, title, badge, notes, save, remove }) {
  const input = (attrs) => h('input', { class: 'input mono', dir: 'ltr', autocapitalize: 'off', spellcheck: 'false', disabled: ro, ...attrs });
  const host = input({ value: em.host || '', placeholder: 'smtp.example.com', required: true });
  const port = input({ type: 'number', min: 1, max: 65535, inputmode: 'numeric', value: em.port || '', placeholder: '587', style: 'max-width:120px' });
  const security = h('select', { class: 'select', disabled: ro }, [['', t('smtpAuto')], ['tls', 'TLS'], ['starttls', 'STARTTLS'], ['none', t('smtpNone')]]
    .map(([v, l]) => h('option', { value: v, text: l, selected: v === (em.security || '') })));
  const user = input({ value: em.username || '', autocomplete: 'off' });
  const pass = input({ type: 'password', autocomplete: 'new-password', placeholder: em.hasPassword ? t('smtpPasswordKept') : '' });
  const from = input({ type: 'email', value: em.from || '', placeholder: 'notify@example.com', required: true });
  const fromName = h('input', { class: 'input', dir: 'auto', maxlength: 80, value: em.fromName || '', placeholder: t('smtpFromNamePlaceholder'), disabled: ro });
  const errEl = h('div', { class: 'err-text', hidden: true, style: 'overflow-wrap:anywhere' });
  const onsubmit = async (e) => {
    e.preventDefault();
    errEl.hidden = true;
    const btn = e.currentTarget.querySelector('[type=submit]');
    btn.disabled = true;
    const email = { host: host.value.trim(), port: Number(port.value) || 0, security: security.value, username: user.value.trim(), from: from.value.trim(), fromName: fromName.value.trim() };
    if (pass.value || !user.value.trim()) email.password = pass.value;
    try { await save(email); } catch (ex) { errEl.textContent = fieldErrors(ex); errEl.hidden = false; btn.disabled = false; }
  };
  return h('form', { class: 'card', onsubmit },
    h('div', { class: 'card-head' }, icon('mail', 18), h('h2', { text: title }), badge || null),
    h('div', { class: 'card-body' },
      notes,
      h('div', { class: 'row stack-sm' },
        h('div', { class: 'field', style: 'flex:3' }, h('label', { class: 'label', text: t('smtpHost') }), host),
        h('div', { class: 'field' }, h('label', { class: 'label', text: t('smtpPort') }), port)),
      h('div', { class: 'field' }, h('label', { class: 'label', text: t('smtpSecurity') }), security),
      h('div', { class: 'row stack-sm' },
        h('div', { class: 'field' }, h('label', { class: 'label', text: t('smtpUser') }), user),
        h('div', { class: 'field' }, h('label', { class: 'label', text: t('smtpPassword') }), pass)),
      h('div', { class: 'row stack-sm' },
        h('div', { class: 'field' }, h('label', { class: 'label', text: t('smtpFrom') }), from),
        h('div', { class: 'field' }, h('label', { class: 'label', text: t('smtpFromName') }), fromName)),
      errEl,
      ro ? null : h('div', { style: 'margin-top:14px;display:flex;gap:8px;justify-content:flex-end' },
        em.configured && remove ? h('button', { type: 'button', class: 'btn danger', onclick: remove }, t('remove')) : null,
        h('button', { type: 'submit', class: 'btn primary' }, t('save')))));
}

/** A card that sends a test email with a POST to path. */
function mailTestCard(path) {
  const to = h('input', { class: 'input mono', dir: 'ltr', type: 'email', placeholder: 'you@example.com', autocomplete: 'email', autocapitalize: 'off', required: true });
  const out = h('div', { style: 'margin-top:8px' });
  const onsubmit = async (e) => {
    e.preventDefault();
    const btn = e.currentTarget.querySelector('[type=submit]');
    btn.disabled = true;
    clear(out);
    try {
      const r = await api('POST', path, { to: to.value.trim() });
      const ok = r.result === 'delivered';
      out.appendChild(h('div', { class: ok ? 'hint' : 'err-text', style: 'display:flex;gap:6px;align-items:center' },
        icon(ok ? 'check' : 'error', 15), ok ? t('emailTestSent', { to: to.value.trim() }) : t('testFailed', { e: r.error || r.result })));
    } catch (err) { showError(err); }
    btn.disabled = false;
  };
  return h('form', { class: 'card', onsubmit },
    h('div', { class: 'card-head' }, icon('send', 18), h('h2', { text: t('emailTest') })),
    h('div', { class: 'card-body' },
      h('div', { class: 'row stack-sm' }, to, h('button', { type: 'submit', class: 'btn sm' }, icon('send', 14), t('sendTest'))),
      out));
}

const needsAddressNote = () => h('div', { class: 'err-text', style: 'margin-bottom:12px' }, t('emailNeedsAddress'), ' ',
  h('a', { href: '#/settings/server', text: t('addressAndWebPush') }));

/** The mail server of one app: its own account and sender, or else the server's. */
function settingsAppEmail(app) {
  subTop(t('emailServer'), true);
  const box = h('div', { class: 'set-page' }, loading());
  const path = `/v1/apps/${encodeURIComponent(app.id)}/push/smtp`;
  const load = async () => {
    try {
      const [info, st] = await Promise.all([api('GET', `/v1/apps/${encodeURIComponent(app.id)}/push`), api('GET', '/v1/push/settings')]);
      draw(info, st);
    } catch (err) { clear(box).appendChild(errorBox(err, load)); }
  };
  const draw = (info, st) => {
    const own = info.smtp || { configured: false };
    const eff = info.email || { configured: false };
    const noAddress = eff.configured && !(st.publicUrl && st.publicUrl.value);
    const viaServer = eff.source === 'server';
    clear(box);
    append(box, [
      mailServerForm({
        em: own, title: t('emailOfApp', { app: app.name }), badge: own.configured ? okBadge(t('connectedShort')) : null,
        notes: [
          h('div', { class: 'hint', style: 'margin-bottom:12px', text: t('emailAppHint') }),
          own.configured ? null : h('div', { class: 'hint', style: 'margin-bottom:12px;display:flex;gap:6px;align-items:flex-start' }, icon('info', 15),
            h('span', null, viaServer ? t('emailUsesServer', { from: eff.from }) : t('emailAppNone'), ' ', h('a', { href: '#/settings/mail', text: t('emailDefault') }))),
          noAddress ? needsAddressNote() : null,
        ],
        save: async (email) => {
          await api('PUT', path, email);
          state.apps = null;
          snack(t('emailSaved'));
          await load();
        },
        remove: async () => {
          if (!(await confirmDialog({ title: t('emailRemove'), text: t('emailAppRemoveConfirm'), confirm: t('remove'), danger: true }))) return;
          try { await api('DELETE', path); state.apps = null; snack(t('updated')); } catch (err) { showError(err); }
          load();
        },
      }),
      eff.configured ? mailTestCard(path + '/test') : null,
    ]);
  };
  load();
  return box;
}

/** The server's mail server: what apps without one of their own send through. */
async function settingsEmail() {
  subTop(t('emailDefault'));
  const box = h('div', { class: 'set-page' }, loading());
  const draw = (st) => {
    const em = st.email;
    clear(box);
    append(box, [
      mailServerForm({
        em, ro: em.managed, title: t('emailDefault'), badge: em.configured ? okBadge(t('connectedShort')) : null,
        notes: [
          h('div', { class: 'hint', style: 'margin-bottom:12px', text: t('emailDefaultHint') }),
          em.managed ? h('div', { class: 'hint', style: 'margin-bottom:12px', text: t('managedBy', { v: 'NC_SMTP_HOST' }) }) : null,
          em.configured && !(st.publicUrl && st.publicUrl.value) ? needsAddressNote() : null,
        ],
        save: async (email) => { draw(await api('PATCH', '/v1/push/settings', { email })); snack(t('emailSaved')); },
        remove: async () => {
          if (!(await confirmDialog({ title: t('emailRemove'), text: t('emailRemoveConfirm'), confirm: t('remove'), danger: true }))) return;
          try { draw(await api('PATCH', '/v1/push/settings', { email: { host: '' } })); snack(t('updated')); } catch (err) { showError(err); }
        },
      }),
      em.configured ? mailTestCard('/v1/push/settings/email/test') : null,
    ]);
  };
  const load = async () => {
    try { draw(await api('GET', '/v1/push/settings')); }
    catch (err) { clear(box).appendChild(errorBox(err, load)); }
  };
  load();
  return box;
}

/** Your own password and two-step sign-in. */
async function settingsSecurity() {
  subTop(t('passwordAndTwoStep'));
  const session = await api('GET', '/v1/auth/session');
  const user = session.user || me();
  const managed = session.passwordManaged && user.role === 'owner';
  const cur = h('input', { class: 'input', type: 'password', autocomplete: 'current-password', dir: 'ltr', required: true });
  const nw = h('input', { class: 'input', type: 'password', autocomplete: 'new-password', minlength: 8, dir: 'ltr', required: true });
  const pwErr = h('div', { class: 'err-text', hidden: true });
  const passwordCard = h('form', {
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
    managed
      ? h('div', { class: 'hint', text: t('passwordManaged') })
      : [
        h('div', { class: 'field' }, h('label', { class: 'label', text: t('currentPassword') }), cur),
        h('div', { class: 'field' }, h('label', { class: 'label', text: t('newPassword') }), nw),
        pwErr,
        h('div', { style: 'margin-top:14px;display:flex;justify-content:flex-end' }, h('button', { class: 'btn primary', type: 'submit' }, t('save'))),
      ]));

  // Two-step sign-in: off, being set up (a QR code and a first code), or on.
  const twoBody = h('div', { class: 'card-body' });
  const drawTwo = (on, setup) => {
    clear(twoBody);
    if (state.session && state.session.user) state.session.user.twoFactor = on;
    if (on) {
      append(twoBody, [
        h('div', { style: 'display:flex;gap:8px;align-items:center' }, okBadge(t('twoStepOnShort')), h('span', { class: 'hint', text: t('twoStepOnHint') })),
        h('div', { style: 'margin-top:14px;display:flex;justify-content:flex-end' }, h('button', { type: 'button', class: 'btn danger', onclick: async () => {
          const password = await dialog((close) => {
            const inp = h('input', { class: 'input', type: 'password', autocomplete: 'current-password', dir: 'ltr', required: true });
            return { title: t('twoStepOff'), text: t('twoStepOffText'), body: inp,
              actions: [{ label: t('cancel') }, { label: t('twoStepOff'), cls: 'danger solid', submit: true }], onSubmit: (c) => c(inp.value) };
          });
          if (!password) return;
          try { await api('POST', '/v1/auth/2fa/disable', { password }); snack(t('updated')); drawTwo(false); }
          catch (ex) { showError(ex.code === 'wrong_password' ? new Error(t('wrongPassword')) : ex); }
        } }, t('twoStepOff'))),
      ]);
      return;
    }
    if (!setup) {
      append(twoBody, [
        h('div', { class: 'hint', text: t('twoStepHint') }),
        h('div', { style: 'margin-top:14px;display:flex;justify-content:flex-end' }, h('button', { type: 'button', class: 'btn primary', onclick: async (e) => {
          e.currentTarget.disabled = true;
          try { drawTwo(false, await api('POST', '/v1/auth/2fa/setup')); } catch (err) { showError(err); drawTwo(false); }
        } }, t('twoStepSetUp'))),
      ]);
      return;
    }
    const code = h('input', { class: 'input mono', dir: 'ltr', inputmode: 'numeric', autocomplete: 'one-time-code', maxlength: 10, placeholder: '123 456', required: true, style: 'max-width:160px' });
    const errEl = h('div', { class: 'err-text', hidden: true });
    append(twoBody, [
      h('div', { class: 'hint', text: t('twoStepScan') }),
      setup.qr ? h('div', { class: 'qr' }, h('img', { alt: t('twoStepQr'), width: 200, height: 200,
        src: 'data:image/svg+xml;charset=utf-8,' + encodeURIComponent(setup.qr) })) : null,
      h('div', { class: 'hint', style: 'margin-top:8px', text: t('twoStepManual') }),
      h('div', { class: 'keybox', style: 'margin-top:6px' }, h('code', { text: setup.secret.replace(/(.{4})/g, '$1 ').trim() }), copyBtn(setup.secret)),
      h('a', { class: 'btn sm', style: 'margin-top:8px', href: setup.uri }, icon('external', 14), t('twoStepOpenApp')),
      h('form', { style: 'margin-top:16px', onsubmit: async (e) => {
        e.preventDefault();
        errEl.hidden = true;
        try {
          const res = await api('POST', '/v1/auth/2fa/enable', { code: code.value.trim() });
          const all = res.recoveryCodes.join('\n');
          await dialog(() => ({ title: t('recoveryCodes'), text: t('recoveryCodesText'),
            body: h('div', null, h('pre', { class: 'code', dir: 'ltr', style: 'text-align:center;line-height:1.9', text: all }),
              h('div', { style: 'margin-top:10px;display:flex;justify-content:flex-end' }, copyBtn(all, t('copy')))),
            actions: [{ label: t('recoverySaved'), cls: 'primary', value: true }] }));
          drawTwo(true);
        } catch (ex) { errEl.textContent = ex.fields && ex.fields.length ? t('wrongCode') : ex.message; errEl.hidden = false; code.select(); }
      } },
      h('div', { class: 'field' }, h('label', { class: 'label', text: t('twoStepFirstCode') }), code),
      errEl,
      h('div', { style: 'margin-top:12px;display:flex;gap:8px;justify-content:flex-end' },
        h('button', { type: 'button', class: 'btn', onclick: () => drawTwo(false) }, t('cancel')),
        h('button', { type: 'submit', class: 'btn primary' }, t('twoStepTurnOn')))),
    ]);
  };
  drawTwo(!!user.twoFactor);
  return h('div', { class: 'set-page' },
    h('div', { class: 'hint', style: 'margin:0 4px', dir: 'auto', text: t('signedInAs', { user: user.username, role: t('role-' + user.role) }) }),
    passwordCard,
    h('div', { class: 'card' }, h('div', { class: 'card-head' }, icon('shield', 18), h('h2', { text: t('twoStep') })), twoBody));
}

/** The people who use the panel, for the owner and admins. */
function settingsTeam() {
  subTop(t('team'));
  const box = h('div', { class: 'set-page' }, loading());
  const roleSelect = (current, attrs = {}) => h('select', { class: 'select', ...attrs },
    ['admin', 'editor', 'viewer'].map((r) => h('option', { value: r, text: `${t('role-' + r)} · ${t('roleDesc-' + r)}`, selected: r === current })));
  const randomPassword = () => {
    const abc = 'abcdefghjkmnpqrstuvwxyz23456789';
    const a = new Uint32Array(15);
    crypto.getRandomValues(a);
    return Array.from(a, (n, i) => (i && i % 5 === 0 ? '-' : '') + abc[n % abc.length]).join('');
  };
  const edit = (m) => dialog((close) => {
    const self = m.id === me().id;
    const name = h('input', { class: 'input', dir: 'auto', maxlength: 80, value: m.name || '' });
    const role = roleSelect(m.role, { disabled: self });
    const pass = h('input', { class: 'input mono', dir: 'ltr', autocomplete: 'new-password', minlength: 8, placeholder: t('smtpPasswordKept') });
    const st = { disabled: m.disabled };
    const errEl = h('div', { class: 'err-text', hidden: true });
    const act = async (fn) => { errEl.hidden = true; try { await fn(); close(true); } catch (ex) { errEl.textContent = fieldErrors(ex); errEl.hidden = false; } };
    return {
      title: m.username,
      body: h('div', null,
        h('div', { class: 'field' }, h('label', { class: 'label', text: t('memberName') }), name),
        h('div', { class: 'field' }, h('label', { class: 'label', text: t('role') }), role),
        h('div', { class: 'field' }, h('label', { class: 'label', text: t('newPassword') }), pass, h('div', { class: 'hint', text: t('memberPasswordHint') })),
        self ? null : sw(t('memberOff'), st.disabled, (v) => { st.disabled = v; }),
        errEl,
        h('div', { class: 'actions-row', style: 'margin-top:14px' },
          m.twoFactor ? h('button', { type: 'button', class: 'btn sm', onclick: async () => {
            if (!(await confirmDialog({ title: t('twoStepReset'), text: t('twoStepResetText', { user: m.username }), confirm: t('twoStepReset') }))) return;
            act(() => api('POST', `/v1/members/${encodeURIComponent(m.id)}/2fa/reset`));
          } }, icon('shield', 14), t('twoStepReset')) : null,
          self ? null : h('button', { type: 'button', class: 'btn sm danger', onclick: async () => {
            if (!(await confirmDialog({ title: t('memberRemove'), text: t('memberRemoveText', { user: m.username }), confirm: t('remove'), danger: true }))) return;
            act(() => api('DELETE', '/v1/members/' + encodeURIComponent(m.id)));
          } }, icon('trash', 14), t('memberRemove')))),
      actions: [{ label: t('cancel') }, { label: t('save'), cls: 'primary', submit: true }],
      onSubmit: () => act(() => {
        const patch = { name: name.value.trim() };
        if (!self) { patch.role = role.value; patch.disabled = st.disabled; }
        if (pass.value) patch.password = pass.value;
        return api('PATCH', '/v1/members/' + encodeURIComponent(m.id), patch);
      }),
    };
  });
  const row = (m, owner) => h(owner ? 'div' : 'button', { class: 'list-item' + (owner ? ' static' : ''), type: owner ? null : 'button', style: 'width:100%;text-align:start',
    onclick: owner ? null : async () => { if (await edit(m)) load(); } },
  h('div', { class: 'kind', style: 'background:var(--accent-soft);color:var(--accent)' }, icon(owner ? 'shield' : 'users', 18)),
  h('div', { class: 'grow' },
    h('div', { class: 'ttl' }, h('bdi', { text: m.name ? `${m.name} (${m.username})` : m.username })),
    h('div', { class: 'meta' },
      h('span', { class: 'badge plain', text: t('role-' + m.role) }),
      m.twoFactor ? h('span', { class: 'badge st-active', text: t('twoStepOnShort') }) : null,
      m.disabled ? h('span', { class: 'badge st-expired', text: t('offShort') }) : null,
      m.id === me().id ? h('span', { class: 'm', text: t('you') }) : null,
      m.lastLoginAt ? h('span', { class: 'm', text: t('lastSignIn', { t: relTime(m.lastLoginAt) }) }) : null)),
  owner ? null : icon('chevron', 18, 'flip'));
  const load = async () => {
    try {
      const res = await api('GET', '/v1/members');
      const username = h('input', { class: 'input mono', dir: 'ltr', autocapitalize: 'off', spellcheck: 'false', maxlength: 32, placeholder: 'sara', required: true, autocomplete: 'off' });
      const name = h('input', { class: 'input', dir: 'auto', maxlength: 80, placeholder: t('optional') });
      const role = roleSelect('editor');
      const pass = h('input', { class: 'input mono', dir: 'ltr', minlength: 8, required: true, autocomplete: 'new-password', value: randomPassword() });
      const errEl = h('div', { class: 'err-text', hidden: true });
      const add = async (e) => {
        e.preventDefault();
        errEl.hidden = true;
        const btn = e.currentTarget.querySelector('[type=submit]');
        btn.disabled = true;
        try {
          const m = await api('POST', '/v1/members', { username: username.value.trim(), name: name.value.trim(), role: role.value, password: pass.value });
          const text = `${location.origin}/admin/\n${t('username')}: ${m.username}\n${t('password')}: ${pass.value}`;
          await dialog(() => ({ title: t('memberAdded'), text: t('memberAddedText'),
            body: h('div', null, h('pre', { class: 'code', dir: 'ltr', text }), h('div', { style: 'margin-top:10px;display:flex;justify-content:flex-end' }, copyBtn(text, t('copy')))),
            actions: [{ label: t('done'), cls: 'primary', value: true }] }));
          load();
        } catch (ex) { errEl.textContent = fieldErrors(ex); errEl.hidden = false; btn.disabled = false; }
      };
      clear(box);
      append(box, [
        h('div', { class: 'card list' }, row(res.owner, true), res.items.map((m) => row(m, false))),
        h('form', { class: 'card', onsubmit: add },
          h('div', { class: 'card-head' }, icon('plus', 18), h('h2', { text: t('memberAdd') })),
          h('div', { class: 'card-body' },
            h('div', { class: 'row stack-sm' },
              h('div', { class: 'field' }, h('label', { class: 'label', text: t('username') }), username),
              h('div', { class: 'field' }, h('label', { class: 'label', text: t('memberName') }), name)),
            h('div', { class: 'field' }, h('label', { class: 'label', text: t('role') }), role),
            h('div', { class: 'field' }, h('label', { class: 'label', text: t('password') }), pass, h('div', { class: 'hint', text: t('memberNewPasswordHint') })),
            errEl,
            h('div', { style: 'margin-top:14px;display:flex;justify-content:flex-end' }, h('button', { type: 'submit', class: 'btn primary' }, icon('plus', 16), t('memberAdd'))))),
        h('div', { class: 'hint', style: 'margin:0 4px', text: t('teamHint') }),
      ]);
    } catch (err) { clear(box).appendChild(errorBox(err, load)); }
  };
  load();
  return box;
}

/** What was changed in the panel, by whom. */
function settingsActivity() {
  subTop(t('activityLog'));
  const list = h('div', { class: 'list' });
  const more = h('div', { style: 'display:flex;justify-content:center;margin-top:12px' });
  const filter = h('select', { class: 'select', 'aria-label': t('activityBy'), onchange: () => load(true) }, h('option', { value: '', text: t('everyoneShort') }));
  let cursor = '';
  const ICON = { notification: 'bell', app: 'apps', key: 'key', push: 'ring', settings: 'settings', member: 'users', auth: 'lock', segment: 'users', automation: 'send', user: 'users', backup: 'archive', funnel: 'chart' };
  const actionText = (a) => { const k = 'act-' + a; const v = t(k); return v === k ? a : v; };
  // What an entry was about: a title or a name; for people, who and what changed.
  const about = (e) => {
    if (!e.action.startsWith('member.')) return e.detail || e.target;
    const role = ['admin', 'editor', 'viewer'].includes(e.detail) ? t('role-' + e.detail) : e.detail;
    return [e.target, role].filter(Boolean).join(' · ');
  };
  const row = (e) => h('div', { class: 'list-item static' },
    h('div', { class: 'kind', style: 'background:var(--accent-soft);color:var(--accent)' }, icon(ICON[e.action.split('.')[0]] || 'edit', 18)),
    h('div', { class: 'grow' },
      h('div', { class: 'ttl' }, actionText(e.action), about(e) ? ': ' : null, about(e) ? h('bdi', { text: about(e) }) : null),
      h('div', { class: 'meta' },
        h('span', { class: 'badge plain', dir: 'auto', text: e.actor === 'token' ? t('adminToken') : e.name }),
        e.app ? h('span', { class: 'm ltr', text: e.app }) : null,
        h('span', { class: 'm', title: dateTime(e.at), text: relTime(e.at) }),
        e.ip ? h('span', { class: 'm ltr', text: e.ip }) : null)));
  const load = async (fresh) => {
    if (fresh) { cursor = ''; clear(list).appendChild(loading()); }
    clear(more);
    try {
      const q = new URLSearchParams({ limit: '50' });
      if (filter.value) q.set('actor', filter.value);
      if (cursor) q.set('cursor', cursor);
      const res = await api('GET', '/v1/audit?' + q);
      if (fresh) clear(list);
      if (fresh && !res.items.length) list.appendChild(h('div', { class: 'empty' }, h('p', { text: t('activityEmpty') })));
      res.items.forEach((e) => list.appendChild(row(e)));
      cursor = res.nextCursor;
      if (cursor) more.appendChild(h('button', { type: 'button', class: 'btn sm', onclick: () => load(false) }, t('loadMore')));
      hint.textContent = res.keptDays ? t('activityKept', { n: num(res.keptDays) }) : '';
    } catch (err) { clear(list).appendChild(errorBox(err, () => load(true))); }
  };
  const hint = h('div', { class: 'hint', style: 'margin:0 4px' });
  api('GET', '/v1/members').then((res) => {
    append(filter, [h('option', { value: 'owner', text: `${res.owner.username} · ${t('role-owner')}` }),
      res.items.map((m) => h('option', { value: m.id, text: m.username })), h('option', { value: 'token', text: t('adminToken') })]);
  }).catch(() => {});
  load(true);
  return h('div', { class: 'set-page' }, filter, h('div', { class: 'card' }, list), more, hint);
}

/** A file's size in words. */
function fileSize(n) {
  if (n >= 1073741824) return t('sizeGB', { n: num(Math.round(n / 107374182.4) / 10) });
  if (n >= 1048576) return t('sizeMB', { n: num(Math.round(n / 104857.6) / 10) });
  return t('sizeKB', { n: num(Math.max(1, Math.round(n / 1024))) });
}

const BACKUP_EVERY = [1, 6, 12, 24, 72, 168];

/** Backups: one now, the schedule, a copy in S3 storage, and the files on the server. */
function settingsBackups() {
  subTop(t('backups'));
  const box = h('div', { class: 'set-page' }, loading());
  const draw = (bk) => {
    const set = bk.settings;
    const st = bk.status;
    const s3 = set.s3;
    const patch = async (body, done) => {
      try { draw(await api('PATCH', '/v1/backup', body)); snack(t(done || 'updated')); } catch (err) { showError(err); load(); }
    };

    // How the last one went, and one now.
    const runBtn = h('button', { type: 'button', class: 'btn primary' }, icon('archive', 15), t('backupNow'));
    runBtn.onclick = async () => {
      runBtn.disabled = true;
      runBtn.lastChild.textContent = t('backupWorking');
      try { draw(await api('POST', '/v1/backup/run')); snack(t('backupMade')); } catch (err) { showError(err); load(); }
    };
    const line = (ok, ...kids) => h('div', { class: ok ? 'hint' : 'err-text', style: 'display:flex;gap:6px;align-items:flex-start' }, icon(ok ? 'check' : 'error', 15), h('span', { style: 'min-width:0;overflow-wrap:anywhere' }, kids));
    const last = !st.at ? h('div', { class: 'hint', text: t('backupNever') })
      : st.ok ? line(true, t('backupLast', { t: relTime(st.at) }), ' · ', fileSize(st.size))
        : line(false, t('backupFailed', { t: relTime(st.at) }), ' ', h('bdi', { text: st.error }));
    const remote = !st.at || !st.ok || !st.remote ? null
      : st.remote === 'ok' ? line(true, t('backupRemoteOk')) : line(false, t('backupRemoteFailed'), ' ', h('bdi', { text: st.remote }));

    // The schedule saves as it is changed.
    const every = h('select', { class: 'select', 'aria-label': t('backupEvery'), disabled: !set.enabled, onchange: (e) => patch({ everyHours: Number(e.target.value) }) },
      [...new Set([...BACKUP_EVERY, set.everyHours])].sort((a, b) => a - b).map((n) => h('option', { value: n, selected: n === set.everyHours,
        text: BACKUP_EVERY.includes(n) ? t('backupEvery-' + n) : t('backupEveryHours', { n: num(n) }) })));
    const keep = h('input', { class: 'input', type: 'number', min: 1, max: 365, inputmode: 'numeric', value: set.keep, style: 'max-width:120px',
      onchange: (e) => { const n = Number(e.target.value); if (n >= 1 && n <= 365 && n !== set.keep) patch({ keep: n }); else e.target.value = set.keep; } });

    // Storage: tried by the server before it is saved.
    const input = (attrs) => h('input', { class: 'input mono', dir: 'ltr', autocapitalize: 'off', spellcheck: 'false', ...attrs });
    const endpoint = input({ value: s3.endpoint || '', placeholder: 'https://s3.example.com', inputmode: 'url' });
    const region = input({ value: s3.bucket ? s3.region : '', placeholder: 'us-east-1' });
    const bucket = input({ value: s3.bucket || '', required: true });
    const prefix = input({ value: s3.prefix || '', placeholder: 'notifycenter' });
    const accessKey = input({ value: s3.accessKey || '', autocomplete: 'off', required: true });
    const secretKey = input({ type: 'password', autocomplete: 'new-password', placeholder: s3.hasSecret ? t('storageSecretKept') : '', required: !s3.hasSecret });
    const errEl = h('div', { class: 'err-text', hidden: true, style: 'overflow-wrap:anywhere' });
    const saveStorage = async (e) => {
      e.preventDefault();
      errEl.hidden = true;
      const btn = e.currentTarget.querySelector('[type=submit]');
      btn.disabled = true;
      const body = { endpoint: endpoint.value.trim(), region: region.value.trim(), bucket: bucket.value.trim(), prefix: prefix.value.trim(), accessKey: accessKey.value.trim() };
      if (secretKey.value) body.secretKey = secretKey.value;
      try { draw(await api('PATCH', '/v1/backup', { s3: body })); snack(t('storageConnected')); }
      catch (ex) { errEl.textContent = fieldErrors(ex); errEl.hidden = false; btn.disabled = false; }
    };
    const removeStorage = async () => {
      if (!(await confirmDialog({ title: t('storageRemove'), text: t('storageRemoveConfirm'), confirm: t('remove'), danger: true }))) return;
      patch({ s3: { bucket: '' } });
    };

    const del = async (f) => {
      if (!(await confirmDialog({ title: t('backupDelete'), text: t('backupDeleteConfirm', { t: dateTime(f.createdAt) }), confirm: t('delete'), danger: true }))) return;
      try { await api('DELETE', '/v1/backup/files/' + encodeURIComponent(f.name)); snack(t('deleted')); } catch (err) { showError(err); }
      load();
    };
    const fileRow = (f) => h('div', { class: 'list-item static' },
      h('div', { class: 'kind', style: 'background:var(--accent-soft);color:var(--accent)' }, icon('archive', 18)),
      h('div', { class: 'grow' },
        h('div', { class: 'ttl', text: dateTime(f.createdAt) }),
        h('div', { class: 'meta' }, h('span', { class: 'm', text: fileSize(f.size) }), h('span', { class: 'm', text: relTime(f.createdAt) }))),
      h('a', { class: 'icon-btn', href: '/v1/backup/files/' + encodeURIComponent(f.name), download: f.name, title: t('download'), 'aria-label': t('download') }, icon('download', 18)),
      h('button', { type: 'button', class: 'icon-btn', title: t('delete'), 'aria-label': t('delete'), onclick: () => del(f) }, icon('trash', 18)));

    const restoreCmd = 'notifycenter restore ' + (bk.items[0] ? bk.items[0].name : 'notifycenter-….tar.gz');
    clear(box);
    append(box, [
      h('div', { class: 'card' },
        h('div', { class: 'card-head' }, icon('archive', 18), h('h2', { text: t('backups') }),
          st.at && !st.ok ? warnBadge(t('backupFailedShort')) : set.enabled ? okBadge(t('backupAutoShort')) : null),
        h('div', { class: 'card-body' },
          h('div', { class: 'hint', style: 'margin-bottom:12px', text: t('backupsHint') }),
          h('div', { class: 'stack', style: 'gap:6px' }, last, remote),
          h('div', { style: 'margin-top:14px;display:flex;justify-content:flex-end' }, runBtn))),
      h('div', { class: 'card' },
        h('div', { class: 'card-head' }, icon('clock', 18), h('h2', { text: t('backupSchedule') })),
        h('div', { class: 'card-body' },
          h('div', { class: 'field' }, sw(t('backupAuto'), set.enabled, (v) => patch({ enabled: v }))),
          h('div', { class: 'row stack-sm' },
            h('div', { class: 'field', style: 'flex:2' }, h('label', { class: 'label', text: t('backupEvery') }), every),
            h('div', { class: 'field' }, h('label', { class: 'label', text: t('backupKeep') }), keep)),
          h('div', { class: 'hint', text: t('backupKeepHint') }))),
      h('form', { class: 'card', onsubmit: saveStorage },
        h('div', { class: 'card-head' }, icon('cloud', 18), h('h2', { text: t('storage') }), s3.bucket ? okBadge(t('connectedShort')) : null),
        h('div', { class: 'card-body' },
          h('div', { class: 'hint', style: 'margin-bottom:12px', text: t('storageHint') }),
          h('div', { class: 'field' }, h('label', { class: 'label', text: t('storageEndpoint') }), endpoint, h('div', { class: 'hint', text: t('storageEndpointHint') })),
          h('div', { class: 'row stack-sm' },
            h('div', { class: 'field' }, h('label', { class: 'label', text: t('storageBucket') }), bucket),
            h('div', { class: 'field' }, h('label', { class: 'label', text: t('storageRegion') }), region)),
          h('div', { class: 'field' }, h('label', { class: 'label', text: t('storagePrefix') }), prefix),
          h('div', { class: 'row stack-sm' },
            h('div', { class: 'field' }, h('label', { class: 'label', text: t('storageAccessKey') }), accessKey),
            h('div', { class: 'field' }, h('label', { class: 'label', text: t('storageSecretKey') }), secretKey)),
          errEl,
          h('div', { style: 'margin-top:14px;display:flex;gap:8px;justify-content:flex-end' },
            s3.bucket ? h('button', { type: 'button', class: 'btn danger', onclick: removeStorage }, t('remove')) : null,
            h('button', { type: 'submit', class: 'btn primary' }, t('storageSave'))))),
      h('div', { class: 'card' },
        h('div', { class: 'card-head' }, icon('database', 18), h('h2', { text: t('backupFiles') }), bk.items.length ? h('span', { class: 'badge plain', text: num(bk.items.length) }) : null),
        bk.items.length ? h('div', { class: 'list' }, bk.items.map(fileRow)) : h('div', { class: 'empty' }, h('p', { text: t('backupNone') }))),
      h('div', { class: 'card' },
        h('div', { class: 'card-head' }, icon('undo', 18), h('h2', { text: t('backupRestore') })),
        h('div', { class: 'card-body' },
          h('div', { class: 'hint', style: 'margin-bottom:10px', text: t('backupRestoreHint') }),
          h('div', { class: 'keybox' }, h('code', { style: 'white-space:normal;overflow-wrap:anywhere', text: restoreCmd }), copyBtn(restoreCmd)),
          h('div', { class: 'hint', style: 'margin-top:10px' }, t('backupFolder'), ' ', h('code', { class: 'ltr', style: 'overflow-wrap:anywhere', text: bk.dir })))),
    ]);
  };
  const load = async () => {
    try { draw(await api('GET', '/v1/backup')); }
    catch (err) { clear(box).appendChild(errorBox(err, load)); }
  };
  load();
  return box;
}

async function settingsAbout() {
  subTop(t('about'));
  const session = await api('GET', '/v1/auth/session');
  const logout = async () => {
    try { await api('POST', '/v1/auth/logout'); } catch { /* ignore */ }
    state.session = null;
    state.apps = null;
    location.hash = '#/';
    route();
  };
  return h('div', { class: 'set-page' },
    h('div', { class: 'card' },
      h('div', { class: 'card-body' },
        h('dl', { class: 'kv' }, h('dt', { text: t('version') }), h('dd', { class: 'ltr', style: 'text-align:start', text: session.version })),
        h('div', { class: 'actions-row', style: 'margin-top:14px' },
          h('a', { class: 'btn sm', href: '/docs', target: '_blank', rel: 'noopener' }, icon('external', 14), t('apiDocs')),
          h('button', { class: 'btn sm danger', onclick: logout }, icon('logout', 14, 'flip'), t('signOut'))))));
}

async function viewSettings(parts = []) {
  const page = parts[0] || '';
  const appPages = { connect: settingsConnect, push: settingsPush, email: settingsAppEmail, display: settingsDisplay, advanced: settingsAdvanced };
  const ownPages = { general: settingsGeneral, security: settingsSecurity, password: settingsSecurity, about: settingsAbout };
  const serverPages = { server: settingsServer, telegram: settingsTelegram, mail: settingsEmail, team: settingsTeam, activity: settingsActivity, backups: settingsBackups };
  if (ownPages[page]) return ownPages[page]();
  // The rest is for the owner and admins.
  if ((appPages[page] || serverPages[page]) && !isAdmin()) { go('settings'); return null; }
  if (appPages[page]) {
    const app = currentApp();
    if (!app) { go('settings'); return null; }
    return appPages[page](await api('GET', '/v1/apps/' + encodeURIComponent(app.id)));
  }
  if (serverPages[page]) return serverPages[page]();
  return settingsHome();
}

// ---------------------------------------------------------------------------

applyTheme();
route();
