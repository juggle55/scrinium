import assert from "node:assert/strict";
import test from "node:test";
import { QueryClient, QueryObserver } from "@tanstack/react-query";
import { reloadQueries } from "./reload.ts";

test("a change during the first load is not lost", async () => {
  const client = new QueryClient();
  const queryKey = ["state"];
  const answers: ((state: string) => void)[] = [];
  const queryFn = () => new Promise<string>((resolve) => answers.push(resolve));
  const observer = new QueryObserver(client, { queryKey, queryFn });
  const stop = observer.subscribe(() => {});
  const next = () => new Promise((resolve) => setTimeout(resolve, 5));

  await next();
  const done = reloadQueries(client, { queryKey });
  answers[0]("old");
  await next();
  assert.equal(answers.length, 2);
  answers[1]("new");
  await done;
  assert.equal(observer.getCurrentResult().data, "new");

  // Afterwards, one request is enough.
  const again = reloadQueries(client, { queryKey });
  await next();
  assert.equal(answers.length, 3);
  answers[2]("newer");
  await again;
  assert.equal(observer.getCurrentResult().data, "newer");
  stop();
  client.clear();
});
