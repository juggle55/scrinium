import { useState, type ReactNode } from "react";
import { closeDialog } from "./actions";
import { currentZone } from "./calendar/zone.ts";
import { t } from "./i18n";
import { Buttons, Modal } from "./Modal";
import { fromField, toField } from "./sendLater.ts";
import { Button } from "./ui/Button";
import { errorText } from "./ui/classes";
import { Field, Input } from "./ui/Field";

type Props = {
  title: string;
  /** What one click chooses. The detail says when that is. */
  presets: { label: string; detail?: string; pick: () => void }[];
  /** What the field for another time has at first. */
  start: Date;
  /** What the button says that takes that time. */
  submit: string;
  onPick: (at: string) => void;
  /** Below the field, after the time zone. */
  note?: string;
  /** Next to the button. */
  children?: ReactNode;
};

/** Asks for a time: one of a few, or any other from now on. */
export function PickTime({ title, presets, start, submit, onPick, note, children }: Props) {
  const [now] = useState(() => new Date());
  const [value, setValue] = useState(() => toField(start));
  const [wrong, setWrong] = useState(false);
  return (
    <Modal title={title}>
      <div className="flex flex-col gap-2">
        {presets.map(({ label, detail, pick }, i) => (
          <Button
            key={label}
            autoFocus={i === 0}
            onClick={() => {
              closeDialog();
              pick();
            }}
            className="flex-wrap !justify-between"
          >
            <span>{label}</span>
            {detail && <span className="font-normal text-muted">{detail}</span>}
          </Button>
        ))}
      </div>
      <form
        className="space-y-3"
        onSubmit={(e) => {
          e.preventDefault();
          const date = fromField(value, new Date());
          if (date) {
            closeDialog();
            onPick(date.toISOString());
          } else {
            setWrong(true);
          }
        }}
      >
        <Field label={t.later.other}>
          <Input
            type="datetime-local"
            value={value}
            min={toField(now)}
            onChange={(e) => {
              setValue(e.target.value);
              setWrong(false);
            }}
          />
        </Field>
        {wrong && (
          <p role="alert" className={`text-14 ${errorText}`}>
            {t.later.past}
          </p>
        )}
        <p className="text-12 text-muted">
          {t.later.zone({ zone: currentZone() })} {note}
        </p>
        <Buttons>
          {children}
          <Button kind="main" type="submit">
            {submit}
          </Button>
        </Buttons>
      </form>
    </Modal>
  );
}
