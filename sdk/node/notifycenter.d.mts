// Type definitions for the NotifyCenter client for Node.js.
// https://github.com/iprodev/NotifyCenter (MIT License)

export const VERSION: string;

export type Display = 'inbox' | 'toast' | 'banner' | 'modal';
export type Level = 'info' | 'success' | 'warning' | 'error';
export type Status = 'draft' | 'scheduled' | 'active' | 'expired' | 'archived';

export interface Action {
  id?: string;
  label: string;
  /** https://…, /path, mailto:, tel: or an app deep link. */
  url?: string;
}

export interface Translation {
  title?: string;
  body?: string;
  /** Button labels, in the order of `actions`. */
  actions?: string[];
}

/** Display settings of a toast, banner or modal. */
export interface Appearance {
  position?: string;
  size?: 'small' | 'medium' | 'large' | '';
  /** Seconds it stays; 0 until closed. */
  duration?: number | null;
  /** Seconds to wait before it shows. */
  delay?: number | null;
}

export interface Target {
  /** Your user IDs, up to 10,000. */
  users?: string[];
  /** A segment's ID, instead of users. */
  segment?: string;
  platforms?: string[];
  locales?: string[];
  tags?: string[];
  /** "any" (the default): one of tags is enough; "all": every one is needed. */
  tagsMatch?: 'any' | 'all';
  minVersion?: string;
  maxVersion?: string;
  /** Read-only: how many users the segment had when it was sent. */
  segmentUsers?: number;
}

/** Another version of a notification in an A/B test. */
export interface Variant {
  title?: string;
  body?: string;
  url?: string;
  imageUrl?: string;
  translations?: Record<string, Translation>;
}

/** What you send to create a notification. */
export interface NotificationInput {
  /** App ID. Only with the admin token; the client's `app` option fills it in. */
  app?: string;
  display?: Display;
  level?: Level;
  title: string;
  body?: string;
  format?: 'text' | 'markdown';
  translations?: Record<string, Translation>;
  imageUrl?: string;
  /** Opened when the notification is clicked. */
  url?: string;
  actions?: Action[];
  /** Your own JSON, passed to clients as is. */
  data?: Record<string, unknown>;
  /** 0–100; higher shows first. */
  priority?: number;
  dismissible?: boolean;
  /** Also list it in the inbox. */
  inbox?: boolean;
  appearance?: Appearance;
  target?: Target;
  /** ISO 8601 time; now when left out. */
  startsAt?: string;
  endsAt?: string | null;
  /** Seconds after the start at which it ends. */
  ttl?: number;
  draft?: boolean;
  /** Also send it as a push notification. */
  push?: boolean;
  /** The push ignores the app's quiet hours and daily cap. */
  urgent?: boolean;
  /** Up to three other versions: an A/B test. */
  variants?: Variant[];
}

export interface Stats {
  seen: number;
  read: number;
  clicked: number;
  dismissed: number;
  pushSent: number;
  pushFailed: number;
  pushOpened: number;
}

/** A notification as the server returns it. */
export interface Notification extends Omit<NotificationInput, 'ttl'> {
  id: string;
  app: string;
  status: Status;
  /** The automation that sent it, if one did. */
  automation?: string;
  pushedAt?: string | null;
  archivedAt?: string | null;
  createdAt: string;
  updatedAt: string;
  stats?: Stats;
}

export interface Page<T> {
  items: T[];
  /** Empty on the last page. */
  nextCursor: string;
}

export interface FieldError {
  field: string;
  message: string;
}

export class NotifyCenterError extends Error {
  /** HTTP status, or 0 for a network error, a timeout or a cancelled request. */
  status: number;
  /** The API's code, such as invalid_input; network, timeout or aborted when status is 0. */
  code: string;
  /** The invalid fields of a 422. */
  fields: FieldError[];
  /** Seconds the server asked to wait, on a 429 that says so. */
  retryAfter: number;
  readonly notFound: boolean;
}

export interface ClientOptions {
  /** The app to work in. Only needed with the admin token. */
  app?: string;
  /** Milliseconds for one request. Default 10000. */
  timeout?: number;
  /** Extra tries after a network error or a 429, 502, 503 or 504. Default 2. */
  retries?: number;
  fetch?: typeof fetch;
  userAgent?: string;
}

