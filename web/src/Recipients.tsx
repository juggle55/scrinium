import { useState, type KeyboardEvent } from "react";
import { useQuery } from "@tanstack/react-query";
import { api, type Address } from "./api";
import { formatAddress } from "./drafts";
import { lastEntry } from "./people.ts";
import { suggestionsKey } from "./queries";
import { fieldClass } from "./ui/Field";

type Props = {
  label: string;
  value: string;
  autoFocus?: boolean;
  placeholder?: string;
  onChange: (value: string) => void;
  onBlur?: () => void;
};

/** Addresses separated by commas, with suggestions for the last one. */
export default function Recipients({ label, value, autoFocus, placeholder, onChange, onBlur }: Props) {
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
  const list = open && typed !== "" ? (query.data ?? []) : [];
  const listId = `suggestions-${label}`;

  function choose(address: Address) {
    onChange(`${value.slice(0, start)}${start > 0 ? " " : ""}${formatAddress(address)}, `);
    setOpen(false);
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
              key={a.addr}
              id={`${listId}-${i}`}
              role="option"
              aria-selected={i === active}
              onMouseDown={(e) => {
                e.preventDefault(); // keeps the focus in the field
                choose(a);
              }}
              className={`flex min-h-11 cursor-pointer items-center gap-1.5 px-3 max-md:min-h-13 max-md:flex-col max-md:items-start max-md:justify-center max-md:gap-0 max-md:text-15 ${i === active ? "bg-selected" : ""}`}
            >
              {a.name && <span className="max-w-[60%] shrink-0 truncate max-md:max-w-full">{a.name} </span>}
              <span className="max-w-full min-w-0 truncate text-muted max-md:text-13">{a.addr}</span>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
