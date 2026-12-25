import { useEffect, useRef, type ReactNode } from "react";
import type { EventRefusalReason, Notify, ServerText } from "./api";
import { say, t } from "./i18n";
import { primaryButton, secondaryButton, warningBox } from "./ui/classes";

/** How to save again after the user has decided. */
export type Attempt = { etag?: string; dropMisfits?: boolean; anew?: boolean; notify?: Notify };

type Props = {
  refusal: { error: ServerText; reason: EventRefusalReason; current: { etag: string } | null };
  /** What creating it again would lose. */
  goneText: string;
  busy: boolean;
  /** Keeps the version that is there now. */
  onKeep: () => void;
  onSave: (attempt: Attempt) => void;
  /** Compares both versions. */
  children: ReactNode;
};

/** What to do if something is no longer as it was when the form was opened. */
export default function Decision({ refusal, goneText, busy, onKeep, onSave, children }: Props) {
  const box = useRef<HTMLDivElement>(null);
  useEffect(() => {
    box.current?.scrollIntoView({ block: "nearest" });
  }, [refusal]);
  const { current } = refusal;
  const button = (label: string, attempt: Attempt) => (
    <button type="button" disabled={busy} onClick={() => onSave(attempt)} className={primaryButton}>
      {label}
    </button>
  );
  return (
    <div ref={box} role="alert" className={`${warningBox} scroll-mb-24 space-y-3`}>
      <p className="font-medium">{say(refusal.error)}</p>
      {refusal.reason === "misfits" && (
        <>
          <p>{t.form.misfits}</p>
          {button(t.form.saveAnyway, { dropMisfits: true })}
        </>
      )}
      {refusal.reason === "deleted" && (
        <>
          <p>{goneText}</p>
          {button(t.form.createAgain, { anew: true })}
        </>
      )}
      {refusal.reason === "changed" && current && (
        <>
          <p>{t.form.conflict}</p>
          {children}
          <div className="flex flex-wrap gap-2">
            <button type="button" onClick={onKeep} className={secondaryButton}>
              {t.form.keepOther}
            </button>
            {button(t.form.overwrite, { etag: current.etag })}
          </div>
        </>
      )}
    </div>
  );
}

/** A field as it was, as it is there now, and as it would be after saving. */
export type Compared = { label: string; before: string; there: string; after: string };

/** Every field that either side has changed. */
export function Comparison({ fields }: { fields: Compared[] }) {
  return (
    <dl className="space-y-2">
      {fields
        .filter(({ before, there, after }) => there !== before || after !== there)
        .map(({ label, there, after }) => (
          <div key={label}>
            <dt className="font-medium">{label}</dt>
            <dd className="grid grid-cols-[auto_1fr] gap-x-2">
              <span>{t.form.there}:</span>
              <span className="min-w-0 break-words whitespace-pre-wrap">{there || t.form.nothing}</span>
              <span>{t.form.yours}:</span>
              <span className="min-w-0 break-words whitespace-pre-wrap">{after || t.form.nothing}</span>
            </dd>
          </div>
        ))}
    </dl>
  );
}
