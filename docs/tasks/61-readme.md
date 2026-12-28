# 61 · A new README

The README has over 300 lines, and what is new was added at the end of paragraphs. It becomes a page that shows in
half a minute what Scrinium is, how it looks, and how to start it. The details move to `docs/`.

Needs tasks 60, 64 and 65, which change what the pictures show. Read the README, `docs/` and `docs/ui-plan.md` first.

## What it looks like

- **At the top:** the icon, the name, one sentence, a few badges (CI, version, license), and links to installing, docs and
  changelog. Then one large picture that follows the theme of GitHub, light or dark (`<picture>`).
- **What it can do:** a grid of six to nine parts (mail, calendar, contacts, tasks, search, sharing, phone,
  security, backup), each with an icon and one or two sentences. No list of everything: that is the changelog.
- **Pictures:** mail wide, calendar, a phone, and dark mode. Few and good.
- **Install:** the shortest way with Docker and with Podman, and then a link to the rest.
- **What it is not,** what it needs (memory, disk, a domain with HTTPS), and an honest word on how far it is.
- **For developers:** the shortest way to a running copy, and a link to the rest.
- **The roadmap** as a short table. What is done moves to the changelog.

## How

- **Icons** are the line icons of Scrinium itself (`web/src/ui/icons.ts`), written as SVG files into `docs/images/` by a
  script, each for light and dark. What is missing is drawn in the same way. No emoji as icons, and nothing that is loaded from other servers, except for the badges.
- **Pictures** come from the made-up data with a script in the repository, so that they can be made again after a change:
  English, both themes, no real names or addresses. PNG, together below 2 MB.
- Everything has an `alt` text, and it can be read without pictures.
- What is taken out goes to `docs/`: `install.md`, `configuration.md` (a table of all environment variables),
  `reverse-proxy.md`, `users.md`, `development.md`. Nothing is lost, and nothing is there twice. A
  `docs/README.md` leads through them.
- Short sentences in plain English, as in Scrinium itself.

## Out of scope

A website of its own, a logo, translations of the README, other changes to the program.

## New dependencies allowed

None.

## Tests

- All links, also those from the program, the briefs, `CLAUDE.md`, `deploy/` and the changelog.
- All environment variables of the code are in the table, and the other way round: a test compares them.
- On GitHub, light and dark, wide and on a phone. It is looked at on the branch before the merge.
- Someone who does not know Scrinium follows "Install" from nothing. If nobody is there, do so in an empty
  container, with nothing but the README.
