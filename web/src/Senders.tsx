import { useState, type FormEvent } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { api, type Account, type Sender } from "./api";
import { t } from "./i18n";
import { ConfirmRemoval, Failure, Labelled } from "./parts";
import { senderRules } from "./presets";
import { outboxQuery, reloadAccounts } from "./queries";
import { errorBox, field, primaryButton, secondaryButton, warningBox } from "./ui";

/** The addresses that an account can send from, with names and signatures. */
export default function Senders({ account, onDone }: { account: Account; onDone: () => void }) {
  // Who comes here to enter their name can start at once.
  const [editing, setEditing] = useState<number | "new" | null>(() => account.senders.find((s) => s.main && s.needsName)?.id ?? null);
  const rules = senderRules(account.smtpHost);
  return (
    <div className="space-y-4">
      <h2 className="text-base font-semibold">{t.senders.title({ account: account.displayName })}</h2>
      <p className="text-sm text-zinc-500">{t.senders.about}</p>
      <ul className="space-y-2">
        {account.senders.map((s) => (
          <li key={s.id} className="rounded-md border border-zinc-200 p-3 dark:border-zinc-800">
            {editing === s.id ? (
              <SenderForm account={account} sender={s} onDone={() => setEditing(null)} />
            ) : (
              <SenderRow account={account} sender={s} onEdit={() => setEditing(s.id)} />
            )}
          </li>
        ))}
        {editing === "new" && (
          <li className="rounded-md border border-zinc-200 p-3 dark:border-zinc-800">
            <SenderForm account={account} onDone={() => setEditing(null)} />
          </li>
        )}
      </ul>
      {rules && <p className={warningBox}>{t.senders.rules[rules]}</p>}
      <div className="flex flex-wrap gap-2">
        <button type="button" disabled={editing === "new"} onClick={() => setEditing("new")} className={secondaryButton}>
          {t.senders.add}
        </button>
        <button type="button" onClick={onDone} className={secondaryButton}>
          {t.close}
        </button>
      </div>
    </div>
  );
}

function SenderRow({ account, sender: s, onEdit }: { account: Account; sender: Sender; onEdit: () => void }) {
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
    <>
      <div className="flex items-start gap-3 max-md:flex-wrap">
        <div className="min-w-0 flex-1 max-md:basis-full">
          <p className="text-sm font-medium break-words">
            {s.name || <span className="font-normal text-zinc-500">{t.senders.noName}</span>}
          </p>
          <p className="text-xs break-words text-zinc-500">
            {s.address}
            {s.default && account.senders.length > 1 && ` · ${t.senders.isDefault}`}
          </p>
          {s.signature && <p className="mt-2 line-clamp-4 text-xs break-words whitespace-pre-wrap text-zinc-500">{s.signature}</p>}
        </div>
        <div className="flex flex-wrap gap-2">
          {!s.default && (
            <button type="button" disabled={makeDefault.isPending} onClick={() => makeDefault.mutate()} className={secondaryButton}>
              {t.senders.makeDefault}
            </button>
          )}
          <button type="button" aria-label={t.senders.editOne({ address: s.address })} onClick={onEdit} className={secondaryButton}>
            {t.edit}
          </button>
          {!s.main && (
            <button
              type="button"
              aria-label={t.senders.removeOne({ address: s.address })}
              disabled={confirming}
              onClick={() => setConfirming(true)}
              className={secondaryButton}
            >
              {t.senders.remove}
            </button>
          )}
        </div>
      </div>
      {makeDefault.isError && <Failure className="mt-2">{t.thatFailed({ reason: makeDefault.error.message })}</Failure>}
      {confirming && (
        <ConfirmRemoval button={t.senders.remove} removal={remove} onKeep={() => setConfirming(false)}>
          {t.senders.reallyRemove}
          {scheduled > 0 && ` ${t.senders.scheduled({ n: scheduled })}`}
        </ConfirmRemoval>
      )}
    </>
  );
}

/** Adds an address, or changes the name and signature of the given one. */
function SenderForm({ account, sender, onDone }: { account: Account; sender?: Sender; onDone: () => void }) {
  const [address, setAddress] = useState("");
  const [name, setName] = useState(sender?.name ?? account.senders[0].name);
  const [signature, setSignature] = useState(sender?.signature ?? "");
  const save = useMutation({
    mutationFn: () =>
      sender ? api.updateSender(account.id, sender.id, { name, signature }) : api.addSender(account.id, { address, name, signature }),
    onSuccess: async () => {
      await reloadAccounts();
      onDone();
    },
  });
  return (
    <form
      onSubmit={(e: FormEvent) => {
        e.preventDefault();
        save.mutate();
      }}
      className="space-y-3"
    >
      {sender ? (
        <p className="text-sm font-medium break-words">{sender.address}</p>
      ) : (
        <Labelled label={t.account.email}>
          <input
            className={field}
            type="email"
            required
            autoFocus
            autoComplete="off"
            value={address}
            onChange={(e) => setAddress(e.target.value)}
          />
        </Labelled>
      )}
      <Labelled label={t.senders.name}>
        <input
          className={field}
          maxLength={100}
          autoFocus={!!sender}
          autoComplete="name"
          placeholder={t.senders.nameExample}
          value={name}
          onChange={(e) => setName(e.target.value)}
        />
      </Labelled>
      <Labelled label={t.senders.signature}>
        <textarea
          className={`${field} min-h-28`}
          maxLength={5000}
          value={signature}
          onChange={(e) => setSignature(e.target.value)}
        />
      </Labelled>
      {save.isError && (
        <p role="alert" className={errorBox}>
          {save.error.message}
        </p>
      )}
      <div className="flex flex-wrap gap-2">
        <button type="submit" disabled={save.isPending} className={primaryButton}>
          {save.isPending ? t.saving : t.save}
        </button>
        <button type="button" onClick={onDone} className={secondaryButton}>
          {t.cancel}
        </button>
      </div>
    </form>
  );
}
