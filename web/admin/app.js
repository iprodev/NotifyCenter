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
  send: '<path d="M14.54 21.69a.5.5 0 0 0 .94-.03l6.5-19a.5.5 0 0 0-.64-.64l-19 6.5a.5.5 0 0 0-.03.94l7.93 3.18a2 2 0 0 1 1.11 1.11z"/><path d="m21.85 2.15-10.94 10.93"/>',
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

function chart(days) {
  const W = 560, H = 170, padB = 22, padT = 8;
  const max = Math.max(1, ...days.map((d) => d.seen));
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
    const hs = ((H - padB - padT) * d.seen) / max;
    const hc = ((H - padB - padT) * d.clicked) / max;
    const g = add('g', {});
    const bar = (cls, hh) => {
      const r = document.createElementNS(ns, 'rect');
      Object.entries({ x: x + bw * 0.18, y: H - padB - hh, width: bw * 0.64, height: Math.max(hh, d.seen ? 2 : 0), rx: 4, class: cls }).forEach(([k, v]) => r.setAttribute(k, v));
      g.appendChild(r);
    };
    bar('bar-seen', hs);
    bar('bar-click', hc);
    const title = document.createElementNS(ns, 'title');
    title.textContent = `${d.day}: ${t('seen')} ${d.seen}, ${t('clicked')} ${d.clicked}`;
    g.appendChild(title);
    if (i % 2 === 0 || days.length <= 7) {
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
    imageUrl: n.imageUrl, actions: (n.actions || []).map((a) => ({ ...a })),
    data: JSON.stringify(n.data || {}, null, 2), priority: n.priority, dismissible: n.dismissible, inbox: n.inbox,
    startMode: duplicate || new Date(n.startsAt) <= new Date() ? (duplicate ? 'now' : 'keep') : 'later',
    startsAt: toLocalInput(n.startsAt), keepStartsAt: n.startsAt,
    endMode: n.endsAt && !duplicate ? 'custom' : 'never', endsAt: duplicate ? '' : toLocalInput(n.endsAt),
    audience: n.target.users.length ? 'users' : 'all', users: n.target.users.join('\n'),
    platforms: [...n.target.platforms], locales: n.target.locales.join(', '), tags: n.target.tags.join(', '),
    minVersion: n.target.minVersion, maxVersion: n.target.maxVersion, draft: n.draft,
  };
}

function blankForm(app) {
  return {
    app: app || '', display: 'inbox', level: 'info', title: '', body: '', format: 'text', translations: {},
    imageUrl: '', actions: [], data: '{}', priority: 0, dismissible: true, inbox: null,
    startMode: 'now', startsAt: '', endMode: 'never', endsAt: '', audience: 'all', users: '',
    platforms: [], locales: '', tags: '', minVersion: '', maxVersion: '', draft: false,
  };
}

const splitList = (s) => String(s || '').split(/[\s,،]+/).map((x) => x.trim()).filter(Boolean);

