import { useState, type ReactNode } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { notify } from "../actions";
import { api, ApiError, isNotFound, type AddressBook, type ContactDetails, type ContactKind, type ContactRefusal, type SavedContact } from "../api";
import { formatDay } from "../calendar/format.ts";
import Decision, { Comparison, type Attempt, type Compared } from "../Decision";
import { say, t } from "../i18n";
import { Failure, Icon, Labelled } from "../parts";
import { reloadContacts } from "../queries";
import { errorBox, field, primaryButton, secondaryButton } from "../ui";
import { useUnsaved } from "../unsaved";
import { addressLines } from "./contacts.ts";
import { birthday } from "./ContactDetails";
import { changed, contactKeeper, type FormState, type Input } from "./edit.ts";
import {
  applied, changes, isDirty, kinds, newAddress, newEntry, newValues, toBirthday, toNewContact, toValues,
  type AddressValue, type EntryValue, type Lists, type TextField, type Values,
} from "./form.ts";

type Props = {
  form: FormState;
  /** All of them, also those without the right to write. */
  addressBooks: AddressBook[];
  /** Called with the contact as it is now, or without one after giving up. */
  onDone: (contact?: ContactDetails) => void;
  /** Opens the form again with the input that was not saved. */
  onRestore: (id: number) => void;
};

/** Creates or changes a contact, in place of its details. */
export default function ContactForm(props: Props) {
  const { form, addressBooks, onDone } = props;
  const restored = contactKeeper.get(form.restore);
  // Loaded once: what changes meanwhile must not change the input. The server
  // notices it when saving.
  const contact = useQuery({
    queryKey: ["contactForm", form.edit],
    queryFn: () => api.getContact(form.edit!),
    enabled: form.edit !== undefined && !restored,
    staleTime: Infinity,
    gcTime: 0,
  });
  const writable = addressBooks.filter((b) => !b.readOnly);
  const heading = form.edit === undefined ? t.contactForm.create : t.contactForm.change;

  let body: ReactNode = null;
  if (writable.length === 0) {
    body = null; // the address books are loading
  } else if (restored) {
    body = <Fields {...props} addressBooks={writable} input={restored} />;
  } else if (form.edit === undefined) {
    const book = writable.find((b) => b.id === lastBook) ?? writable.find((b) => !b.hidden) ?? writable[0];
    const values = newValues(book.id, form.prefill);
    body = <Fields {...props} addressBooks={writable} input={{ before: values, values }} />;
  } else if (contact.data) {
    const values = toValues(contact.data);
    body = <Fields {...props} addressBooks={writable} input={{ before: values, values, contact: contact.data }} />;
  } else if (contact.isError) {
    body = (
      <>
        <p role="alert" className={`${errorBox} mb-4`}>
          {isNotFound(contact.error) ? t.contacts.gone : contact.error.message}
        </p>
        <button type="button" onClick={() => onDone()} className={secondaryButton}>
          {t.close}
        </button>
      </>
    );
  }
  return (
    <section aria-label={heading} className="min-h-0 min-w-0 flex-1 overflow-y-auto p-4 text-sm md:p-6">
      <div className="mx-auto max-w-2xl">
        <h2 className="mb-4 text-lg font-semibold">{heading}</h2>
        {body}
      </div>
    </section>
  );
}

/** Where the last new contact went, until the page is loaded again. */
let lastBook: number | undefined;

