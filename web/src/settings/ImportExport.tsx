import { useRef, useState } from "react";
import { keepPreviousData, useMutation, useQuery } from "@tanstack/react-query";
import { api, requestForm, type Import, type ImportProblem, type ImportSource, type ImportTarget } from "../api";
import { say, t } from "../i18n";
import { choiceOf, newTarget, targetFor, type Choice, type Place } from "../importTargets.ts";
import { Failure } from "../parts";
import { useCollectionLabel } from "../davStatus";
import { addressBooksQuery, calendarsQuery, davAccountsQuery, importPreviewKey, importQuery, taskListsQuery } from "../queries";
import { queryClient } from "../session";
import { Button, LinkButton } from "../ui/Button";
import { Check, Field, Select } from "../ui/Field";
import { useForNew } from "../useShares";
import { card, Section } from "./Section";

const show = (current: Import | null) => queryClient.setQueryData(importQuery.queryKey, { import: current });

/** Lets the server take files apart. It stores nothing before the import starts. */
function readFiles(files: File[]): Promise<Import> {
  const form = new FormData();
  files.forEach((file) => form.append("file", file));
  return requestForm(api.readImportUrl(), form);
}

/** Brings events and contacts in from files, and saves all of them. */
export default function ImportExport() {
  const accounts = useQuery(davAccountsQuery).data;
  const current = useQuery(importQuery).data?.import;
  const picker = useRef<HTMLInputElement>(null);
  const read = useMutation({ mutationFn: readFiles, onSuccess: show });
  if (!accounts?.some((a) => a.dav.hasPassword)) {
    return null;
  }
  const busy = current?.state === "running" || current?.state === "undoing";
  return (
    <Section title={t.transfer.title} about={t.transfer.about}>
      <div className="flex flex-wrap gap-2">
        <input
          ref={picker}
          type="file"
          multiple
          hidden
          accept=".ics,.ical,.vcf,.vcard,.csv,.zip,text/calendar,text/vcard,text/csv,application/zip"
          onChange={(e) => {
            const files = [...(e.target.files ?? [])];
            e.target.value = ""; // so that the same file can be chosen again
            if (files.length > 0) {
              read.mutate(files);
            }
          }}
        />
        <Button disabled={busy || read.isPending} onClick={() => picker.current?.click()}>
          {read.isPending ? t.transfer.reading : t.transfer.choose}
        </Button>
        <LinkButton icon="download" href={api.exportEverythingUrl()} download>
          {t.transfer.saveAll}
        </LinkButton>
      </div>
      {read.isError && <Failure>{read.error.message}</Failure>}
      {current && !read.isPending && (
        <div className={`space-y-3 ${card}`}>
          {busy ? <Progress current={current} /> : current.state === "ready" || current.state === "stopped" ? <Plan key={current.id} current={current} /> : <Result current={current} />}
        </div>
      )}
    </Section>
  );
}

