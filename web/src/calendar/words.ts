// Repetitions, reminders, links and colours, without React.

import { isDay, wall } from "./dates.ts";

const weekdays: Record<string, string> = {
  MO: "Monday",
  TU: "Tuesday",
  WE: "Wednesday",
  TH: "Thursday",
  FR: "Friday",
  SA: "Saturday",
  SU: "Sunday",
};
const months = [
  "January", "February", "March", "April", "May", "June",
  "July", "August", "September", "October", "November", "December",
];
const units: Record<string, string> = { HOURLY: "hour", DAILY: "day", WEEKLY: "week", MONTHLY: "month", YEARLY: "year" };
const positions: Record<string, string> = { 1: "first", 2: "second", 3: "third", 4: "fourth", 5: "fifth", "-1": "last", "-2": "second to last" };

function list(words: string[]): string {
  return words.length < 2 ? words.join("") : `${words.slice(0, -1).join(", ")} and ${words.at(-1)}`;
}

/**
 * An RRULE in words. Rules that are too unusual for a short sentence only say
 * that the event repeats, because a wrong sentence would be worse.
 */
export function describeRule(rule: string, zone: string, formatDay: (day: string) => string): string {
  const unknown = "Repeats";
  const parts = new Map<string, string>();
  for (const part of rule.toUpperCase().split(";").filter(Boolean)) {
    const [name, value] = part.split("=");
    if (!value || parts.has(name)) {
      return unknown;
    }
    parts.set(name, value.trim());
  }
  const take = (name: string) => {
    const value = parts.get(name);
    parts.delete(name);
    return value;
  };

  const freq = take("FREQ") ?? "";
  const unit = units[freq];
  const interval = Number(take("INTERVAL") ?? 1);
  take("WKST");
  if (!unit || !Number.isInteger(interval) || interval < 1) {
    return unknown;
  }
  let text = interval === 1 ? `Every ${unit}` : `Every ${interval} ${unit}s`;

  const byMonth = take("BYMONTH")?.split(",").map((m) => months[Number(m) - 1]);
  let byDay = take("BYDAY")?.split(",");
  const byMonthDay = take("BYMONTHDAY")?.split(",").map(Number);
  const position = take("BYSETPOS");
  if (byMonth?.some((m) => !m) || (byDay && byMonthDay) || (position && (!byDay || freq !== "MONTHLY"))) {
    return unknown;
  }
  if (byDay) {
    if (position && byDay.length === 1) {
      byDay = [position + byDay[0]];
    } else if (position) {
      return unknown;
    }
    const found = byDay.map((d) => /^([+-]?\d+)?(MO|TU|WE|TH|FR|SA|SU)$/.exec(d));
    const numbered = found.some((m) => m?.[1]);
    if (freq === "WEEKLY" || freq === "DAILY") {
      if (numbered || found.some((m) => !m)) {
        return unknown;
      }
      const all = [...new Set(byDay)];
      if (all.length === 5 && !all.includes("SA") && !all.includes("SU")) {
        if (interval === 1) {
          text = "Every weekday, Monday to Friday";
        } else {
          text += " from Monday to Friday";
        }
      } else {
        text += ` on ${list(Object.keys(weekdays).filter((d) => all.includes(d)).map((d) => weekdays[d]))}`;
      }
    } else if ((freq === "MONTHLY" || (freq === "YEARLY" && byMonth)) && found.every((m) => m?.[1] && positions[Number(m[1])])) {
      text += ` on ${list(found.map((m) => `the ${positions[Number(m![1])]} ${weekdays[m![2]]}`))}`;
    } else {
      return unknown;
    }
  }
  if (byMonthDay) {
    if ((freq !== "MONTHLY" && !(freq === "YEARLY" && byMonth)) || byMonthDay.some((d) => !(d === -1 || (d >= 1 && d <= 31)))) {
      return unknown;
    }
    text += ` on ${list(byMonthDay.map((d) => (d === -1 ? "the last day" : `day ${d}`)))}`;
  }
  if (byMonth) {
    text += byDay || byMonthDay ? ` of ${list(byMonth)}` : ` in ${list(byMonth)}`;
  }

  const count = take("COUNT");
  const until = take("UNTIL");
  if (parts.size > 0) {
    return unknown; // something we did not look at
  }
  if (count) {
    text += count === "1" ? ", once" : `, ${Number(count)} times`;
  } else if (until) {
    const m = /^(\d{4})(\d\d)(\d\d)(?:T(\d\d)(\d\d)(\d\d)(Z)?)?$/.exec(until);
    let day = m ? `${m[1]}-${m[2]}-${m[3]}` : "";
    if (m?.[7] && isDay(day)) {
      day = wall(Date.parse(`${day}T${m[4]}:${m[5]}:${m[6]}Z`), zone).day;
    }
    if (isDay(day)) {
      text += ` until ${formatDay(day)}`;
    }
  }
  return text;
}

