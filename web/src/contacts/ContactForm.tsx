import { useEffect, useRef, useState, type ReactNode, type RefObject } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { notify } from "../actions";
import { api, ApiError, isNotFound, type AddressBook, type ContactDetails, type ContactKind, type ContactRefusal, type SavedContact } from "../api";
import { formatDay } from "../calendar/format.ts";
import Decision, { Comparison, type Attempt, type Compared } from "../Decision";
import { Panel } from "../frame/Panel";
import { say, t } from "../i18n";
import { portrait } from "../images";
import { Failure } from "../parts";
import { reloadContacts } from "../queries";
import { useKeyboard, useTouch } from "../screen";
import { sameOwner } from "../shared.ts";
import { collectionLabel } from "../sharing";
import { Button } from "../ui/Button";
import { errorBox } from "../ui/classes";
import { Field, Input, Select, TextArea } from "../ui/Field";
import { IconButton } from "../ui/IconButton";
import { useUnsaved } from "../unsaved";
import Avatar from "./Avatar";
import { addressLines } from "./contacts.ts";
import { birthday } from "./ContactDetails";
import { changed, contactKeeper, type FormState, type Input as Entered } from "./edit.ts";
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

/** Creates or changes a contact, in the place of its details. */
export default function ContactForm(props: Props) {
  const { form, addressBooks } = props;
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
  // The bar on top asks the form, which knows whether something would be lost.
  const close = useRef(() => props.onDone());
  const covered = useKeyboard();
  useEffect(() => {
    if (covered > 0) {
      document.activeElement?.scrollIntoView({ block: "nearest" });
    }
  }, [covered]);
  const writable = addressBooks.filter((b) => !b.readOnly);
  const heading = form.edit === undefined ? t.contactForm.create : t.contactForm.change;

  let body: ReactNode = null;
  if (writable.length === 0) {
    body = null; // the address books are loading
  } else if (restored) {
    body = <Fields {...props} close={close} addressBooks={restored.contact ? sameOwner(writable, restored.contact.addressBookId) : writable} input={restored} />;
  } else if (form.edit === undefined) {
    const book = writable.find((b) => b.id === lastBook) ?? writable.find((b) => !b.hidden) ?? writable[0];
    const values = newValues(book.id, form.prefill);
    body = <Fields {...props} close={close} addressBooks={writable} input={{ before: values, values }} />;
  } else if (contact.data) {
    const values = toValues(contact.data);
    body = <Fields {...props} close={close} addressBooks={sameOwner(writable, contact.data.addressBookId)} input={{ before: values, values, contact: contact.data }} />;
  } else if (contact.isError) {
    body = (
      <p role="alert" className={`${errorBox} m-5`}>
        {isNotFound(contact.error) ? t.contacts.gone : contact.error.message}
      </p>
    );
  }
  return (
    <Panel main label={heading} named heads back={t.compose.back} onClose={() => close.current()} covered={covered}>
      {body}
    </Panel>
  );
}

/** Where the last new contact went, until the page is loaded again. */
let lastBook: number | undefined;

