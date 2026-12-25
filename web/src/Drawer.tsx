import { useEffect, useRef, type ReactNode } from "react";
import { t } from "./i18n";
import { createStore } from "./store";
import { Drawer } from "./ui/Drawer";
import { Icon } from "./ui/Icon";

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
      className="-ml-2 shrink-0 rounded-control p-2 hover:bg-selected/50 md:hidden"
    >
      <Icon name="menu" />
    </button>
  );
}

/** The sidebar in narrow windows. */
export default function SidebarDrawer({ location, children }: { location: string; children: ReactNode }) {
  const openedAt = useRef(location);

  useEffect(() => {
    const query = window.matchMedia(wide);
    const close = () => query.matches && drawer.set(false);
    close();
    query.addEventListener("change", close);
    return () => {
      query.removeEventListener("change", close);
      // The button that had the focus is gone if another page was opened. The dialog
      // gives it back only after it was closed.
      queueMicrotask(() => {
        if (!document.activeElement || document.activeElement === document.body) {
          document.querySelector<HTMLElement>("[data-menu]")?.focus();
        }
      });
    };
  }, []);
  useEffect(() => {
    if (location !== openedAt.current) {
      drawer.set(false);
    }
  }, [location]);

  return (
    <Drawer label={t.menu} onClose={() => drawer.set(false)} className="w-72 max-w-[85vw]">
      {/* Also for a click on the page that is already open. */}
      <div className="contents" onClick={(e) => (e.target as HTMLElement).closest("[aria-current=page]") && drawer.set(false)}>
        {children}
      </div>
    </Drawer>
  );
}
