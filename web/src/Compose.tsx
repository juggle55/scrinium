import { useCallback, useEffect, useLayoutEffect, useRef, useState, type KeyboardEvent, type ReactNode } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { possibleSenders, senderLabel } from "./accounts.ts";
import { canTakeBack, notify, showDialog } from "./actions";
import { api, isNotFound, type Address, type Draft, type DraftContent, type RichText, type Template } from "./api";
import { showCaret } from "./caret.ts";
import { addImage, attachFiles, changeFiles, changeImages, closeDraft, contentOf, draftKey, formatAddress, keepAsNew, loadDraft, openDraft, originalOf, rememberPlace, storeInTime, storing, takeBack, takePlace, takeTemplate, uploads, type Place } from "./drafts";
import { useDrop } from "./dropFiles";
import { fileSize, pickedTime } from "./format";
import { MenuButton } from "./frame/MenuButton";
import { t } from "./i18n";
import { PlainText } from "./PlainText";
import { accountsQuery, draftsQuery, outboxQuery, statusQuery } from "./queries";
import Recipients from "./Recipients";
import RichEditor, { type Images } from "./RichEditor";
import { paragraph, type Range } from "./richText.ts";
import { useKeyboard, useScreen } from "./screen";
import { daysOf } from "./sendLater.ts";
import { meKey } from "./session";
import { exchangeInRich, exchangeSignature } from "./signature";
import { useStoreFirst } from "./storeFirst";
import { Attachment } from "./ui/Attachment";
import { Button } from "./ui/Button";
import { errorBox, warningBox } from "./ui/classes";
import { Dot } from "./ui/Dot";
import { Input, Select } from "./ui/Field";
import { Icon } from "./ui/Icon";
import { IconButton } from "./ui/IconButton";
import { Menu, type MenuItem } from "./ui/Menu";
import { SplitButton } from "./ui/SplitButton";
import { Toolbar, ToolbarGroup } from "./ui/Toolbar";

type Props = {
  id: number;
  /** It is next to the calendar, as an event is, and not what the page is about. */
  aside?: boolean;
  /** There is no list next to it whose title opens the folders. */
  alone?: boolean;
};

/** Writes a message, in the place of what is open otherwise. Remount it to switch to another draft. */
export default function Compose({ id, aside = false, alone = false }: Props) {
  const query = useQuery({
    queryKey: draftKey(id),
    queryFn: () => loadDraft(id),
    staleTime: Infinity, // while it is open, only this page changes it
    gcTime: 0,
    retry: (count, err) => count < 2 && !isNotFound(err),
  });
  const covered = useKeyboard();
  const newer = query.data && query.data.id !== id ? query.data.id : undefined;
  useEffect(() => {
    if (newer) {
      openDraft(newer);
    }
  }, [newer]);
  const Region = aside ? "section" : "main";
  return (
    <Region
      data-compose
      style={{ paddingBottom: covered || undefined }}
      className={`flex min-h-0 w-full min-w-0 flex-col bg-surface-read ${aside ? "lg:box-border lg:w-[clamp(26.5rem,40%,32rem)] lg:shrink-0 lg:border-l lg:border-line" : "flex-1"}`}
    >
      {query.isError && (
        <div className="space-y-3 p-6">
          <h1 className="sr-only">{t.compose.form}</h1>
          <p role="alert" className={errorBox}>
            {isNotFound(query.error) ? t.compose.missing : query.error.message}
          </p>
          <div className="flex flex-wrap gap-2">
            {!isNotFound(query.error) && <Button onClick={() => void query.refetch()}>{t.message.tryAgain}</Button>}
            <Button onClick={closeDraft}>{t.compose.back}</Button>
          </div>
        </div>
      )}
      {query.data && !newer && <Editor draft={query.data} covered={covered} aside={aside} alone={alone} />}
    </Region>
  );
}

type EditorProps = Required<Omit<Props, "id">> & { draft: Draft; /** By the keyboard, in pixels. */ covered: number };

