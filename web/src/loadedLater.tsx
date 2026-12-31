import { useEffect, type ComponentType } from "react";
import { t } from "./i18n";
import { checkVersion, newVersion } from "./install";
import { leave } from "./router";
import { createStore } from "./store";
import { Button } from "./ui/Button";

/**
 * A page in a file of its own, which is loaded when it is opened, or before with load. React has `lazy`
 * for this, but that shows nothing for a moment even if the file is there, and never tries again.
 */
export function loadedLater<Props extends object>(file: () => Promise<{ default: ComponentType<Props> }>) {
  const page = createStore<{ is?: ComponentType<Props>; failed?: true }>({});
  let loading: Promise<void> | undefined;
  /** How many places show it. If nobody waits for it, a failure does not count: opening it tries again. */
  let shown = 0;

  async function start() {
    // On the way, a single request is easily lost.
    for (const wait of [1000, 0]) {
      try {
        page.set({ is: (await file()).default });
        return;
      } catch (err) {
        console.warn("a page is missing:", String(err));
        await new Promise((resolve) => setTimeout(resolve, wait));
      }
    }
    await checkVersion(); // after an update, the server has other files
    loading = undefined;
    if (shown > 0) {
      page.set({ failed: true });
    }
  }
  const load = () => (loading ??= start());

  function Page(props: Props) {
    const { is: Loaded, failed } = page.use();
    useEffect(() => {
      shown++;
      void load();
      return () => {
        shown--;
        if (page.get().failed) {
          page.set({});
        }
      };
    }, []);
    return Loaded ? <Loaded {...props} /> : failed ? <Missing /> : null;
  }
  return Object.assign(Page, { load });
}

/** Loads everything anew, because some browsers remember that a file was missing. What was written is stored first. */
function Missing() {
  const updated = newVersion.use();
  return (
    <div role="alert" className="flex min-w-0 flex-1 flex-col items-center justify-center gap-4 bg-surface-read p-6 text-center">
      <p className="font-semibold">{t.app.pageMissing}</p>
      <p className="max-w-md text-14 text-muted">{updated ? t.app.newVersion : t.app.offline}</p>
      <Button kind="main" onClick={() => leave(() => window.location.reload())}>
        {updated ? t.app.load : t.app.tryAgain}
      </Button>
    </div>
  );
}

/** Loads the files of pages one after the other, once the browser has nothing else to do. */
export function loadWhenIdle(pages: { load: () => Promise<void> }[]) {
  // Safari does not have it.
  const idle = window.requestIdleCallback ?? ((then: () => void) => window.setTimeout(then, 1000));
  idle(() => void pages.reduce((before, page) => before.then(page.load), Promise.resolve()));
}
