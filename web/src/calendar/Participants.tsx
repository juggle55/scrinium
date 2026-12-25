import type { Dispatch, SetStateAction } from "react";
import type { Participant } from "../api";
import { t } from "../i18n";
import { addPeople, takePeople } from "../people.ts";
import Recipients from "../Recipients";
import { Check, fieldClass } from "../ui/Field";
import { IconButton } from "../ui/IconButton";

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
    <div>
      <span className="mb-1 block text-14 font-medium" aria-hidden>
        {t.event.participants}
      </span>
      <Recipients label={t.form.addPeople} placeholder={t.form.addPeople} className={fieldClass} value={typed} onChange={(text) => take(text, false)} onBlur={() => take(typed, true)} />
      {people.length > 0 && (
        <ul className="mt-2 space-y-2">
          {people.map((p) => (
            <li key={p.addr} className="flex items-center gap-2 rounded-control border border-line pl-3">
              <span className="min-w-0 flex-1 py-1.5 break-words">
                {p.name || p.addr}
                {p.name && <span className="block text-12 text-muted">{p.addr}</span>}
              </span>
              <Check checked={p.optional} onChange={(e) => change(p.addr, e.target.checked)} className="shrink-0 text-muted">
                {t.event.optional}
              </Check>
              <IconButton icon="close" iconSize={16} tone="plain" label={t.compose.remove({ name: p.name || p.addr })} onClick={() => onChange(people.filter((q) => q.addr !== p.addr))} />
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
