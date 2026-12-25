import { useState, type FormEvent } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { showDialog } from "../actions";
import { api, needsConfirmation, type LoginEntry, type Passkey } from "../api";
import { deviceName } from "../deviceName";
import { dateTime } from "../format";
import { say, t } from "../i18n";
import { ConfirmRemoval, Failure } from "../parts";
import { addPasskey, explainPasskeyError, passkeysSupported } from "../passkeys";
import { loginsQuery, passkeysQuery, reloadLogins } from "../queries";
import { leave } from "../router";
import { Button } from "../ui/Button";
import { Field, Input } from "../ui/Field";
import { useAskFirst } from "../unsaved";
import { card, Section } from "./Section";

const thisBrowser = () => deviceName(navigator.userAgent, navigator.maxTouchPoints);

/** Does something that needs a confirmation. If there is none, it asks and tries again. */
function useConfirmed<Args>(action: (args: Args) => Promise<unknown>, onSuccess?: () => void) {
  const mutation = useMutation({
    mutationFn: action,
    onSuccess,
    onError: (err, args) => {
      if (needsConfirmation(err)) {
        showDialog({ kind: "identity", run: () => mutation.mutate(args) });
      }
    },
    onSettled: reloadLogins,
  });
  return { ...mutation, error: needsConfirmation(mutation.error) ? null : mutation.error };
}

/** Passkeys, and where the user is logged in. */
export default function SecurityArea() {
  return (
    <>
      <Passkeys />
      <Logins />
    </>
  );
}

function Passkeys() {
  const settings = useQuery(passkeysQuery).data;
  const [name, setName] = useState<string>();
  const add = useConfirmed(addPasskey, () => setName(undefined));
  if (!settings) {
    return null;
  }
  const problem = settings.problem
    ? say(settings.problem)
    : passkeysSupported()
      ? ""
      : window.isSecureContext
        ? t.passkeys.unsupported
        : t.passkeys.insecure;
  return (
    <Section title={t.passkeys.title} about={t.passkeys.about}>
      {problem && <p>{problem}</p>}
      {settings.passkeys.some((p) => p.elsewhere) && !settings.problem && (
        <p className="text-warning">{t.passkeys.moved}</p>
      )}
      {settings.passkeys.length > 0 && (
        <ul className="space-y-3">
          {settings.passkeys.map((p) => (
            <PasskeyRow key={p.id} passkey={p} />
          ))}
        </ul>
      )}
      {!problem &&
        (name === undefined ? (
          <Button kind="main" icon="add" onClick={() => setName(thisBrowser())}>
            {t.passkeys.add}
          </Button>
        ) : (
          <NameForm
            name={name}
            button={t.passkeys.go}
            busy={add.isPending}
            onSave={(chosen) => add.mutate(chosen)}
            onCancel={() =>
              leave(() => {
                add.reset();
                setName(undefined);
              })
            }
          />
        ))}
      {add.error && <Failure>{explainPasskeyError(add.error)}</Failure>}
      <p className="text-13 text-muted">{t.passkeys.passwordStays}</p>
    </Section>
  );
}

type NameFormProps = { name: string; button: string; busy: boolean; onSave: (name: string) => void; onCancel: () => void };

function NameForm({ name, button, busy, onSave, onCancel }: NameFormProps) {
  const [value, setValue] = useState(name);
  useAskFirst(value !== name, t.passkeys.discardText);
  return (
    <form
      onSubmit={(e: FormEvent) => {
        e.preventDefault();
        onSave(value);
      }}
      className="space-y-4"
    >
      <Field label={t.passkeys.name}>
        <Input className="max-w-80" required maxLength={60} autoFocus value={value} onChange={(e) => setValue(e.target.value)} />
      </Field>
      <div className="flex flex-wrap gap-2">
        <Button kind="main" type="submit" disabled={busy}>
          {button}
        </Button>
        <Button onClick={onCancel}>{t.cancel}</Button>
      </div>
    </form>
  );
}

