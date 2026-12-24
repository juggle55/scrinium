import test from "node:test";
import assert from "node:assert/strict";
import { readLink } from "./router.ts";

test("addresses of notifications", () => {
  assert.deepEqual(readLink("/m/7"), { path: "/m/7", state: null });
  assert.deepEqual(readLink("/calendar/list/2026-12-24?event=9&key=20261224T090000Z"), {
    path: "/calendar/list/2026-12-24",
    state: { event: { id: 9, key: "20261224T090000Z" } },
  });
  for (const bad of ["?event=x", "?event=-1", "?event=1.5", "?signin"]) {
    assert.deepEqual(readLink(`/calendar/list/2026-12-24${bad}`).state, null);
  }
});
