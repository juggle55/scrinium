// Dragging messages and contacts, with what browsers have for a mouse or a pen, and with a finger that holds them. What
// happens after that is decided in drop.ts.

import { useEffect, useRef, useState, type DragEvent, type HTMLAttributes, type PointerEvent } from "react";
import { act, moveEach, putAway, remove, showDialog, star, tagMessages, type Target } from "./actions";
import { putInto } from "./contacts/changeGroups";
import { moveContact } from "./contacts/move";
import { outcomeOf, type Dragged, type DropTarget, type Outcome } from "./drop.ts";
import { accountsQuery, addressBooksQuery, mailboxesQuery } from "./queries";
import { holdTime, holdTouch, shaking } from "./holding.ts";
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

type Start = () => Drag & { label: string };

/** For the rows: a finger that holds one selects no text. */
export const holdable = "[@media(hover:none)]:select-none [-webkit-touch-callout:none] data-lifted:opacity-50";

/**
 * What has to be on a row so that it can be dragged. label is what follows the pointer. onHeld is for a finger that has
 * held it and not moved. What the row is in needs useHoldable.
 */
export function draggable(start: Start, onHeld?: () => void) {
  return {
    // This comes before the browser decides what the pointer does.
    onPointerDown: (e: PointerEvent<HTMLElement>) => {
      const finger = e.pointerType === "touch";
      e.currentTarget.draggable = !finger;
      if (finger) {
        hold(e, start, onHeld);
      }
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

/** What follows the pointer. It is out of sight at first. */
function draw(label: string): HTMLElement {
  const element = document.createElement("div");
  element.dataset.dragged = "";
  element.className = "pointer-events-none fixed -top-24 left-0 z-50 max-w-72 truncate rounded-control bg-accent px-3 py-2 text-14 font-medium text-on-accent";
  element.textContent = label;
  document.body.append(element);
  return element;
}

let giveUp = () => {};
/** So often, browsers say where a mouse is, also while it rests. */
const often = 50;

/**
 * Browsers drag nothing with a finger, or each in its own way. So this does it, and tells the elements below the finger
 * the same as browsers do with a mouse. Where the folders have no column, their drawer opens as soon as the finger moves.
 */
function hold(e: PointerEvent<HTMLElement>, start: Start, onHeld?: () => void) {
  giveUp(); // of one that was never let go
  if (!e.isPrimary || (window.visualViewport?.scale ?? 1) > 1.01) {
    return;
  }
  const { pointerId, clientX, clientY, currentTarget: row } = e;
  const life = new AbortController();
  const listen = { signal: life.signal, capture: true };
  let [x, y] = [clientX, clientY];
  let label: HTMLElement | undefined; // since it is held
  let left = false; // the place where it was
  let below: Element | null = null;
  let ticking = 0;

  const data = { types: [type], items: [], files: [], effectAllowed: "move", dropEffect: "none", getData: () => "" };
  const tell = (what: string, element: Element | null, relatedTarget: Element | null = null) => {
    const event = new MouseEvent(what, { bubbles: true, cancelable: true, clientX: x, clientY: y, relatedTarget });
    element?.dispatchEvent(Object.defineProperty(event, "dataTransfer", { value: data }));
  };
  const look = () => {
    const at = document.elementFromPoint(x, y);
    if (at !== below) {
      tell("dragleave", below, at);
      tell("dragenter", at, below);
      below = at;
    }
    tell("dragover", at);
  };
  const trail = () => {
    // Nothing is above a modal dialog but what is in it.
    const home = document.querySelector("dialog[open]") ?? document.body;
    if (label!.parentElement !== home) {
      home.append(label!);
    }
    const { offsetWidth: width, offsetHeight: height } = label!;
    label!.style.top = `${Math.max(8, y - height - 28)}px`; // where the finger does not cover it
    label!.style.left = `${Math.max(8, Math.min(window.innerWidth - width - 8, x - width / 2))}px`;
  };
  const finish = (drop: boolean) => {
    life.abort();
    window.clearTimeout(timer);
    window.clearInterval(ticking);
    giveUp = () => {};
    if (!label) {
      return;
    }
    label.remove();
    delete row.dataset.lifted;
    if (left) {
      look();
      tell(drop ? "drop" : "dragleave", below);
    }
    end();
    if (drop && !left) {
      onHeld?.();
    }
  };
  const timer = window.setTimeout(() => {
    const { label: text, ...drag } = start();
    now = drag;
    label = draw(text);
    row.dataset.lifted = "";
    trail();
    navigator.vibrate?.(10); // not on iPhones
  }, holdTime);
  giveUp = () => finish(false);
  holdTouch(e.target as Element, () => !!label);

  window.addEventListener("pointermove", (m) => {
    if (m.pointerId !== pointerId) {
      return;
    }
    [x, y] = [m.clientX, m.clientY];
    const far = Math.hypot(x - clientX, y - clientY) >= shaking;
    if (!label) {
      if (far) {
        finish(false); // it scrolls, or moves the row aside
      }
      return;
    }
    m.stopPropagation();
    if (far && !left) {
      left = true;
      ticking = window.setInterval(look, often);
      if ([...document.querySelectorAll("[data-menu]")].some((b) => b.checkVisibility())) {
        openedDrawer = true;
        openDrawer();
      }
    }
    trail();
  }, listen);
  window.addEventListener("pointerup", (u) => {
    if (u.pointerId === pointerId) {
      if (label) {
        u.stopPropagation();
        [x, y] = [u.clientX, u.clientY];
      }
      finish(true);
    }
  }, listen);
  window.addEventListener("pointercancel", (c) => c.pointerId === pointerId && finish(false), listen);
  window.addEventListener("contextmenu", (c) => c.preventDefault(), listen);
  // The second finger wants something else, such as to zoom. The first one is on its way here while this begins to listen.
  window.addEventListener("pointerdown", (d) => d.pointerId !== pointerId && finish(false), listen);
}

/** The browser takes a picture of an element, which has to be on the page for that. */
function follow(data: DataTransfer, label: string) {
  const element = draw(label);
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
    case "tag":
      return void tagMessages(what.messages, what.tag, true, true);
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