/** The form for one draft. */
function Editor({ draft, covered, aside, alone }: EditorProps) {
  const { id, attachments: files } = draft;
  const queryClient = useQueryClient();
  const screen = useScreen();
  const phone = screen === "phone";
  const accounts = useQuery(accountsQuery);
  const limit = useQuery(statusQuery).data?.maxUploadBytes ?? Infinity;
  const [content, setContent] = useState<DraftContent>(() => contentOf(draft));
  const [showCopies, setShowCopies] = useState(draft.cc !== "" || draft.bcc !== "");
  const uploading = uploads.use().filter((u) => u.draftId === id);
  const [uploadError, setUploadError] = useState("");
  const status = storing.useStatus(id);
  const unsaved = storing.isUnsaved(id);
  const { waiting, stuck, release, hold } = useStoreFirst(id, unsaved);

  /** What the server gets. It is remembered at once, and not only when the page is drawn again. */
  const latest = useRef(content);
  function change(patch: Partial<DraftContent>) {
    latest.current = { ...latest.current, ...patch };
    storing.remember(id, { ...draft, ...latest.current });
    hold();
    setContent(latest.current);
  }

  // --- leaving -----------------------------------------------------------------------

  const open = useRef(true);
  /** Sent or discarded, or on the way: there is nothing to store or to say when the form goes. */
  const finished = useRef(false);
  /** The user has closed it with its button. */
  const closing = useRef(false);
  const filesNow = useRef(files);
  filesNow.current = files;
  useEffect(() => {
    const before = whatCounts(latest.current, filesNow.current);
    open.current = true;
    storing.opened(id);
    return () => {
      open.current = false;
      if (finished.current) {
        return;
      }
      const stored = storing.closed(id);
      const changed = whatCounts(latest.current, filesNow.current) !== before;
      const { state } = storing.status(id);
      if ((state === "failed" || (changed && !closing.current)) && state !== "gone" && queryClient.getQueryData(meKey)) {
        const say = (failed: boolean) => {
          if (failed || !canTakeBack()) {
            notify(failed ? t.compose.keptHere : t.compose.stored, failed, () => openDraft(id), t.compose.goOn);
          }
        };
        if (state === "failed") {
          say(true);
        } else if (storing.isUnsaved(id)) {
          stored.then(() => say(false), () => say(true));
        } else {
          say(false);
        }
      }
      stored.catch(() => {}); // it is tried again
    };
  }, [id]);
  function close() {
    closing.current = true;
    closeDraft();
  }
  useEffect(() => {
    if (stuck) {
      closing.current = false;
    }
  }, [stuck]);

  function done() {
    finished.current = true;
    storing.forget(id);
    void queryClient.invalidateQueries({ queryKey: draftsQuery.queryKey });
    void queryClient.invalidateQueries({ queryKey: outboxQuery.queryKey });
    if (open.current) {
      release();
      closeDraft();
    }
  }

  // --- what other windows and programs do --------------------------------------------

  const drafts = useQuery(draftsQuery).data;
  const newer = drafts?.find((d) => d.replaces === id);
  const listed = drafts?.find((d) => d.id === id);
  const notice = listed?.notice ?? draft.notice;
  const wasListed = useRef(false);
  useEffect(() => {
    if (listed) {
      wasListed.current = true;
      storing.find(id);
    } else if (drafts && !newer && wasListed.current && !finished.current) {
      // A draft without any text is not listed either, so ask for it.
      api.getDraft(id).catch((err) => isNotFound(err) && open.current && !finished.current && storing.lose(id));
    }
  }, [id, drafts, listed, newer]);
  const gone = status.state === "gone";
  const keep = useMutation({ mutationFn: () => keepAsNew({ ...draft, ...latest.current }), onMutate: release, onError: hold });

  // --- sending and discarding --------------------------------------------------------

  const text = useRef<HTMLTextAreaElement>(null);
  const richPlace = useRef<Range>(undefined);
  const lastFocus = useRef<Element>(null);
  /** For when the draft is opened again. */
  const placeNow = (): Place => (text.current ? { plain: [text.current.selectionStart, text.current.selectionEnd] } : { rich: richPlace.current });
  useLayoutEffect(
    () => () => {
      const now = placeNow();
      const { from } = now.rich ?? {};
      if (!finished.current && (now.plain?.[1] || from?.block || from?.offset)) {
        rememberPlace(id, now);
      }
    },
    [id],
  );
  const sending = useRef(false);
  const send = useMutation({
    mutationFn: async (at?: string) => {
      lastFocus.current = document.activeElement;
      rememberPlace(id, placeNow());
      await storing.store(id);
      finished.current = true;
      return api.sendMessage({ draftId: id, at });
    },
    onSuccess: ({ outboxId, undoSeconds }, at) => {
      done();
      const undo = () => void takeBack(outboxId);
      if (at) {
        notify(t.compose.scheduled({ time: pickedTime(at) }), false, undo);
      } else if (undoSeconds > 0) {
        notify(t.compose.sent, false, undo, undefined, undoSeconds);
      }
    },
    onError: (err) => {
      sending.current = finished.current = false;
      if (!open.current) {
        // Whoever has gone on to something else has to hear of it.
        notify(t.compose.notSent({ subject: latest.current.subject || t.noSubject, reason: err.message }), true, () => openDraft(id), t.compose.goOn);
        void storing.closed(id).catch(() => {});
      }
    },
  });
  /** Once, however often someone presses it before the page shows that. */
  function sendAt(at?: string) {
    if (ready && !sending.current) {
      sending.current = true;
      send.mutate(at);
    }
  }
  const discard = useMutation({
    onMutate: () => {
      finished.current = true;
      release();
    },
    mutationFn: () => (gone ? Promise.resolve() : api.deleteDraft(id).catch((err) => (isNotFound(err) ? undefined : Promise.reject(err)))),
    onSuccess: done,
    onError: () => {
      finished.current = false;
      hold();
    },
  });
  const busy = send.isPending || discard.isPending || keep.isPending;
  const ready = !busy && uploading.length === 0 && !gone;
  const sendLater = () => showDialog({ kind: "sendLater", onPick: sendAt });
  const askToDiscard = () => showDialog({ kind: "confirm", title: t.compose.discardTitle, text: t.compose.discardText, button: t.discard, run: () => discard.mutate() });
  // Nothing can be typed while it is being sent. If that fails, the user goes on where they were.
  useEffect(() => {
    if (!busy) {
      if (document.activeElement === document.body && lastFocus.current instanceof HTMLElement) {
        lastFocus.current.focus({ preventScroll: true });
      }
      lastFocus.current = null;
    }
  }, [busy]);

  // --- the text ----------------------------------------------------------------------

  const senders = possibleSenders(accounts.data, content.senderId);
  const sender = senders.find((s) => s.id === content.senderId);
  function sendFrom(senderId: number) {
    const next = senders.find((s) => s.id === senderId);
    if (next) {
      // Without the old address, its signature is unknown and stays.
      const { text, rich } = latest.current;
      const signed = sender && {
        text: exchangeSignature(text, sender.signature, next.signature),
        rich: rich && exchangeInRich(rich, sender.signature, next.signature),
      };
      change({ accountId: next.accountId, senderId, ...signed });
    }
  }

  const format = useMutation({
    mutationFn: async () => {
      const { text, rich } = latest.current;
      if (!rich) {
        const converted = (await api.convertText({ text })).rich;
        if (latest.current.text === text) {
          change({ rich: converted });
        }
        return;
      }
      const converted = await api.convertText({ rich });
      // The server does the same with the uploads when it gets the text.
      const shown = new Set(rich.flatMap((b) => (b.image ? [b.image.upload] : [])));
      const turnOff = () => {
        const files = queryClient.getQueryData<Draft>(draftKey(id))?.images.filter((u) => shown.has(u.id)) ?? [];
        change({ text: converted.text, rich: null });
        changeImages(id, (old) => old.filter((u) => !shown.has(u.id)));
        changeFiles(id, (old) => [...old, ...files]);
      };
      if (latest.current.rich !== rich) {
        return; // something was typed meanwhile
      }
      if (converted.plain) {
        turnOff();
      } else {
        showDialog({ kind: "confirm", title: t.editor.turnOffTitle, text: `${t.editor.turnOffText}${shown.size > 0 ? ` ${t.editor.turnOffImages}` : ""}`, button: t.editor.turnOff, run: turnOff });
      }
    },
  });

  const [place] = useState(() => takePlace(id));
  const answering = useRef(draft.to !== "").current;
  const box = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (place?.plain) { // taken back
      text.current?.focus({ preventScroll: true });
      text.current?.setSelectionRange(...place.plain);
      showCaret(box.current!);
      return;
    }
    if (answering) {
      text.current?.focus({ preventScroll: true });
    }
    // Above the signature and the quoted text.
    text.current?.setSelectionRange(0, 0);
  }, [answering, place]);
  useLayoutEffect(() => showCaret(box.current!), [content.text, content.rich, covered]);

  // --- templates ---------------------------------------------------------------------

  const richEditor = useRef<{ insert: (doc: RichText) => void }>(null);
  function insertTemplate(template: Template) {
    const { subject, rich, text: plain } = latest.current;
    if (!subject.trim() && template.subject) {
      change({ subject: template.subject });
    }
    if (rich) {
      richEditor.current?.insert(template.rich ?? template.text.split("\n").map((line) => paragraph(line)));
      return;
    }
    const at = text.current?.selectionEnd ?? 0;
    change({ text: plain.slice(0, at) + template.text + plain.slice(at) });
    afterInsert.current = at + template.text.length;
  }
  const afterInsert = useRef<number>(undefined);
  useLayoutEffect(() => {
    if (afterInsert.current !== undefined) {
      text.current?.focus({ preventScroll: true });
      text.current?.setSelectionRange(afterInsert.current, afterInsert.current);
      afterInsert.current = undefined;
    }
  }, [content.text]);
  const insertLatest = useRef(insertTemplate);
  insertLatest.current = insertTemplate;
  useEffect(() => {
    const template = takeTemplate(id);
    if (template) {
      insertLatest.current(template);
    }
  }, [id]);
  const templateItems: MenuItem[] = [
    { label: t.templates.insert, icon: "template", disabled: busy || gone, group: true, onSelect: () => showDialog({ kind: "pickTemplate", onPick: (template) => insertLatest.current(template) }) },
    { label: t.templates.save, icon: "copy", disabled: busy, onSelect: () => showDialog({ kind: "saveTemplate", content: { subject: content.subject, text: content.text, rich: content.rich } }) },
  ];

  // --- files -------------------------------------------------------------------------

  const picker = useRef<HTMLInputElement>(null);
  const attach = useCallback(
    (chosen: File[]) => {
      setUploadError("");
      const total = [...filesNow.current, ...uploads.get().filter((u) => u.draftId === id), ...chosen].reduce((sum, f) => sum + f.size, 0);
      if (total > limit) {
        setUploadError(t.compose.tooLarge({ limit: fileSize(limit), total: fileSize(total) }));
      } else if (chosen.length > 0) {
        void attachFiles(id, chosen, (error) => (open.current ? setUploadError(error) : notify(error, true)));
      }
    },
    [id, limit],
  );
  async function detach(file: number) {
    setUploadError("");
    try {
      await api.deleteUpload(file);
      changeFiles(id, (old) => old.filter((f) => f.id !== file));
    } catch (err) {
      setUploadError((err as Error).message);
    }
  }
  /** A large group, whose people do not see each other. */
  function hide(people: Address[]) {
    const { bcc } = latest.current;
    const more = people.filter(({ addr }) => !bcc.toLowerCase().includes(addr.toLowerCase()));
    const before = bcc.trim() && !/[,;]\s*$/.test(bcc) ? `${bcc}, ` : bcc;
    change({ bcc: before + more.map((p) => `${formatAddress(p)}, `).join("") });
    setShowCopies(true);
  }
  const drop = useDrop(ready || uploading.length > 0 ? attach : undefined);
  const [intoText, setIntoText] = useState(false);
  const images: Images = {
    own: draft.images,
    add: (file) => {
      setUploadError("");
      return addImage(id, file, (error) => (open.current ? setUploadError(error) : notify(error, true)));
    },
    original: (upload) => {
      const file = originalOf(upload);
      return file && (() => attach([file]));
    },
    onDrag: setIntoText,
  };

  // --- how it looks ------------------------------------------------------------------

  const [bar, setBar] = useState<HTMLElement | null>(null);
  const formatting: MenuItem = { label: t.editor.label, icon: "formatting", disabled: format.isPending || busy, onSelect: () => format.mutate() };
  const later: MenuItem = { label: t.compose.later, icon: "outbox", disabled: !ready, onSelect: sendLater };
  const askToRemind = () => showDialog({ kind: "remindMe", onPick: (remind) => change({ remind }) });
  const remindItem: MenuItem = { label: t.awaiting.menu, icon: "bell", disabled: busy || gone, onSelect: askToRemind };
  const discardItem: MenuItem = { label: t.discard, icon: "trash", tone: "danger", disabled: busy, onSelect: askToDiscard, group: true };
  /** There is little room for the bar, so that what is needed less is in its menu. */
  const narrow = aside || (screen === "medium" && !alone);
  const say = send.isPending ? t.compose.sending : t.compose.send;
  const attachButton = <IconButton icon="attachment" label={t.compose.attach} disabled={busy || gone} onClick={() => picker.current?.click()} />;
  const closeButton = <IconButton icon="close" label={t.close} disabled={busy} onClick={close} />;
  const state = <State status={status.state} waiting={waiting} />;
  const error = send.error ?? discard.error ?? format.error ?? keep.error;

  function onKeyDown(e: KeyboardEvent) {
    if (e.key === "Enter" && (e.ctrlKey || e.metaKey)) {
      e.preventDefault();
      sendAt();
    } else if (e.key === "Enter" && e.target instanceof HTMLInputElement) {
      e.preventDefault(); // too easy to hit for something that sends
    }
  }
  return (
    <form aria-label={t.compose.form} onSubmit={(e) => e.preventDefault()} onKeyDown={onKeyDown} {...drop.handlers} className="relative flex min-h-0 flex-1 flex-col">
      <h1 className="sr-only">{content.subject || t.compose.newMessage}</h1>
      <input
        ref={picker}
        type="file"
        multiple
        hidden
        onChange={(e) => {
          attach([...(e.target.files ?? [])]);
          e.target.value = ""; // so that the same file can be chosen again
        }}
      />
      {phone ? (
        <header data-bar className="box-content flex h-15 shrink-0 items-center gap-1 border-b border-line bg-surface-side px-1.5">
          {closeButton}
          {state}
          <Button kind="main" disabled={!ready} aria-keyshortcuts="Control+Enter" onClick={() => sendAt()}>
            {say}
          </Button>
          <Menu
            label={t.blocks.more}
            items={[
              later,
              remindItem,
              { ...formatting, label: content.rich ? t.editor.turnOff : t.editor.turnOn },
              ...templateItems,
              discardItem,
            ]}
          >
            {(trigger) => <IconButton icon="more" label={t.blocks.more} disabled={busy} {...trigger} />}
          </Menu>
        </header>
      ) : (
        // Where there is little room, the state needs that of the lines between the groups.
        <Toolbar label={t.compose.actions} className={narrow ? "*:before:!hidden" : ""}>
          {alone && <MenuButton />}
          <SplitButton align="left" shortcut="Control+Enter" disabled={!ready} onClick={() => sendAt()} menuLabel={t.compose.otherWays} items={[later, remindItem]} className="mr-1 ml-1 shrink-0 wide:ml-0">
            {say}
          </SplitButton>
          <ToolbarGroup>
            {attachButton}
            <IconButton icon="formatting" label={t.editor.label} pressed={!!content.rich} disabled={formatting.disabled} onClick={formatting.onSelect} />
          </ToolbarGroup>
          {state}
          <ToolbarGroup>
            <Menu label={t.blocks.more} items={narrow ? [...templateItems, discardItem] : templateItems}>
              {(trigger) => <IconButton icon="more" label={t.blocks.more} disabled={busy} {...trigger} />}
            </Menu>
            {!narrow && <IconButton icon="trash" tone="danger" label={t.discard} disabled={busy} onClick={askToDiscard} />}
            {closeButton}
          </ToolbarGroup>
        </Toolbar>
      )}
      {!phone && content.rich && <div ref={setBar} inert={busy} className="shrink-0 border-b border-line px-1.5 wide:px-4" />}
      {stuck && (
        <div role="alert" className={`m-3 mb-0 max-h-1/2 shrink-0 overflow-y-auto md:mx-4 ${errorBox}`}>
          <p>{gone ? `${t.compose.gone} ${t.compose.goneText}` : t.compose.stays({ reason: stuck.reason })}</p>
          {status.state === "failed" && <p className="mt-1">{t.compose.leaveNote}</p>}
          <div className="mt-3 flex flex-wrap gap-2">
            {gone && <Button onClick={() => keep.mutate()}>{t.compose.keepAsNew}</Button>}
            {gone && <Button onClick={() => discard.mutate()}>{t.discard}</Button>}
            {!gone && <Button onClick={() => void storeInTime(id).then(stuck.go, () => {})}>{t.message.tryAgain}</Button>}
            {status.state === "failed" && <Button onClick={stuck.go}>{t.compose.leaveAnyway}</Button>}
          </div>
        </div>
      )}
      <div ref={box} inert={busy} className="flex min-h-0 flex-1 flex-col gap-2 overflow-y-auto px-4 py-4 max-md:px-3.5 max-md:py-3 wide:px-6">
        {gone ? (
          !stuck && (
            <Notice button={unsaved ? t.compose.keepAsNew : undefined} onClick={() => keep.mutate()}>
              {t.compose.gone} {unsaved && t.compose.goneText} {unsaved && files.length > 0 && t.compose.goneFiles}
            </Notice>
          )
        ) : newer ? (
          <Notice button={t.compose.showNewer} onClick={() => openDraft(newer.id)}>
            {t.compose.newerElsewhere}
          </Notice>
        ) : (
          notice && <Notice>{t.compose.notices[notice]}</Notice>
        )}
        {status.state === "refused" && !stuck && (
          <p role="alert" className={errorBox}>
            {t.notSaved({ reason: status.reason ?? "" })}
          </p>
        )}
        {error && (
          <p role="alert" className={errorBox}>
            {error.message}
          </p>
        )}
        <Line label={t.compose.from}>
          {sender && senders.length === 1 ? (
            <span className="flex min-h-11 min-w-0 items-center gap-2.5 px-3 text-16 break-words max-md:min-h-12 md:text-14">
              <Dot color={accounts.data?.find((a) => a.id === sender.accountId)?.color} />
              <span className="min-w-0 [overflow-wrap:anywhere]">{senderLabel(sender)}</span>
            </span>
          ) : (
            <span className="relative min-w-0 flex-1">
              {sender && <Dot color={accounts.data?.find((a) => a.id === sender.accountId)?.color} className="pointer-events-none absolute top-1/2 left-3.5 -translate-y-1/2" />}
              <Select aria-label={t.compose.from} className={sender ? "pl-8" : ""} value={content.senderId} onChange={(e) => sendFrom(Number(e.target.value))}>
                {!sender && <option value={content.senderId}>{accounts.data ? t.compose.chooseSender : ""}</option>}
                {senders.map((s) => (
                  <option key={s.id} value={s.id}>
                    {senderLabel(s)}
                  </option>
                ))}
              </Select>
            </span>
          )}
        </Line>
        <Line label={t.compose.to}>
          <Recipients label={t.compose.to} value={content.to} autoFocus={!answering && !place} onChange={(to) => change({ to })} onHide={hide} />
          {!showCopies && (
            <button type="button" onClick={() => setShowCopies(true)} className="min-h-11 shrink-0 px-1 text-13 text-muted underline max-md:min-h-12">
              {t.compose.copies}
            </button>
          )}
        </Line>
        {showCopies && (
          <>
            <Line label={t.compose.cc}>
              <Recipients label={t.compose.cc} value={content.cc} onChange={(cc) => change({ cc })} onHide={hide} />
            </Line>
            <Line label={t.compose.bcc}>
              <Recipients label={t.compose.bcc} value={content.bcc} onChange={(bcc) => change({ bcc })} />
            </Line>
          </>
        )}
        <Line label={t.compose.subject}>
          <Input aria-label={t.compose.subject} value={content.subject} onChange={(e) => change({ subject: e.target.value })} />
        </Line>
        {content.remind && (
          <div data-remind className="flex flex-wrap items-center gap-x-3 rounded-control bg-selected/50 px-3 text-14">
            <Icon name="bell" size={18} />
            <span className="min-w-48 flex-1 py-2">
              {content.remind.at ? t.awaiting.waits({ time: pickedTime(content.remind.at) }) : t.awaiting.whenAfter({ n: daysOf(content.remind.afterSeconds ?? 0) })}
            </span>
            <button type="button" onClick={askToRemind} className={textButton}>
              {t.awaiting.change}
            </button>
            <button type="button" onClick={() => change({ remind: undefined })} className={textButton}>
              {t.awaiting.remove}
            </button>
          </div>
        )}
        {uploadError && (
          <p role="alert" className={errorBox}>
            {uploadError}
          </p>
        )}
        {files.length + uploading.length > 0 && (
          <ul aria-label={t.compose.attachments} className="flex flex-wrap gap-2">
            {files.map((f) => (
              <li key={f.id} className={fileWidth}>
                <Attachment name={f.name} size={fileSize(f.size)} onRemove={gone ? undefined : () => void detach(f.id)} />
              </li>
            ))}
            {uploading.map((u) => (
              <li key={`u${u.key}`} className={fileWidth}>
                <Attachment name={u.name} size={fileSize(u.size)} progress={Math.min(u.progress, 0.99)} onRemove={u.cancel} />
              </li>
            ))}
          </ul>
        )}
        <p role="status" className="sr-only">
          {uploading.length > 0 && t.compose.uploading}
        </p>
        {content.rich ? (
          <RichEditor label={t.compose.text} bar={bar} value={content.rich} autoFocus={answering} place={place?.rich} onPlace={(range) => (richPlace.current = range)} onChange={(rich) => change({ rich })} images={gone ? undefined : images} handle={richEditor} />
        ) : (
          <PlainText ref={text} label={t.compose.text} value={content.text} onChange={(text) => change({ text })} onFiles={attach} />
        )}
      </div>
      {phone && (
        <div inert={busy} className={`flex shrink-0 items-end gap-1 border-t border-line bg-surface-side px-1.5 py-1 ${covered ? "" : "pb-[calc(0.25rem+env(safe-area-inset-bottom))]"}`} data-tools>
          {attachButton}
          {content.rich && <div ref={setBar} className="relative min-w-0 flex-1 pl-1 before:absolute before:bottom-2.5 before:left-0 before:h-7 before:w-px before:bg-line-short" />}
        </div>
      )}
      {drop.over && !intoText && (
        <div className="pointer-events-none absolute inset-0 z-30 flex flex-col items-center justify-center gap-3 border-2 border-dashed border-accent bg-surface-read/95 p-6 text-center text-16 font-semibold" data-drop>
          <Icon name="attachment" size={32} />
          {t.compose.drop}
        </div>
      )}
    </form>
  );
}