export interface CallOptions {
  /** Another app than the client's, with the admin token. */
  app?: string;
  signal?: AbortSignal;
}

export interface PublishOptions extends CallOptions {
  /** A repeated call with the same key returns the first notification. */
  idempotencyKey?: string;
}

export interface ListFilters extends CallOptions {
  status?: 'all' | Status;
  /** Search in title and body, or an exact ID. */
  q?: string;
  /** 1–100, default 30. */
  limit?: number;
  cursor?: string;
}

export interface DeliveryCounts {
  total: number;
  delivered: number;
  failed: number;
  pending: number;
  opened: number;
}

export interface Delivery {
  id: number;
  kind: string;
  user: string;
  owner: boolean;
  label: string;
  platform: string;
  status: 'pending' | 'delivered' | 'failed';
  attempts: number;
  error: string;
  createdAt: string;
  deliveredAt: string | null;
  openedAt: string | null;
}

export interface DeliveryReport extends Page<Delivery> {
  notification: string;
  push: boolean;
  pushedAt: string | null;
  summary: DeliveryCounts;
  byKind: Record<string, DeliveryCounts>;
  pruned?: boolean;
}

export interface DeliveryFilters {
  status?: 'pending' | 'delivered' | 'failed' | 'opened';
  kind?: string;
  user?: string;
  limit?: number;
  cursor?: string;
  signal?: AbortSignal;
}

export interface EventCount {
  name: string;
  count: number;
  amount: number;
}

export interface Conversions {
  enabled: boolean;
  attributionHours: number;
  clicked: number;
  conversions: number;
  amount: number;
  /** Conversions per user who clicked. */
  rate: number;
  events: EventCount[];
}

export interface VariantResult {
  /** 0 is A. */
  variant: number;
  name: string;
  title: string;
  stats: { seen: number; read: number; clicked: number; dismissed: number };
  clickRate: number;
  conversions: number;
  amount: number;
  conversionRate: number;
  events: EventCount[];
}

export interface VariantReport {
  items: VariantResult[];
  /** The version that does best, or null while it is too early or a tie. */
  leader: number | null;
  minSeen: number;
}

export interface Device {
  id: string;
  app: string;
  /** webpush, fcm, telegram, webhook or email. */
  kind: string;
  user: string;
  owner: boolean;
  platform: string;
  locale: string;
  version: string;
  tags: string[];
  label: string;
  createdAt: string;
  updatedAt: string;
  lastSuccessAt: string | null;
  failures: number;
  lastError: string;
}

export type PropValue = string | number | boolean | null;

/** Property values an event must have. Compared as text: "2" matches 2. */
export type EventProps = Record<string, string | number | boolean>;

export interface UserEmail {
  user: string;
  /** With most of it hidden; empty when there is none. */
  email: string;
  subscribed: boolean;
  /** Why nothing changed, such as "unsubscribed". */
  reason?: string;
}

export interface TrackEvent {
  name: string;
  props?: Record<string, string | number | boolean>;
  /** An amount, such as revenue. */
  value?: number;
}

export interface Tracked {
  accepted: number;
  /** The notification the events were credited to, or "". */
  notification: string;
}

export interface Period {
  /** So many days ending today. */
  days?: number;
  /** YYYY-MM-DD, with `to`. */
  from?: string;
  to?: string;
}

export interface Condition {
  type: 'active' | 'inactive' | 'new' | 'visited' | 'notVisited' | 'did' | 'didNot' | 'prop';
  days?: number;
  path?: string;
  /** For paths and event names. */
  match?: 'exact' | 'prefix';
  event?: string;
  /** For did and didNot: only events with these values. */
  props?: EventProps;
  min?: number;
  key?: string;
  op?: 'is' | 'isNot' | 'contains' | 'gt' | 'lt' | 'exists' | 'notExists';
  value?: string;
}

export interface Rules {
  match: 'all' | 'any';
  conditions: Condition[];
}

export interface SegmentInput {
  app?: string;
  name: string;
  rules: Rules;
}

export interface Segment extends SegmentInput {
  id: string;
  app: string;
  /** How many users it has now, when asked for. */
  users?: number;
  createdAt: string;
  updatedAt: string;
}