function PasskeyRow({ passkey: p }: { passkey: Passkey }) {
  const [state, setState] = useState<"renaming" | "deleting">();
  const rename = useMutation({
    mutationFn: (name: string) => api.renamePasskey(p.id, { name }),
    onSuccess: () => setState(undefined),
    onSettled: reloadLogins,
  });
  const remove = useConfirmed(() => api.deletePasskey(p.id));
  return (
    <li className={card}>
      {state === "renaming" ? (
        <NameForm name={p.name} button={t.save} busy={rename.isPending} onSave={(name) => rename.mutate(name)} onCancel={() => leave(() => setState(undefined))} />
      ) : (
        <div className="flex flex-wrap items-center gap-2">
          <div className="min-w-0 flex-1 @max-lg:basis-full">
            <p className="font-semibold break-words">{p.name}</p>
            <p className="text-13 text-muted">
              {t.passkeys.added({ date: dateTime(p.createdAt) })} · {p.lastUsedAt ? t.passkeys.used({ date: dateTime(p.lastUsedAt) }) : t.passkeys.neverUsed}
              {p.elsewhere && ` · ${t.passkeys.elsewhere}`}
            </p>
          </div>
          <Button aria-label={t.passkeys.renameOne({ name: p.name })} onClick={() => setState("renaming")}>
            {t.passkeys.rename}
          </Button>
          <Button aria-label={t.passkeys.deleteOne({ name: p.name })} disabled={state === "deleting"} onClick={() => setState("deleting")}>
            {t.delete}
          </Button>
        </div>
      )}
      {p.copied && <p className="mt-2 text-danger">{t.passkeys.copied}</p>}
      {rename.isError && <Failure className="mt-2">{rename.error.message}</Failure>}
      {state === "deleting" && (
        <ConfirmRemoval
          button={t.delete}
          removal={{ mutate: () => remove.mutate(undefined), isPending: remove.isPending, error: remove.error }}
          onKeep={() => setState(undefined)}
        >
          {t.passkeys.reallyDelete}
        </ConfirmRemoval>
      )}
    </li>
  );
}

function Logins() {
  const list = useQuery(loginsQuery).data;
  const change = useMutation({ mutationFn: (action: () => Promise<unknown>) => action(), onSettled: reloadLogins });
  if (!list) {
    return null;
  }
  return (
    <Section title={t.logins.title}>
      <ul className="divide-y divide-line-soft rounded-card border border-line">
        {list.map((l) => (
          <LoginRow key={l.id} login={l} busy={change.isPending} onChange={change.mutate} />
        ))}
      </ul>
      {list.length > 1 && (
        <Button disabled={change.isPending} onClick={() => change.mutate(api.endOtherLogins)}>
          {t.logins.endOthers}
        </Button>
      )}
      {change.isError && <Failure>{t.thatFailed({ reason: change.error.message })}</Failure>}
      <p className="text-13 text-muted">{t.logins.note}</p>
    </Section>
  );
}

function LoginRow({ login: l, busy, onChange }: { login: LoginEntry; busy: boolean; onChange: (action: () => Promise<unknown>) => void }) {
  const name = (l.current ? thisBrowser() : l.deviceName || deviceName(l.userAgent, 0)) || t.logins.unnamed;
  return (
    <li className="flex flex-wrap items-center gap-x-4 px-4 py-2.5">
      <div className="min-w-0 flex-1 @max-lg:basis-full">
        <p className="font-semibold break-words">
          {name}
          {l.current && <span className="font-normal text-muted"> · {t.logins.thisDevice}</span>}
        </p>
        <p className="text-13 text-muted">
          {t.logins.since[l.method]({ date: dateTime(l.createdAt) })} · {t.logins.lastUsed({ date: dateTime(l.lastSeenAt) })}
          {l.deviceId && ` · ${t.logins.notified}`}
        </p>
      </div>
      {l.deviceId && (
        <button type="button" disabled={busy} aria-label={t.logins.muteOne({ name })} onClick={() => onChange(() => api.removeDevice(l.deviceId!))} className="min-h-11 text-accent underline disabled:opacity-50 max-md:min-h-12">
          {t.logins.mute}
        </button>
      )}
      {!l.current && (
        <button type="button" disabled={busy} aria-label={t.logins.endOne({ name })} onClick={() => onChange(() => api.endLogin(l.id))} className="min-h-11 text-accent underline disabled:opacity-50 max-md:min-h-12">
          {t.login.logOut}
        </button>
      )}
    </li>
  );
}
