import type { Dispatch, SetStateAction } from "react";
import type { Participant } from "../api";
import { t } from "../i18n";
import { addPeople, takePeople } from "../people.ts";
import Recipients from "../Recipients";

type Props = {
  people: Participant[];
  typed: string;
  onTyped: Dispatch<SetStateAction<string>>;
  onChange: (people: Participant[]) => void;
};

/** Who is invited. An address is taken over with a comma, a suggestion, or on leaving the field. */
export default function Participants({ people, typed, onTyped, onChange }: Props) {
  function take(text: string, all: boolean) {
    const { people: more, rest } = takePeople(text, all);
    onTyped(rest);
    if (more.length > 0) {
      onChange(addPeople(people, more));
    }
  }
  const change = (addr: string, optional: boolean) => onChange(people.map((p) => (p.addr === addr ? { ...p, optional } : p)));
  return (
    <div className="space-y-2">
      <span className="block font-medium" aria-hidden>
        {t.event.participants}
      </span>
      <Recipients label={t.form.addPeople} placeholder={t.form.addPeople} value={typed} onChange={(text) => take(text, false)} onBlur={() => take(typed, true)} />
      {people.length > 0 && (
        <ul className="space-y-2">
          {people.map((p) => (
            <li key={p.addr} className="flex items-start gap-2 rounded-md border border-zinc-200 px-2 py-1.5 dark:border-zinc-800">
              <span className="min-w-0 flex-1 break-words">
                {p.name || p.addr}
                {p.name && <span className="block text-xs text-zinc-500">{p.addr}</span>}
              </span>
              <label className="flex shrink-0 items-center gap-1.5 text-xs text-zinc-500">
                <input type="checkbox" checked={p.optional} onChange={(e) => change(p.addr, e.target.checked)} />
                {t.event.optional}
              </label>
              <button
                type="button"
                aria-label={t.compose.remove({ name: p.name || p.addr })}
                onClick={() => onChange(people.filter((q) => q.addr !== p.addr))}
                className="shrink-0 px-1"
              >
                ×
              </button>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