const textButton = "min-h-11 shrink-0 px-1 text-13 underline max-md:min-h-12";
const fileWidth = "max-w-full max-md:w-full md:max-w-80 md:min-w-52.5";

/** To find out whether anything was changed. */
const whatCounts = (content: DraftContent, files: { id: number }[]) => JSON.stringify([content, files.map((f) => f.id)]);

/** The state of the draft. Not every time it is stored is worth telling, only the first one, and when it fails. */
function State({ status, waiting }: { status: "saved" | "changed" | "failed" | "refused" | "gone"; waiting: boolean }) {
  const failed = status === "failed" || status === "refused" || status === "gone";
  const [said, setSaid] = useState("");
  const changed = useRef(false);
  useEffect(() => {
    if (status === "changed") {
      changed.current = true;
    } else if (failed) {
      setSaid(status === "failed" ? t.compose.notSaved : t.compose.notSavedShort);
      changed.current = true;
    } else if (changed.current) {
      setSaid(t.compose.saved);
    }
  }, [status, failed]);
  const text = failed && !waiting ? t.compose.notSavedShort : status === "saved" ? t.compose.saved : t.compose.saving;
  return (
    <span className="min-w-0 flex-1 px-1 text-right text-12 max-md:text-left max-md:text-13 wide:px-1.5">
      <span aria-hidden title={status === "failed" ? t.compose.notSaved : text} data-state={status} className={`line-clamp-2 ${failed && !waiting ? "font-semibold text-danger" : "text-muted"}`}>
        {text}
      </span>
      <span role="status" className="sr-only">
        {said}
      </span>
    </span>
  );
}

/** What the user has to know about the draft. */
function Notice({ button, onClick, children }: { button?: string; onClick?: () => void; children: ReactNode }) {
  return (
    <div role="status" className={`flex flex-wrap items-center gap-x-4 gap-y-2 ${warningBox}`}>
      <span className="min-w-48 flex-1">{children}</span>
      {button && <Button onClick={onClick}>{button}</Button>}
    </div>
  );
}

function Line({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="flex items-center gap-3 max-md:gap-2">
      <span aria-hidden className="w-14 shrink-0 text-14 text-muted">
        {label}
      </span>
      {children}
    </div>
  );
}
