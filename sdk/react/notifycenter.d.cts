// Type definitions for the NotifyCenter browser SDK.
// https://github.com/iprodev/NotifyCenter — MIT License
//
// Use with the script tag (window.NotifyCenter) or a bundler:
//   /// <reference path="./notifycenter.d.ts" />

declare namespace NotifyCenter {
  type Level = 'info' | 'success' | 'warning' | 'error';
  type Display = 'inbox' | 'toast' | 'banner' | 'modal';
  type EventType = 'seen' | 'read' | 'click' | 'dismiss' | 'unread';
  type PushState = 'unsupported' | 'denied' | 'on' | 'off';

  interface Action {
    id?: string;
    label: string;
    /** https://…, /path or an app deep link. */
    url?: string;
  }

  interface ItemState {
    seen: boolean;
    read: boolean;
    clicked: boolean;
    dismissed: boolean;
  }

  type ToastPosition = 'top-start' | 'top-center' | 'top-end' | 'bottom-start' | 'bottom-center' | 'bottom-end';

  /** Display settings of a toast, banner or modal, set in the admin panel or the API. */
  interface Appearance {
    /** Toasts: a ToastPosition. Banners: top or bottom. Modals: center, top or bottom. */
    position?: ToastPosition | 'top' | 'bottom' | 'center';
    size?: 'small' | 'medium' | 'large';
    /** Seconds before it closes by itself; 0 keeps it until closed. */
    duration?: number;
    /** Seconds to wait before showing it. */
    delay?: number;
  }

  /** A notification as the user sees it, already translated. */
  interface Item {
    id: string;
    display: Display;
    level: Level;
    title: string;
    /** Plain text of the body. */
    text: string;
    /** Safe HTML of the body. */
    html: string;
    /** Opened when the notification itself is clicked. */
    url?: string;
    imageUrl?: string;
    actions: Action[];
    data: Record<string, unknown>;
    priority: number;
    dismissible: boolean;
    inbox: boolean;
    /** The notification's display settings over the app's defaults; absent when none are set. */
    appearance?: Appearance;
    locale: string;
    dir: 'ltr' | 'rtl';
    createdAt: string;
    endsAt?: string;
    state: ItemState;
  }

  interface ChangeEvent {
    items: Item[];
    unread: number;
    initial?: boolean;
  }

  interface PushConfig {
    webPush: { enabled: boolean; publicKey: string };
    fcm: { enabled: boolean };
    telegram: { enabled: boolean; bot: string };
  }

  interface TelegramLink {
    /** https://t.me/<bot>?start=<code>, valid for a few minutes. */
    url: string;
    bot: string;
    expiresAt: string;
  }

  interface ClientOptions {
    /** The app's public key (pk_…). */
    key: string;
    /** Server URL. Defaults to where notifycenter.js was loaded from. */
    server?: string;
    /** Your user's ID. An anonymous device ID (anon-…) is used when omitted. */
    user?: string;
    /** HMAC-SHA256(signing secret, user) in hex, made on your server. Needed when the app requires signed users. */
    userHash?: string;
    /** e.g. "fa", "ckb", "sv". Defaults to <html lang> or the browser language. */
    locale?: string;
    /** Defaults to "web". */
    platform?: string;
    /** Your app version, for version targeting. */
    version?: string;
    /** false never sends site statistics. By default they follow the app's setting in the admin panel. */
    analytics?: boolean;
    /** Count signed-out visitors by their device ID instead of a daily hash. Only with their consent. */
    trackAnonymous?: boolean;
    /** false ignores Do Not Track and Global Privacy Control. Default true. */
    respectDNT?: boolean;
    /** Count #/routes of hash-routed single-page apps as pages. */
    hashRoutes?: boolean;
    /** Tags for tag targeting, e.g. ["pro"]. */
    tags?: string[];
    /** false polls only, without the live stream. */
    realtime?: boolean;
    /** Path of your service worker that imports /sdk/push-sw.js. Turns on Web Push. */
    serviceWorker?: string;
  }

  interface InitOptions extends ClientOptions {
    /** false for data only: no bell and no popups. */
    ui?: boolean;
    /** true: floating bell; a selector or element: the bell goes inside it; false: no bell. */
    bell?: boolean | string | Element;
    bellPosition?: 'bottom-end' | 'bottom-start' | 'top-end' | 'top-start';
    /** Where toasts go unless a notification says otherwise. */
    toastPosition?: ToastPosition;
    /** Milliseconds a toast stays unless a notification says otherwise; 0 keeps it until closed. Default 6000. */
    toastDuration?: number;
    /** Where banners go. Default: an overlay at the top of the page. */
    bannerContainer?: string | Element;
    banners?: boolean;
    toasts?: boolean;
    modals?: boolean;
    theme?: 'auto' | 'light' | 'dark';
    /** CSS colour for buttons and highlights. */
    accent?: string;
    /** CSS font-family. Default: the page's font. */
    font?: string;
    zIndex?: number;
    /** Language of the widget's own labels. Defaults to locale. */
    uiLocale?: string;
    /** Overrides of the widget's labels. */
    strings?: Partial<Record<'title' | 'markAll' | 'empty' | 'dismiss' | 'close' | 'open' | 'unread' | 'markRead' | 'markUnread' | 'pushOn' | 'telegram', string>>;
    /** false hides the "Turn on notifications" button in the panel. */
    pushButton?: boolean;
    /** true shows a "Get them on Telegram" button when the server has a bot. */
    telegram?: boolean;
    /** Called when a button is clicked. Return false to stop navigation. */
    onAction?: (action: Action, item: Item) => boolean | void;
    /** Called when a notification with a link is clicked. Return false to stop navigation. */
    onOpen?: (item: Item) => boolean | void;
    onChange?: (e: ChangeEvent) => void;
  }

