import { useContext, useEffect, useMemo, useRef, useState } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { notify, showDialog } from "./actions";
import { api, loadBlob, type Address, type MessageDetail } from "./api";
import { answerItems, CommandsContext, viewItems, type Commands } from "./commands.ts";
import { initials, splitName } from "./contacts/contacts.ts";
import { showSender } from "./contacts/edit";
import { usePhoto } from "./contacts/known";
import { shortName } from "./conversations.ts";
import { compose } from "./drafts";
import { fileSize, fullDateTime, longDate, nameList, shortDate } from "./format";
import { fill, fixHeights, hasEarlier, page, placeholder, printEarlier, printPage, printText } from "./frame.ts";
import { t } from "./i18n";
import Invitation from "./Invitation";
import { AccountTag } from "./OriginTag";
import { useCollections, useOrigin } from "./useShares";
import { askToRemind, isSent, useWaiting } from "./later";
import { WaitingLine } from "./LaterLines";
import MessageFrame from "./MessageFrame";
import { printFrame } from "./print";
import { isClosed, ProtectionLine } from "./ProtectionLine";
import { mailAccountsQuery, imageSendersQuery, mailboxesQuery, messageQuery } from "./queries";
import { navigate } from "./router";
import { useScreen, useTouch } from "./screen";
import { oauthProvider } from "./presets";
import { ruleFor } from "./rules.ts";
import { areaPath } from "./settings/areas.ts";
import { openRule } from "./settings/openRule.ts";
import { queryClient } from "./session";
import { useShortcuts } from "./shortcuts";
import { Attachment } from "./ui/Attachment";
import { Avatar } from "./ui/Avatar";
import { Button } from "./ui/Button";
import { errorBox, warningBox } from "./ui/classes";
import { Icon } from "./ui/Icon";
import { IconButton } from "./ui/IconButton";
import { Menu } from "./ui/Menu";
import { unlockFirst } from "./unlocking";
import { NewsletterLine } from "./Unsubscribe";

/** One opened message. Remount it to switch to another. */
export default function MessageView({ id }: { id: number }) {
  const query = useQuery(messageQuery(id));
  const fit = useFit();
  const loaded = query.isSuccess;
  useEffect(() => {
    if (loaded) {
      api.messageOpened(id).catch(() => {}); // it can still be read
    }
  }, [loaded, id]);

  return (
    <article data-open className="flex min-h-0 flex-1 flex-col overflow-y-auto *:shrink-0">
      {query.isPending && <Loading />}
      {query.isError && <LoadFailed error={query.error} onRetry={() => query.refetch()} />}
      {query.data && <MessageContent message={query.data} active whole={fit} />}
    </article>
  );
}

/** Phones and tablets have little room, and no way to make a window wider. There, a message that is too wide is made to fit. */
function useFit(): boolean {
  const phone = useScreen() === "phone";
  return useTouch() || phone;
}

/** While a message is loading. It has the heading of the page. */
export const Loading = () => <h1 className="px-5 py-7 text-14 text-muted md:px-6 wide:px-10">{t.loading}</h1>;

export const LoadFailed = ({ error, onRetry }: { error: Error; onRetry: () => void }) => (
  <div className="space-y-3 px-5 py-6 md:px-6 wide:px-10">
    <h1 className="sr-only">{t.message.label}</h1>
    <p className={errorBox}>{error.message}</p>
    <Button onClick={onRetry}>{t.message.tryAgain}</Button>
  </div>
);

type ContentProps = {
  message: MessageDetail;
  /** The bars and the keyboard concern this message. */
  active: boolean;
  /** The frame of its text is as high as the text. Otherwise it fills the room there is, and scrolls by itself. */
  whole: boolean;
  /** One of several below each other, which have their sender above and need no heading. */
  among?: boolean;
  /** Its own subject, if it is another than that of the conversation. */
  showSubject?: boolean;
};

