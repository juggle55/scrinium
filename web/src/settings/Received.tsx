import { useMutation, useQuery } from "@tanstack/react-query";
import { api, type ReceivedShare, type ReceivedShareChoice } from "../api";
import { t } from "../i18n";
import { Failure } from "../parts";
import { receivedQuery, reloadShares } from "../queries";
import { nameOf, shareLabel } from "../sharing";
import { errorBox } from "../ui/classes";
import { Check } from "../ui/Field";
import { Section } from "./Section";

/** What others share with the user, by who it belongs to. */
export default function Received() {
  const received = useQuery(receivedQuery);
  if (!received.data) {
    return received.isError && <p className={errorBox}>{t.received.failed({ reason: received.error.message })}</p>;
  }
  if (received.data.length === 0) {
    return <p className="text-muted">{t.received.none}</p>;
  }
  const owners = [...new Set(received.data.map((s) => s.owner))];
  return (
    <>
      {owners.map((owner) => (
        <Section key={owner} title={t.received.fromOwner({ owner })}>
          <ul className="divide-y divide-line-soft rounded-card border border-line">
            {received.data.filter((s) => s.owner === owner).map((s) => <Row key={s.id} share={s} />)}
          </ul>
        </Section>
      ))}
      <p className="text-13 text-muted">{t.received.note}</p>
    </>
  );
}

function Row({ share: s }: { share: ReceivedShare }) {
  const choose = useMutation({ mutationFn: (choice: Partial<ReceivedShareChoice>) => api.changeReceived(s.id, choice), onSettled: reloadShares });
  /** What was just clicked, until the server has answered. */
  const now = { ...s, ...(choose.isPending && choose.variables) };
  const name = nameOf(s.name);
  const kind = s.kind === "mailbox" ? t.received.kinds.mailbox({ account: s.account ?? "" }) : t.received.kinds[s.kind];
  return (
    <li className="px-4 py-2">
      <div className="flex items-center gap-4">
        <div className="min-w-0 flex-1">
          <p className="font-semibold break-words">{name}</p>
          <p className="text-13 break-words text-muted">
            {kind} · {t.sharing.permissions[s.permission]}
          </p>
        </div>
        <Check aria-label={t.received.showOne({ name, owner: s.owner })} checked={!now.hidden} onChange={(e) => choose.mutate({ hidden: !e.target.checked })}>
          {t.received.show}
        </Check>
      </div>
      {s.state && <p className={`text-13 ${s.state === "stopped" ? "text-danger" : "text-muted"}`}>{(s.collectionId ? t.received.states.stoppedDav : t.received.states[s.state])({ owner: s.owner })}</p>}
      {s.hasInbox && !now.hidden && (
        <div role="group" aria-label={shareLabel(s)} className="flex flex-wrap gap-x-6">
          <Check checked={now.inInbox} onChange={(e) => choose.mutate({ inInbox: e.target.checked })}>
            {t.received.inInbox}
          </Check>
          <Check checked={now.notify} onChange={(e) => choose.mutate({ notify: e.target.checked })}>
            {t.received.notify}
          </Check>
        </div>
      )}
      {s.kind === "calendar" && !now.hidden && (
        <Check checked={now.remind} onChange={(e) => choose.mutate({ remind: e.target.checked })}>
          {t.received.remind}
        </Check>
      )}
      {choose.isError && <Failure>{t.notSaved({ reason: choose.error.message })}</Failure>}
    </li>
  );
}
