import { useId, useRef, useState, type FormEvent } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { possibleSenders } from "../accounts.ts";
import { notify, showDialog } from "../actions";
import { api, ApiError, type KeyList, type OtherKey, type OwnKey } from "../api";
import { copy } from "../copy";
import { inFours } from "../encryption.ts";
import { dateTime } from "../format";
import { say, t } from "../i18n";
import { ConfirmRemoval, Failure } from "../parts";
import { PassphraseInput } from "../Passphrase";
import { askToReplace } from "../ProtectionLine";
import { keysQuery, mailAccountsQuery, reloadKeys } from "../queries";
import { leave } from "../router";
import { Button } from "../ui/Button";
import { Check, Field, Input, TextArea } from "../ui/Field";
import { saveFile } from "../unlocking";
import { useAskFirst } from "../unsaved";
import { useConfirmed } from "./confirmed";
import { card, Section } from "./Section";

const minPassphrase = 12;

/** The user's keys for encrypted mail, and those of others. */
export default function EncryptionArea() {
  const keys = useQuery(keysQuery).data;
  if (!keys) {
    return null;
  }
  return (
    <>
      <OwnKeys keys={keys} />
      <OtherKeys keys={keys} />
    </>
  );
}

const Fingerprint = ({ value }: { value: string }) => (
  <p translate="no" className="font-mono text-12 break-words text-muted">
    {inFours(value)}
  </p>
);

// --- one's own ---------------------------------------------------------------------------

function OwnKeys({ keys }: { keys: KeyList }) {
  const [adding, setAdding] = useState<"new" | "import">();
  const [made, setMade] = useState(false);
  const close = () => setAdding(undefined);
  const done = () => {
    setMade(adding === "new");
    close();
  };
  const lock = useMutation({ mutationFn: api.lockKeys, onSettled: reloadKeys });
  const locked = keys.own.some((k) => !k.unlocked);
  return (
    <Section title={t.encryption.own} about={t.encryption.about}>
      {made && (
        <p role="status" className="text-success">
          ✓ {t.encryption.made}
        </p>
      )}
      {keys.own.length > 0 && (
        <ul className="space-y-3">
          {keys.own.map((k) => (
            <OwnKeyRow key={k.id} ownKey={k} />
          ))}
        </ul>
      )}
      {keys.problem ? (
        <p>{say(keys.problem)}</p>
      ) : adding === "new" ? (
        <NewKeyForm taken={keys.own.flatMap((k) => k.addresses)} onDone={done} onCancel={close} />
      ) : adding === "import" ? (
        <ImportForm onDone={done} onCancel={close} />
      ) : (
        <div className="flex flex-wrap gap-2">
          {locked && (
            <Button kind="main" icon="lock" onClick={() => showDialog({ kind: "passphrase" })}>
              {t.encryption.unlock}
            </Button>
          )}
          {keys.own.some((k) => k.unlocked) && (
            <Button icon="lock" disabled={lock.isPending} onClick={() => lock.mutate()}>
              {t.encryption.lock}
            </Button>
          )}
          <Button kind={keys.own.length === 0 ? "main" : "plain"} icon="add" onClick={() => setAdding("new")}>
            {t.encryption.make}
          </Button>
          <Button onClick={() => setAdding("import")}>{t.encryption.import}</Button>
        </div>
      )}
    </Section>
  );
}

/** Of a file with a key. */
const fileOf = (fingerprint: string, what: string) => `scrinium-${what}-0x${fingerprint.slice(-16)}.asc`;

function OwnKeyRow({ ownKey: k }: { ownKey: OwnKey }) {
  const [deleting, setDeleting] = useState(false);
  const backup = useConfirmed(() => api.backupKey(k.id), { onSuccess: ({ key }) => saveFile(fileOf(k.fingerprint, "private"), key) });
  const remove = useConfirmed(() => api.deleteKey(k.id), { reload: reloadKeys });
  return (
    <li data-key={k.id} className={card}>
      <p className="font-semibold break-words">{k.addresses.join(", ")}</p>
      <Fingerprint value={k.fingerprint} />
      <p className="text-13 text-muted">
        {t.encryption.since({ date: dateTime(k.createdAt) })}
        {k.expires && ` · ${t.encryption.expires({ date: dateTime(k.expires) })}`} · {k.unlocked ? t.encryption.isOpen : t.encryption.isLocked}
      </p>
      <div className="mt-3 flex flex-wrap gap-2">
        <Button icon="download" disabled={backup.isPending} onClick={() => backup.mutate(undefined)}>
          {t.encryption.backup}
        </Button>
        <Button icon="copy" onClick={() => void copy(k.public, t.encryption.publicCopied)}>
          {t.encryption.copyPublic}
        </Button>
        <Button icon="download" onClick={() => saveFile(fileOf(k.fingerprint, "public"), k.public)}>
          {t.encryption.savePublic}
        </Button>
        <Button kind="danger" icon="trash" disabled={deleting} onClick={() => setDeleting(true)}>
          {t.delete}
        </Button>
      </div>
      {backup.error && <Failure className="mt-2">{backup.error.message}</Failure>}
      {deleting && (
        <ConfirmRemoval button={t.delete} removal={{ mutate: () => remove.mutate(undefined), isPending: remove.isPending, error: remove.error }} onKeep={() => setDeleting(false)}>
          {t.encryption.reallyDelete}
        </ConfirmRemoval>
      )}
    </li>
  );
}

