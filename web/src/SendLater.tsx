import { useState } from "react";
import { closeDialog } from "./actions";
import { locale, t } from "./i18n";
import { Buttons, Modal } from "./Modal";
import { Labelled } from "./parts";
import { fromField, mondayMorning, toField, tomorrowMorning } from "./sendLater.ts";
import { errorText, field, primaryButton, secondaryButton } from "./ui/classes";

/** With the day of the week, because that is what people think of. */
export const sendTime = (date: Date) =>
  date.toLocaleString(locale, { weekday: "short", day: "numeric", month: "short", hour: "2-digit", minute: "2-digit" });

/** Asks when to send a message. */
export default function SendLater({ onPick }: { onPick: (at: string) => void }) {
  const [now] = useState(() => new Date());
  const [value, setValue] = useState(() => toField(tomorrowMorning(now)));
  const [wrong, setWrong] = useState(false);
  const pick = (date: Date) => {
    closeDialog();
    onPick(date.toISOString());
  };
  const tomorrow = tomorrowMorning(now);
  const monday = mondayMorning(now);
  const presets = [{ label: t.later.tomorrow, date: tomorrow }, ...(monday.getTime() === tomorrow.getTime() ? [] : [{ label: t.later.monday, date: monday }])];
  return (
    <Modal title={t.later.title}>
      <div className="flex flex-col gap-2">
        {presets.map(({ label, date }, i) => (
          <button key={label} type="button" autoFocus={i === 0} onClick={() => pick(date)} className={`${secondaryButton} flex flex-wrap justify-between gap-x-3`}>
            <span>{label}</span>
            <span className="font-normal text-muted">{sendTime(date)}</span>
          </button>
        ))}
      </div>
      <form
        className="space-y-3"
        onSubmit={(e) => {
          e.preventDefault();
          const date = fromField(value, new Date());
          if (date) {
            pick(date);
          } else {
            setWrong(true);
          }
        }}
      >
        <Labelled label={t.later.other}>
          <input
            type="datetime-local"
            className={field}
            value={value}
            min={toField(now)}
            onChange={(e) => {
              setValue(e.target.value);
              setWrong(false);
            }}
          />
        </Labelled>
        {wrong && (
          <p role="alert" className={`text-14 ${errorText}`}>
            {t.later.past}
          </p>
        )}
        <p className="text-12 text-muted">
          {t.later.zone({ zone: Intl.DateTimeFormat().resolvedOptions().timeZone })} {t.later.server}
        </p>
        <Buttons>
          <button type="submit" className={primaryButton}>
            {t.later.schedule}
          </button>
        </Buttons>
      </form>
    </Modal>
  );
}
