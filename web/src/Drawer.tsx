import { useEffect, useRef, type ReactNode } from "react";
import { t } from "./i18n";
import { Icon } from "./parts";
import { createStore } from "./store";

/** Where Tailwind's "md" begins and the sidebar has its place next to the page. */
const wide = "(width >= 48rem)";

// Every page has its own header with the button, so the state lives here.
export const drawer = createStore(false);

/** Opens the sidebar in narrow windows. Belongs at the start of each header. */
export function MenuButton() {
  const open = drawer.use();
  return (
    <button
      type="button"
      data-menu
      aria-label={t.menu}
      aria-haspopup="dialog"
      aria-expanded={open}
      onClick={() => drawer.set(true)}
      className="-ml-2 shrink-0 rounded-md p-2 hover:bg-zinc-100 md:hidden dark:hover:bg-zinc-800"
    >
      <Icon path="M4 6h16M4 12h16M4 18h16" />
    </button>
  );
}

/** A modal dialog, so the browser keeps the focus inside and handles Escape. */
export default function Drawer({ location, children }: { location: string; children: ReactNode }) {
  const ref = useRef<HTMLDialogElement>(null);
  const openedAt = useRef(location);

  useEffect(() => {
    const dialog = ref.current!;
    dialog.showModal();
    const query = window.matchMedia(wide);
    const close = () => query.matches && drawer.set(false);
    close();
    query.addEventListener("change", close);
    return () => {
      query.removeEventListener("change", close);
      dialog.close();
      // The button that had the focus is gone if another page was opened.
      if (!document.activeElement || document.activeElement === document.body) {
        document.querySelector<HTMLElement>("[data-menu]")?.focus();
      }
    };
  }, []);
  useEffect(() => {
    if (location !== openedAt.current) {
      drawer.set(false);
    }
  }, [location]);

  return (
    <dialog
      ref={ref}
      aria-label={t.menu}
      onCancel={(e) => {
        e.preventDefault(); // React removes it
        drawer.set(false);
      }}
      // Some browsers do not ask before they close it.
      onClose={() => !ref.current?.open && drawer.set(false)}
      onClick={(e) => {
        const target = e.target as HTMLElement;
        // Outside, or on the page that is already open.
        if (target === ref.current || target.closest("[aria-current=page]")) {
          drawer.set(false);
        }
      }}
      className="m-0 h-full max-h-none w-72 max-w-[85vw] bg-zinc-50 p-0 text-zinc-900 shadow-xl backdrop:bg-black/40 dark:bg-zinc-900 dark:text-zinc-100"
    >
      <div data-drawer className="flex h-full flex-col">{children}</div>
    </dialog>
  );
}
