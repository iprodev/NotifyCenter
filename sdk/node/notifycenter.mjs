/**
 * NotifyCenter for Node.js: a client for the management API.
 * https://github.com/iprodev/NotifyCenter (MIT License)
 *
 * One file without dependencies. It runs wherever there is fetch:
 * Node.js 18+, Deno, Bun and Cloudflare Workers.
 *
 *   import { NotifyCenter } from './notifycenter.mjs';
 *   const nc = new NotifyCenter('https://notify.example.com', process.env.NOTIFYCENTER_SECRET);
 *   await nc.sendToUser('42', { title: 'Your order shipped' });
 */

/** Version of this client. */
export const VERSION = '1.10.0';

/** An error answer of the API. `status` is 0 when the server was not reached. */
export class NotifyCenterError extends Error {
  constructor(message, { status = 0, code = '', fields = [], cause } = {}) {
    super(message, cause ? { cause } : undefined);
    this.name = 'NotifyCenterError';
    /** HTTP status, or 0 for a network error or a timeout. */
    this.status = status;
    /** The API's error code, such as invalid_input or not_found; "network" or "timeout" when status is 0. */
    this.code = code;
    /** The invalid fields of a 422: [{ field, message }]. */
    this.fields = fields;
    /** Seconds the server asked to wait, on a 429 that says so. */
    this.retryAfter = 0;
  }

  /** True for a 404. */
  get notFound() { return this.status === 404; }
}

const enc = encodeURIComponent;
const RETRY_STATUS = new Set([429, 502, 503, 504]);
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

/**
 * HMAC-SHA256(signing secret, user ID) in hex: the `userHash` your site
 * gives the browser SDK when the app requires signed users.
 */
export async function userHash(signingSecret, userId) {
  const te = new TextEncoder();
  const crypto = globalThis.crypto ?? (await import('node:crypto')).webcrypto;
  const key = await crypto.subtle.importKey('raw', te.encode(String(signingSecret)), { name: 'HMAC', hash: 'SHA-256' }, false, ['sign']);
  const sig = await crypto.subtle.sign('HMAC', key, te.encode(String(userId)));
  return [...new Uint8Array(sig)].map((b) => b.toString(16).padStart(2, '0')).join('');
}

