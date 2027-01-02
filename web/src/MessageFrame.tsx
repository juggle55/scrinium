import { useEffect, useRef, useState } from "react";
import { fitting, type Fitting } from "./fitMessage.ts";
import { t } from "./i18n";
import { paper } from "./themes/paper.ts";

const first = 160;
/** A message can make its height depend on that of the frame, and would grow forever. */
const maxChanges = 20;

type Props = {
  srcDoc: string;
  /** As high as the message, for several below each other. Otherwise the frame fills the room there is. */
  whole: boolean;
  /** Make it fit if it is too wide. Only with whole, because we have to look inside. */
  fit?: boolean;
};

/**
 * Shows the HTML of a message. The sandbox allows no scripts, and the policy in
 * the page allows nothing to be loaded.
 *
 * Usually it has no origin either, so it could reach neither the page around it
 * nor the API. For its height we have to look inside, which takes our origin.
 * Without scripts, that gives the message nothing.
 */
export default function MessageFrame({ srcDoc, whole, fit = false }: Props) {
  const [height, setHeight] = useState(first);
  /** Whether it looks different from how it came, or would. */
  const [fitted, setFitted] = useState(false);
  const [original, setOriginal] = useState(false);
  const inside = useRef<Fitting>(undefined);
  const active = useRef(fit);
  active.current = fit && !original;
  const observer = useRef<ResizeObserver>(undefined);
  const frame = useRef<HTMLIFrameElement>(null);
  useEffect(() => {
    // The message can be loaded before this runs. In development, React also clears up once and begins again, and nobody would
    // measure the height any more.
    if (observer.current && frame.current) {
      watch(frame.current);
    }
    return () => observer.current?.disconnect();
  }, []);

  function watch({ contentDocument: page }: HTMLIFrameElement) {
    observer.current?.disconnect();
    const root = page?.documentElement;
    if (!root) {
      return;
    }
    let changes = 0;
    let last = 0;
    let width = root.clientWidth;
    inside.current = fitting(page);
    const makeFit = () => active.current && inside.current?.fit() && setFitted(true);
    makeFit();
    observer.current = new ResizeObserver(() => {
      if (root.clientWidth !== width) {
        // The phone was turned: it begins anew.
        width = root.clientWidth;
        changes = 0;
        inside.current?.undo();
        makeFit();
      } else if (changes < maxChanges) {
        makeFit(); // what was folded may be wider
      }
      const bar = root.scrollWidth > root.clientWidth ? 18 : 0; // too wide, so it scrolls sideways
      const next = Math.ceil(root.getBoundingClientRect().height) + bar;
      if (next !== last && changes++ < maxChanges) {
        last = next;
        setHeight(Math.max(next, 40));
      }
      if (changes >= maxChanges) {
        root.style.overflowY = "auto";
      }
    });
    observer.current.observe(root);
  }

  function toggle() {
    active.current = original;
    if (original) {
      inside.current?.fit();
    } else {
      inside.current?.undo();
    }
    setOriginal(!original);
  }

  const common = "allow-popups allow-popups-to-escape-sandbox";
  return whole ? (
    <>
      {fit && fitted && (
        <div className="flex justify-end px-5 md:px-6">
          <button type="button" onClick={toggle} className="min-h-11 text-13 text-accent underline max-md:min-h-12">
            {original ? t.message.fitScreen : t.message.originalSize}
          </button>
        </div>
      )}
      <iframe
        ref={frame}
        title={t.message.text}
        sandbox={`${common} allow-same-origin`}
        referrerPolicy="no-referrer"
        srcDoc={srcDoc}
        onLoad={(e) => watch(e.currentTarget)}
        style={{ height, backgroundColor: paper.background }}
        className="block w-full wide:rounded-row"
      />
    </>
  ) : (
    // In a low window and on phones, the page around it scrolls as well, so that it has enough room.
    <iframe
      title={t.message.text}
      sandbox={common}
      referrerPolicy="no-referrer"
      srcDoc={srcDoc}
      style={{ backgroundColor: paper.background }}
      className="block w-full flex-1 wide:rounded-row"
    />
  );
}
