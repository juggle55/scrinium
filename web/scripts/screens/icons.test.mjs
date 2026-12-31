// The icons of accounts in a real browser, with a made-up API: choosing one, and where it shows. See browser.mjs.

import assert from "node:assert/strict";
import { describe } from "node:test";
import { ask, click, drawer, happens, inBrowser, phone, tooSmall, until, wide } from "../browser.mjs";
import { field, pick, sent, type } from "../settings.mjs";
import { symbols } from "../../src/ui/symbols.ts";
import { icons } from "../../src/ui/icons.ts";

const drawing = (name) => icons[symbols[name]];
/** What is in the round button of a thing: the name of the icon by its drawing, or the letters. */
const inside = (el) => `((b) => b?.querySelector("svg path")?.getAttribute("d") ?? b?.innerText)(${el}?.querySelector("span[aria-hidden=true] > span.rounded-full"))`;
const group = (name) => `[...document.querySelectorAll("nav [role=group]")].find((g) => g.ariaLabel === ${JSON.stringify(name)} && visible(g))`;
const picker = "[...document.querySelectorAll('main fieldset')].find((f) => f.querySelector('legend').innerText === 'Symbol')";
const choice = (label) => `${picker}.querySelector('input[aria-label="${label}"]')`;
const some = { allInOne: true, tasks: true, icons: ["home", "work"] };