/** A message that is loaded. */
export function MessageContent({ message: m, active, whole, among = false, showSubject = true }: ContentProps) {
  const phone = useScreen() === "phone";
  const fit = useFit();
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

  const start = useMutation({ mutationFn: compose, onError: (err, what) => unlockFirst(err, () => start.mutate(what)) || notify(err.message, true) });
  const accounts = useQuery(mailAccountsQuery).data;
  const answer = (mode: "reply" | "replyAll" | "forward" | "continue") => {
    if (accounts?.length === 0) {
      notify(t.received.noSender, true); // whoever has only what others share
    } else if (!start.isPending) {
      start.mutate({ mode, messageId: m.id });
    }
  };
  useShortcuts(active && !m.draft ? { r: () => answer("reply"), a: () => answer("replyAll"), f: () => answer("forward") } : {});
  const mailboxes = useQuery(mailboxesQuery).data;
  const waiting = useWaiting(m.id);
  const own = isSent(m, accounts, mailboxes);
  const canWait = !waiting && own;
  const rule = ruleFor(m);
  // Gmail and Outlook.com have no such rules.
  const canSort = !!rule && !own && !m.draft && !!accounts?.some((a) => a.id === m.accountId && !a.readOnly && !oauthProvider(a.mail.imapHost));
  const latest = useRef<Commands["run"]>(undefined);
  latest.current = (what) => {
    switch (what) {
      case "goOn":
        return answer("continue");
      case "plain":
        return setPlain(!plain);
      case "print":
        return print();
      case "remind":
        return askToRemind(m.id);
      case "rule":
        return rule && openRule(m.accountId, rule);
      case "original":
        return showDialog({ kind: "origin", message: m });
      default:
        return answer(what);
    }
  };
  const commands = useMemo<Commands>(
    () => ({ draft: m.draft, canWait, canSort, several: m.to.length + m.cc.length > 1, busy: start.isPending, plain: m.html === "" ? undefined : plain, run: (what) => latest.current?.(what) }),
    [m, plain, start.isPending, canWait, canSort],
  );
  const publish = useContext(CommandsContext);
  useEffect(() => {
    if (active) {
      publish(commands);
      return () => publish(undefined);
    }
  }, [active, commands, publish]);

  const from = m.from[0];
  const origin = useOrigin()(m);
  return (
    <>
      <header className={`px-5 text-14 md:px-6 wide:px-10 ${among ? "pb-2" : "pt-4.5 pb-4 md:pt-7 md:pb-5"}`}>
        {showSubject &&
          (among ? <h2 className="pb-1 font-semibold break-words">{m.subject || t.noSubject}</h2> : <h1 className="mb-4.5 text-22 font-bold break-words md:mb-5.5 wide:text-26">{m.subject || t.noSubject}</h1>)}
        {among ? (
          <div className="flex items-start gap-2">
            <div className="min-w-0">
              <Recipients message={m} />
              <NewsletterLine message={m} />
            </div>
            <div className="-mt-2.5 -mr-2 ml-auto shrink-0">
              <Menu items={[...answerItems(commands), ...viewItems(commands)]} label={t.message.actionsOf({ name: from?.name || from?.addr || t.list.noSender })}>
                {(trigger) => <IconButton icon="more" label={t.message.actionsOf({ name: from?.name || from?.addr || t.list.noSender })} {...trigger} />}
              </Menu>
            </div>
          </div>
        ) : (
          <div className="flex gap-3">
            <SenderAvatar from={from} size={phone ? 40 : 42} />
            <div className="min-w-0 flex-1">
              <Sender from={from} />
              <Recipients message={m} />
              <NewsletterLine message={m} />
            </div>
            <div className="flex shrink-0 flex-col items-end gap-1">
              <time dateTime={m.date} title={m.date && fullDateTime(m.date)} className="text-13 text-muted max-md:text-12">
                {m.date && (phone ? shortDate(m.date) : longDate(m.date))}
              </time>
              {!phone && <AccountTag of={m} />}
            </div>
          </div>
        )}
      </header>

      {waiting && <WaitingLine message={waiting} />}
      <ProtectionLine message={m} />
      {m.invitation && <Invitation messageId={m.id} />}
      {m.incomplete && (
        <p className={`mx-5 mb-4 md:mx-6 wide:mx-10 ${warningBox}`}>
          {t.message.incomplete}
        </p>
      )}
      {showHtml && m.remoteImages > 0 && (!remote || loadingRemote || failed > 0) && (
        <div role="status" className={`mx-5 mb-4 flex flex-wrap items-center gap-x-4 gap-y-2 md:mx-6 wide:mx-10 ${warningBox}`}>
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
              {m.senderCheck === "noServer" && !origin?.shared && (
                <button type="button" onClick={() => navigate(areaPath("mail"))} className="shrink-0 text-12 underline">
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
        <div className={`wide:px-4 ${whole ? "" : "flex min-h-[max(16rem,50%)] flex-1 flex-col max-md:min-h-[85%]"}`}>
          <MessageFrame key={images.dataUpdatedAt} whole={whole} fit={fit} srcDoc={page(fill(whole ? fixHeights(m.html) : m.html, images.data?.urls, t.message.earlier), whole ? wholeStyle : "")} />
        </div>
      ) : (
        <div className="px-5 pb-4 text-reading break-words max-md:leading-[1.5625rem] md:px-6 wide:px-10">
          {!isClosed(m) && <Paragraphs text={m.text || t.message.noText} />}
          {m.earlierText && (
            <details className="mt-4">
              <summary className="cursor-pointer text-14 text-muted">{t.message.earlier}</summary>
              <Paragraphs text={m.earlierText} />
            </details>
          )}
        </div>
      )}
      {m.attachments.length > 0 && (
        <ul aria-label={t.message.attachments} className="flex flex-wrap gap-2 px-5 pt-1.5 pb-6 md:px-6 wide:px-10">
          {m.attachments.map((a) => (
            <li key={a.id} className="max-w-full min-w-52.5 max-md:w-full md:max-w-80">
              <Attachment name={a.name} size={fileSize(a.size)} href={api.getPartUrl(m.id, a.id)} />
            </li>
          ))}
        </ul>
      )}
    </>
  );
}

/** Plain text. The first empty line between two paragraphs is less high than a line, further ones stay as they are. */
const Paragraphs = ({ text }: { text: string }) =>
  text.split(/\r?\n[ \t]*\r?\n/).map((part, i) => (
    <p key={i} className={`whitespace-pre-wrap ${i > 0 ? "mt-3.5 max-md:mt-3" : ""}`}>
      {part}
    </p>
  ));

/** The photo of the contact, otherwise the initials. */
export function SenderAvatar({ from, size }: { from?: Address; size: number }) {
  const photo = usePhoto(from?.addr ?? "");
  const name = from?.name || from?.addr || "";
  return <Avatar initials={initials({ name, ...splitName(name) })} name={from?.addr.toLowerCase() || name} photo={photo} size={size} />;
}

/** The address is always visible: anyone can choose any name. */
function Sender({ from }: { from?: Address }) {
  const canShow = useCollections("addressbook");
  if (!from) {
    return <p className="font-bold">{t.list.noSender}</p>;
  }
  const text = (
    <>
      <span className="font-bold max-md:block max-md:text-15">{from.name || from.addr}</span>{" "}
      {from.name && from.addr && (
        <span className="text-muted max-md:block max-md:text-13">
          <span className="max-md:hidden">&lt;</span>
          {from.addr}
          <span className="max-md:hidden">&gt;</span>
        </span>
      )}
    </>
  );
  const look = "block max-w-full text-left leading-[1.1875rem] break-words [overflow-wrap:anywhere]";
  return canShow && from.addr ? (
    <button type="button" data-print title={t.contacts.show({ address: from.addr })} onClick={() => void showSender(from)} className={`${look} hover:underline`}>
      {text}
    </button>
  ) : (
    <p className={look}>{text}</p>
  );
}

const mostNames = 4;

/** To whom it went, in a few words, and all addresses behind that. */
function Recipients({ message: m }: { message: MessageDetail }) {
  const [open, setOpen] = useState(false);
  const all = [...m.to, ...m.cc];
  const names = all.slice(0, all.length > mostNames ? mostNames - 1 : mostNames).map((a) => (a.name ? shortName(a.name) : a.addr));
  const left = all.length - names.length;
  return (
    <div className="min-w-0 text-13 text-muted">
      <button
        type="button"
        data-print
        aria-expanded={open}
        title={t.message.details}
        onClick={() => setOpen(!open)}
        className="relative inline-flex max-w-full items-center gap-1 text-left before:absolute before:-inset-x-1 before:-top-1 before:-bottom-4 hover:underline"
      >
        <span className="min-w-0 truncate">{all.length > 0 ? t.message.toPeople({ people: nameList([...names, ...(left > 0 ? [t.message.others({ n: left })] : [])]) }) : t.message.details}</span>
        <Icon name={open ? "chevronDown" : "chevronRight"} size={12} />
      </button>
      {open && (
        <dl className="relative mt-2 space-y-1 text-text">
          <Addresses label={t.message.from} list={m.from} />
          <Addresses label={t.message.to} list={m.to} />
          <Addresses label={t.message.cc} list={m.cc} />
          {m.date && (
            <div className="flex gap-2">
              <dt className="w-12 shrink-0 text-muted">{t.message.date}</dt>
              <dd>{fullDateTime(m.date)}</dd>
            </div>
          )}
        </dl>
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
  const canShow = useCollections("addressbook");
  if (list.length === 0) {
    return null;
  }
  return (
    <div className="flex gap-2">
      <dt className="w-12 shrink-0 text-muted">{label}</dt>
      <dd className="max-h-40 min-w-0 overflow-y-auto [overflow-wrap:anywhere]">
        {list.map((a, i) => {
          const text = fullAddress(a);
          return (
            <span key={i}>
              {i > 0 && ", "}
              {canShow && a.addr ? (
                <button type="button" data-print title={t.contacts.show({ address: a.addr })} onClick={() => void showSender(a)} className="text-left hover:underline">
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