/** Saved things with the usual five calls: segments, automations, funnels. */
class Resource {
  #nc; #path;
  constructor(nc, path) { this.#nc = nc; this.#path = path; }

  /** All of the app's, as an array. */
  async list(options = {}) {
    const { app, signal, ...query } = options;
    return (await this.#nc.request('GET', this.#path, { query: { app: this.#nc._app(app), ...query }, signal })).items;
  }

  create(input, options = {}) {
    return this.#nc.request('POST', this.#path, { body: this.#nc._withApp(input, options.app), signal: options.signal });
  }

  get(id, options = {}) {
    const { signal, ...query } = options;
    return this.#nc.request('GET', `${this.#path}/${enc(id)}`, { query, signal });
  }

  update(id, changes, options = {}) {
    return this.#nc.request('PATCH', `${this.#path}/${enc(id)}`, { body: changes, signal: options.signal });
  }

  async delete(id, options = {}) {
    await this.#nc.request('DELETE', `${this.#path}/${enc(id)}`, { signal: options.signal });
  }

  /** The numbers of something that is not saved yet. */
  preview(input, options = {}) {
    const { app, signal, ...query } = options;
    return this.#nc.request('POST', `${this.#path}/preview`, { body: this.#nc._withApp(input, app), query, signal, safe: true });
  }
}

export class NotifyCenter {
  #key; #fetch;

  /**
   * @param {string} server Address of your NotifyCenter, like https://notify.example.com
   * @param {string} key An app's secret key, a scoped API key (sk_…) or the admin token
   * @param {object} [options]
   * @param {string} [options.app] The app to work in. Only needed with the admin token
   * @param {number} [options.timeout] Milliseconds for one request. Default 10000
   * @param {number} [options.retries] Extra tries after a network error or a 429, 502, 503 or 504. Default 2
   * @param {typeof fetch} [options.fetch] Another fetch, for tests or proxies
   * @param {string} [options.userAgent]
   */
  constructor(server, key, options = {}) {
    if (!server || typeof server !== 'string') throw new TypeError('NotifyCenter: the server address is required');
    if (!key || typeof key !== 'string') throw new TypeError('NotifyCenter: a key is required');
    this.server = server.replace(/\/+$/, '');
    this.#key = key;
    this.app = options.app || '';
    this.timeout = options.timeout ?? 10000;
    this.retries = Math.max(0, options.retries ?? 2);
    this.userAgent = options.userAgent || `notifycenter-node/${VERSION}`;
    this.#fetch = options.fetch || globalThis.fetch;
    if (typeof this.#fetch !== 'function') throw new TypeError('NotifyCenter: this runtime has no fetch; pass one in options.fetch');

    /** Saved groups of users. list({ count: 1 }), create, get(id, { users: 20 }), update, delete, preview({ rules }). */
    this.segments = new Resource(this, '/v1/segments');
    /** Notifications sent after something a user did. list, create, get, update, delete. */
    this.automations = new Resource(this, '/v1/automations');
    /** Steps visitors take in order. list, create, get(id, { days: 30 }), update, delete, preview({ steps }, { days }). */
    this.funnels = new Resource(this, '/v1/funnels');
  }

  /** @internal */
  _app(app) { return app || this.app || undefined; }

  /** @internal */
  _withApp(body, app) {
    const a = this._app(app);
    return a && body && body.app === undefined ? { ...body, app: a } : body;
  }

  // ---- Notifications ----

  /**
   * Creates a notification. With `idempotencyKey`, a repeated call returns
   * the first notification instead of making a second one.
   */
  publish(notification, options = {}) {
    return this.request('POST', '/v1/notifications', { body: this._withApp(notification, options.app), idempotencyKey: options.idempotencyKey, signal: options.signal });
  }

  /** Publishes to one or more of your users: `send(['42', '43'], 'Title', 'Text', { display: 'toast' })`. */
  send(users, title, body = '', extra = {}, options = {}) {
    const list = (Array.isArray(users) ? users : [users]).map(String);
    return this.publish({ ...extra, title, body, target: { ...(extra.target || {}), users: list } }, options);
  }

  /**
   * A notification for one user: their inbox and, as a push, every browser,
   * phone, chat and address they have. Put `push: false` in the notification
   * for the inbox only.
   */
  sendToUser(user, notification, options = {}) {
    return this.request('POST', `/v1/users/${enc(user)}/notifications`, {
      body: notification, query: { app: this._app(options.app) }, idempotencyKey: options.idempotencyKey, signal: options.signal,
    });
  }

  /**
   * The same notification in several apps, or in all of them with 'all'.
   * Needs the admin token. Returns one notification per app.
   */
  async broadcast(apps, notification, options = {}) {
    const body = apps === 'all' ? { ...notification, allApps: true } : { ...notification, apps: Array.isArray(apps) ? apps : [apps] };
    delete body.app;
    return (await this.request('POST', '/v1/notifications/broadcast', { body, idempotencyKey: options.idempotencyKey, signal: options.signal })).notifications;
  }

  /** A notification with its stats. */
  get(id, options = {}) {
    return this.request('GET', `/v1/notifications/${enc(id)}`, { signal: options.signal });
  }

  /** One page: `{ items, nextCursor }`. Filters: status, q, limit, cursor. */
  list(filters = {}) {
    const { app, signal, ...query } = filters;
    return this.request('GET', '/v1/notifications', { query: { app: this._app(app), ...query }, signal });
  }

  /** Every notification that matches, page after page: `for await (const n of nc.all({ status: 'active' }))`. */
  async *all(filters = {}) {
    let cursor = filters.cursor || '';
    do {
      const page = await this.list({ ...filters, cursor: cursor || undefined });
      yield* page.items;
      cursor = page.nextCursor;
    } while (cursor);
  }

  /** Changes the fields you give; the others stay. */
  update(id, changes, options = {}) {
    return this.request('PATCH', `/v1/notifications/${enc(id)}`, { body: changes, signal: options.signal });
  }

  archive(id, options = {}) {
    return this.request('POST', `/v1/notifications/${enc(id)}/archive`, { safe: true, signal: options.signal });
  }

  unarchive(id, options = {}) {
    return this.request('POST', `/v1/notifications/${enc(id)}/unarchive`, { safe: true, signal: options.signal });
  }

  async delete(id, options = {}) {
    await this.request('DELETE', `/v1/notifications/${enc(id)}`, { signal: options.signal });
  }

  /** How a client would get a notification that is not saved: options locale, variant, user. */
  preview(notification, options = {}) {
    const { app, signal, ...query } = options;
    return this.request('POST', '/v1/preview', { body: this._withApp(notification, app), query, safe: true, signal });
  }

  /** The delivery report. Filters: status, kind, user, limit, cursor. */
  deliveries(id, filters = {}) {
    const { signal, ...query } = filters;
    return this.request('GET', `/v1/notifications/${enc(id)}/deliveries`, { query, signal });
  }

  /** What the notification brought in: events of users who clicked it. */
  conversions(id, options = {}) {
    return this.request('GET', `/v1/notifications/${enc(id)}/conversions`, { signal: options.signal });
  }

  /** How each version of an A/B test did: `{ items, leader, minSeen }`. */
  variants(id, options = {}) {
    return this.request('GET', `/v1/notifications/${enc(id)}/variants`, { signal: options.signal });
  }

  /** Ends an A/B test: version `variant` (0 is A) becomes the notification for everyone. */
  pickVariant(id, variant, options = {}) {
    return this.request('POST', `/v1/notifications/${enc(id)}/variants/${enc(variant)}/pick`, { safe: true, signal: options.signal });
  }

  // ---- One user ----

  /** The user's browsers, app installs, chats and address. */
  async devices(user, options = {}) {
    return (await this.request('GET', `/v1/users/${enc(user)}/devices`, { query: { app: this._app(options.app) }, signal: options.signal })).items;
  }

  /** Removes them all, for example when the account is deleted. Returns how many. */
  async deleteDevices(user, options = {}) {
    return (await this.request('DELETE', `/v1/users/${enc(user)}/devices`, { query: { app: this._app(options.app) }, signal: options.signal })).removed;
  }

  /** What is known about the user, as it was given: `{ name: 'Sara', seats: 3, trial: true }`. */
  async properties(user, options = {}) {
    return (await this.request('GET', `/v1/users/${enc(user)}/properties`, { query: { app: this._app(options.app) }, signal: options.signal })).props;
  }

  /** Sets properties for {{placeholders}} and segments. Others stay; null removes one. Returns them all. */
  async setProperties(user, props, options = {}) {
    return (await this.request('PUT', `/v1/users/${enc(user)}/properties`, { body: props, query: { app: this._app(options.app) }, signal: options.signal })).props;
  }

  /** `{ user, email, subscribed }`; the address comes back with most of it hidden. */
  email(user, options = {}) {
    return this.request('GET', `/v1/users/${enc(user)}/email`, { query: { app: this._app(options.app) }, signal: options.signal });
  }

  /** Sets the address notifications are emailed to. Options: locale, tags, resubscribe. */
  setEmail(user, email, options = {}) {
    const { app, signal, ...more } = options;
    return this.request('PUT', `/v1/users/${enc(user)}/email`, { body: { email, ...more }, query: { app: this._app(app) }, signal });
  }

  /** Removes the address. Returns how many were removed. */
  async deleteEmail(user, options = {}) {
    return (await this.request('DELETE', `/v1/users/${enc(user)}/email`, { query: { app: this._app(options.app) }, signal: options.signal })).removed;
  }

  /** Removes the user's page views, events and properties. Returns how many rows. */
  async deleteAnalytics(user, options = {}) {
    return (await this.request('DELETE', `/v1/users/${enc(user)}/analytics`, { query: { app: this._app(options.app) }, signal: options.signal })).removed;
  }

  // ---- Statistics ----

  /**
   * An event from your server, such as a confirmed payment:
   * `track('42', 'purchase', { plan: 'pro' }, 29)`. Or several at once:
   * `track('42', [{ name: 'signup' }, { name: 'purchase', value: 29 }])`.
   */
  track(user, nameOrEvents, props, value, options = {}) {
    const body = { user: String(user) };
    if (Array.isArray(nameOrEvents)) {
      body.events = nameOrEvents;
      options = props || {};
    } else {
      body.name = nameOrEvents;
      if (props && Object.keys(props).length) body.props = props;
      if (value !== undefined && value !== null) body.value = value;
    }
    return this.request('POST', '/v1/track', { body: this._withApp(body, options.app), signal: options.signal });
  }

  /** The statistics report. Options: days, or from and to (YYYY-MM-DD), and limit. */
  analytics(options = {}) {
    const { app, signal, ...query } = options;
    return this.request('GET', '/v1/analytics', { query: { app: this._app(app), ...query }, signal });
  }

  /**
   * An event in total and per value of one of its properties:
   * `eventBreakdown('practice', { by: 'lang', where: { collection: 'b_colours' }, days: 30 })`.
   * `match: 'prefix'` counts every event whose name starts with the one given.
   */
  eventBreakdown(event, options = {}) {
    const { app, signal, where, ...query } = options;
    const w = Object.entries(where || {}).map(([k, v]) => `${k}:${v}`);
    return this.request('GET', `/v1/analytics/events/${enc(event)}`, { query: { app: this._app(app), ...query, where: w }, signal });
  }

  /** The properties an event was sent with, the most used first. */
  async eventProps(event, options = {}) {
    const { app, signal, ...query } = options;
    return (await this.request('GET', `/v1/analytics/events/${enc(event)}/props`, { query: { app: this._app(app), ...query }, signal })).props;
  }

  /** Weekly cohorts: of the users first seen in a week, how many came back in each week after. */
  retention(options = {}) {
    const { app, signal, ...query } = options;
    return this.request('GET', '/v1/analytics/retention', { query: { app: this._app(app), ...query }, signal });
  }

  /**
   * A CSV file as text. `what` is days, notifications, or a list of the
   * report: page, entry, source, medium, campaign, device, browser, os,
   * country, event, conversion. With what 'event', `{ event: 'practice',
   * by: 'lang', where: { level: 2 } }` gives one event per day or per value.
   */
  exportCsv(what = 'days', options = {}) {
    const { app, signal, where, ...query } = options;
    const w = Object.entries(where || {}).map(([k, v]) => `${k}:${v}`);
    return this.request('GET', '/v1/export', { query: { app: this._app(app), what, ...query, where: w }, signal, text: true });
  }

  // ---- Any other call ----

  /**
   * Calls the API directly, for anything this client has no method for:
   * `nc.request('GET', '/v1/apps')`.
   *
   * @param {string} method
   * @param {string} path Starting with /v1/
   * @param {object} [options]
   * @param {object} [options.query] Query values; arrays repeat the name; undefined, null and '' are left out
   * @param {unknown} [options.body] Sent as JSON
   * @param {string} [options.idempotencyKey]
   * @param {AbortSignal} [options.signal]
   * @param {boolean} [options.safe] Whether it may be sent again after a failure. Default: everything but a POST without an idempotency key
   * @param {boolean} [options.text] Return the answer as text instead of parsed JSON
   */
  async request(method, path, options = {}) {
    const { query, body, idempotencyKey, signal, text } = options;
    let url = this.server + path;
    if (query) {
      const qs = new URLSearchParams();
      for (const [k, v] of Object.entries(query)) {
        for (const x of Array.isArray(v) ? v : [v]) if (x !== undefined && x !== null && x !== '') qs.append(k, String(x));
      }
      const s = qs.toString();
      if (s) url += (url.includes('?') ? '&' : '?') + s;
    }
    const headers = { Authorization: `Bearer ${this.#key}`, Accept: text ? '*/*' : 'application/json', 'User-Agent': this.userAgent };
    let payload;
    if (body !== undefined && body !== null) {
      payload = JSON.stringify(body);
      headers['Content-Type'] = 'application/json';
    }
    if (idempotencyKey) headers['Idempotency-Key'] = idempotencyKey;
    const safe = options.safe ?? (method !== 'POST' || Boolean(idempotencyKey));

    for (let attempt = 0; ; attempt++) {
      let retry = false;
      let wait = 250 * 2 ** attempt;
      let error;
      try {
        return await this.#once(method, url, headers, payload, signal, text);
      } catch (e) {
        error = e;
        if (e instanceof NotifyCenterError) {
          retry = e.status === 0 ? e.code !== 'aborted' : RETRY_STATUS.has(e.status);
          if (e.status === 429) wait = Math.max(wait, Math.min(e.retryAfter || 1, 30) * 1000);
        }
      }
      if (!retry || !safe || attempt >= this.retries || signal?.aborted) throw error;
      await sleep(wait);
    }
  }

  async #once(method, url, headers, payload, signal, text) {
    const ctl = new AbortController();
    let timedOut = false;
    const timer = setTimeout(() => { timedOut = true; ctl.abort(); }, this.timeout);
    const onAbort = () => ctl.abort();
    if (signal?.aborted) ctl.abort();
    else signal?.addEventListener('abort', onAbort, { once: true });
    let res;
    let raw;
    try {
      res = await this.#fetch(url, { method, headers, body: payload, signal: ctl.signal, redirect: 'manual' });
      raw = await res.text();
    } catch (cause) {
      if (timedOut) throw new NotifyCenterError(`No answer within ${this.timeout} ms`, { code: 'timeout', cause });
      if (signal?.aborted) throw new NotifyCenterError('The request was cancelled', { code: 'aborted', cause });
      throw new NotifyCenterError(cause?.cause?.message || cause?.message || 'The server was not reached', { code: 'network', cause });
    } finally {
      clearTimeout(timer);
      signal?.removeEventListener('abort', onAbort);
    }
    if (res.status >= 300 && res.status < 400) {
      // Following it would drop the key or turn a POST into a GET.
      const to = res.headers.get('Location') || 'another address';
      throw new NotifyCenterError(`The server redirects to ${to}; use the address it redirects to`, { status: res.status, code: 'redirect' });
    }
    if (res.status >= 300) {
      let err = {};
      try { err = JSON.parse(raw).error || {}; } catch { /* not JSON */ }
      const e = new NotifyCenterError(err.message || res.statusText || `HTTP ${res.status}`, { status: res.status, code: err.code || '', fields: err.fields || [] });
      const after = Number(res.headers.get('Retry-After'));
      if (after > 0) e.retryAfter = after;
      throw e;
    }
    if (text) return raw;
    if (!raw) return null;
    try { return JSON.parse(raw); } catch (cause) {
      throw new NotifyCenterError('The server sent an answer that is not JSON', { status: res.status, code: 'bad_answer', cause });
    }
  }
}

export default NotifyCenter;
