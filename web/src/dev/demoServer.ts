// Answers the requests of the page in the page itself. The made-up API is written for the server of Vite, so
// this gives it requests and answers that look like those of Node.

import type { FakeApi } from "./fakeApi.ts";

type Answer = { status: number; headers: Record<string, string>; body: Uint8Array<ArrayBuffer> | string | undefined };
type Call = {
  api: FakeApi;
  method: string;
  url: string;
  headers?: Headers;
  body?: BodyInit | null;
  /** What comes before the end, as in a stream of events. */
  onPart?: (text: string) => void;
  onLost?: () => void;
};

const isOurs = ({ origin, pathname }: URL) => origin === window.location.origin && /^\/(api|locales)\//.test(pathname);

/** Calls the made-up API. The function in the result ends the connection from this side. */
function call({ api, method, url, headers, body, onPart, onLost }: Call, onEnd: (answer: Answer) => void): () => void {
  const closing: (() => void)[] = [];
  void (async () => {
    // It writes forms as a browser sends them, and knows their type.
    const sent = new Response(body ?? null);
    const bytes = new Uint8Array(await sent.arrayBuffer());
    const all = new Headers(headers);
    const type = sent.headers.get("Content-Type");
    if (type && !all.has("Content-Type")) {
      all.set("Content-Type", type);
    }
    const answer: Answer = { status: 200, headers: {}, body: undefined };
    const req = {
      method, url, headers: Object.fromEntries(all),
      on(event: "data" | "end", listener: (part: { toString(): string }) => void) {
        if (event === "end") {
          queueMicrotask(() => listener(""));
        } else if (bytes.length > 0) {
          listener(bytes);
        }
      },
    };
    const res = {
      setHeader: (name: string, value: string) => void (answer.headers[name] = value),
      writeHead(status: number, more: Record<string, string> = {}) {
        answer.status = status;
        Object.assign(answer.headers, more);
        return res;
      },
      write: (text: string) => onPart?.(text),
      destroy: () => onLost?.(),
      end: (text?: string) => onEnd({ ...answer, body: text as Answer["body"] }), // it can be bytes, too
      on: (_: "close", listener: () => void) => void closing.push(listener),
    };
    if (!api.handle(req, res)) {
      onEnd({ status: 404, headers: {}, body: undefined });
    }
  })();
  return () => closing.forEach((end) => end());
}

export function answerInPage(api: FakeApi) {
  const load = window.fetch.bind(window);

  window.fetch = async (input, init) => {
    const request = input instanceof Request ? input : undefined;
    const url = new URL(request?.url ?? String(input), window.location.href);
    if (!isOurs(url)) {
      return load(input, init);
    }
    const signal = init?.signal ?? request?.signal;
    signal?.throwIfAborted();
    const answer = await new Promise<Answer>((resolve, reject) => {
      signal?.addEventListener("abort", () => reject(signal.reason as Error), { once: true });
      const body = init?.body ?? (request?.body ? request.blob() : undefined);
      void Promise.resolve(body).then((body) =>
        call({
          api, method: init?.method ?? request?.method ?? "GET", url: url.pathname + url.search, headers: new Headers(init?.headers ?? request?.headers), body,
          onLost: () => reject(new TypeError("no server")),
        }, resolve),
      );
    });
    if (answer.status === 302) {
      return load(answer.headers.Location);
    }
    // These may have no body, not even an empty one.
    return new Response([204, 304].includes(answer.status) ? null : answer.body, { status: answer.status, headers: answer.headers });
  };

  /** What the page needs of the real one: only the stream of changes uses it. */
  class Events extends EventTarget {
    static readonly CONNECTING = 0;
    static readonly OPEN = 1;
    static readonly CLOSED = 2;
    readyState = Events.CONNECTING;
    onopen: (() => void) | null = null;
    onerror: (() => void) | null = null;
    readonly #hangUp: () => void;

    constructor(url: string) {
      super();
      this.#hangUp = call(
        {
          api, method: "GET", url,
          onPart: (text) => queueMicrotask(() => this.#hear(text)),
          onLost: () => this.#lost(),
        },
        () => this.#lost(),
      );
    }

    #hear(text: string) {
      if (this.readyState === Events.CLOSED) {
        return;
      }
      if (this.readyState === Events.CONNECTING) {
        this.readyState = Events.OPEN;
        this.onopen?.();
      }
      const line = (name: string) => new RegExp(`^${name}: (.*)$`, "m").exec(text)?.[1] ?? "";
      this.dispatchEvent(new MessageEvent(line("event"), { data: line("data"), lastEventId: line("id") }));
    }

    #lost() {
      if (this.readyState !== Events.CLOSED) {
        this.readyState = Events.CLOSED;
        this.onerror?.();
      }
    }

    close() {
      this.readyState = Events.CLOSED;
      this.#hangUp();
    }
  }
  window.EventSource = Events as unknown as typeof EventSource;

  /** The same for sending files, see sendFile in api.ts. */
  class Sending {
    upload: { onprogress: ((e: { lengthComputable: boolean; loaded: number; total: number }) => void) | null } = { onprogress: null };
    onload: (() => void) | null = null;
    onerror: (() => void) | null = null;
    onabort: (() => void) | null = null;
    status = 0;
    responseText = "";
    #method = "GET";
    #url = "";
    readonly #stop = new AbortController();

    open(method: string, url: string) {
      this.#method = method;
      this.#url = url;
    }
    send(body: FormData) {
      void fetch(this.#url, { method: this.#method, body, signal: this.#stop.signal }).then(
        async (res) => {
          this.status = res.status;
          this.responseText = await res.text();
          this.upload.onprogress?.({ lengthComputable: true, loaded: 1, total: 1 });
          this.onload?.();
        },
        () => (this.#stop.signal.aborted ? this.onabort?.() : this.onerror?.()),
      );
    }
    abort() {
      this.#stop.abort();
    }
  }
  window.XMLHttpRequest = Sending as unknown as typeof XMLHttpRequest;
}