/** Asks where everything goes, and says what would happen. */
function Plan({ current }: { current: Import }) {
  const calendars = useQuery(calendarsQuery).data?.calendars;
  const lists = useQuery(taskListsQuery).data?.lists;
  const books = useQuery(addressBooksQuery).data?.addressBooks;
  const [choices, setChoices] = useState<Record<number, Choice>>({});
  const [replace, setReplace] = useState(false);
  const accounts = useForNew();
  const label = useCollectionLabel();
  const ready = !!calendars && !!lists && !!books;
  const places = (s: ImportSource): Place[] => ((s.kind === "events" ? calendars : s.kind === "tasks" ? lists : books) ?? []).filter((p) => !p.readOnly && !p.owner);
  const targets: ImportTarget[] = current.sources.map((s, i) => targetFor(s, places(s), accounts.map((a) => a.id), choices[i], i, t.transfer.unnamed));
  const somewhere = targets.some((x) => x.collectionId || x.newName);
  const preview = useQuery({
    queryKey: [...importPreviewKey, current.id, current.added, targets],
    queryFn: () => api.previewImport(current.id, { targets }),
    enabled: ready && somewhere,
    placeholderData: keepPreviousData,
    gcTime: 0,
  });
  const start = useMutation({ mutationFn: () => api.startImport(current.id, { targets, replace }), onSuccess: show });
  const previews = somewhere ? preview.data : undefined;
  const sum = (key: "new" | "different") => previews?.reduce((n, p) => n + p[key], 0) ?? 0;
  const different = sum("different");
  const total = sum("new") + (replace ? different : 0);

  return (
    <>
      {current.state === "stopped" && <Stopped current={current} />}
      <ul className="space-y-4">
        {current.sources.map((s, i) => {
          const p = previews?.[i];
          const target = targets[i];
          return (
            <li key={i} className="space-y-1">
              <p className="font-medium break-words">
                {s.name || t.transfer.unnamed} <span className="font-normal text-muted">· {(s.kind === "contacts" ? t.transfer.contacts : t.transfer[s.kind])({ n: s.entries })}</span>
              </p>
              {s.entries > 0 && (
                <Field label={t.transfer.into}>
                  <Select
                    value={String(choiceOf(target))}
                    onChange={(e) => setChoices({ ...choices, [i]: (Number(e.target.value) || e.target.value) as Choice })}
                  >
                    {places(s).map((c) => (
                      <option key={c.id} value={c.id}>
                        {label(c)}
                      </option>
                    ))}
                    {accounts.map(
                      (a) =>
                        newTarget(s, places(s), a.id, i, t.transfer.unnamed) && (
                          <option key={a.id} value={`new:${a.id}`}>
                            {(s.kind === "events" ? t.transfer.newCalendar : s.kind === "tasks" ? t.transfer.newTaskList : t.transfer.newAddressBook)({
                              name: accounts.length > 1 ? t.collections.inAccount({ account: a.name, name: s.name || t.transfer.unnamed }) : s.name || t.transfer.unnamed,
                            })}
                          </option>
                        ),
                    )}
                    <option value="none">{t.transfer.leaveOut}</option>
                  </Select>
                </Field>
              )}
              {p && (target.collectionId || target.newName) && (
                <p>
                  {[
                    p.new > 0 && t.transfer.isNew({ n: p.new }),
                    p.same > 0 && t.transfer.isSame({ n: p.same }),
                    p.different > 0 && t.transfer.isDifferent({ n: p.different }),
                    p.elsewhere > 0 && (s.kind === "events" ? t.transfer.isInOtherCalendar : s.kind === "tasks" ? t.transfer.isInOtherList : t.transfer.isInOtherBook)({ n: p.elsewhere }),
                    p.twice > 0 && t.transfer.isTwice({ n: p.twice }),
                  ]
                    .filter(Boolean)
                    .join(", ")}
                </p>
              )}
              {p && p.examples.length > 0 && <p className="break-words text-muted">{t.transfer.differentOnes({ titles: p.examples.join(", ") + (p.different > p.examples.length ? ", …" : "") })}</p>}
              {s.others > 0 && <p className="text-muted">{t.transfer.others({ n: s.others })}</p>}
              {s.columns.length > 0 && <p className="break-words text-warning">{t.transfer.columns({ names: s.columns.join(", ") })}</p>}
            </li>
          );
        })}
      </ul>
      <Problems title={t.transfer.problems({ n: current.problemCount })} list={current.problems} count={current.problemCount} />
      {different > 0 && (
        <Check checked={replace} onChange={(e) => setReplace(e.target.checked)}>
          {t.transfer.replace({ n: different })}
        </Check>
      )}
      {current.sources.some((s) => s.kind === "events" && s.entries > 0) && <p className="text-muted">{t.transfer.noMail}</p>}
      {preview.isError && somewhere && <Failure>{preview.error.message}</Failure>}
      {start.isError && <Failure>{start.error.message}</Failure>}
      <div className="flex flex-wrap gap-2">
        <Button kind="main" disabled={total === 0 || start.isPending || preview.isPlaceholderData} onClick={() => start.mutate()}>
          {previews && total === 0 ? t.transfer.nothing : t.transfer.start({ n: total })}
        </Button>
        {current.canUndo && <Undo current={current} />}
        <Forget current={current} label={t.transfer.discard} />
      </div>
    </>
  );
}