function Fields({ form, addressBooks, onDone, onRestore, input }: Props & { input: Input }) {
  // The first values stay, even if the page draws this again with others.
  const [first] = useState(input);
  const [v, setValues] = useState(input.values);
  const set = (patch: Partial<Values>) => setValues((old) => ({ ...old, ...patch }));
  const { edit, prefill } = form;
  // A name that came with a message is worth saving as it is.
  const dirty = isDirty(first.before, v);

  const save = useMutation({
    mutationFn: ({ etag = first.contact?.etag, anew = false }: Attempt): Promise<SavedContact> =>
      edit !== undefined && !anew ? api.updateContact(edit, { ...changes(first.before, v), etag }) : api.createContact(toNewContact(v)),
    onSuccess: ({ contact, warning }) => {
      if (edit === undefined) {
        lastBook = contact.addressBookId;
      }
      changed(contact);
      done(contact);
      notify(warning ? say(warning) : edit === undefined ? t.contactForm.created : t.contactForm.saved, !!warning);
    },
  });
  const { leave, cancel } = useUnsaved({
    keeper: contactKeeper,
    input: { ...first, values: v },
    dirty,
    saving: save.isPending,
    texts: t.contactForm,
    onRestore,
  });
  const done = (contact?: ContactDetails) => {
    leave();
    onDone(contact);
  };
  const refusal = save.error instanceof ApiError ? (save.error.refusal as ContactRefusal | undefined) : undefined;

  const text = (name: TextField, label: string, extra = {}) => (
    <Labelled label={label}>
      <input maxLength={250} autoComplete="off" value={v[name]} onChange={(e) => set({ [name]: e.target.value })} className={field} {...extra} />
    </Labelled>
  );
  /** Rare fields only appear if the contact has them. */
  const rare = (name: TextField, label: string) => first.before[name] && text(name, label);
  return (
    <form
      className="space-y-5"
      onSubmit={(e) => {
        e.preventDefault();
        if (save.isPending) {
          return;
        }
        if (edit !== undefined && !dirty) {
          done();
          return;
        }
        save.mutate({});
      }}
      onKeyDown={(e) => {
        if (e.key === "Escape" && !e.defaultPrevented) {
          e.preventDefault();
          cancel(onDone);
        } else if (e.key === "Enter" && (e.ctrlKey || e.metaKey)) {
          e.preventDefault();
          e.currentTarget.requestSubmit();
        }
      }}
    >
      <div className="grid gap-4 sm:grid-cols-2">
        {rare("prefix", t.contactForm.prefix)}
        {text("firstName", t.contactForm.firstName, { autoFocus: !prefill })}
        {rare("middleName", t.contactForm.middleName)}
        {text("lastName", t.contactForm.lastName)}
        {rare("suffix", t.contactForm.suffix)}
        {text("nickname", t.contactForm.nickname)}
        {text("organization", t.contactForm.organization)}
        {rare("department", t.contactForm.department)}
        {text("title", t.contactForm.title)}
      </div>
      <Entries list="emails" title={t.contactForm.emails} one={t.contactForm.email} add={t.contactForm.addEmail} v={v} set={set} input={{ inputMode: "email" }} />
      <Entries list="phones" title={t.contactForm.phones} one={t.contactForm.phone} add={t.contactForm.addPhone} v={v} set={set} input={{ inputMode: "tel" }} />
      <Addresses list={v.addresses} onChange={(addresses) => set({ addresses })} />
      <Entries list="websites" title={t.contactForm.websites} one={t.contactForm.website} add={t.contactForm.addWebsite} v={v} set={set} input={{ inputMode: "url", placeholder: "https://" }} />
      <Birthday v={v} set={set} />
      <Labelled label={t.contactForm.note}>
        <textarea rows={4} value={v.note} onChange={(e) => set({ note: e.target.value })} className={field} />
      </Labelled>
      <Labelled label={t.contactForm.addressBook}>
        <select value={v.addressBookId} onChange={(e) => set({ addressBookId: Number(e.target.value) })} className={field}>
          {addressBooks.map((b) => (
            <option key={b.id} value={b.id}>
              {b.name}
            </option>
          ))}
        </select>
      </Labelled>

      {refusal ? (
        <Decision
          refusal={refusal}
          goneText={t.contactForm.goneText}
          busy={save.isPending}
          onKeep={() => {
            if (refusal.current) {
              changed(refusal.current);
            } else {
              reloadContacts();
            }
            done(refusal.current ?? undefined);
          }}
          onSave={(attempt) => save.mutate({ ...save.variables, ...attempt })}
        >
          {refusal.current && <Comparison fields={compare(first.before, v, toValues(refusal.current), addressBooks)} />}
        </Decision>
      ) : (
        save.isError && <Failure>{save.error.message}</Failure>
      )}
      <div className="sticky -bottom-4 -mx-4 -mb-4 flex justify-end gap-2 border-t border-zinc-200 bg-white p-4 md:-bottom-6 md:-mx-6 md:-mb-6 dark:border-zinc-800 dark:bg-zinc-950">
        <button type="button" onClick={() => cancel(onDone)} className={secondaryButton}>
          {t.cancel}
        </button>
        <button type="submit" disabled={save.isPending || !!refusal} className={primaryButton}>
          {save.isPending ? t.form.saving : t.form.save}
        </button>
      </div>
    </form>
  );
}

const narrowField = field.replace("w-full", "min-w-0");

