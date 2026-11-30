// One connection for the whole app, and many topics on top of it.
//
// PocketBase opens a stream over `EventSource` and hangs the subscriptions it
// is sent on it: a screen that wants to hear about something does not need its
// own connection, it needs to say which topic. With one per screen we would
// have two reconnection handlers, two "I missed what happened meanwhile"
// windows, and the browser counting connections against the same origin.
//
// Two things this client does that are easy to forget:
//
//   · The subscription is sent with the TOKEN, and the `EventSource` is
//     anonymous. The stream is worthless until the `clientId` is sent back by
//     POST — and that id changes on every reconnection, so the send hangs off
//     the connect message, not off start-up.
//   · A subscription starts NOW. What happened while you were disconnected
//     does not travel through the stream, so every (re)connection tells all
//     interested parties to re-read.
//
// The rules are still the server's: PocketBase filters each event by its
// collection's read rule, so opening a stream opens no door.
import { api } from './api';

type Watcher = (data: unknown) => void;

class Live {
  private stream: EventSource | null = null;
  /** topics that ALREADY have their listener on this stream. Without this,
   *  each `sync` would add another and an event would be delivered two, three,
   *  four times. */
  private attached = new Set<string>();
  /** topic → who listens to it */
  private watchers = new Map<string, Set<Watcher>>();
  private clientId = '';

  /** Listens to a topic — a collection, or `collection/id`. Returns its unsubscribe. */
  watch(topic: string, fn: Watcher): () => void {
    const set = this.watchers.get(topic) ?? new Set<Watcher>();
    set.add(fn);
    this.watchers.set(topic, set);
    this.open();
    this.sync();
    return () => {
      set.delete(fn);
      if (!set.size) this.watchers.delete(topic);
      this.sync();
      // The connection closes when nobody is left listening: an open stream
      // without topics is a connection the server keeps for nothing.
      if (!this.watchers.size) this.close();
    };
  }

  close() {
    this.stream?.close();
    this.stream = null;
    this.clientId = '';
    this.attached.clear();
    this.sent = '';
  }

  private open() {
    if (this.stream) return;
    const es = new EventSource('/api/realtime');
    this.stream = es;

    es.addEventListener('PB_CONNECT', (e) => {
      const { clientId } = JSON.parse((e as MessageEvent).data ?? '{}');
      if (!clientId) return;
      this.clientId = clientId;
      this.sync(true);
    });

    // A single listener per topic, added when the topic appears. The SDK sends
    // the topic's name as the event's name.
    for (const topic of this.watchers.keys()) this.listen(es, topic);
  }

  private listen(es: EventSource, topic: string) {
    if (this.attached.has(topic)) return;
    this.attached.add(topic);
    es.addEventListener(topic, (e) => {
      let data: unknown = null;
      try {
        data = JSON.parse((e as MessageEvent).data ?? 'null');
      } catch {
        data = null;
      }
      for (const fn of this.watchers.get(topic) ?? []) fn(data);
    });
  }

  /** Sends the server the list of topics. Resending it REPLACES it, which is
   *  PocketBase's contract: it is sent whole or not at all. */
  private sent = '';
  private sync(reconnected = false) {
    if (!this.stream || !this.clientId) return;
    const topics = [...this.watchers.keys()].sort();
    const key = topics.join('|');
    if (key === this.sent && !reconnected) return;
    this.sent = key;
    for (const topic of topics) this.listen(this.stream, topic);
    api
      .subscribe(this.clientId, topics)
      // Every (re)connection invites a re-read: the subscription starts now, and
      // what happened while we were away does not arrive this way.
      .then(() => {
        if (reconnected) {
          for (const set of this.watchers.values()) for (const fn of set) fn(null);
        }
      })
      .catch(() => {});
  }
}

export const live = new Live();
