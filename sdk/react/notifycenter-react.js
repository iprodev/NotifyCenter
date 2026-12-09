'use client';
/**
 * NotifyCenter for React: the browser SDK as a provider, hooks and a bell.
 * https://github.com/iprodev/NotifyCenter (MIT License)
 *
 * One file without a build step; it needs React 18 or newer.
 *
 *   <NotifyCenterProvider options={{ key: 'pk_…', server: 'https://notify.example.com', user: user.id }}>
 *     <header><NotificationBell /></header>
 *     <App />
 *   </NotifyCenterProvider>
 */
import { createContext, createElement, useCallback, useContext, useEffect, useMemo, useRef, useState, useSyncExternalStore } from 'react';

/** Version of this wrapper. */
export const VERSION = '1.10.0';

const Context = createContext(null);
const EMPTY = Object.freeze({ items: Object.freeze([]), unread: 0, loaded: false });

// Options that change on a running widget instead of starting a new one.
const LIVE = ['user', 'userHash', 'locale', 'tags', 'version'];

let pending = null; // one script tag per page

/** Loads the browser SDK from the server, unless the page already has it. */
function loadSdk(server) {
  if (typeof window === 'undefined') return Promise.reject(new Error('NotifyCenter runs in the browser'));
  if (window.NotifyCenter) return Promise.resolve(window.NotifyCenter);
  if (!server) return Promise.reject(new Error('NotifyCenter: give options.server, or load notifycenter.js yourself'));
  if (!pending) {
    pending = new Promise((resolve, reject) => {
      const s = document.createElement('script');
      s.src = server.replace(/\/+$/, '') + '/sdk/notifycenter.js';
      s.async = true;
      s.onload = () => (window.NotifyCenter ? resolve(window.NotifyCenter) : reject(new Error('NotifyCenter: ' + s.src + ' is not the browser SDK')));
      s.onerror = () => { pending = null; s.remove(); reject(new Error('NotifyCenter: could not load ' + s.src)); };
      document.head.appendChild(s);
    });
  }
  return pending;
}

/** The options that make a widget what it is, as text: when it changes, the widget starts again. */
function fingerprint(options) {
  const out = {};
  for (const k of Object.keys(options).sort()) {
    const v = options[k];
    if (LIVE.includes(k) || typeof v === 'function' || k === 'bell' || k === 'bannerContainer') continue;
    out[k] = v;
  }
  return JSON.stringify(out);
}

function useContextOrThrow() {
  const ctx = useContext(Context);
  if (!ctx) throw new Error('NotifyCenter: this needs a <NotifyCenterProvider> above it');
  return ctx;
}

/**
 * Starts NotifyCenter for the components below it and stops it when it
 * unmounts. `options` are the browser SDK's (key, server, user, userHash,
 * locale, theme, …). A new user, locale, tags or version is applied to the
 * running widget; any other change starts it again.
 *
 * @param {object} props
 * @param {object} props.options The browser SDK's options; `key` is required
 * @param {object} [props.sdk] The SDK itself, when you bundle it instead of loading it from the server
 * @param {(error: Error) => void} [props.onError]
 */