function Fields({ form, addressBooks, onDone, onRestore, input, close }: Props & { input: Entered; /** What the button on top does. */ close: RefObject<() => void> }) {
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
  useEffect(() => {
    close.current = () => cancel(onDone);
  });
  const done = (contact?: ContactDetails) => {
    leave();
    onDone(contact);
  };
  const refusal = save.error instanceof ApiError ? (save.error.refusal as ContactRefusal | undefined) : undefined;

  const text = (name: TextField, label: string, extra = {}) => (
    <Field label={label}>
      <Input maxLength={250} autoComplete="off" value={v[name]} onChange={(e) => set({ [name]: e.target.value })} {...extra} />
    </Field>
  );
  /** Rare fields only appear if the contact has them. */
  const rare = (name: TextField, label: string) => first.before[name] && text(name, label);
  return (
    <form
      className="flex min-h-0 flex-1 flex-col"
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
      <div className="min-h-0 flex-1 overflow-y-auto px-5 py-5 md:px-6 wide:px-10">
        <div className="max-w-2xl space-y-6">
          <Photo v={v} set={set} contact={first.contact} />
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
          <Field label={t.contactForm.note}>
            <TextArea rows={4} value={v.note} onChange={(e) => set({ note: e.target.value })} />
          </Field>
          <Field label={t.contactForm.addressBook}>
            <Select value={v.addressBookId} onChange={(e) => set({ addressBookId: Number(e.target.value) })}>
              {addressBooks.map((b) => (
                <option key={b.id} value={b.id}>
                  {collectionLabel(b)}
                </option>
              ))}
            </Select>
          </Field>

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
        </div>
      </div>
      <div data-buttons className="shrink-0 border-t border-line px-5 py-3 md:px-6 wide:px-10">
        <div className="flex max-w-2xl justify-end gap-2">
          <Button onClick={() => cancel(onDone)}>{t.cancel}</Button>
          <Button kind="main" type="submit" disabled={save.isPending || !!refusal}>
            {save.isPending ? t.form.saving : t.form.save}
          </Button>
        </div>
      </div>
    </form>
  );
}

/** The photo as it will be, and ways to change it. */
function Photo({ v, set, contact }: { v: Values; set: (patch: Partial<Values>) => void; contact?: ContactDetails }) {
  const touch = useTouch();
  const [failed, setFailed] = useState(false);
  const picker = useRef<HTMLInputElement>(null);
  const camera = useRef<HTMLInputElement>(null);
  const has = v.photo === null ? v.hasPhoto : v.photo !== "";
  const take = async (file: File | undefined) => {
    if (file) {
      try {
        set({ photo: await portrait(file) });
        setFailed(false);
      } catch {
        setFailed(true);
      }
    }
  };
  const input = (ref: RefObject<HTMLInputElement | null>, capture?: "environment") => (
    <input
      ref={ref}
      type="file"
      hidden
      accept="image/jpeg,image/png,image/webp,image/gif"
      capture={capture}
      onChange={(e) => {
        void take(e.target.files?.[0]);
        e.target.value = ""; // so that the same file can be chosen again
      }}
    />
  );
  const person = { id: contact?.id ?? 0, name: contact?.name ?? "", firstName: v.firstName, lastName: v.lastName, hasPhoto: has };
  return (
    <fieldset className="min-w-0">
      <legend className="sr-only">{t.contactForm.photo}</legend>
      <div className="flex items-center gap-4">
        <Avatar contact={person} address={contact?.emails[0]?.value} size={80} version={contact?.etag} src={v.photo ? `data:image/jpeg;base64,${v.photo}` : undefined} label={t.contactForm.photo} />
        <div className="flex min-w-0 flex-wrap gap-2">
          <Button onClick={() => picker.current?.click()}>{t.contactForm.choosePhoto}</Button>
          {touch && <Button onClick={() => camera.current?.click()}>{t.contactForm.takePhoto}</Button>}
          {has && <Button onClick={() => set({ photo: v.hasPhoto ? "" : null })}>{t.contactForm.removePhoto}</Button>}
        </div>
      </div>
      {input(picker)}
      {input(camera, "environment")}
      {v.photo && <p className="mt-2 text-13 text-muted">{t.contactForm.photoNote}</p>}
      {failed && <Failure className="mt-2">{t.contactForm.noPhoto}</Failure>}
    </fieldset>
  );
}

type KindProps = { list: keyof Lists; entry: { kind: ContactKind; label: string }; onChange: (kind: ContactKind) => void };

