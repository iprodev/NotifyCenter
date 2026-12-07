# NotifyCenter for React

The [NotifyCenter](https://github.com/iprodev/NotifyCenter) browser widget for React apps: a provider that starts and stops it with your app, hooks for the user's notifications and for push, and a place for the bell.

One file without a build step, with TypeScript types. It needs React 18 or newer, and works with Next.js (it is a client component), Vite, Remix and the rest.

## Install

Copy these into your project:

- [`notifycenter-react.js`](notifycenter-react.js)
- for TypeScript, [`notifycenter-react.d.ts`](notifycenter-react.d.ts) and [`notifycenter.d.cts`](notifycenter.d.cts) next to it

The widget itself is loaded from your NotifyCenter server when the provider mounts, so it always matches the server's version.

## Use

```jsx
import { NotifyCenterProvider, NotificationBell } from './notifycenter-react.js';

export default function App({ user }) {
  return (
    <NotifyCenterProvider options={{ key: 'pk_…', server: 'https://notify.example.com', user: user?.id, userHash: user?.notifyHash }}>
      <header>
        <Logo />
        <NotificationBell />   {/* the bell, with the unread count and the inbox panel */}
      </header>
      <Routes />
    </NotifyCenterProvider>
  );
}
```

That is all the widget needs: the bell with the inbox, toasts, banners and modals, live.

`options` are the [browser SDK's options](../../README.md#show-notifications-on-a-website): `key` (the app's public key) and `server`, then `user`, `userHash`, `locale`, `theme`, `accent`, `serviceWorker` and so on. When `user`, `userHash`, `locale`, `tags` or `version` change, the running widget is told; any other change starts it again. Callbacks (`onOpen`, `onAction`, `onChange`) may be new functions on every render.

Without a `<NotificationBell />` the bell floats in a corner of the page (`bellPosition`); `bell: false` hides it.

### Your own list

`useNotifications()` gives the user's notifications and keeps them up to date. Start the provider with `ui: false` when you draw everything yourself.

```jsx
import { useNotifications } from './notifycenter-react.js';

function Inbox() {
  const { items, unread, loaded, markRead, markAllRead, dismiss, click } = useNotifications();
  if (!loaded) return <Spinner />;
  return (
    <section>
      <h2>Notifications ({unread}) <button onClick={markAllRead}>Mark all as read</button></h2>
      {items.map((n) => (
        <article key={n.id} dir={n.dir} className={n.state.read ? 'read' : 'new'} onClick={() => { markRead(n.id); click(n.id); }}>
          <h3>{n.title}</h3>
          <div dangerouslySetInnerHTML={{ __html: n.html }} />   {/* made safe by the server */}
          {n.dismissible && <button onClick={() => dismiss(n.id)}>×</button>}
        </article>
      ))}
    </section>
  );
}
```

It also returns `markUnread`, `refresh`, `error` (when the widget could not be loaded) and `open`, `close`, `toggle` for the widget's own panel.

### Push

```jsx
import { usePush } from './notifycenter-react.js';

function PushButton() {
  const { state, subscribe, unsubscribe } = usePush();   // null, 'unsupported', 'denied', 'on' or 'off'
  if (state === 'off') return <button onClick={subscribe}>Turn on notifications</button>;
  if (state === 'on') return <button onClick={unsubscribe}>Turn off</button>;
  return null;
}
```

Push needs the `serviceWorker` option, as described for the [browser SDK](../../README.md#show-notifications-on-a-website).

### Everything else

`useNotifyCenter()` returns the running widget (or `null` until it has started), for what the hooks do not cover:

```jsx
const nc = useNotifyCenter();
nc?.event('purchase', { plan: 'pro' }, 29);   // site statistics
nc?.identify({ name: 'Sara', plan: 'pro' });  // for {{name}} and segments
```

### Bundling the widget

To ship the widget in your own bundle instead of loading it from the server, copy `notifycenter.js` from your server (`/sdk/notifycenter.js`) and pass it in: `import NotifyCenter from './notifycenter.js'` and `<NotifyCenterProvider sdk={NotifyCenter} options={…}>`.

## Tests

```bash
npm install
npm test          # the wrapper in jsdom, with a stand-in for the widget
npm run types     # the type definitions, with the TypeScript compiler
```