type FormProps = { onDone: () => void; onCancel: () => void };

function NewKeyForm({ taken, onDone, onCancel }: FormProps & { taken: string[] }) {
  const accounts = useQuery(mailAccountsQuery).data;
  const all = [...new Set(possibleSenders(accounts, 0).map((s) => s.address.toLowerCase()))];
  const [wish, setWish] = useState<string[]>();
  const chosen = wish ?? all.filter((a) => !taken.includes(a)).slice(0, 1);
  const [passphrase, setPassphrase] = useState("");
  const [again, setAgain] = useState("");
  const saved = useAskFirst(passphrase !== "", t.encryption.discardText);
  const make = useMutation({
    mutationFn: () => api.createKey({ addresses: chosen, passphrase }),
    onSuccess: () => {
      saved();
      onDone();
    },
    onSettled: reloadKeys,
    gcTime: 0,
  });
  const differs = again !== "" && again !== passphrase;
  return (
    <form
      onSubmit={(e: FormEvent) => {
        e.preventDefault();
        make.mutate();
      }}
      className="space-y-4"
    >
      <fieldset>
        <legend className="mb-1 text-14 font-medium">{t.encryption.forAddresses}</legend>
        {all.map((a) => (
          <Check key={a} checked={chosen.includes(a)} onChange={(e) => setWish(e.target.checked ? [...chosen, a] : chosen.filter((x) => x !== a))}>
            <span className="min-w-0 [overflow-wrap:anywhere]">{a}</span>
          </Check>
        ))}
        {chosen.length > 1 && <p className="text-13 text-muted">{t.encryption.together}</p>}
      </fieldset>
      <Field label={t.encryption.passphrase} note={t.encryption.passphraseNote} className="max-w-80">
        <PassphraseInput minLength={minPassphrase} value={passphrase} onChange={setPassphrase} />
      </Field>
      <Field label={t.encryption.passphraseAgain} className="max-w-80">
        <PassphraseInput value={again} onChange={setAgain} />
      </Field>
      {differs && <Failure>{t.encryption.differs}</Failure>}
      {make.isError && <Failure>{make.error.message}</Failure>}
      <div className="flex flex-wrap gap-2">
        <Button kind="main" type="submit" disabled={make.isPending || chosen.length === 0 || again !== passphrase}>
          {make.isPending ? t.encryption.making : t.encryption.make}
        </Button>
        <Button onClick={() => leave(onCancel)}>{t.cancel}</Button>
      </div>
    </form>
  );
}

/** A key as text: pasted, or from a file. */
function KeyText({ label, value, onChange }: { label: string; value: string; onChange: (text: string) => void }) {
  const picker = useRef<HTMLInputElement>(null);
  const id = useId();
  return (
    <div className="space-y-2">
      <label htmlFor={id} className="block text-14 font-medium">
        {label}
      </label>
      <TextArea id={id} rows={4} required spellCheck={false} className="font-mono !text-12" placeholder="-----BEGIN PGP …" value={value} onChange={(e) => onChange(e.target.value)} />
      <input
        ref={picker}
        type="file"
        accept=".asc,.gpg,.pgp,.key,.txt,application/pgp-keys"
        hidden
        onChange={(e) => {
          const [file] = e.target.files ?? [];
          e.target.value = "";
          if (file) {
            void file.text().then(onChange, (err: Error) => notify(err.message, true));
          }
        }}
      />
      <Button icon="attachment" onClick={() => picker.current?.click()}>
        {t.encryption.fromFile}
      </Button>
    </div>
  );
}

function ImportForm({ onDone, onCancel }: FormProps) {
  const [key, setKey] = useState("");
  const [passphrase, setPassphrase] = useState("");
  const add = useMutation({
    mutationFn: () => api.importKey({ key, passphrase }),
    onSuccess: onDone,
    onError: (err) => err instanceof ApiError && err.code === "wrongPassphrase" && setPassphrase(""),
    onSettled: reloadKeys,
    gcTime: 0,
  });
  return (
    <form
      onSubmit={(e: FormEvent) => {
        e.preventDefault();
        add.mutate();
      }}
      className="space-y-4"
    >
      <p className="text-muted">{t.encryption.importText}</p>
      <KeyText label={t.encryption.privateKey} value={key} onChange={setKey} />
      <Field label={t.encryption.passphrase} note={t.encryption.importPassphrase} className="max-w-80">
        <PassphraseInput value={passphrase} onChange={setPassphrase} />
      </Field>
      {add.isError && <Failure>{add.error.message}</Failure>}
      <div className="flex flex-wrap gap-2">
        <Button kind="main" type="submit" disabled={add.isPending}>
          {t.encryption.import}
        </Button>
        <Button onClick={onCancel}>{t.cancel}</Button>
      </div>
    </form>
  );
}

