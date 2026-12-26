import { useState } from "react";
import { useMutation } from "@tanstack/react-query";
import { closeDialog, notify, showDialog } from "./actions";
import { api, type MessageDetail, type Newsletter, type UnsubscribeWay } from "./api";
import { openDraft } from "./drafts";
import { fullDate } from "./format";
import { t } from "./i18n";
import { Buttons, Modal } from "./Modal";
import { reloadNewsletters } from "./queries";
import { navigate } from "./router";
import { areaPath } from "./settings/areas.ts";
import { Button, LinkButton } from "./ui/Button";
import { Chip } from "./ui/Chip";
import { errorBox, warningBox } from "./ui/classes";

/** Below the sender of a newsletter: the way to end it, and when that was done before. */
export function NewsletterLine({ message: m }: { message: MessageDetail }) {
  const n = m.unsubscribe;
  if (!n) {
    return null;
  }
  return (
    <div className="relative mt-2 flex flex-wrap items-center gap-x-3 gap-y-3">
      {n.done && <span className="text-13 text-muted">{t.unsubscribe.done[n.done.way]({ date: fullDate(n.done.at) })}</span>}
      <Chip aria-haspopup="dialog" onClick={() => showDialog({ kind: "unsubscribe", message: m })}>
        {n.done ? t.unsubscribe.again : t.unsubscribe.button}
      </Chip>
    </div>
  );
}

/** The ways that a newsletter offers, the easiest one first. */
const waysOf = (n: Newsletter): UnsubscribeWay[] => [...(n.oneClick ? ["oneClick" as const] : []), ...(n.mail ? ["mail" as const] : []), ...(n.page ? ["page" as const] : [])];

/** Says what will happen, and does it if the user agrees. If one way fails, the next one follows. */
export function UnsubscribeDialog({ message: m, newsletter: n }: { message: MessageDetail; newsletter: Newsletter }) {
  const ways = waysOf(n);
  const [at, setAt] = useState(0);
  const way = ways[at];
  const host = n.ascii ? `${n.host} (${n.ascii})` : n.host;
  const name = m.from[0]?.name || m.from[0]?.addr || t.list.noSender;
  const run = useMutation({
    mutationFn: () => api.unsubscribe(m.id, { way }),
    onSuccess: ({ draftId }) => {
      closeDialog();
      if (draftId) {
        openDraft(draftId);
      } else if (way === "oneClick") {
        notify(t.unsubscribe.told({ host: n.host }));
      }
      reloadNewsletters();
    },
    onError: () => setAt(Math.min(at + 1, ways.length - 1)),
  });
  const next = () => {
    run.reset();
    setAt((at + 1) % ways.length);
  };
  return (
    <Modal title={t.unsubscribe.title({ name })}>
      {run.isError && (
        <p role="alert" className={errorBox}>
          {run.error.message}
        </p>
      )}
      <div className="space-y-2 text-14 break-words">
        <p>{way === "oneClick" ? t.unsubscribe.oneClick({ host }) : way === "mail" ? t.unsubscribe.mail({ address: n.mail }) : t.unsubscribe.page({ host })}</p>
        {way === "page" && n.page.startsWith("http:") && <p className={warningBox}>{t.unsubscribe.notEncrypted}</p>}
        {n.obstacle && (
          <p className="text-13 text-muted">
            {n.obstacle === "notSigned" ? t.unsubscribe.notSigned : m.senderCheck === "noServer" ? t.unsubscribe.noServer : t.unsubscribe.notReal}{" "}
            {n.obstacle === "notReal" && m.senderCheck === "noServer" && (
              <button
                type="button"
                className="underline"
                onClick={() => {
                  closeDialog();
                  navigate(areaPath("mail"));
                }}
              >
                {t.unsubscribe.settings}
              </button>
            )}
          </p>
        )}
      </div>
      <Buttons>
        {ways.length > 1 && (
          <Button className="order-first mr-auto" disabled={run.isPending} onClick={next}>
            {t.unsubscribe.other}
          </Button>
        )}
        {way === "page" ? (
          // The browser opens it, and nobody there learns where it was clicked.
          <LinkButton kind="main" href={n.page} target="_blank" rel="noopener noreferrer" onClick={() => run.mutate()}>
            {t.unsubscribe.open}
          </LinkButton>
        ) : (
          <Button kind="main" autoFocus disabled={run.isPending} onClick={() => run.mutate()}>
            {way === "mail" ? t.unsubscribe.write : t.unsubscribe.button}
          </Button>
        )}
      </Buttons>
    </Modal>
  );
}
