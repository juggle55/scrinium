import { useMutation } from "@tanstack/react-query";
import { notify, showDialog } from "./actions";
import { api, ApiError, type MessageDetail } from "./api";
import { inFours } from "./encryption.ts";
import { t } from "./i18n";
import { reloadKeys } from "./queries";
import { navigate } from "./router";
import { areaPath } from "./settings/areas.ts";
import { errorBox, warningBox } from "./ui/classes";
import { Icon } from "./ui/Icon";

const inside = "mx-5 mb-4 md:mx-6 wide:mx-10";
const link = "min-h-11 shrink-0 px-1 font-medium underline max-md:min-h-12";

/** Whether there is nothing of the text to show yet. */
export const isClosed = ({ protection: p }: MessageDetail) => !!p?.state && p.state !== "open";

/** What is known about how a message is encrypted and signed. */
export function ProtectionLine({ message: m }: { message: MessageDetail }) {
  const p = m.protection;
  return (
    <>
      {p && isClosed(m) && (
        <div role="status" data-protection={p.state} className={`${inside} flex flex-wrap items-center gap-x-4 gap-y-2 ${p.state === "broken" ? errorBox : warningBox}`}>
          <Icon name="lock" size={18} />
          <span className="min-w-60 flex-1">{t.encryption.states[p.state as "locked" | "noKey" | "broken" | "smime"]}</span>
          {p.state === "locked" && (
            <button type="button" onClick={() => showDialog({ kind: "passphrase" })} className={link}>
              {t.encryption.unlock}
            </button>
          )}
          {p.state === "noKey" && (
            <button type="button" onClick={() => navigate(areaPath("encryption"))} className={link}>
              {t.encryption.toSettings}
            </button>
          )}
        </div>
      )}
      {p && !isClosed(m) && <Signed message={m} />}
      {m.senderKey && <Offered message={m} />}
    </>
  );
}

function Signed({ message: { protection: p } }: { message: MessageDetail }) {
  if (!p) {
    return null;
  }
  const bad = p.signature === "wrong" || p.signature === "otherSender";
  const said = p.signature === "" ? t.encryption.unsigned : p.signature === "valid" ? (p.verified ? t.encryption.signatures.verified : t.encryption.signatures.valid) : t.encryption.signatures[p.signature];
  return (
    <div data-protection={p.signature || "unsigned"} role={bad ? "alert" : undefined} className={`${inside} flex items-start gap-2 text-13 ${bad ? errorBox : "text-muted"}`}>
      <Icon name={p.state === "open" ? "lock" : bad ? "junk" : "check"} size={16} className={p.signature === "valid" ? "text-success" : ""} />
      <span className="min-w-0">
        {p.state === "open" && `${t.encryption.encrypted} `}
        {said}
      </span>
    </div>
  );
}

/** The message has the key of its sender. */
function Offered({ message: m }: { message: MessageDetail }) {
  const offer = m.senderKey!;
  const address = m.from[0]?.addr ?? "";
  const add = useMutation({
    mutationFn: (replace: boolean) => api.addOtherKeys({ messageId: m.id, part: offer.part, replace }),
    onSuccess: () => {
      reloadKeys();
      notify(t.encryption.keyTaken({ address }));
    },
    onError: (err) => {
      if (err instanceof ApiError && err.code === "keyChanged") {
        askToReplace(err, () => add.mutate(true));
      } else {
        notify(err.message, true);
      }
    },
  });
  return (
    <div role="status" data-offer className={`${inside} flex flex-wrap items-center gap-x-4 gap-y-2 ${warningBox}`}>
      <span className="min-w-60 flex-1">
        {(offer.another ? t.encryption.offersAnother : t.encryption.offers)({ address })}
        <span className="block font-mono text-12 text-muted">{inFours(offer.fingerprint)}</span>
      </span>
      <button type="button" disabled={add.isPending} onClick={() => add.mutate(false)} className={link}>
        {t.encryption.takeKey}
      </button>
    </div>
  );
}

/** Another key can mean that somebody has a new phone, or that somebody else has written. */
export const askToReplace = (err: Error, run: () => void) => showDialog({ kind: "confirm", title: t.encryption.replaceTitle, text: err.message, button: t.encryption.replace, run });
