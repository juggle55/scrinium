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
});

test("requests", async () => {
  assert.deepEqual(await sent(() => api.setVisibility({ page: "p", visible: true })), {
    path: "/api/v1/visibility", method: "POST", body: '{"page":"p","visible":true}', result: undefined,
  });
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
  // @ts-expect-error: another answer
  void api.status().then((s): number => s.version);
}