describe("the icons of accounts", { concurrency: 4 }, () => {
for (const size of [wide, phone]) {
  inBrowser(`an icon is chosen in the form of an account, at ${size.width} px`, "/settings/accounts", size, async (page, api) => {
    await click(page, "Personal bearbeiten");
    await until(page, `${picker} && ${choice("Anfangsbuchstabe")}.checked`);
    assert.equal(await ask(page, `${picker}.querySelectorAll("input[type=radio]").length`), 24);
    // The names are there for screen readers and on hover, and each choice looks as it will.
    assert.deepEqual(await ask(page, `[...${picker}.querySelectorAll("label")].filter((l) => !l.title || l.title !== l.querySelector("input").ariaLabel).length`), 0);
    assert.equal(await ask(page, `[...${picker}.querySelectorAll("label")].every((l) => l.getBoundingClientRect().height >= ${size === phone ? 48 : 44} && l.getBoundingClientRect().width >= 44)`), true);
    assert.equal(await ask(page, "document.documentElement.scrollWidth <= innerWidth"), true);
    // One stop for Tab, and the arrow keys from there.
    await ask(page, `${choice("Anfangsbuchstabe")}.focus()`);
    await page.press("ArrowRight");
    await until(page, `${choice("Zuhause")}.checked && document.activeElement === ${choice("Zuhause")}`);
    await ask(page, `${choice("Musik")}.closest("label").click()`);
    await until(page, `${choice("Musik")}.checked`);
    await ask(page, "document.querySelector('main form').requestSubmit()");
    await until(page, `button("Personal bearbeiten") && ${inside("[...document.querySelectorAll('main li')].find((li) => li.innerText.includes('Personal'))")} === ${JSON.stringify(drawing("music"))}`);
    assert.equal(sent(api, "PATCH /accounts/1")[0].icon, "music");
  });
}

inBrowser("the colour of the icons follows, and the letter the name", "/settings/accounts/new", wide, async (page, api) => {
  await until(page, picker);
  const letter = `${choice("Anfangsbuchstabe")}.closest("label").innerText.trim()`;
  assert.equal(await ask(page, letter), "?");
  await type(page, "E-Mail-Adresse", "neu@example.org");
  await until(page, `${letter} === "N"`);
  await type(page, "Name des Kontos", "Verein");
  await until(page, `${letter} === "V"`);
  await ask(page, `[...document.querySelectorAll("main button")].find((b) => b.ariaLabel === "Farbe #2e7470").click()`);
  await until(page, `getComputedStyle(${choice("Stern")}.closest("label").querySelector("span[aria-hidden=true] > span")).backgroundColor === "rgb(46, 116, 112)"`);
  assert.equal(api.asked.some((a) => a.startsWith("POST /accounts {")), false);
}, { builtinServer: "none" });

inBrowser("signing in with Google keeps the choice", "/settings/accounts/new", wide, async (page, api) => {
  await until(page, field("Was das Konto hat"));
  await pick(page, "Was das Konto hat", "mail");
  await pick(page, "Anbieter", await ask(page, `[...${field("Anbieter")}.options].find((o) => o.text === "Gmail").value`));
  await type(page, "E-Mail-Adresse", "neu@gmail.example");
  await until(page, `${picker} && button("Mit Google anmelden")`);
  await ask(page, `${choice("Stern")}.closest("label").click()`);
  await until(page, `${choice("Stern")}.checked`);
  await click(page, "Mit Google anmelden");
  await happens(() => sent(api, "POST /oauth/google/start").length === 1);
  assert.equal(sent(api, "POST /oauth/google/start")[0].icon, "star");
}, { google: [2] });

for (const [path, dark] of [["/", false], ["/calendar", true], ["/tasks/today", false], ["/contacts", true]]) {
  inBrowser(`the column at ${path} has the icons, and the letter without one`, path, { ...wide, dark }, async (page) => {
    await until(page, `${group("Personal")} && ${group("Work")} && ${group("Club")}`);
    assert.deepEqual(await ask(page, `["Personal", "Work", "Club"].map((name) => ${inside(group("x").replace('"x"', "name"))})`), [drawing("home"), drawing("work"), "C"]);
    // Screen readers hear the name of the account and nothing of the icon.
    assert.equal(await ask(page, `[...${group("Personal")}.querySelectorAll("svg")].some((s) => s.getAttribute("role") === "img" && s.closest("span.rounded-full"))`), false);
    assert.deepEqual((await ask(page, tooSmall(44))).filter((s) => /Personal|Work|Club/.test(s)), []);
  }, some);
}

inBrowser("the lists have them, too", "/", wide, async (page) => {
  const marks = (row) => `[...new Set([...document.querySelectorAll('${row} [data-account]')].map((m) => m.title + ": " + ${inside("m")}))].sort()`;
  await until(page, `document.querySelectorAll("li[data-message] [data-account]").length > 3`);
  assert.deepEqual(await ask(page, marks("li[data-message]")), ["Club: C", `Personal: ${drawing("home")}`, `Work: ${drawing("work")}`]);
  assert.ok(await ask(page, "[...document.querySelectorAll('li[data-message] [data-account]')].every((m) => m.querySelector('.sr-only').innerText === m.title)"));
  await click(page, "Kontakte");
  await until(page, `document.querySelectorAll("li[data-contact] [data-account]").length > 3`);
  assert.deepEqual(await ask(page, marks("li[data-contact]")), [`Personal: ${drawing("home")}`, `Work: ${drawing("work")}`]);
}, some);

inBrowser("in the drawer of a phone", "/", phone, async (page) => {
  await click(page, "Menü");
  await until(page, `${drawer} && ${group("Personal")}`);
  assert.deepEqual(await ask(page, `[${inside(group("Personal"))}, ${group("Personal")}.querySelector("span[aria-hidden=true] > span").getBoundingClientRect().width]`), [drawing("home"), 32]);
}, some);

inBrowser("a name that the page does not know shows the letter", "/", wide, async (page) => {
  await until(page, `${group("Personal")} && ${group("Work")}`);
  assert.deepEqual(await ask(page, `[${inside(group("Personal"))}, ${inside(group("Work"))}]`), ["P", "W"]);
}, { icons: ["unicorn", "constructor"] });

for (const [sharedIcon, what] of [["music", "the icon that its owner has chosen"], [undefined, "the initials of its owner"]]) {
  inBrowser(`a shared account has ${what}, and a shared folder always the initials`, "/", wide, async (page) => {
    const share = (name) => `[...document.querySelectorAll("nav [role=group]")].find((g) => g.ariaLabel.includes(${JSON.stringify(name)}))`;
    await until(page, `${share("Choir office")} && ${share("Bills")}`);
    assert.deepEqual(await ask(page, `[${inside(share("Choir office"))}, ${inside(share("Bills"))}]`), [sharedIcon ? drawing(sharedIcon) : "A", "T"]);
  }, { sharedMail: true, sharedIcon });
}

inBrowser("every icon can be seen at every size, on every colour, in every theme", "/dev/ui", wide, async (page) => {
  await until(page, "document.querySelectorAll('[data-symbols]').length === 18"); // three themes, light and dark, three sizes
  const found = await ask(page, `(() => {
    const light = (rgb) => { const [r, g, b] = rgb.match(/\\d+/g).map((v) => v / 255).map((v) => (v <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4)); return 0.2126 * r + 0.7152 * g + 0.0722 * b; };
    const wrong = []; let seen = 0;
    for (const box of document.querySelectorAll("[data-symbols]")) {
      for (const button of box.querySelectorAll("span[aria-hidden=true] > span.rounded-full:first-child")) {
        const svg = button.querySelector("svg"), path = svg?.querySelector("path"), style = getComputedStyle(button), size = Number(box.dataset.symbols);
        if (!path) { wrong.push("no icon"); continue; }
        seen++;
        const [a, b] = [light(style.color), light(style.backgroundColor)].sort((x, y) => y - x), shape = path.getBBox(), line = Number(svg.getAttribute("stroke-width")) / 2, px = svg.getBoundingClientRect().width;
        if ((a + 0.05) / (b + 0.05) < 4.5) wrong.push(style.backgroundColor + ": contrast");
        if (px < size * 0.55 || px > size * 0.7) wrong.push(size + ": " + px + " px wide");
        if ((2 * line * px) / 24 < 1.2) wrong.push(size + ": thin lines");
        if (shape.x - line < 0 || shape.y - line < 0 || shape.x + shape.width + line > 24 || shape.y + shape.height + line > 24) wrong.push("cut off: " + path.getAttribute("d").slice(0, 30));
        if (Math.abs(shape.x + shape.width / 2 - 12) > 1.2 || Math.abs(shape.y + shape.height / 2 - 12) > 1.2) wrong.push("not in the middle: " + path.getAttribute("d").slice(0, 30));
      }
    }
    return { seen, wrong: [...new Set(wrong)] };
  })()`);
  assert.deepEqual(found, { seen: 18 * 23 * 6, wrong: [] });
}, {});

// --- pictures of one's own ------------------------------------------------------

/** Chooses a file, as its text or as what the page makes. */
const chooseFile = (page, name, type, content) =>
  ask(page, `(async () => {
    const input = ${picker}.querySelector("input[type=file]");
    const data = new DataTransfer();
    data.items.add(new File([${content}], ${JSON.stringify(name)}, { type: ${JSON.stringify(type)} }));
    input.files = data.files;
    input.dispatchEvent(new Event("change", { bubbles: true }));
  })()`);
/** The colours of a picture in some places, as "r,g,b,a". */
const colours = (page, png, places) =>
  ask(page, `(async () => {
    const image = new Image();
    image.src = "data:image/png;base64,${png}";
    await image.decode();
    const canvas = document.createElement("canvas");
    [canvas.width, canvas.height] = [image.width, image.height];
    const context = canvas.getContext("2d");
    context.drawImage(image, 0, 0);
    return [image.width + "x" + image.height, ...${JSON.stringify(places)}.map(([x, y]) => [...context.getImageData(x, y, 1, 1).data].join())];
  })()`);
const save = (page) => ask(page, "document.querySelector('main form').requestSubmit()");
const own = choice("Dein eigenes Bild");
const pictureIn = (el) => `${el}?.querySelector("span[aria-hidden=true] > span.rounded-full > img")`;
const loaded = (el) => `(${pictureIn(el)}?.naturalWidth === 160 && ${pictureIn(el)}.complete)`;

inBrowser("an SVG becomes a small picture, and its scripts and addresses come to nothing", "/settings/accounts/1", wide, async (page, api) => {
  await until(page, picker);
  assert.equal(await ask(page, `!!${own}`), false);
  const svg = `<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" viewBox="0 0 50 50" onload="window.hacked = 1"><script>window.hacked = 2</script>
    <image href="/api/v1/stolen" width="9" height="9"/><foreignObject width="1" height="1"><img xmlns="http://www.w3.org/1999/xhtml" src="x" onerror="window.hacked = 3"/></foreignObject>
    <rect x="10" y="10" width="30" height="30" fill="#00cc00"/></svg>`;
  await chooseFile(page, "logo.svg", "image/svg+xml", JSON.stringify(svg));
  await until(page, `${own}?.checked`);
  assert.equal(sent(api, "PATCH /accounts/1").length, 0);
  await save(page);
  await until(page, `button("Personal bearbeiten") && ${loaded("[...document.querySelectorAll('main li')].find((li) => li.innerText.includes('Personal'))")}`);
  const [{ newPicture }] = sent(api, "PATCH /accounts/1");
  assert.ok(!atob(newPicture).includes("script"));
  // The square is whole, in a circle that shows the colour of the account around it.
  assert.deepEqual(await colours(page, newPicture, [[80, 80], [30, 30], [130, 130], [2, 2], [80, 8]]), ["160x160", "0,204,0,255", "0,204,0,255", "0,204,0,255", "0,0,0,0", "0,0,0,0"]);
  assert.equal(await ask(page, "window.hacked"), undefined);
  assert.equal(api.asked.some((a) => a.includes("stolen")), false);
  // Everywhere at once.
  await page.run(`(history.pushState(null, "", "/"), dispatchEvent(new Event("popstate")))`);
  await until(page, `${group("Personal")} && ${loaded(group("Personal"))} && !${pictureIn(group("Work"))}`);
  await until(page, `${loaded("[...document.querySelectorAll('li[data-message] [data-account]')].find((m) => m.title === 'Personal')")}`);
});

/** One that works: a red square. */
const redSquare = (page) => chooseFile(page, "red.svg", "image/svg+xml", `'<svg xmlns="http://www.w3.org/2000/svg" width="10" height="10"><path d="M0 0h10v10H0z" fill="#ff0000"/></svg>'`);

inBrowser("an icon of a mail provider has the colour of the account, and stays chosen", "/settings/accounts/1", phone, async (page, api) => {
  await until(page, picker);
  const names = await ask(page, `[...${picker}.querySelectorAll("input[type=radio]")].map((i) => i.ariaLabel).slice(-7)`);
  assert.deepEqual(names, ["Gmail", "Outlook.com", "Posteo", "mailbox.org", "Fastmail", "GMX", "Web.de"]);
  await ask(page, `${choice("mailbox.org")}.closest("label").click()`);
  await until(page, `${choice("mailbox.org")}.checked`);
  await save(page);
  const entry = "[...document.querySelectorAll('main li')].find((li) => li.innerText.includes('Personal'))";
  await until(page, `button("Personal bearbeiten") && ${inside(entry)} === ${JSON.stringify(drawing("mailboxorg"))}`);
  assert.equal(await ask(page, `getComputedStyle(${entry}.querySelector("span[aria-hidden=true] > span.rounded-full")).backgroundColor`), "rgb(181, 71, 58)");
  assert.deepEqual(sent(api, "PATCH /accounts/1").map((a) => [a.icon, a.newPicture]), [["mailboxorg", undefined]]);
  await click(page, "Personal bearbeiten");
  await until(page, `${choice("mailbox.org")}?.checked`);
});

inBrowser("an icon or the letter takes the place of a picture, and it can come back", "/settings/accounts/1", phone, async (page, api) => {
  await until(page, picker);
  await redSquare(page);
  await until(page, `${own}?.checked`);
  assert.deepEqual(await ask(page, tooSmall(44)), []);
  assert.equal(await ask(page, "document.documentElement.scrollWidth <= innerWidth"), true);
  await ask(page, `${choice("Zuhause")}.closest("label").click()`);
  await until(page, `${choice("Zuhause")}.checked && !${own}.checked`);
  await ask(page, `${own}.closest("label").click()`);
  await until(page, `${own}.checked`);
  await save(page);
  await until(page, "button('Personal bearbeiten')");
  const [first] = sent(api, "PATCH /accounts/1");
  // One colour alone goes up to the edges.
  assert.deepEqual(await colours(page, first.newPicture, [[1, 80], [158, 80]]), ["160x160", "255,0,0,255", "255,0,0,255"]);

  await click(page, "Personal bearbeiten");
  await until(page, `${own}?.checked`);
  await save(page); // nothing about the picture
  await until(page, "button('Personal bearbeiten')");
  await click(page, "Personal bearbeiten");
  await until(page, `${own}?.checked`);
  await ask(page, `${choice("Anfangsbuchstabe")}.closest("label").click()`);
  await save(page);
  await until(page, `button("Personal bearbeiten") && ${inside("[...document.querySelectorAll('main li')].find((li) => li.innerText.includes('Personal'))")} === "P"`);
  assert.deepEqual(sent(api, "PATCH /accounts/1").slice(1).map((a) => a.newPicture), [undefined, ""]);
});

inBrowser("a file that is no picture says so, and changes nothing", "/settings/accounts/1", wide, async (page) => {
  await until(page, picker);
  const said = `${picker}.querySelector("[role=alert]")?.innerText.includes("kein Bild machen")`;
  for (const [name, type, content] of [
    ["note.txt", "text/plain", '"hello"'],
    ["broken.png", "image/png", '"nothing"'],
    ["broken.svg", "image/svg+xml", '"<svg"'],
    ["empty.svg", "image/svg+xml", `'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 9 9"/>'`],
    ["page.svg", "image/svg+xml", `'<html xmlns="http://www.w3.org/1999/xhtml"/>'`],
  ]) {
    await chooseFile(page, name, type, content);
    await until(page, said);
    assert.equal(await ask(page, `!!${own}`), false, name);
    await redSquare(page); // which works, and takes the sentence away
    await until(page, `${own}?.checked && !${said}`);
    await page.reload();
    await until(page, picker);
  }
});

inBrowser("a photo and a logo on a ground of its own, with a new account", "/settings/accounts/new", wide, async (page, api) => {
  await until(page, picker);
  const drawn = (width, height, script) =>
    `await (async () => { const c = document.createElement("canvas"); [c.width, c.height] = [${width}, ${height}]; const x = c.getContext("2d"); ${script}; return new Promise((r) => c.toBlob(r, "image/png")); })()`;
  await chooseFile(page, "logo.png", "image/png", drawn(300, 100, `x.fillStyle = "#ffee00"; x.fillRect(0, 0, 300, 100); x.fillStyle = "#0000ff"; x.fillRect(100, 30, 100, 40)`));
  await until(page, `${own}?.checked`);
  await pick(page, "Was das Konto hat", "mail");
  await type(page, "E-Mail-Adresse", "neu@example.org");
  await type(page, "Passwort", "geheim");
  await type(page, "Server", "imap.example.org").catch(() => {});
  await ask(page, "document.querySelector('main form').noValidate = true");
  await save(page);
  await happens(() => sent(api, "POST /accounts").length === 1);
  assert.deepEqual(await colours(page, sent(api, "POST /accounts")[0].newPicture, [[80, 80], [1, 80], [80, 1]]), ["160x160", "0,0,255,255", "255,238,0,255", "255,238,0,255"]);
}, { builtinServer: "none" });

inBrowser("signing in with Google keeps the picture", "/settings/accounts/new", wide, async (page, api) => {
  await until(page, field("Was das Konto hat"));
  await pick(page, "Was das Konto hat", "mail");
  await pick(page, "Anbieter", await ask(page, `[...${field("Anbieter")}.options].find((o) => o.text === "Gmail").value`));
  await type(page, "E-Mail-Adresse", "neu@gmail.example");
  await redSquare(page);
  await until(page, `${own}?.checked`);
  await click(page, "Mit Google anmelden");
  await happens(() => sent(api, "POST /oauth/google/start").length === 1);
  assert.ok(sent(api, "POST /oauth/google/start")[0].newPicture.length > 100);
}, { google: [2] });
});
