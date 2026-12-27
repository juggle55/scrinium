// When to send a message, and when one comes back that was put away. All times are in the time
// zone of the browser.

const morning = 8; // o'clock
const weekendMorning = 9;
const evening = 18;

function at(now: Date, days: number, hour = morning): Date {
  // By the calendar, because a day can have 23 or 25 hours.
  return new Date(now.getFullYear(), now.getMonth(), now.getDate() + days, hour);
}

export const tomorrowMorning = (now: Date) => at(now, 1);

/** The next Monday that is not today. */
export const mondayMorning = (now: Date) => at(now, (8 - now.getDay()) % 7 || 7);

type Preset<Name extends string> = { name: Name; date: Date };

/** When to send something. On Sundays, tomorrow is Monday. */
export const sendPresets = (now: Date): Preset<"tomorrow" | "monday">[] => [
  { name: "tomorrow", date: tomorrowMorning(now) },
  ...(now.getDay() === 0 ? [] : [{ name: "monday" as const, date: mondayMorning(now) }]),
];

/** When something can come back that is put away. Leaves out what is over, or the same as another one. */
export function awayPresets(now: Date): Preset<"evening" | "tomorrow" | "weekend" | "week">[] {
  const day = now.getDay();
  const tonight = at(now, 0, evening);
  return [
    ...(tonight > now ? [{ name: "evening" as const, date: tonight }] : []),
    { name: "tomorrow", date: tomorrowMorning(now) },
    ...(day === 0 || day === 6 ? [] : [{ name: "weekend" as const, date: at(now, 6 - day, weekendMorning) }]),
    ...(day === 0 ? [] : [{ name: "week" as const, date: mondayMorning(now) }]),
  ];
}

const daySeconds = 86_400;
/** After how many days to remind of a message that nobody has answered. */
export const waitDays = [3, 7];
export const afterDays = (days: number) => ({ afterSeconds: days * daySeconds });
export const daysOf = (afterSeconds: number) => Math.max(1, Math.round(afterSeconds / daySeconds));

/** The value of a field for date and time. */
export function toField(date: Date): string {
  const two = (n: number) => String(n).padStart(2, "0");
  return `${date.getFullYear()}-${two(date.getMonth() + 1)}-${two(date.getDate())}T${two(date.getHours())}:${two(date.getMinutes())}`;
}

/** Reads the field. Without a time from now on, it returns undefined. */
export function fromField(value: string, now: Date): Date | undefined {
  const date = new Date(value); // without a zone, it is the local time
  return date.getTime() > now.getTime() ? date : undefined;
}
