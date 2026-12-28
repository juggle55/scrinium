import { useState, type FormEvent } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { api, type Sender } from "../api";
import type { MailAccount } from "../accounts.ts";
import { t } from "../i18n";
import { ConfirmRemoval, Failure } from "../parts";
import { senderRules } from "../presets";
import { outboxQuery, reloadAccounts } from "../queries";
import { leave } from "../router";
import { Button } from "../ui/Button";
import { errorBox, warningBox } from "../ui/classes";
import { Field, Input, TextArea } from "../ui/Field";
import { useAskFirst } from "../unsaved";
import { nameless } from "./attention";
import { card } from "./Section";

/** The addresses that an account can send from, with names and signatures. */
export default function Senders({ account }: { account: MailAccount }) {
  // Who comes here to enter their name can start at once.
  const [editing, setEditing] = useState<number | "new" | null>(() => nameless(account)?.id ?? null);
  // Another form takes the place of the open one, which may have changes.
  const edit = (what: number | "new" | null) => leave(() => setEditing(what));
  const rules = senderRules(account.mail.smtpHost);
  if (account.readOnly) {
    return <p className="text-muted">{t.senders.readOnly}</p>;
  }
  return (
    <div className="space-y-4">
      <p className="text-muted">{t.senders.about}</p>
      <ul className="space-y-3">
        {account.mail.senders.map((s) => (
          <li key={s.id} className={card}>
            {editing === s.id ? (
              <SenderForm account={account} sender={s} onDone={() => edit(null)} />
            ) : (
              <SenderRow account={account} sender={s} onEdit={() => edit(s.id)} />
            )}
          </li>
        ))}
        {editing === "new" && (
          <li className={card}>
            <SenderForm account={account} onDone={() => edit(null)} />
          </li>
        )}
      </ul>
      {rules && <p className={warningBox}>{t.senders.rules[rules]}</p>}
      <Button icon="add" disabled={editing === "new"} onClick={() => edit("new")}>
        {t.senders.add}
      </Button>
    </div>
  );
}

function SenderRow({ account, sender: s, onEdit }: { account: MailAccount; sender: Sender; onEdit: () => void }) {
  const [confirming, setConfirming] = useState(false);
  const scheduled = useQuery(outboxQuery).data?.filter((i) => i.senderId === s.id && i.scheduledAt).length ?? 0;
  const makeDefault = useMutation({
    mutationFn: () => api.updateSender(account.id, s.id, { default: true }),
    onSettled: () => reloadAccounts(),
  });
  const remove = useMutation({
    mutationFn: () => api.deleteSender(account.id, s.id),
    onSettled: () => reloadAccounts(),
  });
  return (
    <div className="space-y-3">
      <div>
        <h2 className="font-semibold break-words">{s.name || <span className="font-normal text-muted">{t.senders.noName}</span>}</h2>
        <p className="text-13 break-words text-muted">
          {s.address}
          {s.default && account.mail.senders.length > 1 && ` · ${t.senders.isDefault}`}
        </p>
        {s.signature && <p className="mt-2 line-clamp-4 text-13 break-words whitespace-pre-wrap text-muted">{s.signature}</p>}
      </div>
      <div className="flex flex-wrap gap-2">
        <Button aria-label={t.senders.editOne({ address: s.address })} onClick={onEdit}>
          {t.edit}
        </Button>
        {!s.default && (
          <Button disabled={makeDefault.isPending} onClick={() => makeDefault.mutate()}>
            {t.senders.makeDefault}
          </Button>
        )}
        {!s.main && (
          <Button aria-label={t.senders.removeOne({ address: s.address })} disabled={confirming} onClick={() => setConfirming(true)}>
            {t.senders.remove}
          </Button>
        )}
      </div>
      {makeDefault.isError && <Failure>{t.thatFailed({ reason: makeDefault.error.message })}</Failure>}
      {confirming && (
        <ConfirmRemoval button={t.senders.remove} removal={remove} onKeep={() => setConfirming(false)}>
          {t.senders.reallyRemove}
          {scheduled > 0 && ` ${t.senders.scheduled({ n: scheduled })}`}
        </ConfirmRemoval>
      )}
    </div>
  );
}

/** Adds an address, or changes the name and signature of the given one. */
function SenderForm({ account, sender, onDone }: { account: MailAccount; sender?: Sender; onDone: () => void }) {
  const [address, setAddress] = useState("");
  // What was there first. The account may change while the form is open.
  const [before] = useState({ name: sender?.name ?? account.mail.senders[0].name, signature: sender?.signature ?? "" });
  const [name, setName] = useState(before.name);
  const [signature, setSignature] = useState(before.signature);
  const saved = useAskFirst(address !== "" || name !== before.name || signature !== before.signature, t.senders.discardText);
  const save = useMutation({
    mutationFn: () =>
      sender ? api.updateSender(account.id, sender.id, { name, signature }) : api.addSender(account.id, { address, name, signature }),
    onSuccess: async () => {
      await reloadAccounts();
      saved();
      onDone();
    },
  });
  return (
    <form
      onSubmit={(e: FormEvent) => {
        e.preventDefault();
        save.mutate();
      }}
      className="space-y-4"
    >
      {sender ? (
        <h2 className="font-semibold break-words">{sender.address}</h2>
      ) : (
        <Field label={t.account.email}>
          <Input type="email" required autoFocus autoComplete="off" value={address} onChange={(e) => setAddress(e.target.value)} />
        </Field>
      )}
      <Field label={t.senders.name}>
        <Input maxLength={100} autoFocus={!!sender} autoComplete="name" placeholder={t.senders.nameExample} value={name} onChange={(e) => setName(e.target.value)} />
      </Field>
      <Field label={t.senders.signature}>
        <TextArea rows={5} maxLength={5000} value={signature} onChange={(e) => setSignature(e.target.value)} />
      </Field>
      {save.isError && (
        <p role="alert" className={errorBox}>
          {save.error.message}
        </p>
      )}
      <div className="flex flex-wrap justify-end gap-2">
        <Button onClick={onDone}>{t.cancel}</Button>
        <Button kind="main" type="submit" disabled={save.isPending}>
          {save.isPending ? t.saving : t.save}
        </Button>
      </div>
    </form>
  );
}
