import test from "node:test";
import assert from "node:assert/strict";
import { api, ApiError, request, withQuery } from "./api.ts";

/** Runs what calls the server, and returns what it sent. */
async function sent(run: () => Promise<unknown>, answer = new Response(null, { status: 204 })) {
  const requests: { path: string; init: RequestInit }[] = [];
  const original = globalThis.fetch;
  globalThis.fetch = (path, init = {}) => {
    requests.push({ path: String(path), init });
    return Promise.resolve(answer);
  };
  try {
    const result = await run();
    assert.equal(requests.length, 1);
    return { path: requests[0].path, method: requests[0].init.method, body: requests[0].init.body, result };
  } finally {
    globalThis.fetch = original;
  }
}

test("what is left out is not in the address", () => {
  assert.equal(withQuery("/x", {}), "/x");
  assert.equal(withQuery("/x", { a: undefined, b: false }), "/x");
  assert.equal(withQuery("/x", { a: "", b: true, c: 0, d: "a b&c+d" }), "/x?a=&b=1&c=0&d=a+b%26c%2Bd");
});

test("addresses", () => {
  assert.equal(api.eventsUrl(), "/api/v1/events");
  assert.equal(api.eventsUrl({ page: "p" }), "/api/v1/events?page=p");
  assert.equal(api.getLocaleUrl("a/b?c"), "/locales/a%2Fb%3Fc");
  assert.equal(api.getPartUrl(7, "1.2/x"), "/api/v1/messages/7/parts/1.2%2Fx");
  assert.equal(api.getSourceUrl(7), "/api/v1/messages/7/source");
  assert.equal(api.getSourceUrl(7, { download: true }), "/api/v1/messages/7/source?download=1");
});

test("requests", async () => {
  assert.deepEqual(await sent(() => api.setVisibility({ page: "p", visible: true })), {
    path: "/api/v1/visibility", method: "POST", body: '{"page":"p","visible":true}', result: undefined,
  });
  // The path, the body, and then the rest of the address.
  assert.deepEqual(await sent(() => api.undoDeleteEvent({ undo: "u" }, { timeZone: "Europe/Berlin" })), {
    path: "/api/v1/calendar/events/undo?timeZone=Europe%2FBerlin", method: "POST", body: '{"undo":"u"}', result: undefined,
  });
  assert.deepEqual(await sent(() => api.updateSender(1, 2, { name: "Bob" })), {
    path: "/api/v1/accounts/1/senders/2", method: "PATCH", body: '{"name":"Bob"}', result: undefined,
  });
  assert.equal((await sent(() => api.listMessages({ mailbox: 3, before: "", grouped: true }))).path, "/api/v1/messages?mailbox=3&before=&grouped=1");
  const { method, body, result } = await sent(() => api.listLocales(), Response.json([{ code: "en", name: "English" }]));
  assert.deepEqual({ method, body, result }, { method: "GET", body: undefined, result: [{ code: "en", name: "English" }] });
});

test("errors", async () => {
  const refused = Response.json({ error: [{ text: "Wait" }], retryAfterSeconds: 3 }, { status: 429 });
  const err = await sent(() => request("GET", "/x").catch((err: unknown) => err), refused).then(({ result }) => result);
  assert.ok(err instanceof ApiError);
  const { status, message, retryAfterSeconds, refusal } = err as ApiError;
  assert.deepEqual({ status, message, retryAfterSeconds, refusal }, { status: 429, message: "Wait", retryAfterSeconds: 3, refusal: undefined });
});

/** Only for the compiler, which refuses what does not fit. */
export function wrongInput() {
  // @ts-expect-error: a field is missing
  void api.setVisibility({ page: "p" });
  // @ts-expect-error: a wrong type
  void api.setVisibility({ page: 1, visible: true });
  // @ts-expect-error: there is no such field
  void api.setVisibility({ page: "p", visible: true, more: 1 });
  // @ts-expect-error: no body at all
  void api.setVisibility();
  // @ts-expect-error: a parameter that the route does not have
  api.eventsUrl({ pages: "p" });
  // @ts-expect-error: a wrong type in the path
  api.getLocaleUrl(1);
  // @ts-expect-error: no id
  void api.getDraft();
  // @ts-expect-error: the id of an import is a text
  void api.stopImport(1);
  // @ts-expect-error: the folder is missing
  void api.listMessages({ before: "" });
  // @ts-expect-error: a change can leave out fields, but not have others
  void api.updatePreferences({ undoSecond: 5 });
  // @ts-expect-error: nothing says where the user is
  void api.getEvent(1, { key: "" });
  // @ts-expect-error: only searches can be stopped
  void api.getDraft(1, new AbortController().signal);
  // @ts-expect-error: another answer
  void api.status().then((s): number => s.version);
}
