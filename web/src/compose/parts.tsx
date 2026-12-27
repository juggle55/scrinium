import { useEffect, useRef, useState, type ReactNode } from "react";
import { t } from "../i18n";
import { Button } from "../ui/Button";
import { warningBox } from "../ui/classes";

// What the form for messages consists of.

/** The state of the draft. Not every time it is stored is worth telling, only the first one, and when it fails. */
export function State({ status, waiting }: { status: "saved" | "changed" | "failed" | "refused" | "gone"; waiting: boolean }) {
  const failed = status === "failed" || status === "refused" || status === "gone";
  const [said, setSaid] = useState("");
  const changed = useRef(false);
  useEffect(() => {
    if (status === "changed") {
      changed.current = true;
    } else if (failed) {
      setSaid(status === "failed" ? t.compose.notSaved : t.compose.notSavedShort);
      changed.current = true;
    } else if (changed.current) {
      setSaid(t.compose.saved);
    }
  }, [status, failed]);
  const text = failed && !waiting ? t.compose.notSavedShort : status === "saved" ? t.compose.saved : t.compose.saving;
  return (
    <span className="min-w-0 flex-1 px-1 text-right text-12 max-md:text-left max-md:text-13 wide:px-1.5">
      <span aria-hidden title={status === "failed" ? t.compose.notSaved : text} data-state={status} className={`line-clamp-2 ${failed && !waiting ? "font-semibold text-danger" : "text-muted"}`}>
        {text}
      </span>
      <span role="status" className="sr-only">
        {said}
      </span>
    </span>
  );
}

/** What the user has to know about the draft. */
export function Notice({ button, onClick, children }: { button?: string; onClick?: () => void; children: ReactNode }) {
  return (
    <div role="status" className={`flex flex-wrap items-center gap-x-4 gap-y-2 ${warningBox}`}>
      <span className="min-w-48 flex-1">{children}</span>
      {button && <Button onClick={onClick}>{button}</Button>}
    </div>
  );
}

/** A field with its name in front. */
export function Line({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="flex items-center gap-3 max-md:gap-2">
      <span aria-hidden className="w-14 shrink-0 text-14 text-muted">
        {label}
      </span>
      {children}
    </div>
  );
}