export function NotifyCenterProvider({ options, sdk, onError, children }) {
  if (!options || !options.key) throw new Error('NotifyCenter: options.key (the app\'s public key) is required');
  const [instance, setInstance] = useState(null);
  const [error, setError] = useState(null);
  const [epoch, setEpoch] = useState(0);
  const [bellSeen, setBellSeen] = useState(0);

  const latest = useRef(options);
  latest.current = options;
  const onErrorRef = useRef(onError);
  onErrorRef.current = onError;
  const bellEl = useRef(null); // the <NotificationBell> on the page, if any
  const usedBell = useRef(null); // the one the running widget was started with
  const applied = useRef({});

  const store = useMemo(() => {
    let snap = EMPTY;
    const subs = new Set();
    return {
      get: () => snap,
      set(next) { snap = next; subs.forEach((f) => f()); },
      subscribe(f) { subs.add(f); return () => subs.delete(f); },
    };
  }, []);

  const print = fingerprint(options);
  const { server, bell: optionBell, bannerContainer } = options;

  useEffect(() => {
    let dead = false;
    let inst = null;
    const bell = bellEl.current;
    usedBell.current = bell;
    const onChange = (e) => store.set({ items: e.items.slice(), unread: e.unread, loaded: true });
    const onErr = (e) => onErrorRef.current && onErrorRef.current(e);
    setError(null);
    Promise.resolve(sdk || loadSdk(server)).then((NC) => {
      if (dead) return;
      const o = latest.current;
      applied.current = { user: o.user, userHash: o.userHash, locale: o.locale, tags: JSON.stringify(o.tags || []), version: o.version };
      inst = NC.init({
        ...o,
        ...(bell ? { bell } : {}),
        // The newest callbacks, without starting again when they change.
        onAction: (action, item) => (latest.current.onAction ? latest.current.onAction(action, item) : undefined),
        onOpen: (item) => (latest.current.onOpen ? latest.current.onOpen(item) : undefined),
        onChange: (e) => { if (latest.current.onChange) latest.current.onChange(e); },
      });
      inst.on('change', onChange);
      inst.on('error', onErr);
      store.set({ items: inst.items.slice(), unread: inst.unread, loaded: Boolean(inst.client && inst.client.loaded) });
      setInstance(inst);
    }).catch((e) => {
      if (dead) return;
      setError(e);
      onErr(e);
    });
    return () => {
      dead = true;
      if (inst) {
        inst.off('change', onChange);
        inst.off('error', onErr);
        inst.destroy();
      }
      store.set(EMPTY);
      setInstance(null);
    };
  }, [sdk, server, print, optionBell, bannerContainer, epoch, store]);

  // A bell that appears or goes away later moves the widget's button.
  useEffect(() => {
    if (usedBell.current !== bellEl.current) setEpoch((n) => n + 1);
  }, [bellSeen]);

  const { user, userHash, locale, version } = options;
  const tags = JSON.stringify(options.tags || []);
  useEffect(() => {
    if (!instance) return;
    const was = applied.current;
    if (was.user !== user || was.userHash !== userHash) instance.setUser(user == null ? null : user, userHash);
    if (was.locale !== locale && locale) instance.setLocale(locale);
    if (was.tags !== tags) instance.setTags(JSON.parse(tags));
    if (was.version !== version && version) instance.setVersion(version);
    applied.current = { user, userHash, locale, tags, version };
  }, [instance, user, userHash, locale, tags, version]);

  const setBell = useCallback((el) => {
    bellEl.current = el;
    setBellSeen((n) => n + 1);
  }, []);

  const value = useMemo(() => ({ instance, error, store, setBell }), [instance, error, store, setBell]);
  return createElement(Context.Provider, { value }, children);
}

/**
 * The running widget (the browser SDK's instance), or null until it has
 * started. Use it for what the hooks do not cover: `nc.event('signup')`,
 * `nc.identify({ name })`, `nc.openTelegram()`.
 */
export function useNotifyCenter() {
  return useContextOrThrow().instance;
}

/**
 * The user's notifications, kept up to date: `items`, `unread`, `loaded`,
 * and what to do with them. For a list of your own, start the provider
 * with `ui: false`.
 */
export function useNotifications() {
  const { instance, store, error } = useContextOrThrow();
  const snap = useSyncExternalStore(store.subscribe, store.get, () => EMPTY);
  return useMemo(() => ({
    items: snap.items,
    unread: snap.unread,
    loaded: snap.loaded,
    error,
    markRead: (id) => { if (instance) instance.markRead(id); },
    markUnread: (id) => { if (instance) instance.markUnread(id); },
    markAllRead: () => (instance ? instance.markAllRead() : Promise.resolve()),
    dismiss: (id) => { if (instance) instance.dismiss(id); },
    /** Records a click, for the notification's stats. */
    click: (id) => { if (instance) instance.track(id, 'click'); },
    refresh: () => (instance ? instance.refresh() : Promise.resolve()),
    open: () => { if (instance) instance.open(); },
    close: () => { if (instance) instance.close(); },
    toggle: () => { if (instance) instance.toggle(); },
  }), [snap, instance, error]);
}

/**
 * Push notifications in this browser: `state` is null until known, then
 * 'unsupported', 'denied', 'on' or 'off'. Call `subscribe` from a click.
 */
export function usePush() {
  const instance = useNotifyCenter();
  const [state, setState] = useState(null);
  useEffect(() => {
    if (!instance) { setState(null); return undefined; }
    let dead = false;
    const read = () => instance.pushState().then((s) => { if (!dead) setState(s); }, () => {});
    read();
    instance.on('push', read);
    return () => { dead = true; instance.off('push', read); };
  }, [instance]);
  const subscribe = useCallback(async () => {
    if (!instance) return false;
    const ok = await instance.subscribePush();
    setState(await instance.pushState());
    return ok;
  }, [instance]);
  const unsubscribe = useCallback(async () => {
    if (!instance) return;
    await instance.unsubscribePush();
    setState(await instance.pushState());
  }, [instance]);
  return { state, subscribe, unsubscribe };
}

/**
 * Where the bell goes: the widget puts its button, with the unread count
 * and the inbox panel, inside this element. Without one the bell floats in
 * a corner of the page. Props go to the element (className, style, …).
 */
export function NotificationBell(props) {
  const { setBell } = useContextOrThrow();
  const ref = useCallback((el) => setBell(el), [setBell]);
  return createElement('span', { 'data-notifycenter-bell': '', ...props, ref });
}
