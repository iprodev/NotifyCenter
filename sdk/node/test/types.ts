// Checked with the TypeScript compiler in CI, not run: the client's types as a user sees them.
import NotifyCenter, { NotifyCenterError, userHash, type Notification, type Segment } from '../notifycenter.mjs';

async function main() {
  const nc = new NotifyCenter('https://notify.example.com', 'sk_x', { app: 'shop', timeout: 5000, retries: 1 });
  const n: Notification = await nc.publish({ title: 'Hi', display: 'toast', level: 'success', variants: [{ title: 'B' }], urgent: true }, { idempotencyKey: 'k' });
  await nc.send([1, '2'], 'T', 'B', { display: 'banner' });
  await nc.sendToUser(42, { title: 'x', push: false });
  const all: Notification[] = [];
  for await (const x of nc.all({ status: 'active' })) all.push(x);
  const props: Record<string, string | number | boolean> = await nc.setProperties(42, { plan: 'pro', trial: null });
  const hash: string = await userHash('s', 42);
  await nc.track(42, 'purchase', { plan: 'pro' }, 29);
  await nc.track(42, [{ name: 'signup' }], { app: 'x' });
  const segs: Segment[] = await nc.segments.list({ count: 1 });
  const s = await nc.segments.get('id', { users: 5 });
  const users: string[] = s.users;
  const f = await nc.funnels.get('id', { days: 7 });
  const v: number[] = f.result.visitors;
  const p = await nc.funnels.preview({ steps: [{ type: 'page', path: '/' }, { type: 'event', event: 'buy' }] }, { days: 7 });
  const rep = await nc.variants(n.id);
  const leader: number | null = rep.leader;
  await nc.automations.create({ name: 'a', trigger: { type: 'inactive', days: 14 }, notification: { title: 'Back?' } });
  const csv: string = await nc.exportCsv('days', { days: 30 });
  const bd = await nc.eventBreakdown('practice', { by: 'lang', where: { level: 2 }, days: 7 });
  const firstValue: string | null = bd.rows[0].value;
  const keys = await nc.eventProps('practice');
  const seats: string | number | boolean = (await nc.properties(42)).seats;
  await nc.segments.create({ name: 's', rules: { match: 'all', conditions: [{ type: 'did', event: 'practice', match: 'prefix', props: { lang: 'fa' }, days: 7 }] } });
  await nc.funnels.preview({ steps: [{ type: 'event', event: 'practice', props: { lang: 'fa' } }, { type: 'event', event: 'buy' }] });
  await nc.automations.create({ name: 'a', trigger: { type: 'event', event: 'practice', props: { lang: 'fa' } }, unlessProps: { lang: 'fa' }, notification: { title: 'x' } });
  const apps = await nc.request<{ items: { id: string }[] }>('GET', '/v1/apps');
  try { await nc.get('x'); } catch (e) { if (e instanceof NotifyCenterError && e.notFound) console.log(e.code, e.fields, e.status); }
  // @ts-expect-error title is required
  await nc.publish({ body: 'x' });
  // @ts-expect-error not a display type
  await nc.publish({ title: 'x', display: 'popup' });
  return [all, props, hash, segs, users, v, p, leader, csv, apps, firstValue, keys, seats];
}
main();