export type Trigger =
  | { type: 'event'; event: string; match?: 'exact' | 'prefix'; props?: EventProps }
  | { type: 'pageview'; path: string; match?: 'exact' | 'prefix' }
  | { type: 'inactive'; days: number };

/** What an automation sends: a notification without app, target, times or draft. */
export type AutomationNotification = Omit<NotificationInput, 'app' | 'target' | 'startsAt' | 'endsAt' | 'draft' | 'variants'>;

export interface AutomationInput {
  app?: string;
  name: string;
  trigger: Trigger;
  /** Wait this long first, up to 30 days. */
  delayMinutes?: number;
  /** An event that cancels the send when the user does it meanwhile. */
  unless?: string;
  /** prefix: any event whose name starts with unless. */
  unlessMatch?: 'exact' | 'prefix';
  /** Only events with these values cancel. */
  unlessProps?: EventProps;
  cooldownDays?: number;
  enabled?: boolean;
  notification: AutomationNotification;
  /** Follow-ups, up to 5. */
  steps?: { delayMinutes: number; notification: AutomationNotification }[];
}

export interface Automation extends AutomationInput {
  id: string;
  app: string;
  sent: number;
  pending: number;
  lastSentAt: string | null;
  createdAt: string;
  updatedAt: string;
}

export type FunnelStep = { type: 'page'; path: string; match?: 'exact' | 'prefix' } | { type: 'event'; event: string; match?: 'exact' | 'prefix'; props?: EventProps };

export interface FunnelInput {
  app?: string;
  name?: string;
  /** Two to six. */
  steps: FunnelStep[];
}

export interface Funnel {
  id: string;
  app: string;
  name: string;
  steps: FunnelStep[];
  createdAt: string;
  updatedAt: string;
}

export interface FunnelReport extends Funnel {
  /** visitors[i] took steps 1 to i+1 in order. */
  result: { from: string; to: string; visitors: number[]; truncated?: boolean };
  keptDays: number;
}

export interface PropRow {
  /** null for the events without the property. */
  value: string | null;
  hits: number;
  visitors: number;
  amount: number;
  /** hits on each of the breakdown's days. */
  daily: number[];
}

export interface EventBreakdown {
  app: string;
  event: string;
  match?: 'prefix';
  by?: string;
  where?: Record<string, string>;
  from: string;
  to: string;
  days: string[];
  total: PropRow;
  /** With by: the most common values first. */
  rows: PropRow[];
  /** Values left out of rows. */
  more: number;
  keptDays: number;
}

export interface EventPropKey {
  key: string;
  events: number;
  /** -1 for more than 1,000. */
  values: number;
  top: string[];
}

export interface Retention {
  /** returned[0] is the first week (everyone), returned[1] the week after, and so on. */
  weeks: { start: string; users: number; returned: number[] }[];
  keptDays: number;
}

interface Resource<T, In, Got = T, Listing = CallOptions, Getting = { signal?: AbortSignal }> {
  list(options?: Listing): Promise<T[]>;
  create(input: In, options?: CallOptions): Promise<T>;
  get(id: string, options?: Getting): Promise<Got>;
  update(id: string, changes: Partial<In>, options?: { signal?: AbortSignal }): Promise<T>;
  delete(id: string, options?: { signal?: AbortSignal }): Promise<void>;
}

/** HMAC-SHA256(signing secret, user ID) in hex, for the browser SDK's `userHash`. */
export function userHash(signingSecret: string, userId: string | number): Promise<string>;

export class NotifyCenter {
  /**
   * @param server Address of your NotifyCenter, like https://notify.example.com
   * @param key An app's secret key, a scoped API key (sk_…) or the admin token
   */
  constructor(server: string, key: string, options?: ClientOptions);
  readonly server: string;
  app: string;
  timeout: number;
  retries: number;

