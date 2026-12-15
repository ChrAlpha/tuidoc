// Requests to the console and its event streams.

export async function api(method, path, body) {
  const init = {method};
  if (body !== undefined) {
    init.headers = {'Content-Type': 'application/json'};
    init.body = JSON.stringify(body);
  }
  const r = await fetch(path, init);
  if (!r.ok) throw new Error((await r.text()).trim() || r.status + ' ' + r.statusText);
  return (r.headers.get('Content-Type') || '').includes('application/json') ? r.json() : null;
}

// stream is an EventSource that reconnects with backoff after any error,
// including the server ending the stream; handlers maps event names to
// functions of the parsed data.
/**
 * @typedef {{close(): void, now(): void}} Stream
 * close ends the stream; now reconnects at once if it waits for its next attempt.
 */

/**
 * @param {string} url
 * @param {Record<string, (data: any) => void>} handlers
 * @returns {Stream}
 */
export function stream(url, handlers) {
  let es = null, timer = 0, delay = 500, closed = false;
  const open = () => {
    timer = 0;
    es = new EventSource(url);
    for (const [name, fn] of Object.entries(handlers)) {
      es.addEventListener(name, m => {
        delay = 500;
        fn(JSON.parse(m.data));
      });
    }
    es.onerror = () => {
      es.close();
      if (closed) return;
      timer = setTimeout(open, delay);
      delay = Math.min(delay * 2, 8000);
    };
  };
  open();
  return {
    close() {
      closed = true;
      clearTimeout(timer);
      es.close();
    },
    // now reconnects at once if the stream waits for its next attempt.
    now() {
      if (!timer) return;
      clearTimeout(timer);
      delay = 500;
      open();
    },
  };
}

