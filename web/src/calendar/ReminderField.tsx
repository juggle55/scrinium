import { t } from "../i18n";
import { Field, Select } from "../ui/Field";
import { describeReminder } from "./words.ts";

/** Seconds before, or "keep" for what this field cannot show. */
export type Reminder = number | "none" | "keep";

const usual = [0, 5, 10, 15, 30, 60, 120, 1440, 2880, 10080].map((minutes) => minutes * 60);

type Props = {
  value: Reminder;
  /** What was there when the form was opened. It can be chosen again. */
  before: Reminder;
  onChange: (value: Reminder) => void;
  /** Other times to choose from, and how to say them. */
  choices?: number[];
  say?: (seconds: number) => string;
};

/** When to be reminded of an event or a task. */
export function ReminderField({ value, before, onChange, choices = usual, say = describeReminder }: Props) {
  const offered = [...new Set([...choices, ...[before, value].filter((r) => typeof r === "number")])].sort((a, b) => a - b);
  return (
    <Field label={t.form.reminder}>
      <Select value={value} onChange={({ target }) => onChange(/^-?\d+$/.test(target.value) ? Number(target.value) : (target.value as "none" | "keep"))}>
        {before === "keep" ? (
          <option value="keep">{t.form.keepReminder}</option>
        ) : (
          <>
            <option value="none">{t.form.noReminder}</option>
            {offered.map((seconds) => (
              <option key={seconds} value={seconds}>
                {say(seconds)}
              </option>
            ))}
          </>
        )}
      </Select>
    </Field>
  );
}