type KindProps = { list: keyof Lists; entry: { kind: ContactKind; label: string }; onChange: (kind: ContactKind) => void };

/** The kind of an entry. One that another program has invented stays until the user picks another. */
function Kind({ list, entry, onChange }: KindProps) {
  const known: readonly ContactKind[] = kinds[list];
  const own = "own";
  return (
    <select
      aria-label={t.contactForm.kind}
      value={entry.label ? own : entry.kind}
      onChange={(e) => e.target.value !== own && onChange(e.target.value as ContactKind)}
      className={`${narrowField} w-32 shrink-0 max-md:w-24 max-md:px-2`}
    >
      {entry.label && <option value={own}>{entry.label}</option>}
      {(known.includes(entry.kind) ? known : [...known, entry.kind]).map((kind) => (
        <option key={kind} value={kind}>
          {t.contactForm.kinds[kind || "none"]}
        </option>
      ))}
    </select>
  );
}

type EntriesProps = {
  list: "emails" | "phones" | "websites";
  title: string;
  one: string;
  add: string;
  v: Values;
  set: (patch: Partial<Values>) => void;
  input: React.InputHTMLAttributes<HTMLInputElement>;
};

function Entries({ list, title, one, add, v, set, input }: EntriesProps) {
  const entries = v[list];
  const change = (key: number, patch: Partial<EntryValue>) => set({ [list]: entries.map((e) => (e.key === key ? { ...e, ...patch } : e)) });
  return (
    <Group title={title} add={add} onAdd={() => set({ [list]: [...entries, newEntry(list === "phones" ? "mobile" : "")] })}>
      {entries.map((e) => (
        <div key={e.key} className="flex items-center gap-2 max-md:gap-1">
          <Kind list={list} entry={e} onChange={(kind) => change(e.key, { kind, label: "" })} />
          <input
            aria-label={one}
            autoComplete="off"
            maxLength={list === "websites" ? 1000 : 250}
            value={e.value}
            onChange={(event) => change(e.key, { value: event.target.value })}
            className={`${narrowField} flex-1`}
            {...input}
          />
          <RemoveButton what={e.value || one} onClick={() => set({ [list]: entries.filter((other) => other.key !== e.key) })} />
        </div>
      ))}
    </Group>
  );
}

function Addresses({ list, onChange }: { list: AddressValue[]; onChange: (list: AddressValue[]) => void }) {
  return (
    <Group title={t.contactForm.addresses} add={t.contactForm.addAddress} onAdd={() => onChange([...list, newAddress()])}>
      {list.map((a) => {
        const change = (patch: Partial<AddressValue>) => onChange(list.map((other) => (other.key === a.key ? { ...a, ...patch } : other)));
        const line = (name: "code" | "city" | "region" | "country", width = "") => (
          <input
            aria-label={t.contactForm[name]}
            placeholder={t.contactForm[name]}
            autoComplete="off"
            maxLength={250}
            value={a[name]}
            onChange={(e) => change({ [name]: e.target.value })}
            className={`${field} ${width}`}
          />
        );
        return (
          // On phones, the address needs the whole width.
          <div key={a.key} className="flex items-start gap-2 max-md:flex-wrap max-md:justify-between">
            <Kind list="addresses" entry={a} onChange={(kind) => change({ kind, label: "" })} />
            <div className="min-w-0 flex-1 max-md:order-last max-md:basis-full">
              <textarea
                rows={2}
                aria-label={t.contactForm.street}
                placeholder={t.contactForm.street}
                autoComplete="off"
                maxLength={250}
                value={a.street}
                onChange={(e) => change({ street: e.target.value })}
                className={field}
              />
              <div className="grid grid-cols-[2fr_3fr] gap-x-2">
                {line("code")}
                {line("city")}
              </div>
              <div className="grid grid-cols-2 gap-x-2">
                {line("region")}
                {line("country")}
              </div>
            </div>
            <RemoveButton what={t.contactForm.address} onClick={() => onChange(list.filter((other) => other.key !== a.key))} />
          </div>
        );
      })}
    </Group>
  );
}

function Group({ title, add, onAdd, children }: { title: string; add: string; onAdd: () => void; children: ReactNode }) {
  return (
    <fieldset className="min-w-0">
      <legend className="font-medium">{title}</legend>
      <div className="space-y-1">{children}</div>
      <button type="button" onClick={onAdd} className="mt-2 font-medium text-brand hover:underline dark:text-sky-300">
        {add}
      </button>
    </fieldset>
  );
}

