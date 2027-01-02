import { useState, type ReactNode } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { notify, notifyLater } from "../actions";
import { api, isNotFound, type AddressBook, type ContactDetails, type ContactMerger, type DuplicateContacts, type MergeTake } from "../api";
import { nameList } from "../format";
import { Panel } from "../frame/Panel";
import { say, t } from "../i18n";
import { Failure } from "../parts";
import { layoutOf } from "../place.ts";
import { contactKey, contactQuery, contactsQuery, duplicatesQuery, reloadContacts } from "../queries";
import { navigate, usePageState } from "../router";
import { useScreen } from "../screen";
import { queryClient } from "../session";
import { useCollectionLabel } from "../davStatus";
import { Button } from "../ui/Button";
import { errorBox, warningBox } from "../ui/classes";
import { Check } from "../ui/Field";
import { FolderRow } from "../ui/FolderRow";
import { useCollections } from "../useShares";
import Avatar from "./Avatar";
import { birthday } from "./ContactDetails";
import { addressLines, position, secondLine } from "./contacts.ts";

const path = "/contacts/duplicates";
/** Two contacts to compare. They belong to an entry in the history: "back" leads to the list. */
type PageState = { pair?: [number, number] };

/** In the column, while there are any. */
export function DuplicatesRow({ current }: { current: boolean }) {
  const count = useQuery({ ...duplicatesQuery, enabled: useCollections("addressbook") }).data?.length ?? 0;
  return (
    (count > 0 || current) && (
      <div className="pt-2">
        <FolderRow name={t.duplicates.title} icon="copy" tone="plain" count={count} countKind="quiet" countLabel={t.duplicates.count({ n: count })} current={current} onSelect={() => navigate(path)} menu={null} />
      </div>
    )
  );
}

type Props = { addressBooks: AddressBook[]; onClose: () => void };

/** Contacts that look the same, or two of them that become one. */
export default function Duplicates({ addressBooks, onClose }: Props) {
  const pair = usePageState<PageState>()?.pair;
  const exit = layoutOf(useScreen(), "contacts").beside ? "none" : "arrow";
  const close = pair ? () => window.history.back() : onClose;
  return (
    <Panel key={pair?.join()} main named heads label={pair ? t.duplicates.merge : t.duplicates.title} back={pair ? t.duplicates.back : t.contacts.back} exit={pair ? "arrow" : exit} shortcut="Escape" onClose={close}>
      <div className="min-h-0 flex-1 overflow-y-auto px-5 py-5 md:px-6 md:py-6 wide:px-10">
        <div className="@container max-w-3xl space-y-6">{pair ? <Compare pair={pair} addressBooks={addressBooks} onDone={close} /> : <List />}</div>
      </div>
    </Panel>
  );
}

function List() {
  const { data, error, refetch } = useQuery(duplicatesQuery);
  const contacts = useQuery(contactsQuery).data;
  const ignore = useMutation({
    mutationFn: ({ contact, other }: DuplicateContacts) => api.notDuplicates({ contact, other }),
    onSuccess: () => {
      notify(t.duplicates.remembered);
      return refetch();
    },
  });
  if (error) {
    return <p className={errorBox}>{t.duplicates.failed({ reason: error.message })}</p>;
  }
  if (!data || !contacts) {
    return <p className="text-muted">{t.loading}</p>;
  }
  const byId = new Map(contacts.map((c) => [c.id, c]));
  return (
    <>
      <p className="text-muted">{data.length === 0 ? t.duplicates.none : t.duplicates.about}</p>
      {ignore.isError && <Failure>{t.thatFailed({ reason: ignore.error.message })}</Failure>}
      <ul className="space-y-3">
        {data.map((d) => {
          const both = [byId.get(d.contact), byId.get(d.other)];
          if (!both[0] || !both[1]) {
            return null; // deleted meanwhile
          }
          const [one, other] = both.map((c) => c!.name || t.contacts.noName);
          return (
            <li key={`${d.contact} ${d.other}`} data-duplicate className="space-y-3 rounded-card border border-line p-4">
              <div className="grid grid-cols-1 gap-3 @lg:grid-cols-2">
                {both.map((c) => (
                  <div key={c!.id} className="flex min-w-0 items-center gap-3">
                    <Avatar contact={c!} address={c!.emails[0]} size={40} />
                    <div className="min-w-0">
                      <p className="truncate font-medium">{c!.name || t.contacts.noName}</p>
                      <p className="truncate text-13 text-muted">{secondLine(c!)}</p>
                    </div>
                  </div>
                ))}
              </div>
              <p className="text-13 text-muted">{nameList(d.same.map((s) => t.duplicates.same[s]))}</p>
              <div className="flex flex-wrap justify-end gap-2">
                <Button aria-label={t.duplicates.differentPair({ one, other })} disabled={ignore.isPending} onClick={() => ignore.mutate(d)}>
                  {t.duplicates.different}
                </Button>
                <Button kind="main" aria-label={t.duplicates.comparePair({ one, other })} onClick={() => navigate(path, { state: { pair: [d.contact, d.other] } satisfies PageState })}>
                  {t.duplicates.compare}
                </Button>
              </div>
            </li>
          );
        })}
      </ul>
    </>
  );
}

