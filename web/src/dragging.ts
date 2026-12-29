// Dragging messages and contacts with a mouse or a pen. What happens after that is decided in drop.ts.

import { useEffect, useRef, useState, type DragEvent, type HTMLAttributes, type PointerEvent } from "react";
import { act, moveEach, putAway, remove, showDialog, star, type Target } from "./actions";
import { putInto } from "./contacts/changeGroups";
import { moveContact } from "./contacts/move";
import { outcomeOf, type Dragged, type DropTarget, type Outcome } from "./drop.ts";
import { accountsQuery, addressBooksQuery, mailboxesQuery } from "./queries";
import { closeDrawer, drawerOpen, openDrawer } from "./router";
import { queryClient } from "./session";
import type { Dropping } from "./ui/dropping.ts";

type Drag = {
  what: Dragged;
  /** Called with the messages that leave their list, before they do. */
  leave?: (gone: Target[]) => void;
};

/** Ours, so that nothing else takes it, and we take nothing from other programs. Pages only learn what is in it after the drop, so `now` has the rest. */
const type = "application/x-scrinium";
let now: Drag | undefined;
let openedDrawer = false;

/** Also closes the drawer if the drag has opened it, and then goes on. */
function end(then = () => {}) {
  now = undefined;
  if (openedDrawer && drawerOpen()) {
    window.addEventListener("popstate", then, { once: true });
    closeDrawer();
  } else {
    then();
  }
  openedDrawer = false;
}

/** What has to be on a row so that it can be dragged. label is what follows the pointer. */
export function draggable(start: () => Drag & { label: string }) {
  return {
    // A finger scrolls, and holding it selects. This comes before the browser decides what the pointer does.
    onPointerDown: (e: PointerEvent<HTMLElement>) => {
      e.currentTarget.draggable = e.pointerType !== "touch";
    },
    onDragStart: (e: DragEvent) => {
      const { label, ...drag } = start();
      now = drag;
      const { what } = drag;
      e.dataTransfer.setData(type, JSON.stringify("contact" in what ? { contact: what.contact.id } : { messages: what.messages.map((m) => m.id) }));
      e.dataTransfer.effectAllowed = "move";
      follow(e.dataTransfer, label);
    },
    onDragEnd: () => end(),
  } satisfies HTMLAttributes<HTMLElement>;
}

/** The browser takes a picture of an element, which has to be on the page for that. */
function follow(data: DataTransfer, label: string) {
  const element = document.createElement("div");
  element.dataset.dragged = "";
  element.className = "fixed -top-24 left-0 max-w-72 truncate rounded-control bg-accent px-3 py-2 text-14 font-medium text-on-accent";
  element.textContent = label;
  document.body.append(element);
  data.setDragImage(element, -12, -8);
  setTimeout(() => element.remove());
}

const ours = (e: DragEvent) => (e.dataTransfer.types.includes(type) ? now : undefined);

const outcome = ({ what }: Drag, target: DropTarget): Outcome =>
  outcomeOf(what, target, {
    accounts: queryClient.getQueryData(accountsQuery.queryKey),
    mailboxes: queryClient.getQueryData(mailboxesQuery.queryKey),
    addressBooks: queryClient.getQueryData(addressBooksQuery.queryKey)?.addressBooks,
  });

const inside = (e: DragEvent) => e.currentTarget.contains(e.relatedTarget as Node | null);

/** What has to be on a row where something can be dropped. Browsers show that nothing is taken unless a page objects. */
export function useDropOn(target: DropTarget): Dropping {
  const [over, setOver] = useState(false);
  const takes = (e: DragEvent) => {
    const drag = ours(e);
    const what = drag && outcome(drag, target);
    return what && what.does !== "nothing" ? { ...drag, what } : undefined;
  };
  const onDragOver = (e: DragEvent) => {
    if (takes(e)) {
      e.preventDefault();
      e.dataTransfer.dropEffect = "move";
      setOver(true);
    }
  };
  return {
    over,
    onDragEnter: onDragOver,
    onDragOver,
    onDragLeave: (e) => !inside(e) && setOver(false),
    onDrop: (e) => {
      setOver(false);
      const drop = takes(e);
      if (drop) {
        e.preventDefault();
        end(() => carryOut(drop.what, drop.leave));
      }
    },
  };
}

/** The same as with the buttons, the dialogs or the form. */
function carryOut(what: Outcome, leave: Drag["leave"] = () => {}) {
  switch (what.does) {
    case "move":
      leave(what.moves.flatMap((m) => m.messages));
      return void moveEach(what.moves);
    case "archive":
    case "junk":
      leave(what.messages);
      return void act(what.messages, what.does);
    case "trash":
      return remove(what.messages, () => leave(what.messages));
    case "flag":
      return void star(what.messages);
    case "putAway":
      return showDialog({
        kind: "putAway",
        onPick: (at) => {
          leave(what.messages);
          void putAway(what.messages, at);
        },
      });
    case "changeBook":
      return void moveContact(what.contact, what.to, what.from);
    case "addMember":
      return void putInto(what.group, what.contact);
  }
}

const restTime = 600;

/** Does something when what is dragged rests on an element: opens what is closed. */
export function useRest(run: (() => void) | undefined): Dropping {
  const timer = useRef<number>(undefined);
  const latest = useRef(run);
  latest.current = run;
  const stop = () => {
    window.clearTimeout(timer.current);
    timer.current = undefined;
  };
  useEffect(() => stop, []);
  return {
    // Not onDragEnter: that also comes when the pointer moves over what is in the element.
    onDragOver: (e) => {
      if (ours(e) && latest.current && timer.current === undefined) {
        timer.current = window.setTimeout(() => now && latest.current?.(), restTime);
      }
    },
    onDragLeave: (e) => !inside(e) && stop(),
    onDrop: stop,
  };
}

/** For the buttons that open the drawer, where the folders have no column. It closes again after the drop. */
export const useRestOpensDrawer = () =>
  useRest(() => {
    openedDrawer = true;
    openDrawer();
  });

const edge = 56;

/** Scrolls an element while something is dragged near its top or bottom. */
export function useEdgeScroll(): Dropping {
  const timer = useRef<number>(undefined);
  const by = useRef(0);
  const stop = () => {
    window.clearInterval(timer.current);
    timer.current = undefined;
  };
  useEffect(() => stop, []);
  return {
    onDragOver: (e) => {
      if (!ours(e)) {
        return;
      }
      const box = e.currentTarget;
      const { top, bottom } = box.getBoundingClientRect();
      by.current = Math.min(0, e.clientY - top - edge) + Math.max(0, e.clientY - bottom + edge);
      // Browsers say far too seldom that nothing has moved.
      timer.current ??= window.setInterval(() => (now ? box.scrollBy(0, by.current / 5) : stop()), 16);
    },
    onDragLeave: (e) => !inside(e) && stop(),
    onDrop: stop,
  };
}
