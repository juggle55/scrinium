import { useRef, useState, type KeyboardEvent } from "react";
import { useQuery } from "@tanstack/react-query";
import { api, type Address, type ContactGroup } from "./api";
import { askWhoSees, loadPeople } from "./contacts/changeGroups";
import { groupKey, matchGroups, sortGroups } from "./contacts/groups.ts";
import { formatAddress } from "./drafts";
import { notify } from "./actions";
import { locale, t } from "./i18n";
import { lastEntry } from "./people.ts";
import { groupsQuery, suggestionsKey } from "./queries";
import { fieldClass } from "./ui/Field";
import { Icon } from "./ui/Icon";
import { useCollections } from "./useShares";

type Props = {
  label: string;
  value: string;
  autoFocus?: boolean;
  placeholder?: string;
  onChange: (value: string) => void;
  onBlur?: () => void;
  /** Puts people where the others do not see them. Without it, nobody asks. */
  onHide?: (people: Address[]) => void;
};

/** Groups come first, but leave room for people. */
const mostGroups = 3;

/** Addresses separated by commas, with suggestions for the last one. */
export default function Recipients({ label, value, autoFocus, placeholder, onChange, onBlur, onHide }: Props) {
  const [open, setOpen] = useState(false);
  const [active, setActive] = useState(0); // -1: none
  const start = lastEntry(value);
  const typed = value.slice(start).trim();
  const query = useQuery({
    queryKey: [...suggestionsKey, typed],
    queryFn: () => api.suggestAddresses({ q: typed }),
    enabled: open && typed !== "",
    placeholderData: (previous) => previous,
    retry: false,
  });
  const known = useQuery({ ...groupsQuery, enabled: useCollections("addressbook") && open }).data;
  const groups = open && known ? sortGroups(matchGroups(known, typed), locale).slice(0, mostGroups) : [];
  const list: (Address | ContactGroup)[] = open && typed !== "" ? [...groups, ...(query.data ?? [])] : [];
  const listId = `suggestions-${label}`;

  /** What is typed now, for when a group has arrived. */
  const latest = useRef(value);
  latest.current = value;
  function choose(what: Address | ContactGroup) {
    setOpen(false);
    if ("members" in what) {
      void chooseGroup(what);
    } else {
      onChange(`${value.slice(0, start)}${start > 0 ? " " : ""}${formatAddress(what)}, `);
    }
  }
  async function chooseGroup(group: ContactGroup) {
    try {
      const people = await loadPeople(group);
      const write = (hidden: boolean) => {
        const before = latest.current.slice(0, lastEntry(latest.current));
        const there = before.toLowerCase();
        const more = hidden ? [] : people.filter(({ addr }) => !there.includes(addr.toLowerCase()));
        onChange(`${before}${before ? " " : ""}${more.map((p) => `${formatAddress(p)}, `).join("")}`);
        if (hidden) {
          onHide?.(people);
        }
      };
      if (people.length > 0 && onHide) {
        askWhoSees(people, write);
      } else if (people.length > 0) {
        write(false);
      }
    } catch (err) {
      notify(t.contacts.failed({ reason: (err as Error).message }), true);
    }
  }

  function onKeyDown(e: KeyboardEvent) {
    if (list.length === 0 || e.ctrlKey || e.metaKey) {
      return;
    }
    if (e.key === "ArrowDown" || e.key === "ArrowUp") {
      const next = e.key === "ArrowDown" ? active + 1 : Math.max(active, 0) + list.length - 1;
      setActive(next % list.length);
    } else if ((e.key === "Enter" || e.key === "Tab") && active >= 0) {
      choose(list[Math.min(active, list.length - 1)]);
    } else if (e.key === "Escape") {
      setOpen(false);
    } else {
      return;
    }
    e.preventDefault();
  }

  return (
    <div className="relative min-w-0 flex-1">
      <input
        className={fieldClass}
        role="combobox"
        aria-label={label}
        aria-expanded={list.length > 0}
        aria-controls={listId}
        aria-activedescendant={list.length > 0 && active >= 0 ? `${listId}-${active}` : undefined}
        autoComplete="off"
        autoCapitalize="none"
        spellCheck={false}
        autoFocus={autoFocus}
        placeholder={placeholder}
        value={value}
        onChange={(e) => {
          onChange(e.target.value);
          setOpen(true);
          // Never replace what looks like a complete address by accident.
          setActive(/@[^@\s]+\.[^@\s]+$/.test(e.target.value) ? -1 : 0);
        }}
        onKeyDown={onKeyDown}
        onBlur={() => {
          setOpen(false);
          onBlur?.();
        }}
      />
      {list.length > 0 && (
        <ul
          id={listId}
          role="listbox"
          className="absolute z-10 mt-1 w-full overflow-hidden rounded-control border border-line-strong bg-surface-raised text-14 shadow-float"
        >
          {list.map((a, i) => (
            <li
              key={"members" in a ? groupKey(a) : a.addr}
              id={`${listId}-${i}`}
              role="option"
              aria-selected={i === active}
              onMouseDown={(e) => {
                e.preventDefault(); // keeps the focus in the field
                choose(a);
              }}
              className={`flex min-h-11 cursor-pointer items-center gap-1.5 px-3 max-md:min-h-13 max-md:flex-col max-md:items-start max-md:justify-center max-md:gap-0 max-md:text-15 ${i === active ? "bg-selected" : ""}`}
            >
              {"members" in a && <Icon name="users" size={18} className="shrink-0 max-md:hidden" />}
              {a.name && <span className="max-w-[60%] shrink-0 truncate max-md:max-w-full">{a.name} </span>}
              <span className="max-w-full min-w-0 truncate text-muted max-md:text-13">{"members" in a ? t.groups.people({ n: a.members.length + a.addresses.length }) : a.addr}</span>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
