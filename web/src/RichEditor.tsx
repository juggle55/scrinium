import { useEffect, useImperativeHandle, useLayoutEffect, useRef, useState, type Ref } from "react";
import { createPortal } from "react-dom";
import { api, type RichImage, type RichText, type Upload } from "./api";
import { t } from "./i18n";
import { isPicture } from "./images.ts";
import { ImageBar, LinkBar } from "./RichBars";
import { gapAt, isTidy, markImage, read, redraw, render, select, selection, touch } from "./richDom.ts";
import { breakLine, ownType, step, toClipboard, wantedBy } from "./richInput.ts";
import * as rich from "./richText.ts";
import type { Looks, Mark, Range, State } from "./richText.ts";
import { errorText } from "./ui/classes";
import { moveFocus } from "./ui/focus.ts";
import { IconButton } from "./ui/IconButton";
import type { IconName } from "./ui/icons.ts";

type Props = {
  value: RichText;
  onChange: (doc: RichText) => void;
  label: string;
  /** Where its buttons go: a bar that stays in view while the text scrolls. */
  bar: HTMLElement | null;
  /** Puts the caret at the start. */
  autoFocus: boolean;
  /** Where the caret goes instead. */
  place?: Range;
  /** Called whenever the selection moves. */
  onPlace?: (range: Range) => void;
  /** For inserting text from outside, where the caret is. */
  handle?: Ref<{ insert: (doc: RichText) => void }>;
  /** Without it, there are no images, as in templates. */
  images?: Images;
};

export type Images = {
  /** Those that the text can have. */
  own: Upload[];
  /** Makes an image smaller and stores it. Returns nothing if that did not work, which the form says. */
  add: (file: File) => Promise<Upload | undefined>;
  /** Attaches the original of an image, if it is still here. */
  original: (upload: number) => (() => void) | undefined;
  /** Something is over the text that would be dropped into it, and not attached. */
  onDrag: (over: boolean) => void;
};

const maxSteps = 200;
const typingPause = 1000;

/**
 * A field for formatted text. The text is a structure of our own (richText.ts),
 * and the page only shows it. Ordinary typing is left to the browser, so that
 * suggestions and input methods work, and is read from the page afterwards.
 * Everything else changes the structure.
 */
