import { useEffect, useRef, useState, type ReactNode } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { showDialog } from "./actions";
import MessageFrame from "./MessageFrame";
import { api, loadBlob, type Address, type Attachment, type MessageDetail } from "./api";
import { showSender } from "./contacts/edit";
import { compose } from "./drafts";
import { dateTime, fileSize, fullDateTime } from "./format";
import { fill, fixHeights, hasEarlier, page, placeholder, printEarlier, printPage, printText } from "./frame.ts";
import Invitation from "./Invitation";
import { t } from "./i18n";
import { printFrame } from "./print";
import { davAccountQuery, imageSendersQuery, messageQuery } from "./queries";
import { navigate } from "./router";
import { queryClient } from "./session";
import { useShortcuts } from "./shortcuts";
import { errorBox, errorText, primaryButton, secondaryButton, warningBox } from "./ui";

type Props = {
  id: number;
  onClose: () => void;
  /** Buttons next to those for answering. */
  actions: ReactNode;
};

/** One opened message. Remount it to switch to another. */
export default function MessageView({ id, onClose, actions }: Props) {
  const query = useQuery(messageQuery(id));
  const loaded = query.isSuccess;
  useEffect(() => {
    if (loaded) {
      api.messageOpened(id).catch(() => {}); // it can still be read
    }
  }, [loaded, id]);

  return (
    <article data-message aria-label={t.message.label} className="flex min-h-0 min-w-0 flex-1 flex-col max-md:overflow-y-auto">
      <div className="flex shrink-0 justify-end px-4 pt-3 lg:hidden">
        <button type="button" onClick={onClose} className={secondaryButton}>
          {t.message.back}
        </button>
      </div>
      {query.isPending && <p className="p-6 text-sm text-zinc-500">{t.loading}</p>}
      {query.isError && (
        <div className="space-y-3 p-6">
          <p className={errorBox}>{query.error.message}</p>
          <button type="button" onClick={() => query.refetch()} className={secondaryButton}>
            {t.message.tryAgain}
          </button>
        </div>
      )}
      {query.data && <MessageContent message={query.data} actions={actions} />}
    </article>
  );
}

type ContentProps = {
  message: MessageDetail;
  /** Buttons next to those for answering. */
  actions?: ReactNode;
  /** Takes as much height as it needs, for several below each other. Otherwise the text scrolls by itself. */
  whole?: boolean;
  /** The keyboard concerns this message. */
  active?: boolean;
  showSubject?: boolean;
};

