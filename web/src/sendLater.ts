// When to send a message. All times are in the time zone of the browser.

const morning = 8; // o'clock

function at(now: Date, days: number): Date {
  // By the calendar, because a day can have 23 or 25 hours.
  return new Date(now.getFullYear(), now.getMonth(), now.getDate() + days, morning);
}

export const tomorrowMorning = (now: Date) => at(now, 1);

/** The next Monday that is not today. */
export const mondayMorning = (now: Date) => at(now, (8 - now.getDay()) % 7 || 7);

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
