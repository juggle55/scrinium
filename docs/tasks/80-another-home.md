# 80 · Ready for another home

The project is on GitHub, and stays there. But one day it may move, for example to a Gitea of one's own. This task makes that a matter of changing a few lines, and **changes nothing about how it works on
GitHub today.** It is no move, and it prepares nothing that nobody can try now.

Most of it is ready already: the tests, the test servers, `compose.yaml` and the look at weak packages are started by `make` and by scripts, and the workflows only call them.

Comes after 76 and 77. Read "Commands" in `CLAUDE.md`, `.github/workflows/`, and "Versions" in [Installing](../install.md#versions) first.

## The address in one place

- **In the program:** `AboutArea.tsx` and `ProviderSteps.tsx` each have the address of the project. There is one constant, in one file. The link to a page of the docs is made of it by a
  function, because GitHub has `/blob/main/` there and Gitea `/src/branch/main/`.
- **In the docs and in `deploy/`,** people copy commands, so the addresses stay written out: `git clone`, `curl -O https://raw…`, and the name of the image. **A test compares them:** all name the same
  project, the same image and the same place for single files as one list in the test. Whoever moves changes the list, and the test says where else.
- Links from one page to another are relative, also those in the README. The badge of CI is the exception.
- **The name of the Go module stays** `github.com/juggle55/scrinium`. It is in more than 300 files, nobody else imports it, and it works wherever the code is.

## Images without the actions of Docker

- **`make image` builds for both platforms, and `make publish` also sends them** to a registry. Both call one script in `dev/`, which takes the registry, the name and the tags from variables. Today three actions
  do that in `ci.yml`: `metadata-action`, `login-action` and `build-push-action`.
- **The rules for tags are in the script,** with a test of their own that sends nothing: `edge` is `main`; a version gets its number and `latest`, but not if it is a pre-release; and `sha-…` for each. That is what
  the actions do now, so compare the results of both before the old way goes.
- **What an image says about itself stays:** labels, and annotations for both platforms, because GitHub shows them and connects the image with the project by them.
- The password for the registry comes from the environment and is never an argument, where other programs could read it.
- **The workflow stays small:** check out, set up, `make`. What only GitHub knows (`github.actor`, `GITHUB_TOKEN`, the cache `type=gha`) is there, and not in the script. Without a cache, everything
  still works, only slower.
- Actions that every such service knows (`checkout`, `setup-go`, `setup-node`) stay.

## The page for whoever moves

`docs/moving.md`, one page: what to change (the constant, the list in the test, the registry), what has to be there (runners with Docker, one for rootless Docker, and a Mac or none of these tests), and what does not come along by itself: issues, pull
requests, and images that are out already. **It says what was tried and what was not.**

## For the owner to decide: the address of the images

`ghcr.io/juggle55/scrinium:latest` is in the files of everyone who runs Scrinium, and nobody can change it there. After a move, they get no more updates, also none that close a hole, and nobody tells them. There are three ways:

| | What it takes | What speaks against it |
|---|---|---|
| **Leave it** | nothing now. After a move, both registries get the images for a long time | GitHub is needed for as long |
| **An address of one's own** that leads to `ghcr.io` | a domain and a small server that answers with a redirect | if it is down, nobody can install or update. The owner of a domain can often be looked up |
| **Say it in Scrinium** | the page for administrators can show where updates come from now | needs a request to the project, which Scrinium has never made, or an update that is already there |

**Recommended is to leave it,** unless a move is certain. If the second one is chosen, try first with Docker, rootless Docker and Podman whether a redirect to `ghcr.io` works for all of them. It is a task of its own.

## Out of scope

Moving. A workflow for Gitea, because without a runner nobody would notice that it is broken. Another name for the Go module. Mirroring the project, which Gitea does by itself and needs nothing from here.

## New dependencies allowed

None.

## Tests

- The list of addresses: one that is wrong on purpose in a page, in `compose.yaml` and in the program is found.
- The tags: `main`, a version, a pre-release, a branch, and a pull request, which publishes nothing.
- `make publish` to a registry on the same computer (`registry:2` as a container), for both platforms, and `podman run` of what is there.
- On GitHub, the first images of the new way have the same tags, labels, annotations and platforms as those before. Compare them with `docker buildx imagetools inspect` before a release is made with it.
- Without the variables for the registry, `make publish` stops with a sentence, and sends nothing.
