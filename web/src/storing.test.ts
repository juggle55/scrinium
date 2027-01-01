import assert from "node:assert/strict";
import test, { mock } from "node:test";
import { createStoring, type Shelf } from "./storing.ts";

type Text = { text: string };

/** A server that can be gone, and a clock that stands still. */
function setUp() {
  mock.timers.enable({ apis: ["setTimeout"] });
  const server = {
    texts: new Map<number, string>(),
    calls: [] as string[],
    /** What it answers instead of storing. */
    error: undefined as "failed" | "refused" | "gone" | undefined,
    /** Set it to let requests wait until it is called. */
    hold: undefined as Promise<void> | undefined,
  };
  const page = { user: "ada" as string | undefined, shelf: undefined as Shelf<Text> | undefined };
  const create = () =>
    createStoring<Text>({
      async put(id, { text }) {
        server.calls.push(`put ${id} ${text}`);
        await server.hold;
        if (server.error) {
          throw new Error(server.error);
        }
        server.texts.set(id, text);
      },
      close: async (id) => void server.calls.push(`close ${id}`),
      judge: (err) => (err as Error).message as "failed",
      user: () => page.user,
      delay: () => 1000,
      readShelf: () => page.shelf,
      writeShelf: (shelf) => (page.shelf = shelf),
    });
  return { server, page, create, storing: create() };
}

/** Lets a time pass, and what follows from it. */
async function pass(ms: number) {
  mock.timers.tick(ms);
  await settle();
}
async function settle() {
  for (let i = 0; i < 20; i++) {
    await null;
  }
}

test.afterEach(() => mock.timers.reset());

test("a text is stored a moment after the last change", async () => {
  const { server, storing } = setUp();
  storing.remember(7, { text: "a" });
  await pass(900);
  storing.remember(7, { text: "ab" });
  await pass(900);
  assert.deepEqual(server.calls, []);
  assert.equal(storing.status(7).state, "changed");
  assert.ok(storing.isUnsaved(7) && storing.anyUnsaved());
  await pass(100);
  assert.deepEqual(server.calls, ["put 7 ab"]);
  assert.equal(storing.status(7).state, "saved");
  assert.ok(!storing.isUnsaved(7) && !storing.anyUnsaved());
});

test("storing now takes along what is written meanwhile", async () => {
  const { server, storing } = setUp();
  let go = () => {};
  server.hold = new Promise((resolve) => (go = resolve));
  storing.remember(7, { text: "a" });
  const done = storing.store(7);
  await settle();
  storing.remember(7, { text: "ab" });
  go();
  await done;
  assert.deepEqual(server.calls, ["put 7 a", "put 7 ab"]);
  assert.equal(storing.isUnsaved(7), false);
});

test("without the server it tries again, also after the form is closed", async () => {
  const { server, storing } = setUp();
  server.error = "failed";
  storing.remember(7, { text: "a" });
  await assert.rejects(storing.store(7));
  assert.deepEqual(storing.status(7), { state: "failed", reason: "failed" });
  await assert.rejects(storing.closed(7));
  await pass(2000);
  assert.equal(storing.status(7).state, "failed");
  assert.equal(server.calls.includes("close 7"), false);
  server.error = undefined;
  await pass(2000);
  assert.equal(server.texts.get(7), "a");
  assert.equal(storing.status(7).state, "saved");
  assert.equal(server.calls.at(-1), "close 7"); // only now
});

test("once the server is back, an older request that fails does not put off the next one", async () => {
  const { server, storing } = setUp();
  let go = () => {};
  server.hold = new Promise((resolve) => (go = resolve));
  server.error = "failed";
  storing.remember(7, { text: "a" });
  void storing.store(7).catch(() => {});
  await settle();
  storing.resume(); // the browser is online again
  go();
  await settle(); // and only now hears that the request was lost
  server.hold = server.error = undefined;
  assert.equal(storing.status(7).state, "failed");
  await pass(1);
  assert.equal(server.texts.get(7), "a");
  assert.equal(storing.status(7).state, "saved");
});

