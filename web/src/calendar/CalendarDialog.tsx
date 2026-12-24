import { useState } from "react";
import { useMutation } from "@tanstack/react-query";
import { closeDialog, notify } from "../actions";
import { api, type Calendar } from "../api";
import ColorPicker from "../ColorPicker";
import { t } from "../i18n";
import { Buttons, Modal } from "../Modal";
import { Failure, Labelled } from "../parts";
import { colors as presets } from "../presets";
import { reloadCalendar } from "../queries";
import { field, primaryButton } from "../ui";
import { colors } from "./words.ts";

/** Creates a calendar, or changes and deletes one. */
export default function CalendarDialog({ calendar }: { calendar?: Calendar }) {
  const before = { name: calendar?.name ?? "", color: calendar ? colors(calendar.color).backgroundColor : presets[0] };
  const [name, setName] = useState(before.name);
  const [color, setColor] = useState(before.color);
  const [removing, setRemoving] = useState(false);
  const done = () => {
    reloadCalendar();
    closeDialog();
  };
  const save = useMutation({
    mutationFn: () =>
      calendar
        ? api.updateCalendar(calendar.id, {
            ...(name.trim() !== before.name && { name }),
            ...(color !== before.color && { color }),
          })
        : api.createCalendar({ name, color }),
    onSuccess: done,
  });
  const unchanged = !!calendar && name.trim() === before.name && color === before.color;

  if (calendar && removing) {
    return <Removal calendar={calendar} onDone={done} />;
  }
  return (
    <Modal title={calendar ? t.calendar.change : t.calendar.create}>
      <form
        className="space-y-4"
        onSubmit={(e) => {
          e.preventDefault();
          if (unchanged) {
            closeDialog();
          } else if (!save.isPending) {
            save.mutate();
          }
        }}
      >
        <Labelled label={t.calendar.name}>
          <input autoFocus required maxLength={100} value={name} onChange={(e) => setName(e.target.value)} className={field} />
        </Labelled>
        <ColorPicker value={color} onChange={setColor} />
        {save.isError && <Failure>{save.error.message}</Failure>}
        {calendar && (
          <button
            type="button"
            onClick={() => setRemoving(true)}
            className="text-sm font-medium text-red-700 hover:underline dark:text-red-300"
          >
            {t.calendar.remove}
          </button>
        )}
        <Buttons>
          <button type="submit" disabled={save.isPending} className={primaryButton}>
            {calendar ? t.calendar.save : t.calendar.create}
          </button>
        </Buttons>
      </form>
    </Modal>
  );
}

/** Deleting cannot be undone, so the name has to be typed. */
function Removal({ calendar, onDone }: { calendar: Calendar; onDone: () => void }) {
  const [name, setName] = useState("");
  const remove = useMutation({
    mutationFn: () => api.deleteCalendar(calendar.id, name),
    onSuccess: () => {
      onDone();
      notify(t.calendar.removed(calendar.name));
    },
  });
  return (
    <Modal title={t.calendar.remove}>
      <form
        className="space-y-4"
        onSubmit={(e) => {
          e.preventDefault();
          remove.mutate();
        }}
      >
        <p className="text-sm break-words">{t.calendar.removeText(calendar.name)}</p>
        <Labelled label={t.calendar.typeName}>
          <input autoFocus autoComplete="off" value={name} onChange={(e) => setName(e.target.value)} className={field} />
        </Labelled>
        {remove.isError && <Failure>{remove.error.message}</Failure>}
        <Buttons>
          <button
            type="submit"
            disabled={remove.isPending || name.trim() !== calendar.name}
            className="rounded-md bg-red-700 px-3 py-2 text-sm font-medium text-white disabled:opacity-60"
          >
            {t.calendar.removeForGood}
          </button>
        </Buttons>
      </form>
    </Modal>
  );
}
