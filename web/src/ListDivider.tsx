import { useEffect, useLayoutEffect, useRef, useState } from "react";
import { t } from "./i18n";
import { leastList, listWidth } from "./place.ts";
import { pixels, useScreen } from "./screen";
import { createStore } from "./store";
import { Divider } from "./ui/Divider";

// How wide the list of messages or contacts is next to what is open. Only this device remembers it,
// also after logging out: it depends on the screen and says nothing about the user.

const key = "scrinium.listWidth";

/** Storage can be missing, full or forbidden, as in private windows. Then the choice lasts as long as the page. */
function storage<T>(action: (storage: Storage) => T): T | undefined {
  try {
    return action(window.localStorage);
  } catch {
    return undefined;
  }
}

/** In rem, so that it follows the size of the text. Undefined is as wide as usual. */
const wanted = createStore(Number(storage((s) => s.getItem(key))) || undefined);

function store(width: number | undefined) {
  wanted.set(width);
  storage((s) => (width ? s.setItem(key, String(width)) : s.removeItem(key)));
}

/** The list with its usual width, where it is next to something. */
export const listColumn = {
  /** From "md" on, as in the mail. */
  medium: "md:box-content md:w-[clamp(18rem,36%,25rem)] md:shrink-0 md:border-r md:border-line wide:w-100 min-[100rem]:w-110",
  /** From "lg" on, as for the contacts. */
  large: "lg:box-content lg:w-[clamp(18rem,36%,25rem)] lg:shrink-0 lg:border-r lg:border-line wide:w-100 min-[100rem]:w-110",
};

/** Belongs between the list and what is next to it. It sets the width of the list by itself, so that nothing else is drawn again. */
export function ListDivider() {
  const line = useRef<HTMLDivElement>(null);
  const width = wanted.use();
  /** For the list and what is next to it, in pixels. */
  const [room, setRoom] = useState(0);
  const [usual, setUsual] = useState(0);
  const rem = pixels(1);
  const { most, now } = listWidth(useScreen(), room / rem, width ?? usual / rem);

  useLayoutEffect(() => {
    const own = line.current!.parentElement!;
    const [list, next, page] = [own.previousElementSibling as HTMLElement, own.nextElementSibling, own.parentElement!];
    const measure = () => {
      const others = [...page.children].filter((c) => c !== list && c !== next).reduce((sum, c) => sum + c.getBoundingClientRect().width, 0);
      setRoom(page.clientWidth - others - 1); // the line itself
      if (width === undefined) {
        setUsual(list.clientWidth);
      }
    };
    list.style.width = width === undefined || room === 0 ? "" : `${now}rem`;
    measure();
    const observer = new ResizeObserver(measure);
    [...page.children, page].forEach((c) => observer.observe(c));
    return () => observer.disconnect();
  }); // each time: what is next to the list can be another one
  useEffect(() => {
    const list = line.current!.parentElement!.previousElementSibling as HTMLElement;
    return () => {
      list.style.width = "";
    };
  }, []);

  const before = useRef(width);
  const moving = useRef(false);
  return (
    <Divider
      ref={line}
      label={t.frame.listWidth}
      hint={t.frame.listWidthHint}
      value={(width === undefined ? usual / rem : now) * rem}
      min={leastList * rem}
      max={most * rem}
      onMove={(to) => {
        if (!moving.current) {
          moving.current = true;
          before.current = width;
        }
        wanted.set(to / rem);
      }}
      onDone={(to) => {
        const back = moving.current ? before.current : width;
        moving.current = false;
        store(to === undefined ? back : to / rem);
      }}
      onReset={() => store(undefined)}
    />
  );
}
