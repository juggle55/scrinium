import { useEffect, type ComponentProps, type ReactNode, type RefObject } from "react";
import type { UseMutationResult } from "@tanstack/react-query";
import { isNotFound } from "./api";
import Decision, { Comparison, type Attempt, type Compared } from "./Decision";
import { Panel } from "./frame/Panel";
import { t } from "./i18n";
import { Failure } from "./parts";
import { useKeyboard } from "./screen";
import { Button } from "./ui/Button";
import { errorBox } from "./ui/classes";

// What the forms for events, tasks and contacts have in common.

/** What the button on top does. It asks the form, which knows whether something would be lost. */
export type Close = RefObject<() => void>;

/** The panel around a form. */
export function FormPanel({ close, ...rest }: Omit<ComponentProps<typeof Panel>, "onClose" | "covered" | "named" | "heads"> & { close: Close }) {
  const covered = useKeyboard();
  useEffect(() => {
    if (covered > 0) {
      document.activeElement?.scrollIntoView({ block: "nearest" });
    }
  }, [covered]);
  return <Panel named heads covered={covered} onClose={() => close.current()} {...rest} />;
}

/** In place of the form, if there is nothing to change. */
export const NotLoaded = ({ error, gone }: { error: Error; gone: string }) => (
  <p role="alert" className={`${errorBox} m-5`}>
    {isNotFound(error) ? gone : error.message}
  </p>
);

type Props = {
  onSave: () => void;
  /** Escape does the same. */
  onCancel: () => void;
  saving: boolean;
  /** What the button says that saves. */
  label?: string;
  /** Nothing can be saved for now. */
  blocked?: boolean;
  readOnly?: boolean;
  /** For a place that is wider than a panel at the side. */
  roomy?: boolean;
  children: ReactNode;
};

/** The fields, and the buttons below them that stay in view. Ctrl and Enter save, too. */
export function PanelForm({ onSave, onCancel, saving, label = t.form.save, blocked = false, readOnly = false, roomy = false, children }: Props) {
  const buttons = (
    <>
      <Button onClick={onCancel}>{readOnly ? t.close : t.cancel}</Button>
      {!readOnly && (
        <Button kind="main" type="submit" disabled={saving || blocked}>
          {saving ? t.form.saving : label}
        </Button>
      )}
    </>
  );
  return (
    <form
      className="flex min-h-0 flex-1 flex-col"
      onSubmit={(e) => {
        e.preventDefault();
        if (!saving && !readOnly) {
          onSave();
        }
      }}
      onKeyDown={(e) => {
        if (e.key === "Escape" && !e.defaultPrevented) {
          e.preventDefault();
          onCancel();
        } else if (e.key === "Enter" && (e.ctrlKey || e.metaKey)) {
          e.preventDefault();
          e.currentTarget.requestSubmit();
        }
      }}
    >
      {roomy ? (
        <div className="min-h-0 flex-1 overflow-y-auto px-5 py-5 md:px-6 wide:px-10">
          <div className="max-w-2xl space-y-6">{children}</div>
        </div>
      ) : (
        <div className="min-h-0 flex-1 space-y-4 overflow-y-auto px-5 py-4">{children}</div>
      )}
      <div data-buttons className={`shrink-0 border-t border-line px-5 py-3 ${roomy ? "md:px-6 wide:px-10" : ""}`}>
        <div className={`flex flex-wrap justify-end gap-2 ${roomy ? "max-w-2xl" : ""}`}>{buttons}</div>
      </div>
    </form>
  );
}

type NotSavedProps<Current> = {
  save: UseMutationResult<unknown, Error, Attempt>;
  /** If the server wants a decision. */
  refusal: (Omit<ComponentProps<typeof Decision>["refusal"], "current"> & { current: Current | null }) | undefined;
  /** What creating it again would lose. */
  goneText: string;
  /** Keeps the version that is there now. */
  onKeep: () => void;
  compare: (current: Current) => Compared[];
};

/** Why something was not saved, and what can be done about it. */
export function NotSaved<Current extends { etag: string }>({ save, refusal, goneText, onKeep, compare }: NotSavedProps<Current>) {
  if (!refusal) {
    return save.isError && <Failure>{save.error.message}</Failure>;
  }
  return (
    <Decision refusal={refusal} goneText={goneText} busy={save.isPending} onKeep={onKeep} onSave={(attempt) => save.mutate({ ...save.variables, ...attempt })}>
      {refusal.current && <Comparison fields={compare(refusal.current)} />}
    </Decision>
  );
}