/** For example "15 minutes before". */
export function describeReminder(secondsBefore: number): string {
  const minutes = Math.round(Math.abs(secondsBefore) / 60);
  if (minutes === 0) {
    return "At the start";
  }
  const [size, name] = ([[10080, "week"], [1440, "day"], [60, "hour"], [1, "minute"]] as const).find(
    ([size]) => minutes % size === 0,
  )!;
  const n = minutes / size;
  return `${n} ${name}${n === 1 ? "" : "s"} ${secondsBefore > 0 ? "before" : "after the start"}`;
}

// --- links -----------------------------------------------------------------------

export type TextPart = { text: string; href?: string };

/** Longer ones stay text, because trimming them would take too long. */
const maxLink = 2000;

/** Finds links in plain text. Everything that is not http, https or mailto stays text. */
export function findLinks(text: string): TextPart[] {
  const parts: TextPart[] = [];
  let done = 0;
  for (const match of text.matchAll(/(?<![\p{L}\p{N}])(?:https?:\/\/|mailto:)[^\s<>"]+/giu)) {
    if (match[0].length > maxLink) {
      continue;
    }
    // What usually belongs to the sentence, not to the address.
    let link = match[0].replace(/[.,;:!?'*]+$/, "");
    while (/[)\]]$/.test(link) && count(link, link.at(-1)!) > count(link, link.at(-1) === ")" ? "(" : "[")) {
      link = link.slice(0, -1).replace(/[.,;:!?'*]+$/, "");
    }
    if (!URL.canParse(link) || !["http:", "https:", "mailto:"].includes(new URL(link).protocol)) {
      continue;
    }
    if (match.index > done) {
      parts.push({ text: text.slice(done, match.index) });
    }
    parts.push({ text: link, href: new URL(link).href });
    done = match.index + link.length;
  }
  if (done < text.length) {
    parts.push({ text: text.slice(done) });
  }
  return parts;
}

const count = (text: string, char: string) => text.split(char).length - 1;

// --- colours -----------------------------------------------------------------------

/** For calendars without a colour. */
const defaultColor = "#1f4e79";

/**
 * The colour of a calendar and the better readable of black and white on it.
 * Transparency is dropped, because it would make the contrast depend on what
 * is behind.
 */
export function colors(color: string): { backgroundColor: string; color: string } {
  const backgroundColor = /^#[0-9a-f]{6}([0-9a-f]{2})?$/i.test(color) ? color.slice(0, 7) : defaultColor;
  return { backgroundColor, color: luminance(backgroundColor) > 0.179 ? "#000000" : "#ffffff" };
}

/** As WCAG defines it. */
export function luminance(color: string): number {
  const [r, g, b] = [1, 3, 5].map((i) => {
    const c = parseInt(color.slice(i, i + 2), 16) / 255;
    return c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
  });
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}
