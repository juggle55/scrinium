// Fingers for browsers whose tools can only tap: Firefox and WebKit, see otherBrowsers.mjs. This is what a page would
// get from a real one, as far as Scrinium asks for it: events of the pointer and of touch, scrolling where
// `touch-action` allows it, and a click after a tap. A real phone can still do something else.

/** Runs on the page, before anything else. */
export function addFingers() {
  const slop = 10;
  const hold = 500;
  const down = new Map();
  let several = false; // since the first one came down: then nothing is a tap

  // Browsers only know the pointers that are really there.
  const captured = new Map();
  const { setPointerCapture, releasePointerCapture, hasPointerCapture } = Element.prototype;
  const ours = (id) => id >= 1000;
  Element.prototype.setPointerCapture = function (id) {
    return ours(id) ? void captured.set(id, this) : setPointerCapture.call(this, id);
  };
  Element.prototype.releasePointerCapture = function (id) {
    return ours(id) ? void captured.delete(id) : releasePointerCapture.call(this, id);
  };
  Element.prototype.hasPointerCapture = function (id) {
    return ours(id) ? captured.get(id) === this : hasPointerCapture.call(this, id);
  };

  const at = (x, y) => document.elementFromPoint(x, y) ?? document.documentElement;
  const send = (target, event, time) => {
    if (time !== undefined) {
      Object.defineProperty(event, "timeStamp", { value: time });
    }
    return target.dispatchEvent(event);
  };
  const pointer = (type, f, time) => {
    const place = { clientX: f.x, clientY: f.y, screenX: f.x, screenY: f.y };
    const event = new PointerEvent(type, { bubbles: type !== "pointerenter" && type !== "pointerleave", cancelable: type !== "pointercancel", composed: true, pointerId: f.id, pointerType: "touch", isPrimary: f.primary, width: 20, height: 20, pressure: type === "pointerup" ? 0 : 0.5, button: type === "pointermove" ? -1 : 0, buttons: type === "pointerup" || type === "pointercancel" ? 0 : 1, ...place });
    return send(captured.get(f.id) ?? f.target, event, time);
  };
  const touch = (type, f, time) => {
    const touchOf = (g) => ({ identifier: g.id, target: g.target, clientX: g.x, clientY: g.y, pageX: g.x + scrollX, pageY: g.y + scrollY, screenX: g.x, screenY: g.y });
    const there = [...down.values()].filter((g) => g !== f || type !== "touchend").map(touchOf);
    // WebKit lets nobody make a TouchEvent. For who listens, this is the same.
    const event = new UIEvent(type, { bubbles: true, cancelable: true, composed: true, view: window });
    const lists = { touches: there, targetTouches: there.filter((t) => t.target === f.target), changedTouches: [touchOf(f)] };
    Object.entries(lists).forEach(([name, value]) => Object.defineProperty(event, name, { value }));
    return send(f.target, event, time);
  };

  /** Whether a finger scrolls here in this direction, and what. */
  const scrolls = (f, across) => {
    for (let el = f.target; el; el = el.parentElement) {
      const action = getComputedStyle(el).touchAction;
      if (action === "none" || (/pan-|pinch/.test(action) && action !== "manipulation" && !new RegExp(across ? "pan-(x|left|right)" : "pan-(y|up|down)").test(action))) {
        return undefined;
      }
    }
    for (let el = f.target; el; el = el.parentElement) {
      const style = getComputedStyle(el);
      if (across ? /auto|scroll/.test(style.overflowX) && el.scrollWidth > el.clientWidth : /auto|scroll/.test(style.overflowY) && el.scrollHeight > el.clientHeight) {
        return el;
      }
    }
    return document.scrollingElement;
  };

  const start = (x, y, id, time) => {
    const f = { id, x, y, from: [x, y], target: at(x, y), primary: down.size === 0, since: performance.now(), moved: false };
    several = down.size > 0;
    down.set(id, f);
    pointer("pointerdown", f, time);
    f.prevented = !touch("touchstart", f, time);
  };
  const move = (f, x, y, time) => {
    const [dx, dy] = [x - f.x, y - f.y];
    if (dx === 0 && dy === 0) {
      return;
    }
    [f.x, f.y] = [x, y];
    const first = !f.moved && Math.hypot(x - f.from[0], y - f.from[1]) > slop;
    f.moved ||= first;
    if (f.scroller) {
      f.scroller.scrollBy({ left: f.across ? -dx : 0, top: f.across ? 0 : -dy, behavior: "instant" });
      touch("touchmove", f, time);
      return;
    }
    pointer("pointermove", f, time);
    const allowed = touch("touchmove", f, time) && !f.prevented;
    // Only the first movement decides whether the browser scrolls.
    if (first && allowed && down.size === 1) {
      f.across = Math.abs(x - f.from[0]) > Math.abs(y - f.from[1]);
      f.scroller = scrolls(f, f.across);
      if (f.scroller) {
        pointer("pointercancel", f, time);
        captured.delete(f.id);
        f.scroller.scrollBy({ left: f.across ? -dx : 0, top: f.across ? 0 : -dy, behavior: "instant" });
      }
    }
  };
  const end = (f, time) => {
    if (!f.scroller) {
      pointer("pointerup", f, time);
    }
    const allowed = touch("touchend", f, time) && !f.prevented;
    down.delete(f.id);
    captured.delete(f.id);
    if (allowed && !several && !f.moved && performance.now() - f.since < hold && down.size === 0) {
      const place = { bubbles: true, cancelable: true, composed: true, clientX: f.x, clientY: f.y, view: window, detail: 1 };
      if (send(f.target, new MouseEvent("mousedown", place))) {
        f.target.closest("input, textarea, select, button, a[href], [tabindex], [contenteditable]")?.focus({ preventScroll: true });
      }
      send(f.target, new MouseEvent("mouseup", place));
      send(f.target, new PointerEvent("click", { ...place, pointerId: f.id, pointerType: "touch" }));
    }
  };

  let next = 1000;
  /** Where all fingers are now, as [x, y]. None is left after []. */
  window.scriniumFingers = (places, time) => {
    const there = [...down.values()];
    there.slice(places.length).forEach((f) => end(f, time));
    places.forEach(([x, y], i) => (there[i] ? move(there[i], x, y, time) : start(x, y, next++, time)));
  };
}
