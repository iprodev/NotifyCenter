// Checked with the TypeScript compiler in CI, not run: the wrapper's types as a user sees them.
import * as React from 'react';
import { NotifyCenterProvider, NotificationBell, useNotifications, useNotifyCenter, usePush, type Item } from '../notifycenter-react.js';

function Inbox() {
  const { items, unread, loaded, markRead, markAllRead, dismiss, click, open } = useNotifications();
  const nc = useNotifyCenter();
  const push = usePush();
  const first: Item | undefined = items[0];
  if (!loaded) return <p>…</p>;
  return (
    <div>
      <button onClick={open}>{unread}</button>
      <button onClick={() => void markAllRead()}>all</button>
      {push.state === 'off' ? <button onClick={() => void push.subscribe()}>push</button> : null}
      <button onClick={() => nc?.event('signup', { plan: 'pro' }, 29)}>event</button>
      {items.map((n) => (
        <article key={n.id} dir={n.dir} onClick={() => { markRead(n.id); click(n.id); }}>
          <h3>{n.title}</h3>
          <div dangerouslySetInnerHTML={{ __html: n.html }} />
          <button onClick={() => dismiss(n.id)}>x</button>
        </article>
      ))}
      {first ? first.state.read : null}
    </div>
  );
}

export function App({ userId, hash }: { userId: string; hash: string }) {
  return (
    <NotifyCenterProvider
      options={{ key: 'pk_x', server: 'https://notify.example.com', user: userId, userHash: hash, locale: 'fa', theme: 'auto', onOpen: (item) => item.url !== '/x' }}
      onError={(e) => console.error(e.message)}
    >
      <NotificationBell className="bell" style={{ marginInlineStart: 'auto' }} />
      <Inbox />
    </NotifyCenterProvider>
  );
}

// @ts-expect-error options are required
export const bad1 = <NotifyCenterProvider />;
// @ts-expect-error not an option of the SDK
export const bad2 = <NotifyCenterProvider options={{ key: 'pk_x', colour: 'red' }} />;