  publish(notification: NotificationInput, options?: PublishOptions): Promise<Notification>;
  send(users: string | number | (string | number)[], title: string, body?: string, extra?: Partial<NotificationInput>, options?: PublishOptions): Promise<Notification>;
  /** The user's inbox and, as a push, all of their devices. `push: false` for the inbox only. */
  sendToUser(user: string | number, notification: NotificationInput, options?: PublishOptions): Promise<Notification>;
  /** Needs the admin token. */
  broadcast(apps: string[] | string | 'all', notification: NotificationInput, options?: { idempotencyKey?: string; signal?: AbortSignal }): Promise<Notification[]>;
  get(id: string, options?: { signal?: AbortSignal }): Promise<Notification>;
  list(filters?: ListFilters): Promise<Page<Notification>>;
  all(filters?: ListFilters): AsyncGenerator<Notification, void, undefined>;
  update(id: string, changes: Partial<NotificationInput>, options?: { signal?: AbortSignal }): Promise<Notification>;
  archive(id: string, options?: { signal?: AbortSignal }): Promise<Notification>;
  unarchive(id: string, options?: { signal?: AbortSignal }): Promise<Notification>;
  delete(id: string, options?: { signal?: AbortSignal }): Promise<void>;
  /** The inbox item a client would get. */
  preview(notification: NotificationInput, options?: CallOptions & { locale?: string; variant?: number; user?: string }): Promise<Record<string, unknown>>;
  deliveries(id: string, filters?: DeliveryFilters): Promise<DeliveryReport>;
  conversions(id: string, options?: { signal?: AbortSignal }): Promise<Conversions>;
  variants(id: string, options?: { signal?: AbortSignal }): Promise<VariantReport>;
  /** Ends an A/B test with one version; 0 keeps A. */
  pickVariant(id: string, variant: number, options?: { signal?: AbortSignal }): Promise<Notification>;

  devices(user: string | number, options?: CallOptions): Promise<Device[]>;
  deleteDevices(user: string | number, options?: CallOptions): Promise<number>;
  /** As they were given: text, numbers and booleans. */
  properties(user: string | number, options?: CallOptions): Promise<Record<string, string | number | boolean>>;
  setProperties(user: string | number, props: Record<string, PropValue>, options?: CallOptions): Promise<Record<string, string | number | boolean>>;
  email(user: string | number, options?: CallOptions): Promise<UserEmail>;
  setEmail(user: string | number, email: string, options?: CallOptions & { locale?: string; tags?: string[]; resubscribe?: boolean }): Promise<UserEmail>;
  deleteEmail(user: string | number, options?: CallOptions): Promise<number>;
  deleteAnalytics(user: string | number, options?: CallOptions): Promise<number>;

  track(user: string | number, name: string, props?: TrackEvent['props'] | null, value?: number | null, options?: CallOptions): Promise<Tracked>;
  track(user: string | number, events: TrackEvent[], options?: CallOptions): Promise<Tracked>;
  analytics(options?: CallOptions & Period & { limit?: number }): Promise<Record<string, any>>;
  retention(options?: CallOptions & { weeks?: number }): Promise<Retention>;
  /** An event in total and per value of a property: `eventBreakdown('practice', { by: 'lang' })`. */
  eventBreakdown(event: string, options?: CallOptions & Period & { by?: string; where?: EventProps; match?: 'exact' | 'prefix'; limit?: number }): Promise<EventBreakdown>;
  /** The properties an event was sent with. */
  eventProps(event: string, options?: CallOptions & Period): Promise<EventPropKey[]>;
  /** `what`: days, notifications, page, entry, source, medium, campaign, device, browser, os, country, event or conversion. */
  exportCsv(what?: string, options?: CallOptions & Period & { event?: string; by?: string; where?: EventProps }): Promise<string>;

  readonly segments: Resource<Segment, SegmentInput, { segment: Segment; users: string[] }, CallOptions & { count?: 1 }, { users?: number; signal?: AbortSignal }> & {
    preview(input: { app?: string; rules: Rules }, options?: CallOptions): Promise<{ users: number; sample: string[] }>;
  };
  readonly automations: Resource<Automation, AutomationInput>;
  readonly funnels: Resource<Funnel, FunnelInput, FunnelReport, CallOptions, Period & { signal?: AbortSignal }> & {
    preview(input: FunnelInput, options?: CallOptions & Period): Promise<FunnelReport>;
  };

  /** Any other call of the API: `nc.request('GET', '/v1/apps')`. */
  request<T = any>(method: string, path: string, options?: {
    query?: Record<string, string | number | boolean | undefined | null | (string | number)[]>;
    body?: unknown;
    idempotencyKey?: string;
    signal?: AbortSignal;
    /** Whether it may be sent again after a failure. */
    safe?: boolean;
    /** Return the answer as text. */
    text?: boolean;
  }): Promise<T>;
}

export default NotifyCenter;