function Progress({ current }: { current: Import }) {
  const stop = useMutation({ mutationFn: () => api.stopImport(current.id) });
  const label = current.state === "undoing" ? t.transfer.undoing : t.transfer.running;
  return (
    <>
      <p role="status">
        {label} {current.total > 0 && t.transfer.progress({ n: String(current.finished), total: String(current.total) })}
      </p>
      <progress aria-label={label} className="block h-2 w-full" max={current.total || 1} value={current.total ? current.finished : undefined} />
      <p className="text-muted">{t.transfer.mayLeave}</p>
      {stop.isError && <Failure>{stop.error.message}</Failure>}
      <Button disabled={stop.isPending || stop.isSuccess} onClick={() => stop.mutate()}>
        {t.transfer.stop}
      </Button>
    </>
  );
}

const stored = (current: Import) =>
  [t.transfer.added({ n: current.added }), current.replaced > 0 && t.transfer.replaced({ n: current.replaced })].filter(Boolean).join(", ");

function Stopped({ current }: { current: Import }) {
  return (
    <div className="space-y-1">
      {current.error ? <Failure>{t.transfer.brokeOff({ reason: say(current.error) })}</Failure> : <p>{t.transfer.stopped}</p>}
      <p>
        {stored(current)}. {t.transfer.goOn}
      </p>
      <Problems title={t.transfer.refused({ n: current.refusedCount })} list={current.refused} count={current.refusedCount} />
    </div>
  );
}

function Result({ current }: { current: Import }) {
  return (
    <>
      <p role="status">{current.state === "undone" ? t.transfer.undone : `✓ ${stored(current)}`}</p>
      {current.kept > 0 && <p>{t.transfer.kept({ n: current.kept })}</p>}
      {current.error && <Failure>{say(current.error)}</Failure>}
      <Problems title={t.transfer.refused({ n: current.refusedCount })} list={current.refused} count={current.refusedCount} />
      <div className="flex flex-wrap gap-2">
        <Forget current={current} label={t.transfer.close} />
        {current.canUndo && <Undo current={current} />}
      </div>
      {current.canUndo && <p className="text-muted">{t.transfer.undoNote}</p>}
    </>
  );
}

function Undo({ current }: { current: Import }) {
  const undo = useMutation({ mutationFn: () => api.undoImport(current.id), onSuccess: show });
  return (
    <>
      <Button disabled={undo.isPending} onClick={() => undo.mutate()}>
        {t.transfer.undo}
      </Button>
      {undo.isError && <Failure>{undo.error.message}</Failure>}
    </>
  );
}

function Forget({ current, label }: { current: Import; label: string }) {
  const forget = useMutation({ mutationFn: () => api.stopImport(current.id), onSuccess: () => show(null) });
  return (
    <>
      <Button disabled={forget.isPending} onClick={() => forget.mutate()}>
        {label}
      </Button>
      {forget.isError && <Failure>{forget.error.message}</Failure>}
    </>
  );
}

function Problems({ title, list, count }: { title: string; list: ImportProblem[]; count: number }) {
  if (count === 0) {
    return null;
  }
  return (
    <details>
      <summary className="min-h-11 cursor-pointer content-center text-warning">{title}</summary>
      <ul className="mt-1 max-h-60 space-y-1 overflow-y-auto">
        {list.map((p, i) => (
          <li key={i} className="break-words">
            {p.title || t.transfer.untitled}
            {p.line > 0 && <span className="text-muted"> ({t.transfer.line({ n: String(p.line) })})</span>}: {say(p.reason)}
          </li>
        ))}
        {count > list.length && <li className="text-muted">{t.transfer.more({ n: count - list.length })}</li>}
      </ul>
    </details>
  );
}