export default function RichEditor({ value, onChange, label, bar, autoFocus, place, onPlace, images, handle }: Props) {
  const root = useRef<HTMLDivElement>(null);
  const state = useRef<State>({ doc: value, range: rich.at(0, 0) });
  const composing = useRef(false);
  const observer = useRef<MutationObserver>(undefined);
  /** For the next character, after a button without a selection. */
  const looks = useRef<Looks>(undefined);
  const history = useRef<{ undo: State[]; redo: State[]; typed: number }>({ undo: [], redo: [], typed: 0 });
  const [range, setRange] = useState<Range>(rich.at(0, 0));
  const [, setTurn] = useState(0); // draws the buttons again
  const [link, setLink] = useState<{ text: string; range: Range; bad?: boolean }>();
  const [failed, setFailed] = useState("");
  const [gap, setGap] = useState<number>();
  const picker = useRef<HTMLInputElement>(null);
  const altField = useRef<HTMLInputElement>(null);
  /** What a new image shows is asked for at once, as soon as its bar is there. */
  const describe = useRef(false);
  const latestImages = useRef(images);
  latestImages.current = images;
  const latest = useRef(onChange);
  latest.current = onChange;
  const latestPlace = useRef(onPlace);
  latestPlace.current = onPlace;
  useEffect(() => {
    latestPlace.current?.(range); // in braces: what it returns is no cleanup
  }, [range]);

  /** Shows a state. Nothing of what we do ourselves counts as a change by the browser. */
  function show(next: State, focus = true) {
    state.current = next;
    render(root.current!, next.doc);
    observer.current?.takeRecords();
    if (focus) {
      select(root.current!, next.range);
    }
    setRange(next.range);
    setTurn((n) => n + 1);
  }

  function remember(typing: boolean) {
    const h = history.current;
    const now = Date.now();
    if (!typing || now - h.typed > typingPause || h.undo.length === 0) {
      h.undo = [...h.undo.slice(1 - maxSteps), state.current];
    }
    h.typed = typing ? now : 0;
    h.redo = [];
  }

  function apply(change: (s: State) => State, typing = false) {
    // The place may have moved without anything else.
    const now = selection(root.current!, state.current.doc);
    if (now) {
      state.current = { ...state.current, range: now };
    }
    const next = change(state.current);
    if (next.doc !== state.current.doc) {
      remember(typing);
      latest.current(next.doc);
    }
    looks.current = undefined;
    show(next);
  }

  function travel(from: "undo" | "redo", to: "undo" | "redo") {
    const h = history.current;
    const next = h[from].pop();
    if (next) {
      h[to].push(state.current);
      h.typed = 0;
      latest.current(next.doc);
      show(next);
    }
  }
  const undo = () => travel("undo", "redo");
  const redo = () => travel("redo", "undo");

  /** Puts images where the caret is by then, or in front of a line, one after the other. */
  async function addImages(files: File[], block?: number) {
    setFailed("");
    let added = 0;
    for (const file of files) {
      const upload = await latestImages.current?.add(file);
      if (!upload || !root.current) {
        continue; // the form has gone, or says what is wrong
      }
      const image = [rich.imageBlock(upload.id)];
      const where = block === undefined ? undefined : Math.min(block + added, state.current.doc.length);
      apply((s) => (where === undefined ? rich.insertDoc(s, image) : rich.insertBefore(s, image, where)));
      added++;
    }
    if (added === 1) {
      describe.current = true;
      setTurn((n) => n + 1);
    }
  }

  /** Changes the chosen image, while the focus is somewhere else. */
  function changeImage(patch: Partial<RichImage>, typing = false) {
    const next = rich.changeImage(state.current, state.current.range.from.block, patch);
    remember(typing);
    latest.current(next.doc);
    show(next, false);
  }
  /** From the bar back into the text. */
  function backToText(change?: (s: State) => State) {
    root.current!.focus({ preventScroll: true });
    select(root.current!, state.current.range);
    if (change) {
      apply(change);
    }
  }

  /** Takes over what the browser has changed by itself. An input method also says so when it only ends what is there. */
  function readPage(method = composing.current) {
    const records = observer.current?.takeRecords() ?? [];
    records.forEach((r) => touch(root.current!, r.target));
    const doc = read(root.current!);
    const now = selection(root.current!, doc) ?? rich.at(0, 0);
    if (!method || JSON.stringify(doc) !== JSON.stringify(state.current.doc)) {
      remember(true); // or taking back would do nothing the first time
    }
    state.current = { doc, range: now };
    latest.current(doc);
    if (!composing.current) {
      tidy();
    }
    setRange(now);
  }

  /** Lines that a browser has filled with its own elements are drawn again. */
  function tidy() {
    const { doc, range: now } = state.current;
    const lines = [...root.current!.childNodes];
    const untidy = lines.slice(now.from.block, now.to.block + 1).filter((line) => !isTidy(line));
    if (untidy.length > 0 || lines.length !== doc.length) {
      untidy.forEach(redraw);
      show(state.current);
    } else {
      render(root.current!, doc); // the numbers of a list
      observer.current?.takeRecords();
    }
  }

  const chosen = rich.chosenImage(state.current.doc, range);
  useLayoutEffect(() => {
    markImage(root.current!, chosen ? range.from.block : -1);
    observer.current?.takeRecords(); // that was not the browser
    if (describe.current && altField.current) {
      describe.current = false;
      altField.current.focus();
    }
  });

  useImperativeHandle(handle, () => ({
    // What is selected stays: a template never replaces what was written.
    insert: (doc) => backToText((s) => rich.insertDoc({ ...s, range: { from: s.range.to, to: s.range.to } }, doc)),
  }));

  const handlers = useRef({ apply, undo, redo, readPage, tidy });
  handlers.current = { apply, undo, redo, readPage, tidy };

  useLayoutEffect(() => {
    const page = root.current!;
    render(page, state.current.doc);
    // It can report before the event comes, because other listeners run first.
    observer.current = new MutationObserver((records) => records.forEach((r) => touch(page, r.target)));
    observer.current.observe(page, { childList: true, characterData: true, subtree: true, attributes: true });
    if (autoFocus || place) {
      const { doc } = state.current;
      page.focus({ preventScroll: true });
      select(page, place ? { from: rich.clamp(doc, place.from), to: rich.clamp(doc, place.to) } : rich.at(0, 0));
    }

    // React's own event comes from other ones, and does not say what happens.
    const before = (e: InputEvent) => {
      if (e.isComposing || composing.current || !e.cancelable) {
        return; // read afterwards
      }
      const wanted = wantedBy(e, page, state.current, looks.current);
      if (!wanted) {
        return; // the browser does it
      }
      e.preventDefault();
      if (wanted === "undo" || wanted === "redo") {
        handlers.current[wanted]();
      } else if (wanted !== "nothing") {
        handlers.current.apply(wanted.change, wanted.typing);
      }
    };
    const input = () => handlers.current.readPage();
    const start = () => {
      // An input method, which is also the keyboard of most phones, writes in the place of what is selected. That would be the
      // image, and nobody can stop it. So it gets a line below, as for keys.
      const { doc } = state.current;
      const now = selection(page, doc);
      if (now && rich.chosenImage(doc, now)) {
        handlers.current.apply((s) => rich.splitBlock(s));
      }
      composing.current = true;
    };
    const end = () => {
      composing.current = false;
      handlers.current.readPage(true);
    };
    const moved = () => {
      const now = composing.current ? null : selection(page, state.current.doc);
      if (now) {
        const old = state.current.range;
        if (JSON.stringify(old) !== JSON.stringify(now)) {
          looks.current = undefined;
          history.current.typed = history.current.typed && rich.isCaret(now) && Math.abs(now.from.offset - old.from.offset) <= 1 ? history.current.typed : 0;
        }
        state.current = { ...state.current, range: now };
        setRange(now);
      }
    };
    page.addEventListener("beforeinput", before);
    page.addEventListener("input", input);
    page.addEventListener("compositionstart", start);
    page.addEventListener("compositionend", end);
    document.addEventListener("selectionchange", moved);
    return () => {
      page.removeEventListener("beforeinput", before);
      page.removeEventListener("input", input);
      page.removeEventListener("compositionstart", start);
      page.removeEventListener("compositionend", end);
      document.removeEventListener("selectionchange", moved);
      observer.current?.disconnect();
    };
  }, []);

  // The value changes from outside, too: another signature.
  useEffect(() => {
    if (value !== state.current.doc) {
      const { range: now } = state.current;
      const next = value.length > 0 ? value : [rich.paragraph()];
      show({ doc: next, range: { from: rich.clamp(next, now.from), to: rich.clamp(next, now.to) } }, document.activeElement === root.current);
    }
  }, [value]);

  async function paste(e: React.ClipboardEvent) {
    e.preventDefault();
    e.stopPropagation();
    setFailed("");
    const data = e.clipboardData;
    const plain = data.getData("text/plain");
    const own = data.getData(ownType);
    // Word and others add a picture of the text. The text itself is what was meant.
    const pictures = [...data.files].filter((f) => isPicture(f.type));
    if (images && !own && pictures.length > 0 && !plain.trim()) {
      void addImages(pictures);
      return;
    }
    const html = data.getData("text/html");
    const asText = () => apply((s) => rich.insertDoc(s, plain.replaceAll("\r\n", "\n").split("\n").map((line) => rich.paragraph(line.replaceAll("\t", "    ")))));
    const code = state.current.doc[state.current.range.from.block]?.kind === "code";
    if (plainPaste.current || code || (!own && !html)) {
      plainPaste.current = false;
      asText();
      return;
    }
    if (own) {
      try {
        const doc = rich.cleanDoc(JSON.parse(own), new Set(images?.own.map((u) => u.id)));
        apply((s) => rich.insertDoc(s, doc));
        return;
      } catch {
        // Not ours after all.
      }
    }
    try {
      // The server reads it, as it does with quoted messages. It never becomes part of this page.
      const { rich: doc } = await api.convertText({ html });
      apply((s) => rich.insertDoc(s, doc));
    } catch (err) {
      setFailed(t.editor.pastedPlain({ reason: (err as Error).message }));
      asText();
    }
  }
  /** Ctrl+Shift+V, which the event itself does not say. */
  const plainPaste = useRef(false);

  function copy(e: React.ClipboardEvent, remove: boolean) {
    const now = selection(root.current!, state.current.doc);
    if (!now || (rich.isCaret(now) && !rich.chosenImage(state.current.doc, now))) {
      return;
    }
    e.preventDefault();
    const part = rich.copyRange(state.current.doc, now);
    toClipboard(e.clipboardData, part);
    if (remove) {
      apply((s) => (rich.chosenImage(s.doc, s.range) ? rich.deleteImage(s) : rich.removeRange(s)));
    }
  }

  function mark(m: Mark) {
    const now = selection(root.current!, state.current.doc) ?? state.current.range;
    if (rich.isCaret(now)) {
      const old = looks.current ?? rich.looksAt(state.current.doc, now.from);
      root.current!.focus({ preventScroll: true });
      select(root.current!, now);
      looks.current = { ...old, [m]: !old[m] };
      setTurn((n) => n + 1);
      return;
    }
    apply((s) => rich.toggleMark(s, m));
  }
  const openLink = () => {
    const now = selection(root.current!, state.current.doc) ?? state.current.range;
    setLink({ text: rich.linkAt(state.current.doc, now), range: now });
  };
  function finishLink(address: string) {
    const clean = address.trim() === "" ? "" : rich.cleanLink(address);
    if (address.trim() !== "" && !clean) {
      setLink((l) => l && { ...l, bad: true });
      return;
    }
    const where = link!.range;
    setLink(undefined);
    root.current!.focus({ preventScroll: true });
    select(root.current!, where);
    apply((s) => rich.setLink({ ...s, range: where }, clean));
  }

  function onKeyDown(e: React.KeyboardEvent) {
    const command = (e.ctrlKey || e.metaKey) && !e.altKey;
    const key = e.key.toLowerCase();
    const now = state.current;
    const run = (f: () => void) => {
      e.preventDefault();
      e.stopPropagation();
      f();
    };
    plainPaste.current = command && e.shiftKey && key === "v";
    if (e.nativeEvent.isComposing) {
      return;
    }
    const target = e.shiftKey || command || e.altKey ? undefined : step(root.current!, now, e.key);
    if (target) {
      run(() => {
        select(root.current!, target);
        (root.current!.childNodes[target.from.block] as HTMLElement).scrollIntoView({ block: "nearest" });
      });
      return;
    }
    if (command && key === "z") {
      run(e.shiftKey ? redo : undo);
    } else if (command && key === "y") {
      run(redo);
    } else if (command && !e.shiftKey && key === "b") {
      run(() => mark("bold"));
    } else if (command && !e.shiftKey && key === "i") {
      run(() => mark("italic"));
    } else if (command && !e.shiftKey && key === "k") {
      run(() => (altField.current ? altField.current.focus() : openLink()));
    } else if (e.key === "Enter" && e.shiftKey && !command && !e.altKey) {
      // Safari on a Mac says that it wants a new paragraph.
      run(() => handlers.current.apply(breakLine));
    } else if (e.key === "Tab" && !command && now.doc.slice(now.range.from.block, now.range.to.block + 1).every((b) => rich.isItem(b.kind))) {
      // Elsewhere, Tab leads to the next field as usual. Escape and Tab do so here.
      if (!leaving.current) {
        run(() => apply((s) => rich.indent(s, e.shiftKey ? -1 : 1)));
      }
    }
    leaving.current = e.key === "Escape";
  }
  const leaving = useRef(false);

  const { doc } = state.current;
  const safe = { from: rich.clamp(doc, range.from), to: rich.clamp(doc, range.to) };
  const lines = doc.slice(safe.from.block, safe.to.block + 1);
  const marked = (m: Mark) => (looks.current ? !!looks.current[m] : rich.hasMark(doc, safe, m));
  const is = (kind: RichText[number]["kind"]) => lines.every((b) => b.kind === kind);
  const buttons: { label: string; on: boolean; icon: IconName; run: () => void }[] = [
    { label: `${t.editor.bold} (Ctrl+B)`, on: marked("bold"), icon: "bold", run: () => mark("bold") },
    { label: `${t.editor.italic} (Ctrl+I)`, on: marked("italic"), icon: "italic", run: () => mark("italic") },
    { label: t.editor.strike, on: marked("strike"), icon: "strike", run: () => mark("strike") },
    { label: `${t.editor.link} (Ctrl+K)`, on: rich.linkAt(doc, safe) !== "", icon: "link", run: openLink },
    { label: t.editor.heading, on: is("heading"), icon: "heading", run: () => apply((s) => rich.toggleKind(s, "heading")) },
    { label: t.editor.bullets, on: is("bullet"), icon: "bullets", run: () => apply((s) => rich.toggleKind(s, "bullet")) },
    { label: t.editor.numbers, on: is("number"), icon: "numbers", run: () => apply((s) => rich.toggleKind(s, "number")) },
    { label: t.editor.quote, on: lines.every((b) => b.quote), icon: "quote", run: () => apply(rich.toggleQuote) },
    { label: t.editor.code, on: is("code"), icon: "code", run: () => apply((s) => rich.toggleKind(s, "code")) },
    ...(images ? [{ label: t.editor.image, on: false, icon: "image" as const, run: () => picker.current?.click() }] : []),
  ];
  const original = chosen && images?.original(chosen.upload);

  // Images that are dropped onto the text go between two lines. Other files, and those next to it, are attached.
  const dropsHere = (e: React.DragEvent) => !!images && e.dataTransfer.items.length > 0 && [...e.dataTransfer.items].every((i) => i.kind === "file" && isPicture(i.type));
  const drag = {
    onDragOver: (e: React.DragEvent) => {
      if (dropsHere(e)) {
        e.preventDefault();
        images?.onDrag(true);
        setGap(gapAt(root.current!, e.clientY).top);
      }
    },
    onDragLeave: (e: React.DragEvent) => {
      if (!e.currentTarget.contains(e.relatedTarget as Node | null)) {
        images?.onDrag(false);
        setGap(undefined);
      }
    },
    onDrop: (e: React.DragEvent) => {
      const here = gap !== undefined;
      images?.onDrag(false);
      setGap(undefined);
      if (here) {
        e.preventDefault(); // the form does not attach them
        void addImages([...e.dataTransfer.files], gapAt(root.current!, e.clientY).block);
      }
    },
  };
  return (
    <div className="flex min-h-40 flex-1 flex-col gap-2">
      {bar &&
        createPortal(
          <>
            {link && (
              <LinkBar
                address={link.text}
                bad={!!link.bad}
                onChange={(text) => setLink({ ...link, text, bad: false })}
                onDone={finishLink}
                onCancel={() => {
                  setLink(undefined);
                  root.current!.focus();
                  select(root.current!, link.range);
                }}
              />
            )}
            {chosen && (
              <ImageBar
                image={chosen}
                altField={altField}
                onChange={changeImage}
                onDone={() => backToText()}
                onRemove={() => backToText(rich.deleteImage)}
                onOriginal={
                  original &&
                  (() => {
                    backToText(rich.deleteImage);
                    original();
                  })
                }
              />
            )}
            {images && (
              <input
                ref={picker}
                type="file"
                accept="image/png,image/jpeg,image/gif,image/webp"
                multiple
                hidden
                data-image-picker
                onChange={(e) => {
                  void addImages([...(e.target.files ?? [])]);
                  e.target.value = "";
                }}
              />
            )}
            <div role="toolbar" aria-label={t.editor.label} onKeyDown={moveFocus} className="flex overflow-x-auto [scrollbar-width:none]">
              {buttons.map((b) => (
                <IconButton
                  key={b.label}
                  icon={b.icon}
                  label={b.label}
                  pressed={b.on}
                  onPointerDown={(e) => e.preventDefault()} // keeps the selection
                  onMouseDown={(e) => e.preventDefault()}
                  onClick={b.run}
                />
              ))}
            </div>
          </>,
          bar,
        )}
      {failed && (
        <p role="alert" className={`text-14 ${errorText}`}>
          {failed}
        </p>
      )}
      <p role="status" className="sr-only">
        {chosen && t.editor.imageChosen({ what: chosen.alt || t.editor.noAlt })}
      </p>
      <div className="relative flex flex-1 flex-col" {...drag}>
        {gap !== undefined && <div aria-hidden data-gap className="pointer-events-none absolute inset-x-2 z-10 h-0.75 -translate-y-1/2 rounded-full bg-accent" style={{ top: gap }} />}
        <div
          ref={root}
          contentEditable
          suppressContentEditableWarning
          role="textbox"
          aria-multiline="true"
          aria-label={label}
          spellCheck
          data-editor
          onKeyDown={onKeyDown}
          onPaste={(e) => void paste(e)}
          onCopy={(e) => copy(e, false)}
          onCut={(e) => copy(e, true)}
          onPointerDown={(e) => {
            const line = e.target instanceof HTMLImageElement ? e.target.parentElement : null;
            if (line?.dataset.kind === "image") {
              e.preventDefault();
              root.current!.focus({ preventScroll: true });
              select(root.current!, rich.at([...root.current!.childNodes].indexOf(line), 0));
            }
          }}
          onMouseDown={(e) => e.target instanceof HTMLImageElement && e.preventDefault()}
          className="flex-1 rounded-control border border-line-strong bg-surface-raised px-3 py-2.5 text-16 text-text md:text-14"
        />
      </div>
    </div>
  );
}
