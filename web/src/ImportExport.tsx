import { useRef, useState } from "react";
import { keepPreviousData, useMutation, useQuery } from "@tanstack/react-query";
import { api, requestForm, type Import, type ImportProblem, type ImportSource, type ImportTarget } from "./api";
import { say, t } from "./i18n";
import { newTarget, targetFor, type Choice, type Place } from "./importTargets.ts";
import { Failure } from "./parts";
import { addressBooksQuery, calendarsQuery, davAccountQuery, importPreviewKey, importQuery } from "./queries";
import { queryClient } from "./session";
import { field, primaryButton, secondaryButton } from "./ui";

const show = (current: Import | null) => queryClient.setQueryData(importQuery.queryKey, { import: current });

/** Lets the server take files apart. It stores nothing before the import starts. */
function readFiles(files: File[]): Promise<Import> {
  const form = new FormData();
  files.forEach((file) => form.append("file", file));
  return requestForm(api.readImportUrl(), form);
}

/** Brings events and contacts in from files, and saves all of them. */
export default function ImportExport() {
  const account = useQuery(davAccountQuery).data;
  const current = useQuery(importQuery).data?.import;
  const picker = useRef<HTMLInputElement>(null);
  const read = useMutation({ mutationFn: readFiles, onSuccess: show });
  if (!account?.configured || !account.username || account.needsPassword) {
    return null;
  }
  const busy = current?.state === "running" || current?.state === "undoing";
  return (
    <section className="space-y-3 pt-6">
      <h2 className="text-base font-semibold">{t.transfer.title}</h2>
      <p className="text-sm text-zinc-500">{t.transfer.about}</p>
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
        <button type="button" disabled={busy || read.isPending} onClick={() => picker.current?.click()} className={secondaryButton}>
          {read.isPending ? t.transfer.reading : t.transfer.choose}
        </button>
        <a href={api.exportEverythingUrl()} download className={secondaryButton}>
          {t.transfer.saveAll}
        </a>
      </div>
      {read.isError && <Failure>{read.error.message}</Failure>}
      {current && !read.isPending && (
        <div className="space-y-3 rounded-md border border-zinc-200 p-3 text-sm dark:border-zinc-800">
          {busy ? <Progress current={current} /> : current.state === "ready" || current.state === "stopped" ? <Plan key={current.id} current={current} /> : <Result current={current} />}
        </div>
      )}
    </section>
  );
}