/** A message that is loaded. */
export function MessageContent({ message: m, actions, whole = false, active = true, showSubject = true }: ContentProps) {
  const [plain, setPlain] = useState(false);
  const real = m.senderCheck === "real";
  const [remote, setRemote] = useState(m.senderListed && real);
  const always = useMutation({
    mutationFn: () => api.addImageSender({ address: m.from[0].addr }),
    onSuccess: () => {
      setRemote(true);
      void queryClient.invalidateQueries({ queryKey: imageSendersQuery.queryKey });
    },
  });
  const images = useQuery({
    queryKey: ["messageImages", m.id, remote],
    queryFn: () => loadImages(m, remote),
    enabled: remote || m.html.includes('src="part:'),
    staleTime: Infinity,
    gcTime: 0, // they can be large, and the message rarely comes back
    placeholderData: (previous) => previous,
  });
  const loadingRemote = remote && images.isFetching;
  const failed = remote && !images.isFetching ? (images.data?.failed ?? 0) : 0;
  const showHtml = m.html !== "" && !plain;

  function print() {
    const run = (earlier: boolean) => () => {
      const people = (list: Address[]) => list.map(fullAddress).join(", ");
      const head = {
        subject: m.subject || t.noSubject,
        lines: [
          [t.message.from, people(m.from)],
          [t.message.to, people(m.to)],
          [t.message.cc, people(m.cc)],
          [t.message.date, m.date && fullDateTime(m.date)],
          [t.message.attachments, m.attachments.map((a) => a.name).join(", ")],
        ] as [string, string][],
      };
      const text = m.text + (earlier && m.earlierText ? `\n\n${m.earlierText}` : "");
      printFrame(printPage(head, showHtml ? fill(printEarlier(m.html, earlier), images.data?.urls, "") : printText(text || t.message.noText)));
    };
    if (showHtml ? hasEarlier(m.html) : m.earlierText) {
      showDialog({
        kind: "choose",
        title: t.message.print,
        options: [
          { label: t.message.printNew, run: run(false) },
          { label: t.message.printAll, run: run(true) },
        ],
      });
    } else {
      run(false)();
    }
  }
  usePrintKey(active ? print : undefined);

  return (
    <>
      <header className={`shrink-0 space-y-2 px-4 text-sm md:px-6 ${whole ? "pt-1 pb-3" : "border-b border-zinc-200 py-4 dark:border-zinc-800"}`}>
        {showSubject && <h2 className={`font-semibold break-words ${whole ? "" : "text-lg"}`}>{m.subject || t.noSubject}</h2>}
        <div className="flex items-start justify-between gap-4 max-md:flex-col max-md:items-stretch max-md:gap-1">
          <dl className="min-w-0 space-y-0.5">
            <Addresses label={t.message.from} list={m.from} />
            <Addresses label={t.message.to} list={m.to} />
            <Addresses label={t.message.cc} list={m.cc} />
          </dl>
          <time dateTime={m.date} className="shrink-0 text-xs text-zinc-500">
            {dateTime(m.date)}
          </time>
        </div>
        {m.attachments.length > 0 && (
          <ul aria-label={t.message.attachments} className="flex max-h-28 flex-wrap gap-2 overflow-y-auto pt-1">
            {m.attachments.map((a) => (
              <AttachmentLink key={a.id} messageId={m.id} attachment={a} />
            ))}
          </ul>
        )}
        {m.draft ? (
          <Continue id={m.id}>{actions}</Continue>
        ) : (
          <Answer id={m.id} several={m.to.length + m.cc.length > 1} active={active}>
            {actions}
          </Answer>
        )}
        <div className="flex flex-wrap gap-x-4 gap-y-1">
          {[
            ...(m.html !== "" ? [{ label: plain ? t.message.formatted : t.message.plain, run: () => setPlain(!plain) }] : []),
            { label: t.message.print, run: print },
            { label: t.message.original, run: () => showDialog({ kind: "origin", message: m }) },
          ].map(({ label, run }) => (
            <button key={label} type="button" onClick={run} className="text-xs text-zinc-500 underline hover:text-zinc-900 dark:hover:text-zinc-100">
              {label}
            </button>
          ))}
        </div>
      </header>

      {m.invitation && <Invitation messageId={m.id} />}
      {m.incomplete && (
        <p className={`m-4 mb-0 shrink-0 ${warningBox}`}>
          {t.message.incomplete}
        </p>
      )}
      {showHtml && m.remoteImages > 0 && (!remote || loadingRemote || failed > 0) && (
        <div role="status" className={`m-4 mb-0 flex shrink-0 flex-wrap items-center gap-x-4 gap-y-2 ${warningBox}`}>
          {!remote && (
            <>
              <span className="min-w-60 flex-1">
                {t.message.remoteImages}
                {m.senderListed && !real && ` ${t.message.notReal[m.senderCheck === "failed" ? "failed" : "unknown"]}`}
              </span>
              <button type="button" onClick={() => setRemote(true)} className="shrink-0 font-medium underline">
                {t.message.loadThem}
              </button>
              {real && !m.senderListed && (
                <button type="button" disabled={always.isPending} onClick={() => always.mutate()} className="shrink-0 font-medium underline">
                  {t.message.always}
                </button>
              )}
              {m.senderCheck === "noServer" && (
                <button type="button" onClick={() => navigate("/settings")} className="shrink-0 text-xs underline">
                  {t.message.alwaysSettings}
                </button>
              )}
              {always.isError && <span role="alert">{always.error.message}</span>}
            </>
          )}
          {loadingRemote && <span>{t.message.loadingImages}</span>}
          {failed > 0 && <span>{t.message.imagesFailed({ n: failed })}</span>}
        </div>
      )}

      {showHtml ? (
        // A new key makes a new frame: changing srcDoc would add a step to the
        // history.
        <MessageFrame key={images.dataUpdatedAt} whole={whole} srcDoc={page(fill(whole ? fixHeights(m.html) : m.html, images.data?.urls, t.message.earlier), whole ? wholeStyle : "")} />
      ) : (
        <pre
          tabIndex={whole ? undefined : 0}
          className={`px-4 py-4 font-sans text-sm break-words whitespace-pre-wrap md:px-6 ${whole ? "" : "min-h-0 flex-1 overflow-auto max-md:flex-none max-md:overflow-visible"}`}
        >
          {m.text || t.message.noText}
          {m.earlierText && (
            <details className="mt-4">
              <summary className="cursor-pointer text-zinc-500">{t.message.earlier}</summary>
              {m.earlierText}
            </details>
          )}
        </pre>
      )}
    </>
  );
}

/** For a message in a folder for drafts, whichever program has stored it there. */
function Continue({ id, children }: { id: number; children: ReactNode }) {
  const start = useMutation({ mutationFn: compose });
  return (
    <div className="flex flex-wrap items-center gap-2 pt-1">
      <button type="button" disabled={start.isPending} onClick={() => start.mutate({ mode: "continue", messageId: id })} className={`${primaryButton} !py-1`}>
        {t.message.goOn}
      </button>
      {children}
      {start.isError && (
        <span role="alert" className={`text-xs ${errorText}`}>
          {start.error.message}
        </span>
      )}
    </div>
  );
}