const RemoveButton = ({ what, onClick }: { what: string; onClick: () => void }) => (
  <button
    type="button"
    aria-label={t.contactForm.removeEntry({ what })}
    title={t.contactForm.removeEntry({ what })}
    onClick={onClick}
    className="mt-1 shrink-0 rounded-md p-2 text-zinc-500 hover:bg-zinc-100 hover:text-zinc-900 dark:hover:bg-zinc-800 dark:hover:text-zinc-100"
  >
    <Icon path="M6 6l12 12M18 6L6 18" className="h-4 w-4" />
  </button>
);

/** Three fields, because a date field of the browser needs a year. */
function Birthday({ v, set }: { v: Values; set: (patch: Partial<Values>) => void }) {
  const month = (n: number) => formatDay(`2000-${String(n).padStart(2, "0")}-01`, { month: "long" });
  return (
    <fieldset className="min-w-0">
      <legend className="font-medium">{t.contactForm.birthday}</legend>
      <div className="flex gap-2">
        <input
          aria-label={t.contactForm.day}
          placeholder={t.contactForm.day}
          inputMode="numeric"
          maxLength={2}
          value={v.birthDay}
          onChange={(e) => set({ birthDay: e.target.value })}
          className={`${narrowField} w-16`}
        />
        <select aria-label={t.contactForm.month} value={v.birthMonth} onChange={(e) => set({ birthMonth: e.target.value })} className={`${narrowField} flex-1`}>
          <option value="">{t.contactForm.month}</option>
          {Array.from({ length: 12 }, (_, i) => (
            <option key={i} value={String(i + 1)}>
              {month(i + 1)}
            </option>
          ))}
        </select>
        <input
          aria-label={t.contactForm.year}
          placeholder={t.contactForm.year}
          inputMode="numeric"
          maxLength={4}
          value={v.birthYear}
          onChange={(e) => set({ birthYear: e.target.value })}
          className={`${narrowField} flex-1`}
        />
      </div>
    </fieldset>
  );
}

/** Everything that either side has changed. */
function compare(before: Values, mine: Values, there: Values, addressBooks: AddressBook[]): Compared[] {
  const f = t.contactForm;
  const single: [label: string, show: (v: Values) => string][] = [
    [f.prefix, (v) => v.prefix],
    [f.firstName, (v) => v.firstName],
    [f.middleName, (v) => v.middleName],
    [f.lastName, (v) => v.lastName],
    [f.suffix, (v) => v.suffix],
    [f.nickname, (v) => v.nickname],
    [f.organization, (v) => v.organization],
    [f.department, (v) => v.department],
    [f.title, (v) => v.title],
    [f.birthday, (v) => showBirthday(toBirthday(v))],
    [f.note, (v) => v.note.trim()],
    [f.addressBook, (v) => addressBooks.find((b) => b.id === v.addressBookId)?.name ?? ""],
  ];
  const fields = single.map(([label, show]) => {
    const [old, other, own] = [show(before), show(there), show(mine)];
    return { label, before: old, there: other, after: own.trim() !== old.trim() ? own : other };
  });
  const lines = (list: EntryValue[]) => list.map((e) => withKind(e.value, e)).filter(Boolean).join("\n");
  const blocks = (list: AddressValue[]) => list.map((a) => withKind(addressLines(a), a)).filter(Boolean).join("\n\n");
  for (const [label, name] of [[f.emails, "emails"], [f.phones, "phones"], [f.websites, "websites"]] as const) {
    fields.push({ label, before: lines(before[name]), there: lines(there[name]), after: lines(applied(there[name], before[name], mine[name])) });
  }
  fields.push({
    label: f.addresses,
    before: blocks(before.addresses),
    there: blocks(there.addresses),
    after: blocks(applied(there.addresses, before.addresses, mine.addresses)),
  });
  return fields;
}

function showBirthday(day: string): string {
  return /^(\d{4}|-)-(0[1-9]|1[0-2])-(0[1-9]|[12]\d|3[01])$/.test(day) ? birthday(day) : day;
}

function withKind(text: string, { kind, label }: { kind: ContactKind; label: string }): string {
  const name = label || (kind && t.contactForm.kinds[kind || "none"]);
  return text.trim() && name ? `${text.trim()} (${name})` : text.trim();
}