type Side = 0 | 1;
type Choice = keyof MergeTake | "book";

/** What stands for a field in the choice, or nothing if it is empty. */
const shown: Record<Exclude<keyof MergeTake, "photo">, (c: ContactDetails) => string> = {
  name: (c) => c.name,
  nickname: (c) => c.nickname,
  organization: (c) => [c.organization, c.department].filter(Boolean).join(", "),
  title: (c) => c.title,
  birthday: (c) => c.birthday && birthday(c.birthday),
};

function Compare({ pair, addressBooks, onDone }: { pair: [number, number]; addressBooks: AddressBook[]; onDone: () => void }) {
  const [one, other] = [useQuery(contactQuery(pair[0])), useQuery(contactQuery(pair[1]))];
  const error = one.error ?? other.error;
  if (error) {
    return <p className={errorBox}>{isNotFound(error) ? t.duplicates.gone : error.message}</p>;
  }
  if (!one.data || !other.data) {
    return <p className="text-muted">{t.loading}</p>;
  }
  return <Both both={[one.data, other.data]} addressBooks={addressBooks} onDone={onDone} />;
}

function Both({ both, addressBooks, onDone }: { both: [ContactDetails, ContactDetails]; addressBooks: AddressBook[]; onDone: () => void }) {
  const label = useCollectionLabel();
  const [chosen, setChosen] = useState<{ [choice in Choice]?: Side }>({});
  const side = (choice: Choice): Side => chosen[choice] ?? 0;
  const bookOf = (c: ContactDetails) => addressBooks.find((b) => b.id === c.addressBookId);

  const choices: { choice: Choice; options: [ReactNode, ReactNode] }[] = [];
  for (const [field, text] of Object.entries(shown) as [Exclude<keyof MergeTake, "photo">, (c: ContactDetails) => string][]) {
    const [a, b] = both.map(text);
    if (a && b && a !== b) {
      choices.push({ choice: field, options: [a, b] });
    }
  }
  if (both[0].hasPhoto && both[1].hasPhoto) {
    const photo = (at: Side) => <Avatar contact={both[at]} size={64} version={both[at].etag} label={t.duplicates.photoOf({ n: at + 1 })} />;
    choices.push({ choice: "photo", options: [photo(0), photo(1)] });
  }
  if (both[0].addressBookId !== both[1].addressBookId) {
    const book = (c: ContactDetails) => {
      const b = bookOf(c);
      return b ? label(b) : "";
    };
    choices.push({ choice: "book", options: [book(both[0]), book(both[1])] });
  }

  // The one whose address book stays is changed, and the other one goes.
  const keep = side("book");
  const [stays, goes] = [both[keep], both[1 - keep]];
  const differs = (field: keyof MergeTake) => choices.some((c) => c.choice === field) && side(field) !== keep;
  const merger: ContactMerger = {
    keep: stays.id, keepEtag: stays.etag, remove: goes.id, removeEtag: goes.etag,
    take: { name: differs("name"), nickname: differs("nickname"), organization: differs("organization"), title: differs("title"), birthday: differs("birthday"), photo: differs("photo") },
  };
  const preview = useQuery({ queryKey: ["mergePreview", merger], queryFn: () => api.previewMerge(merger), placeholderData: (old) => old, gcTime: 0, retry: false });
  const merge = useMutation({
    mutationFn: () => api.mergeContacts(merger),
    onSuccess: ({ contact, warning, undo }) => {
      notify(warning ? say(warning) : t.duplicates.done({ name: contact.name }), !!warning, undo ? () => void takeBack(undo) : undefined);
      reloadContacts();
      onDone();
    },
    // Someone may have changed one of them. Then the page shows that.
    onError: () => void queryClient.invalidateQueries({ queryKey: contactKey }),
  });
  const error = merge.error ?? preview.error;
  return (
    <>
      <div className="grid grid-cols-1 gap-4 @xl:grid-cols-2">
        {both.map((c, i) => (
          <Summary key={c.id} title={i === 0 ? t.duplicates.first : t.duplicates.second} contact={c} book={bookOf(c)} />
        ))}
      </div>
      {choices.length > 0 && (
        <section aria-label={t.duplicates.choose} className="space-y-3">
          <h2 className="font-semibold">{t.duplicates.choose}</h2>
          {choices.map(({ choice, options }) => (
            <fieldset key={choice} data-choice={choice} className="min-w-0">
              <legend className="text-13 text-muted">{t.duplicates.fields[choice]}</legend>
              <div className="grid grid-cols-1 gap-x-4 @lg:grid-cols-2">
                {options.map((option, i) => (
                  <Check key={i} type="radio" name={choice} checked={side(choice) === i} disabled={merge.isPending} onChange={() => setChosen((old) => ({ ...old, [choice]: i as Side }))}>
                    <span className="min-w-0 wrap-anywhere">{option}</span>
                  </Check>
                ))}
              </div>
            </fieldset>
          ))}
        </section>
      )}
      {preview.data && (
        <div data-result className="space-y-2" aria-busy={preview.isPlaceholderData}>
          <Summary
            title={t.duplicates.result}
            contact={{ ...preview.data.contact, id: (side("photo") === 0 && both[0].hasPhoto) || !both[1].hasPhoto ? both[0].id : both[1].id }}
            book={bookOf(stays)}
          />
          <p className="text-13 text-muted">{t.duplicates.resultNote}</p>
          {preview.data.dropped.length > 0 && (
            <div className={warningBox}>
              <p>{t.duplicates.dropped}</p>
              <ul className="mt-1 list-disc pl-5">
                {preview.data.dropped.map((line, i) => (
                  <li key={i} className="wrap-anywhere">
                    {line}
                  </li>
                ))}
              </ul>
            </div>
          )}
        </div>
      )}
      {error && <Failure>{error.message}</Failure>}
      <div className="flex flex-wrap justify-end gap-2">
        <Button onClick={onDone}>{t.cancel}</Button>
        <Button kind="main" disabled={merge.isPending || !preview.data || preview.isPlaceholderData || preview.isError} onClick={() => merge.mutate()}>
          {t.duplicates.button}
        </Button>
      </div>
    </>
  );
}