// --- of others -----------------------------------------------------------------------------

function OtherKeys({ keys }: { keys: KeyList }) {
  const [adding, setAdding] = useState(false);
  return (
    <Section title={t.encryption.others} about={t.encryption.othersAbout}>
      {keys.others.length > 0 && (
        <ul className="space-y-3">
          {keys.others.map((k) => (
            <OtherKeyRow key={k.id} otherKey={k} />
          ))}
        </ul>
      )}
      <Search />
      {adding ? (
        <AddOther onDone={() => setAdding(false)} />
      ) : (
        <Button icon="add" onClick={() => setAdding(true)}>
          {t.encryption.addKey}
        </Button>
      )}
    </Section>
  );
}

function OtherKeyRow({ otherKey: k }: { otherKey: OtherKey }) {
  const [deleting, setDeleting] = useState(false);
  const verify = useMutation({ mutationFn: (verified: boolean) => api.verifyOtherKey(k.id, { verified }), onSettled: reloadKeys });
  const remove = useMutation({ mutationFn: () => api.deleteOtherKey(k.id), onSettled: reloadKeys });
  return (
    <li data-other={k.address} className={card}>
      <div className="flex flex-wrap items-start gap-2">
        <div className="min-w-0 flex-1 @max-lg:basis-full">
          <p className="font-semibold [overflow-wrap:anywhere]">{k.address}</p>
          <Fingerprint value={k.fingerprint} />
          <p className="text-13 text-muted">
            {t.encryption.sources[k.source]({ date: dateTime(k.addedAt) })}
            {!k.usable && <span className="text-danger"> · {t.encryption.unusable}</span>}
          </p>
        </div>
        <Button aria-label={t.encryption.deleteOne({ address: k.address })} disabled={deleting} onClick={() => setDeleting(true)}>
          {t.delete}
        </Button>
      </div>
      <Check checked={k.verified} disabled={verify.isPending} onChange={(e) => verify.mutate(e.target.checked)} note={t.encryption.verifiedNote}>
        {t.encryption.verified}
      </Check>
      {verify.isError && <Failure>{verify.error.message}</Failure>}
      {deleting && (
        <ConfirmRemoval button={t.delete} removal={remove} onKeep={() => setDeleting(false)}>
          {t.encryption.reallyDeleteOther({ address: k.address })}
        </ConfirmRemoval>
      )}
    </li>
  );
}

function Search() {
  const [address, setAddress] = useState("");
  const search = useMutation({
    mutationFn: (replace: boolean) => api.searchOtherKey({ address, replace }),
    onSuccess: () => {
      notify(t.encryption.keyTaken({ address }));
      setAddress("");
    },
    onError: (err) => isChanged(err) && askToReplace(err, () => search.mutate(true)),
    onSettled: reloadKeys,
  });
  return (
    <form
      onSubmit={(e: FormEvent) => {
        e.preventDefault();
        search.mutate(false);
      }}
      className="space-y-2"
    >
      <Field label={t.encryption.searchFor} note={t.encryption.searchNote}>
        <span className="flex flex-wrap gap-2">
          <Input type="email" required className="max-w-80 min-w-40 flex-1" autoCapitalize="none" autoComplete="off" value={address} onChange={(e) => setAddress(e.target.value)} />
          <Button type="submit" icon="search" disabled={search.isPending}>
            {search.isPending ? t.encryption.searching : t.encryption.search}
          </Button>
        </span>
      </Field>
      {search.isError && !isChanged(search.error) && <Failure>{search.error.message}</Failure>}
    </form>
  );
}

const isChanged = (err: Error) => err instanceof ApiError && err.code === "keyChanged";

function AddOther({ onDone }: { onDone: () => void }) {
  const [key, setKey] = useState("");
  const add = useMutation({
    mutationFn: (replace: boolean) => api.addOtherKeys({ key, replace }),
    onSuccess: onDone,
    onError: (err) => isChanged(err) && askToReplace(err, () => add.mutate(true)),
    onSettled: reloadKeys,
  });
  return (
    <form
      onSubmit={(e: FormEvent) => {
        e.preventDefault();
        add.mutate(false);
      }}
      className="space-y-4"
    >
      <KeyText label={t.encryption.publicKey} value={key} onChange={setKey} />
      {add.isError && !isChanged(add.error) && <Failure>{add.error.message}</Failure>}
      <div className="flex flex-wrap gap-2">
        <Button kind="main" type="submit" disabled={add.isPending}>
          {t.encryption.addKey}
        </Button>
        <Button onClick={onDone}>{t.cancel}</Button>
      </div>
    </form>
  );
}