/** The kind of an entry. One that another program has invented stays until the user picks another. */
function Kind({ list, entry, onChange }: KindProps) {
  const known: readonly ContactKind[] = kinds[list];
  const own = "own";
  return (
    <Select
      aria-label={t.contactForm.kind}
      value={entry.label ? own : entry.kind}
      onChange={(e) => e.target.value !== own && onChange(e.target.value as ContactKind)}
      className="!w-32 shrink-0 max-md:!w-26 max-md:px-2"
    >
      {entry.label && <option value={own}>{entry.label}</option>}
      {(known.includes(entry.kind) ? known : [...known, entry.kind]).map((kind) => (
        <option key={kind} value={kind}>
          {t.contactForm.kinds[kind || "none"]}
        </option>
      ))}
    </Select>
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
        <div key={e.key} className="flex items-center gap-2 max-md:gap-1.5">
          <Kind list={list} entry={e} onChange={(kind) => change(e.key, { kind, label: "" })} />
          <Input
            aria-label={one}
            autoComplete="off"
            maxLength={list === "websites" ? 1000 : 250}
            value={e.value}
            onChange={(event) => change(e.key, { value: event.target.value })}
            className="min-w-0 flex-1"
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
        const line = (name: "code" | "city" | "region" | "country") => (
          <Input
            aria-label={t.contactForm[name]}
            placeholder={t.contactForm[name]}
            autoComplete="off"
            maxLength={250}
            value={a[name]}
            onChange={(e) => change({ [name]: e.target.value })}
          />
        );
        return (
          // On phones, the address needs the whole width.
          <div key={a.key} className="flex items-start gap-2 max-md:flex-wrap max-md:justify-between">
            <Kind list="addresses" entry={a} onChange={(kind) => change({ kind, label: "" })} />
            <div className="min-w-0 flex-1 space-y-2 max-md:order-last max-md:basis-full">
              <TextArea
                rows={2}
                aria-label={t.contactForm.street}
                placeholder={t.contactForm.street}
                autoComplete="off"
                maxLength={250}
                value={a.street}
                onChange={(e) => change({ street: e.target.value })}
              />
              <div className="grid grid-cols-[2fr_3fr] gap-2">
                {line("code")}
                {line("city")}
              </div>
              <div className="grid grid-cols-2 gap-2">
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
      <legend className="mb-1 font-medium">{title}</legend>
      <div className="space-y-2">{children}</div>
      <Button icon="add" onClick={onAdd} className="mt-2">
        {add}
      </Button>
    </fieldset>
  );
}

const RemoveButton = ({ what, onClick }: { what: string; onClick: () => void }) => (
  <IconButton icon="close" iconSize={18} tone="plain" label={t.contactForm.removeEntry({ what })} onClick={onClick} className="-mr-2.5" />
);

/** Three fields, because a date field of the browser needs a year. */
function Birthday({ v, set }: { v: Values; set: (patch: Partial<Values>) => void }) {
  const month = (n: number) => formatDay(`2000-${String(n).padStart(2, "0")}-01`, { month: "long" });
  return (
    <fieldset className="min-w-0">
      <legend className="mb-1 font-medium">{t.contactForm.birthday}</legend>
      <div className="flex gap-2">
        <Input
          aria-label={t.contactForm.day}
          placeholder={t.contactForm.day}
          inputMode="numeric"
          maxLength={2}
          value={v.birthDay}
          onChange={(e) => set({ birthDay: e.target.value })}
          className="!w-18 shrink-0"
        />
        <Select aria-label={t.contactForm.month} value={v.birthMonth} onChange={(e) => set({ birthMonth: e.target.value })} className="min-w-0 flex-1">
          <option value="">{t.contactForm.month}</option>
          {Array.from({ length: 12 }, (_, i) => (
            <option key={i} value={String(i + 1)}>
              {month(i + 1)}
            </option>
          ))}
        </Select>
        <Input
          aria-label={t.contactForm.year}
          placeholder={t.contactForm.year}
          inputMode="numeric"
          maxLength={4}
          value={v.birthYear}
          onChange={(e) => set({ birthYear: e.target.value })}
          className="min-w-0 flex-1"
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
    [f.photo, (v) => f.photoStates[v.photo ? "new" : v.photo === null && v.hasPhoto ? "there" : "none"]],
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