async function takeBack(undo: string) {
  const tell = notifyLater();
  try {
    const { warning } = await api.undoMerge({ undo });
    tell(warning ? say(warning) : t.duplicates.undone, !!warning);
  } catch (err) {
    tell(t.form.notRestored({ reason: (err as Error).message }), true);
  }
  reloadContacts();
}

/** All of a contact, in few lines. */
function Summary({ title, contact: c, book }: { title: string; contact: ContactDetails; book?: AddressBook }) {
  const label = useCollectionLabel();
  const lines = [
    position(c), ...c.emails.map((e) => e.value), ...c.phones.map((p) => p.value), ...c.addresses.map((a) => addressLines(a)), ...c.websites.map((w) => w.value),
    c.nickname && `${t.contactForm.nickname}: ${c.nickname}`, c.birthday && `${t.contactForm.birthday}: ${birthday(c.birthday)}`, c.note,
  ].filter(Boolean);
  return (
    <section aria-label={title} className="min-w-0 space-y-2 rounded-card border border-line p-4">
      <h2 className="text-13 font-semibold text-muted">{title}</h2>
      <div className="flex items-center gap-3">
        <Avatar contact={c} address={c.emails[0]?.value} size={44} version={c.etag} />
        <p className="min-w-0 font-semibold wrap-anywhere">{c.name || t.contacts.noName}</p>
      </div>
      {lines.map((line, i) => (
        <p key={i} className="line-clamp-6 wrap-anywhere whitespace-pre-wrap">
          {line}
        </p>
      ))}
      {book && <p className="text-13 wrap-anywhere text-muted">{label(book)}</p>}
    </section>
  );
}
