// All pages in a real browser, with a made-up API, in the same process, so that there is one browser and one server for all
// of them. Skipped if there is no Chrome or Chromium, unless SCRINIUM_TEST_BROWSER is set.

import assert from "node:assert/strict";
import { readdirSync, readFileSync } from "node:fs";
import { test } from "node:test";
import "./screens/accounts.test.mjs";
import "./screens/calendar.test.mjs";
import "./screens/columns.test.mjs";
import "./screens/compose.test.mjs";
import "./screens/contacts.test.mjs";
import "./screens/divider.test.mjs";
import "./screens/cursor.test.mjs";
import "./screens/dragging.test.mjs";
import "./screens/duplicates.test.mjs";
import "./screens/editor.test.mjs";
import "./screens/encryption.test.mjs";
import "./screens/feeds.test.mjs";
import "./screens/fitting.test.mjs";
import "./screens/folders.test.mjs";
import "./screens/front.test.mjs";
import "./screens/groups.test.mjs";
import "./screens/guided.test.mjs";
import "./screens/icons.test.mjs";
import "./screens/images.test.mjs";
import "./screens/invite.test.mjs";
import "./screens/later.test.mjs";
import "./screens/longlists.test.mjs";
import "./screens/mail.test.mjs";
import "./screens/requests.test.mjs";
import "./screens/menu.test.mjs";
import "./screens/newsletters.test.mjs";
import "./screens/pages.test.mjs";
import "./screens/rules.test.mjs";
import "./screens/settings.test.mjs";
import "./screens/setup.test.mjs";
import "./screens/sharedcalendar.test.mjs";
import "./screens/sharedmail.test.mjs";
import "./screens/shares.test.mjs";
import "./screens/swiping.test.mjs";
import "./screens/tags.test.mjs";
import "./screens/tasks.test.mjs";
import "./screens/templates.test.mjs";
import "./screens/twosteps.test.mjs";
import "./screens/users.test.mjs";
import "./screens/writing.test.mjs";

// Only this file is run by `npm test`.
test("every file in screens/ is part of this one", () => {
  const own = readFileSync(new URL(import.meta.url), "utf8");
  const forgotten = readdirSync(new URL("screens", import.meta.url)).filter((file) => !own.includes(`import "./screens/${file}";`));
  assert.deepEqual(forgotten, []);
});
