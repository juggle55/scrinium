import { useEffect, useRef, useState } from "react";
import { t } from "./i18n";
import { paper } from "./themes/paper.ts";

const first = 160;
/** A message can make its height depend on that of the frame, and would grow forever. */
const maxChanges = 20;

type Props = {
  srcDoc: string;
  /** As high as the message, for several below each other. Otherwise the frame fills the room there is. */
  whole: boolean;
};

/**
 * Shows the HTML of a message. The sandbox allows no scripts, and the policy in
 * the page allows nothing to be loaded.
 *
 * Usually it has no origin either, so it could reach neither the page around it
 * nor the API. For its height we have to look inside, which takes our origin.
 * Without scripts, that gives the message nothing.
 */
export default function MessageFrame({ srcDoc, whole }: Props) {
  const [height, setHeight] = useState(first);
  const observer = useRef<ResizeObserver>(undefined);
  useEffect(() => () => observer.current?.disconnect(), []);

  function watch(frame: HTMLIFrameElement) {
    observer.current?.disconnect();
    const root = frame.contentDocument?.documentElement;
    if (!root) {
      return;
    }
    let changes = 0;
    let last = 0;
    observer.current = new ResizeObserver(() => {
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

  const common = "allow-popups allow-popups-to-escape-sandbox";
  return whole ? (
    <iframe
      title={t.message.text}
      sandbox={`${common} allow-same-origin`}
      referrerPolicy="no-referrer"
      srcDoc={srcDoc}
      onLoad={(e) => watch(e.currentTarget)}
      style={{ height, backgroundColor: paper.background }}
      className="block w-full wide:rounded-row"
    />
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
