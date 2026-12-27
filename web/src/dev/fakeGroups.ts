// The part of the made-up API that has groups of contacts, see fakeApi.ts.

import type { ContactCategory, ContactDetails, ContactGroup, ContactGroupChange, NewContactGroup, RemovedContact } from "../apiTypes.ts";

type Surroundings = {
  contacts: ContactDetails[];
  given: Partial<ContactGroup>[];
  /** Tells every page, as the server does. */
  changed: () => void;
};

export function fakeGroups({ contacts, given, changed }: Surroundings) {
  let last = 700;
  const groups: ContactGroup[] = given.map((g) => ({ id: g.name && g.id === 0 ? 0 : ++last, addressBookId: g.id === 0 ? 0 : 1, name: "", members: [], addresses: [], unknown: 0, ...g }));
  let removed: ContactGroup | undefined;

  return {
    groups,
    /** The answer of a route, in a box, or undefined if it is not one of these. */
    answer(method: string, path: string, body: unknown): { body: unknown } | undefined {
      const category = Number(/^\/contacts\/(\d+)\/category$/.exec(path)?.[1]);
      if (category) {
        const { name, member } = body as ContactCategory;
        const g = groups.find((g) => !g.id && g.name === name)!;
        g.members = [...g.members.filter((id) => id !== category), ...(member ? [category] : [])];
        changed();
        return { body: null };
      }
      if (!path.startsWith("/contact-groups")) {
        return undefined;
      }
      if (method === "GET") {
        // Without a contact, a name is nowhere.
        const there = new Set(contacts.map((c) => c.id));
        return { body: groups.filter((g) => g.id || g.members.length > 0).map((g) => ({ ...g, members: g.members.filter((id) => there.has(id)) })) };
      }
      if (path === "/contact-groups") {
        const { members, ...g } = body as NewContactGroup;
        groups.push({ ...g, id: ++last, members: members ?? [], addresses: [], unknown: 0 });
        changed();
        return { body: { id: last } };
      }
      if (path === "/contact-groups/undo") {
        groups.push(removed!);
        changed();
        return { body: null };
      }
      const g = groups.find((g) => g.id === Number(path.split("/")[2]));
      if (!g) {
        return undefined;
      }
      if (method === "DELETE") {
        [removed] = groups.splice(groups.indexOf(g), 1);
        changed();
        return { body: { undo: "g" } satisfies RemovedContact };
      }
      const { name, add = [], remove = [], forgetUnknown } = body as ContactGroupChange;
      Object.assign(g, { name: name || g.name, members: [...g.members.filter((id) => !remove.includes(id) && !add.includes(id)), ...add], unknown: forgetUnknown ? 0 : g.unknown });
      changed();
      return { body: null };
    },
  };
}
