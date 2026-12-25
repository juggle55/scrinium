import { useMutation, useQuery } from "@tanstack/react-query";
import { api, type ReceivedShare } from "../api";
import { t } from "../i18n";
import { Failure } from "../parts";
import { receivedQuery, reloadShares } from "../queries";
import { nameOf } from "../sharing";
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
  const hide = useMutation({ mutationFn: (hidden: boolean) => api.changeReceived(s.id, { hidden }), onSettled: reloadShares });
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
        {/* What was just clicked, until the server has answered. */}
        <Check aria-label={t.received.showOne({ name, owner: s.owner })} checked={!(hide.isPending ? hide.variables : s.hidden)} onChange={(e) => hide.mutate(!e.target.checked)}>
          {t.received.show}
        </Check>
      </div>
      {hide.isError && <Failure>{t.notSaved({ reason: hide.error.message })}</Failure>}
    </li>
  );
}