  interface Events {
    change: ChangeEvent;
    notification: Item;
    action: { action: Action; item: Item };
    click: { item: Item };
    push: { state: 'on' | 'off' };
    open: undefined;
    close: undefined;
    error: Error & { status?: number; code?: string };
  }

  class Client {
    constructor(options: ClientOptions);
    readonly server: string;
    readonly key: string;
    readonly user: string;
    readonly items: Item[];
    readonly unread: number;
    readonly loaded: boolean;
    on<K extends keyof Events>(event: K, fn: (data: Events[K]) => void): this;
    off<K extends keyof Events>(event: K, fn: (data: Events[K]) => void): this;
    start(): this;
    stop(): void;
    refresh(): Promise<void>;
    find(id: string): Item | null;
    track(id: string, type: EventType): void;
    markRead(id: string): void;
    markUnread(id: string): void;
    markSeen(id: string): void;
    dismiss(id: string): void;
    markAllRead(): Promise<unknown>;
    /** Site statistics: record an event with props and a value. */
    event(name: string, props?: Record<string, string | number | boolean>, value?: number): void;
    /** Site statistics: record a page view by hand. */
    pageview(url?: string): void;
    setUser(user: string | null, userHash?: string): void;
    /** Tells the server about the user (name, plan…), for {{placeholders}} and segments. null removes a property. */
    identify(props: Record<string, string | number | boolean | null>): Promise<Record<string, string | number | boolean>>;
    setLocale(locale: string): void;
    setTags(tags: string[]): void;
    setVersion(version: string): void;
    pushConfig(): Promise<PushConfig>;
    pushState(): Promise<PushState>;
    /** Call from a click. Resolves to false when the user did not allow notifications. */
    subscribePush(): Promise<boolean>;
    unsubscribePush(): Promise<void>;
    telegramLink(): Promise<TelegramLink>;
    /** Call from a click. */
    openTelegram(): Promise<TelegramLink>;
  }

  interface Instance {
    readonly client: Client;
    readonly items: Item[];
    readonly unread: number;
    on<K extends keyof Events>(event: K, fn: (data: Events[K]) => void): Instance;
    off<K extends keyof Events>(event: K, fn: (data: Events[K]) => void): Instance;
    refresh(): Promise<void>;
    markRead(id: string): void;
    markUnread(id: string): void;
    dismiss(id: string): void;
    markAllRead(): Promise<unknown>;
    track(id: string, type: EventType): void;
    /** Site statistics: record an event such as "signup" or "purchase", with props and a value (revenue). */
    event(name: string, props?: Record<string, string | number | boolean>, value?: number): Instance;
    /** Site statistics: record a page view by hand. Page views are recorded on their own, including in single-page apps. */
    pageview(url?: string): Instance;
    setUser(user: string | null, userHash?: string): void;
    /** Tells the server about the user (name, plan…), for {{placeholders}} and segments. null removes a property. */
    identify(props: Record<string, string | number | boolean | null>): Promise<Record<string, string | number | boolean>>;
    setLocale(locale: string): void;
    setTags(tags: string[]): void;
    setVersion(version: string): void;
    pushConfig(): Promise<PushConfig>;
    pushState(): Promise<PushState>;
    subscribePush(): Promise<boolean>;
    unsubscribePush(): Promise<void>;
    telegramLink(): Promise<TelegramLink>;
    openTelegram(): Promise<TelegramLink>;
    /** Opens, closes or toggles the inbox panel. */
    open(): void;
    close(): void;
    toggle(): void;
    destroy(): void;
  }

  interface PreviewOptions {
    theme?: 'auto' | 'light' | 'dark';
    locale?: string;
    accent?: string;
    strings?: InitOptions['strings'];
  }

  function init(options: InitOptions): Instance;
  /** Renders one notification without a server. Returns a function that removes it. */
  function preview(container: Element, item: Partial<Item>, options?: PreviewOptions): () => void;
  const version: string;
}

declare global {
  interface Window {
    NotifyCenter: typeof NotifyCenter;
  }
}

export = NotifyCenter;
export as namespace NotifyCenter;
