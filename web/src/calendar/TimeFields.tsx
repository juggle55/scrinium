import { useMemo, useRef, useState } from "react";
import { t } from "../i18n";
import { Field, Input, Select } from "../ui/Field";
import { isDay, weekday } from "./dates.ts";
import { monthlyChoices, ownZone, position, toRule, type RepeatValues, type Values } from "./form.ts";
import { formatDay, longDay } from "./format.ts";
import { describeRule, nthWeekday, sayRule } from "./words.ts";

// Fields for days, time zones and repetition, which events and tasks have.

const browserZones = Intl.supportedValuesOf("timeZone");

/** Keeps what the user is typing until it is a date: browsers report years such as 0002. */
export function DateInput({ value, min, label, onChange }: { value: string; min?: string; label?: string; onChange: (day: string) => void }) {
  const [typed, setTyped] = useState(value);
  const shown = useRef(value);
  if (shown.current !== value) {
    shown.current = value;
    setTyped(value);
  }
  return (
    <Input
      type="date"
      required
      aria-label={label}
      min={min}
      value={typed}
      onChange={(e) => {
        setTyped(e.target.value);
        if (isDay(e.target.value)) {
          shown.current = e.target.value;
          onChange(e.target.value);
        }
      }}
    />
  );
}

export function TimeZone({ value, known, onChange }: { value: string; known: string[]; onChange: (zone: string) => void }) {
  const zones = useMemo(() => [...new Set([...known, "UTC", ...browserZones])], [known.join()]);
  const label = (zone: string) => (zone === ownZone ? t.form.ownZone : zone === "" ? t.form.noZone : zone.replaceAll("_", " "));
  return (
    <Field label={t.form.timeZone}>
      <Select value={value} onChange={(e) => onChange(e.target.value)}>
        {zones.map((zone) => (
          <option key={zone} value={zone}>
            {label(zone)}
          </option>
        ))}
      </Select>
    </Field>
  );
}

type RepetitionProps = { v: RepeatValues; set: (patch: Partial<RepeatValues>) => void; rule: string; keep: boolean; timeZone: string };

export function Repetition({ v, set, rule, keep, timeZone }: RepetitionProps) {
  const day = weekday(v.startDay) - 1;
  // 2024-01-01 was a Monday.
  const dayName = (i: number, style: "long" | "short") => formatDay(`2024-01-0${i + 1}`, { weekday: style });
  const number = (text: string) => Math.min(999, Math.max(1, Math.floor(Number(text)) || 1));
  return (
    <fieldset className="space-y-3">
      <Field label={t.form.repeat}>
        <Select value={v.unit} onChange={(e) => set({ unit: e.target.value as Values["unit"] })}>
          {keep && <option value="keep">{t.form.keepRepeat({ rule: describeRule(rule, timeZone, (d) => formatDay(d, longDay)) })}</option>}
          {(["", "day", "week", "month", "year"] as const).map((unit) => (
            <option key={unit} value={unit}>
              {t.form.units[unit || "none"]}
            </option>
          ))}
        </Select>
      </Field>
      {v.unit !== "" && v.unit !== "keep" && (
        <div className="space-y-3 border-l-2 border-line pl-3">
          <label className="flex items-center gap-2 font-medium">
            {t.form.every}
            <Input
              type="number"
              min={1}
              max={999}
              value={v.interval}
              onChange={(e) => set({ interval: number(e.target.value) })}
              className="!w-20"
            />
            {t.form.unitsAfter[v.unit]}
          </label>
          {v.unit === "week" && (
            <div role="group" aria-label={t.form.onDays} className="flex flex-wrap gap-1">
              {[0, 1, 2, 3, 4, 5, 6].map((i) => {
                const chosen = v.weekdays.includes(i);
                return (
                  <button
                    key={i}
                    type="button"
                    aria-label={dayName(i, "long")}
                    aria-pressed={chosen}
                    onClick={() => {
                      const weekdays = chosen ? v.weekdays.filter((d) => d !== i) : [...v.weekdays, i];
                      set({ weekdays: weekdays.length > 0 ? weekdays : [day] });
                    }}
                    className="h-11 min-w-11 flex-1 rounded-control border border-line-strong px-1 text-13 max-md:h-12 aria-pressed:border-accent aria-pressed:bg-accent aria-pressed:text-on-accent"
                  >
                    {dayName(i, "short")}
                  </button>
                );
              })}
            </div>
          )}
          {v.unit === "month" && (
            <Select
              aria-label={t.form.monthly}
              value={v.monthly}
              onChange={(e) => set({ monthly: e.target.value as Values["monthly"] })}
            >
              {monthlyChoices(v.startDay).map((choice) => (
                <option key={choice} value={choice}>
                  {choice === "date"
                    ? t.form.sameDate({ day: String(Number(v.startDay.slice(8))) })
                    : t.form.sameWeekday({ weekday: nthWeekday(choice === "lastWeekday" ? -1 : (position(v.startDay) as 1 | 2 | 3 | 4), day) })}
                </option>
              ))}
            </Select>
          )}
          <Field label={t.form.ends}>
            <Select value={v.ends} onChange={(e) => set({ ends: e.target.value as Values["ends"] })}>
              {(["never", "until", "count"] as const).map((kind) => (
                <option key={kind} value={kind}>
                  {t.form.endKinds[kind]}
                </option>
              ))}
            </Select>
          </Field>
          {v.ends === "until" && <DateInput label={t.form.lastDay} min={v.startDay} value={v.until} onChange={(until) => set({ until })} />}
          {v.ends === "count" && (
            <Input
              type="number"
              min={1}
              max={999}
              aria-label={t.form.times}
              value={v.count}
              onChange={(e) => set({ count: number(e.target.value) })}
            />
          )}
          <p className="text-muted">{sayRule(toRule(v, (d) => formatDay(d, longDay)))}</p>
        </div>
      )}
    </fieldset>
  );
}