function buildPayload(f, { forPreview } = {}) {
  let data = {};
  try { data = JSON.parse(f.data || '{}'); } catch { data = forPreview ? {} : undefined; }
  const p = {
    app: f.app || undefined,
    display: f.display, level: f.level, title: f.title, body: f.body, format: f.format,
    translations: {}, imageUrl: f.imageUrl,
    actions: f.actions.filter((a) => a.label.trim()).map((a) => ({ id: a.id || undefined, label: a.label, url: a.url || undefined })),
    data, priority: Number(f.priority) || 0, dismissible: f.dismissible,
  };
  if (f.display !== 'inbox' && f.inbox != null) p.inbox = f.inbox;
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
    platforms: f.platforms, locales: splitList(f.locales), tags: splitList(f.tags),
    minVersion: f.minVersion.trim(), maxVersion: f.maxVersion.trim(),
  };
  p.draft = !!f.draft;
  return p;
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
    f = blankForm(query.get('app') || (apps.length === 1 ? apps[0].id : store.get('nc-admin-last-app', '')));
    if (!apps.some((a) => a.id === f.app)) f.app = apps.length === 1 ? apps[0].id : '';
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
    const appSel = h('select', { class: 'select', id: 'f-app', disabled: !!editId, onchange: (e) => { f.app = e.target.value; store.set('nc-admin-last-app', f.app); changed(); } },
      h('option', { value: '', text: t('chooseApp'), disabled: true, selected: !f.app }),
      apps.map((a) => h('option', { value: a.id, text: `${a.name} (${a.id})`, selected: a.id === f.app })));
    const types = h('div', { class: 'types' }, ['inbox', 'toast', 'banner', 'modal'].map((d) => h('button', {
      type: 'button', class: 'type' + (f.display === d ? ' on' : ''), 'aria-pressed': f.display === d ? 'true' : 'false',
      onclick: () => { f.display = d; f.inbox = null; render(); changed(); },
    }, h('span', { class: 'ic' }, icon(DISPLAY_ICON[d], 18)), h('b', { text: t(d) }), h('small', { text: t(d + 'Desc') }))));
    const levels = h('div', { class: 'chips' }, ['info', 'success', 'warning', 'error'].map((l) => h('button', {
      type: 'button', class: 'chip' + (f.level === l ? ' on' : ''), onclick: () => { f.level = l; render(); changed(); },
    }, h('span', { class: 'dot', style: `background:var(--${l})` }), t(l))));
    formEl.appendChild(h('div', { class: 'card pad' },
      field(t('app'), markInvalid(appSel, 'app'), { error: err('app'), id: 'f-app' }),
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
        h('div', { style: 'margin-top:14px' }, field(t('image'), markInvalid(bind(f, 'imageUrl', { type: 'url', inputmode: 'url', dir: 'ltr', placeholder: 'https://…', autocapitalize: 'off' }), 'imageUrl'), { optional: true, error: err('imageUrl') })))));

    // Behaviour.
    const sw = (label, checked, onchange, disabled) => h('label', { class: 'switch' }, h('span', { text: label }),
      h('input', { type: 'checkbox', role: 'switch', checked, disabled, onchange: (e) => { onchange(e.target.checked); changed(); } }));
    const inboxDefault = f.display === 'inbox' || f.display === 'toast';
    formEl.appendChild(h('div', { class: 'card' },
      h('div', { class: 'card-head' }, h('h2', { text: t('behavior') })),
      h('div', { class: 'card-body' },
        sw(t('dismissible'), f.dismissible, (v) => { f.dismissible = v; }),
        sw(t('showInInbox'), f.display === 'inbox' ? true : (f.inbox ?? inboxDefault), (v) => { f.inbox = v; }, f.display === 'inbox'),
        h('div', { style: 'margin-top:10px' }, field(t('priority'), markInvalid(bind(f, 'priority', { type: 'number', min: 0, max: 100, step: 1, inputmode: 'numeric', style: 'max-width:140px' }), 'priority'), { hint: t('priorityHint'), error: err('priority') })))));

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
    const audSeg = h('div', { class: 'seg' }, [['all', t('everyone')], ['users', t('specificUsers')]].map(([k, label]) =>
      h('button', { type: 'button', class: f.audience === k ? 'on' : '', onclick: () => { f.audience = k; render(); } }, label)));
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
    if (!f.app) { errors = { app: t('chooseApp') }; render(); window.scrollTo(0, 0); return; }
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
    translations: n.translations, imageUrl: n.imageUrl, actions: n.actions, data: n.data,
    priority: n.priority, dismissible: n.dismissible, inbox: n.inbox,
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
      h('div', { class: 'card pad' },
        h('dl', { class: 'kv' },
          h('dt', { text: t('id') }), h('dd', null, h('code', { class: 'ltr', text: n.id }), ' ', copyBtn(n.id)),
          h('dt', { text: t('created') }), h('dd', { text: dateTime(n.createdAt) }),
          h('dt', { text: t('starts') }), h('dd', { text: dateTime(n.startsAt) }),
          h('dt', { text: t('ends') }), h('dd', { text: n.endsAt ? dateTime(n.endsAt) : t('never') }),
          h('dt', { text: t('audience') }), h('dd', { text: tg.users.length ? t('usersCount', { n: num(tg.users.length) }) : t('allUsers') }),
          h('dt', { text: t('filters') }), h('dd', { dir: 'auto', text: targetBits.filter((b, i) => !(i === 0 && tg.users.length)).join(' · ') || t('noFilters') }),
          h('dt', { text: t('priority') }), h('dd', { text: num(n.priority) }),
          Object.keys(n.translations).length ? [h('dt', { text: t('translations') }), h('dd', { dir: 'ltr', style: 'text-align:start', text: Object.keys(n.translations).join(', ') })] : null))),
    h('div', { class: 'preview-col' }, preview.node));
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
  let touched = false;
  const slug = (s) => s.toLowerCase().normalize('NFKD').replace(/[^a-z0-9]+/g, '-').replace(/^-+|-+$/g, '').slice(0, 40);
  name.addEventListener('input', () => { if (!touched) id.value = slug(name.value); });
  id.addEventListener('input', () => { touched = true; });
  const created = await dialog((close) => ({
    title: t('newApp'),
    body: h('div', null,
      h('div', { class: 'field' }, h('label', { class: 'label', text: t('appNameLabel') }), name),
      h('div', { class: 'field' }, h('label', { class: 'label', text: t('appId') }), id, h('div', { class: 'hint', text: t('appIdHint') })),
      errEl),
    actions: [{ label: t('cancel') }, { label: t('create'), cls: 'primary', submit: true }],
    onSubmit: async (c) => {
      try {
        const app = await api('POST', '/v1/apps', { id: id.value.trim(), name: name.value.trim() || id.value.trim(), allowedOrigins: [] });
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
  return {
    snippetWeb: `<script src="${origin}/sdk/notifycenter.js"></script>
<script>
  NotifyCenter.init({
    key: '${app.publicKey}',
    user: 'USER_ID',   // your signed-in user's ID (optional)
    locale: 'fa',      // optional, defaults to <html lang>
  });
</script>`,
    snippetCurl: `curl -X POST ${origin}/v1/notifications \\
  -H "Authorization: Bearer $NOTIFYCENTER_SECRET" \\
  -H "Content-Type: application/json" \\
  -d '{"display": "toast", "title": "Hello", "body": "It works!"}'`,
    snippetPhp: `<?php
$ch = curl_init('${origin}/v1/notifications');
curl_setopt_array($ch, [
    CURLOPT_POST => true,
    CURLOPT_RETURNTRANSFER => true,
    CURLOPT_HTTPHEADER => [
        'Authorization: Bearer ' . getenv('NOTIFYCENTER_SECRET'),
        'Content-Type: application/json',
        'Idempotency-Key: order-' . $orderId,
    ],
    CURLOPT_POSTFIELDS => json_encode([
        'display' => 'inbox',
        'title'   => 'New order',
        'body'    => "Order #$orderId was placed",
        'target'  => ['users' => [(string) $userId]],
    ]),
]);
$notification = json_decode(curl_exec($ch), true);`,
    snippetFlutter: `final res = await http.get(
  Uri.parse('${origin}/v1/inbox?user=$userId&platform=android&locale=fa&version=1.2.0'),
  headers: {'X-App-Key': '${app.publicKey}'},
);
final inbox = jsonDecode(res.body); // {items: [...], unread: 3}`,
  };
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
      settingsErr.textContent = ex.fields && ex.fields.length ? ex.fields.map((f) => f.message).join(' ') : ex.message;
      settingsErr.hidden = false;
    }
  };

  const snip = snippets(app);
  let activeSnip = 'snippetWeb';
  const codeEl = h('pre', { class: 'code' });
  const snipTabs = h('div', { class: 'tabs', style: 'margin-bottom:10px' });
  const drawSnip = () => {
    codeEl.textContent = snip[activeSnip];
    clear(snipTabs);
    Object.keys(snip).forEach((k) => snipTabs.appendChild(h('button', { type: 'button', class: 'chip' + (k === activeSnip ? ' on' : ''), onclick: () => { activeSnip = k; drawSnip(); } }, t(k))));
  };
  drawSnip();
  const codeCopy = h('button', { type: 'button', class: 'btn sm copy', onclick: () => copyText(snip[activeSnip]) }, icon('copy', 14), t('copy'));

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
      h('div', { class: 'card' },
        h('div', { class: 'card-head' }, icon('code', 18), h('h2', { text: t('integration') })),
        h('div', { class: 'card-body' }, snipTabs, h('div', { class: 'code-wrap' }, codeEl, codeCopy)))),
    h('div', { class: 'stack' },
      h('form', { class: 'card', onsubmit: saveSettings },
        h('div', { class: 'card-head' }, icon('settings', 18), h('h2', { text: t('settings') })),
        h('div', { class: 'card-body' },
          h('div', { class: 'field' }, h('label', { class: 'label', text: t('appNameLabel') }), nameInput),
          h('div', { class: 'field' }, h('label', { class: 'label' }, icon('globe', 15), t('allowedOrigins')), origins, h('div', { class: 'hint', text: t('allowedOriginsHint') })),
          settingsErr,
          h('div', { style: 'margin-top:14px;display:flex;justify-content:flex-end' }, h('button', { class: 'btn primary', type: 'submit' }, t('save'))))),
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
    pwForm,
    h('div', { class: 'card' },
      h('div', { class: 'card-head' }, icon('info', 18), h('h2', { text: t('about') })),
      h('div', { class: 'card-body' },
        h('dl', { class: 'kv' }, h('dt', { text: t('version') }), h('dd', { class: 'ltr', style: 'text-align:start', text: session.version })),
        h('div', { class: 'actions-row', style: 'margin-top:14px' },
          h('a', { class: 'btn sm', href: 'https://github.com/iprodev/NotifyCenter#readme', target: '_blank', rel: 'noopener' }, icon('external', 14), t('apiDocs')),
          h('button', { class: 'btn sm danger', onclick: logout }, icon('logout', 14, 'flip'), t('signOut'))))));
}

// ---------------------------------------------------------------------------

applyTheme();
route();
