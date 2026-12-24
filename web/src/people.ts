// Lists of people as they are typed, without React.

import type { Address, Participant } from "./api";

/** Where the entry under the cursor starts: after the last comma outside quotes. */
export function lastEntry(value: string): number {
  let start = 0;
  let quoted = false;
  for (let i = 0; i < value.length; i++) {
    if (value[i] === '"') {
      quoted = !quoted;
    } else if (!quoted && (value[i] === "," || value[i] === ";")) {
      start = i + 1;
    }
  }
  return start;
}

/** Reads one entry like `Bob <bob@example.org>`. The server checks it again. */
export function parsePerson(entry: string): Address | undefined {
  const m = /^\s*(?:(.*?)\s*<([^<>\s]+)>|([^<>\s]+))\s*$/.exec(entry);
  const addr = m?.[2] ?? m?.[3] ?? "";
  if (!/^[^@\s,;"]+@[^@\s,;"]+$/.test(addr)) {
    return undefined;
  }
  const name = (m?.[1] ?? "").replace(/^"(.*)"$/, "$1").replace(/\\(.)/g, "$1");
  return { name, addr };
}

/**
 * Takes complete entries out of what is typed: those before the last comma, or
 * all of them at the end. What is not an address stays.
 */
export function takePeople(typed: string, all: boolean): { people: Address[]; rest: string } {
  const people: Address[] = [];
  const rest: string[] = [];
  let text = typed;
  let last = "";
  if (!all) {
    const at = lastEntry(typed);
    [text, last] = [typed.slice(0, at), typed.slice(at).trimStart()];
  }
  while (text !== "") {
    const at = lastEntry(text.replace(/[,;]\s*$/, ""));
    const entry = text.slice(at).replace(/[,;]\s*$/, "").trim();
    text = text.slice(0, at);
    const person = parsePerson(entry);
    if (person) {
      people.unshift(person);
    } else if (entry) {
      rest.unshift(entry);
    }
  }
  return { people, rest: [...rest, last].filter(Boolean).join(", ") };
}

const same = (a: { addr: string }, b: { addr: string }) => a.addr.toLowerCase() === b.addr.toLowerCase();

/** Adds people who are not there yet. */
export const addPeople = (list: Participant[], more: Address[]): Participant[] =>
  more.reduce((all, p) => (all.some((q) => same(p, q)) ? all : [...all, { ...p, optional: false }]), list);