test("closing tells the server once it has everything, unless the form is open again", async () => {
  const { server, storing } = setUp();
  await storing.closed(7);
  storing.remember(8, { text: "b" });
  await storing.closed(8);
  assert.deepEqual(server.calls, ["close 7", "put 8 b", "close 8"]);
  storing.remember(9, { text: "c" });
  const closed = storing.closed(9);
  storing.opened(9);
  await closed;
  assert.equal(server.calls.at(-1), "put 9 c");
});

test("what the server refuses is tried again after a change, and what is gone never", async () => {
  const { server, storing } = setUp();
  server.error = "refused";
  storing.remember(7, { text: "too long" });
  await pass(1000);
  assert.equal(storing.status(7).state, "refused");
  await pass(10_000);
  assert.equal(server.calls.length, 1);
  storing.remember(7, { text: "gone" });
  assert.equal(storing.status(7).state, "changed");
  server.error = "gone";
  await pass(1000);
  assert.equal(storing.status(7).state, "gone");
  storing.remember(7, { text: "gone, and more" });
  await pass(10_000);
  await storing.storeAll();
  assert.equal(server.calls.length, 2);
  assert.deepEqual(storing.unsavedOf(7), { text: "gone, and more" }); // but it is still here
  storing.forget(7);
  assert.equal(storing.anyUnsaved(), false);
  assert.equal(storing.status(7).state, "saved");
});

test("what is forgotten while it is being stored stays forgotten", async () => {
  const { server, storing } = setUp();
  server.error = "gone";
  let go = () => {};
  server.hold = new Promise((resolve) => (go = resolve));
  storing.remember(7, { text: "a" });
  const done = storing.store(7);
  await settle();
  storing.forget(7);
  go();
  await assert.rejects(done);
  assert.equal(storing.status(7).state, "saved");
});

test("a reload keeps what could not be stored", async () => {
  const { server, page, create, storing } = setUp();
  storing.remember(7, { text: "a" });
  storing.shelve();
  mock.timers.reset(); // the old page is gone
  mock.timers.enable({ apis: ["setTimeout"] });
  const reloaded = create();
  reloaded.resume();
  assert.deepEqual(reloaded.unsavedOf(7), { text: "a" });
  await pass(0);
  assert.equal(server.texts.get(7), "a");
  assert.equal(page.shelf, undefined);
});

test("only the same user gets a text back, and nothing of them stays on the device", async () => {
  const { server, page, storing } = setUp();
  server.error = "failed";
  storing.remember(7, { text: "secret" });
  await pass(1000);
  assert.equal(page.shelf?.user, "ada");
  page.user = undefined; // logged out elsewhere
  storing.clearShelf();
  assert.equal(page.shelf, undefined);
  assert.ok(storing.anyUnsaved()); // closing the window would lose it
  storing.shelve();
  assert.equal(page.shelf, undefined);
  server.error = undefined;
  await pass(5000);
  assert.equal(server.texts.size, 0);

  page.user = "bob";
  storing.resume();
  await pass(0);
  assert.equal(storing.unsavedOf(7), undefined);
  assert.equal(storing.anyUnsaved(), false);
  assert.equal(server.texts.size, 0);
  page.user = "ada";
  storing.resume();
  await pass(0);
  assert.equal(server.texts.get(7), "secret");
});

test("a text from before a new login is still there after the page was loaded", async () => {
  const { page, create, storing } = setUp();
  storing.remember(7, { text: "a" });
  storing.shelve();
  page.user = undefined; // the session has ended meanwhile
  const reloaded = create();
  reloaded.clearShelf();
  assert.equal(page.shelf, undefined);
  page.user = "ada";
  assert.deepEqual(reloaded.unsavedOf(7), { text: "a" });
});