/** Asks where everything goes, and says what would happen. */
function Plan({ current }: { current: Import }) {
  const calendars = useQuery(calendarsQuery).data?.calendars;
  const books = useQuery(addressBooksQuery).data?.addressBooks;
  const [choices, setChoices] = useState<Record<number, Choice>>({});
  const [replace, setReplace] = useState(false);
  const ready = !!calendars && !!books;
  const places = (s: ImportSource): Place[] => ((s.kind === "events" ? calendars : books) ?? []).filter((p) => !p.readOnly);
  const targets: ImportTarget[] = current.sources.map((s, i) => targetFor(s, places(s), choices[i], i, t.transfer.unnamed));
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
                {s.name || t.transfer.unnamed} <span className="font-normal text-zinc-500">· {(s.kind === "events" ? t.transfer.events : t.transfer.contacts)({ n: s.entries })}</span>
              </p>
              {s.entries > 0 && (
                <label className="block">
                  <span className="text-zinc-500">{t.transfer.into}</span>
                  <select
                    className={field}
                    value={target.collectionId ? String(target.collectionId) : target.newName ? "new" : "none"}
                    onChange={(e) => setChoices({ ...choices, [i]: e.target.value === "new" || e.target.value === "none" ? e.target.value : Number(e.target.value) })}
                  >
                    {places(s).map((c) => (
                      <option key={c.id} value={c.id}>
                        {c.name}
                      </option>
                    ))}
                    {newTarget(s, places(s), i, t.transfer.unnamed) && (
                      <option value="new">{(s.kind === "events" ? t.transfer.newCalendar : t.transfer.newAddressBook)({ name: s.name || t.transfer.unnamed })}</option>
                    )}
                    <option value="none">{t.transfer.leaveOut}</option>
                  </select>
                </label>
              )}
              {p && (target.collectionId || target.newName) && (
                <p>
                  {[
                    p.new > 0 && t.transfer.isNew({ n: p.new }),
                    p.same > 0 && t.transfer.isSame({ n: p.same }),
                    p.different > 0 && t.transfer.isDifferent({ n: p.different }),
                    p.elsewhere > 0 && (s.kind === "events" ? t.transfer.isInOtherCalendar : t.transfer.isInOtherBook)({ n: p.elsewhere }),
                    p.twice > 0 && t.transfer.isTwice({ n: p.twice }),
                  ]
                    .filter(Boolean)
                    .join(", ")}
                </p>
              )}
              {p && p.examples.length > 0 && <p className="break-words text-zinc-500">{t.transfer.differentOnes({ titles: p.examples.join(", ") + (p.different > p.examples.length ? ", …" : "") })}</p>}
              {s.others > 0 && <p className="text-zinc-500">{t.transfer.others({ n: s.others })}</p>}
              {s.columns.length > 0 && <p className="break-words text-amber-800 dark:text-amber-300">{t.transfer.columns({ names: s.columns.join(", ") })}</p>}
            </li>
          );
        })}
      </ul>
      <Problems title={t.transfer.problems({ n: current.problemCount })} list={current.problems} count={current.problemCount} />
      {different > 0 && (
        <label className="flex items-start gap-2">
          <input type="checkbox" className="mt-1" checked={replace} onChange={(e) => setReplace(e.target.checked)} />
          <span>{t.transfer.replace({ n: different })}</span>
        </label>
      )}
      {current.sources.some((s) => s.kind === "events" && s.entries > 0) && <p className="text-zinc-500">{t.transfer.noMail}</p>}
      {preview.isError && somewhere && <Failure>{preview.error.message}</Failure>}
      {start.isError && <Failure>{start.error.message}</Failure>}
      <div className="flex flex-wrap gap-2">
        <button type="button" disabled={total === 0 || start.isPending || preview.isPlaceholderData} onClick={() => start.mutate()} className={primaryButton}>
          {previews && total === 0 ? t.transfer.nothing : t.transfer.start({ n: total })}
        </button>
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
      <p className="text-zinc-500">{t.transfer.mayLeave}</p>
      {stop.isError && <Failure>{stop.error.message}</Failure>}
      <button type="button" disabled={stop.isPending || stop.isSuccess} onClick={() => stop.mutate()} className={secondaryButton}>
        {t.transfer.stop}
      </button>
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
      {current.canUndo && <p className="text-zinc-500">{t.transfer.undoNote}</p>}
    </>
  );
}

function Undo({ current }: { current: Import }) {
  const undo = useMutation({ mutationFn: () => api.undoImport(current.id), onSuccess: show });
  return (
    <>
      <button type="button" disabled={undo.isPending} onClick={() => undo.mutate()} className={secondaryButton}>
        {t.transfer.undo}
      </button>
      {undo.isError && <Failure>{undo.error.message}</Failure>}
    </>
  );
}

function Forget({ current, label }: { current: Import; label: string }) {
  const forget = useMutation({ mutationFn: () => api.stopImport(current.id), onSuccess: () => show(null) });
  return (
    <>
      <button type="button" disabled={forget.isPending} onClick={() => forget.mutate()} className={secondaryButton}>
        {label}
      </button>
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
      <summary className="cursor-pointer text-amber-800 dark:text-amber-300">{title}</summary>
      <ul className="mt-1 max-h-60 space-y-1 overflow-y-auto">
        {list.map((p, i) => (
          <li key={i} className="break-words">
            {p.title || t.transfer.untitled}
            {p.line > 0 && <span className="text-zinc-500"> ({t.transfer.line({ n: String(p.line) })})</span>}: {say(p.reason)}
          </li>
        ))}
        {count > list.length && <li className="text-zinc-500">{t.transfer.more({ n: count - list.length })}</li>}
      </ul>
    </details>
  );
}