function Answer({ id, several, active, children }: { id: number; several: boolean; active: boolean; children: ReactNode }) {
  const start = useMutation({ mutationFn: compose });
  const answer = (mode: "reply" | "replyAll" | "forward") => {
    if (!start.isPending) {
      start.mutate({ mode, messageId: id });
    }
  };
  useShortcuts(active ? { r: () => answer("reply"), a: () => answer("replyAll"), f: () => answer("forward") } : {});
  const button = (mode: "reply" | "replyAll" | "forward", label: string) => (
    <button
      type="button"
      disabled={start.isPending}
      onClick={() => answer(mode)}
      className={`${secondaryButton} !py-1`}
    >
      {label}
    </button>
  );
  return (
    <div className="flex flex-wrap items-center gap-2 pt-1">
      {button("reply", t.message.reply)}
      {several && button("replyAll", t.message.replyAll)}
      {button("forward", t.message.forward)}
      {children}
      {start.isError && (
        <span role="alert" className={`text-xs ${errorText}`}>
          {start.error.message}
        </span>
      )}
    </div>
  );
}

const fullAddress = (a: Address) => (a.name && a.addr ? `${a.name} <${a.addr}>` : a.name || a.addr);

/** Ctrl+P prints the message: the browser alone would cut it off, because it is in a frame. */
function usePrintKey(print: (() => void) | undefined) {
  const latest = useRef(print);
  latest.current = print;
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if ((e.ctrlKey || e.metaKey) && !e.shiftKey && !e.altKey && e.key.toLowerCase() === "p" && latest.current && !document.querySelector("dialog[open]")) {
        e.preventDefault();
        latest.current();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, []);
}

function Addresses({ label, list }: { label: string; list: Address[] }) {
  const canShow = !!useQuery(davAccountQuery).data?.username;
  if (list.length === 0) {
    return null;
  }
  return (
    <div className="flex gap-2">
      <dt className="w-10 shrink-0 text-zinc-500">{label}</dt>
      <dd className="max-h-24 min-w-0 overflow-y-auto break-words">
        {/* The address is always visible: anyone can choose any name. */}
        {list.map((a, i) => {
          const text = fullAddress(a);
          return (
            <span key={i}>
              {i > 0 && ", "}
              {canShow && a.addr ? (
                <button type="button" title={t.contacts.show({ address: a.addr })} onClick={() => void showSender(a)} className="text-left hover:underline">
                  {text}
                </button>
              ) : (
                text
              )}
            </span>
          );
        })}
      </dd>
    </div>
  );
}

function AttachmentLink({ messageId, attachment: a }: { messageId: number; attachment: Attachment }) {
  return (
    <li className="max-w-full">
      <a
        href={api.getPartUrl(messageId, a.id)}
        download={a.name}
        title={`${a.name} (${a.type})`}
        className="flex items-baseline gap-2 rounded-md border border-zinc-300 px-2 py-1 text-xs hover:bg-zinc-100 dark:border-zinc-700 dark:hover:bg-zinc-800"
      >
        <span className="truncate">{a.name}</span>
        <span className="shrink-0 text-zinc-500">{fileSize(a.size)}</span>
      </a>
    </li>
  );
}

// --- the frame ---------------------------------------------------------------

/** The page around it scrolls, except sideways. */
const wholeStyle = "html { overflow-x: auto; overflow-y: hidden }\n";

type Images = { urls: Map<string, string>; failed: number };

/**
 * Loads the images of a message as data: URLs. The frame cannot do that: it
 * has no origin, so browsers do not let it load anything from Scrinium.
 */
async function loadImages(m: MessageDetail, remote: boolean): Promise<Images> {
  const names = new Set([...m.html.matchAll(placeholder)].map((match) => match[1]));
  const queue = [...names].filter((name) => name.startsWith("part:") || (remote && name.startsWith("remote:")));
  const urls = new Map<string, string>();
  let failed = 0;

  async function worker() {
    for (let name = queue.pop(); name !== undefined; name = queue.pop()) {
      const [kind, id] = name.split(":");
      try {
        const blob = await loadBlob(kind === "part" ? api.getPartUrl(m.id, id) : api.getImageUrl(m.id, id));
        if (!blob.type.startsWith("image/")) {
          throw new Error("not an image");
        }
        urls.set(name, await dataUrl(blob));
      } catch {
        failed++;
      }
    }
  }
  await Promise.all(Array.from({ length: 4 }, worker));
  return { urls, failed };
}

function dataUrl(blob: Blob): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => resolve(reader.result as string);
    reader.onerror = () => reject(reader.error);
    reader.readAsDataURL(blob);
  });
}
