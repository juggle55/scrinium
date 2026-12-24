import { useState, type FormEvent } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { showDialog } from "./actions";
import { api, isForbidden, type LoginEntry, type Passkey } from "./api";
import { deviceName } from "./deviceName";
import { dateTime } from "./format";
import { say, t } from "./i18n";
import { ConfirmRemoval, Failure, Labelled } from "./parts";
import { addPasskey, explainPasskeyError, passkeysSupported } from "./passkeys";
import { loginsQuery, passkeysQuery, reloadLogins } from "./queries";
import { errorText, field, primaryButton, secondaryButton } from "./ui";

const thisBrowser = () => deviceName(navigator.userAgent, navigator.maxTouchPoints);

/** Does something that needs a confirmation. If there is none, it asks and tries again. */
function useConfirmed<Args>(action: (args: Args) => Promise<unknown>, onSuccess?: () => void) {
  const mutation = useMutation({
    mutationFn: action,
    onSuccess,
    onError: (err, args) => {
      if (isForbidden(err)) {
        showDialog({ kind: "identity", run: () => mutation.mutate(args) });
      }
    },
    onSettled: reloadLogins,
  });
  return { ...mutation, error: isForbidden(mutation.error) ? null : mutation.error };
}

/** Passkeys, and where the user is logged in. */
export default function LoginSettings() {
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
    <section className="space-y-3 pt-6">
      <h2 className="text-base font-semibold">{t.passkeys.title}</h2>
      <p className="text-sm text-zinc-500">{t.passkeys.about}</p>
      {problem && <p className="text-sm">{problem}</p>}
      {settings.passkeys.some((p) => p.elsewhere) && !settings.problem && (
        <p className="text-sm text-amber-800 dark:text-amber-300">{t.passkeys.moved}</p>
      )}
      {settings.passkeys.length > 0 && (
        <ul className="space-y-2">
          {settings.passkeys.map((p) => (
            <PasskeyRow key={p.id} passkey={p} />
          ))}
        </ul>
      )}
      {!problem &&
        (name === undefined ? (
          <button type="button" onClick={() => setName(thisBrowser())} className={primaryButton}>
            {t.passkeys.add}
          </button>
        ) : (
          <NameForm
            name={name}
            button={t.passkeys.go}
            busy={add.isPending}
            onSave={(chosen) => add.mutate(chosen)}
            onCancel={() => {
              add.reset();
              setName(undefined);
            }}
          />
        ))}
      {add.error && <Failure>{explainPasskeyError(add.error)}</Failure>}
      <p className="text-sm text-zinc-500">{t.passkeys.passwordStays}</p>
    </section>
  );
}

type NameFormProps = { name: string; button: string; busy: boolean; onSave: (name: string) => void; onCancel: () => void };

function NameForm({ name, button, busy, onSave, onCancel }: NameFormProps) {
  const [value, setValue] = useState(name);
  return (
    <form
      onSubmit={(e: FormEvent) => {
        e.preventDefault();
        onSave(value);
      }}
      className="space-y-2"
    >
      <Labelled label={t.passkeys.name}>
        <input className={`${field} max-w-80 block`} required maxLength={60} autoFocus value={value} onChange={(e) => setValue(e.target.value)} />
      </Labelled>
      <div className="flex flex-wrap gap-2">
        <button type="submit" disabled={busy} className={primaryButton}>
          {button}
        </button>
        <button type="button" onClick={onCancel} className={secondaryButton}>
          {t.cancel}
        </button>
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
    <li className="rounded-md border border-zinc-200 p-3 text-sm dark:border-zinc-800">
      {state === "renaming" ? (
        <NameForm name={p.name} button={t.save} busy={rename.isPending} onSave={(name) => rename.mutate(name)} onCancel={() => setState(undefined)} />
      ) : (
        <div className="flex flex-wrap items-center gap-2">
          <div className="min-w-0 flex-1 max-md:basis-full">
            <p className="font-medium break-words">{p.name}</p>
            <p className="text-xs text-zinc-500">
              {t.passkeys.added({ date: dateTime(p.createdAt) })} · {p.lastUsedAt ? t.passkeys.used({ date: dateTime(p.lastUsedAt) }) : t.passkeys.neverUsed}
              {p.elsewhere && ` · ${t.passkeys.elsewhere}`}
            </p>
          </div>
          <button type="button" aria-label={t.passkeys.renameOne({ name: p.name })} onClick={() => setState("renaming")} className={secondaryButton}>
            {t.passkeys.rename}
          </button>
          <button
            type="button"
            aria-label={t.passkeys.deleteOne({ name: p.name })}
            disabled={state === "deleting"}
            onClick={() => setState("deleting")}
            className={secondaryButton}
          >
            {t.delete}
          </button>
        </div>
      )}
      {p.copied && <p className={`mt-2 ${errorText}`}>{t.passkeys.copied}</p>}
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
    <section className="space-y-3 pt-6">
      <h2 className="text-base font-semibold">{t.logins.title}</h2>
      <ul className="divide-y divide-zinc-200 rounded-md border border-zinc-200 text-sm dark:divide-zinc-800 dark:border-zinc-800">
        {list.map((l) => (
          <LoginRow key={l.id} login={l} busy={change.isPending} onChange={change.mutate} />
        ))}
      </ul>
      {list.length > 1 && (
        <button type="button" disabled={change.isPending} onClick={() => change.mutate(api.endOtherLogins)} className={secondaryButton}>
          {t.logins.endOthers}
        </button>
      )}
      {change.isError && <Failure>{t.thatFailed({ reason: change.error.message })}</Failure>}
      <p className="text-sm text-zinc-500">{t.logins.note}</p>
    </section>
  );
}

function LoginRow({ login: l, busy, onChange }: { login: LoginEntry; busy: boolean; onChange: (action: () => Promise<unknown>) => void }) {
  const name = (l.current ? thisBrowser() : l.deviceName || deviceName(l.userAgent, 0)) || t.logins.unnamed;
  return (
    <li className="flex flex-wrap items-center gap-x-3 gap-y-1 px-3 py-2">
      <div className="min-w-0 flex-1 max-md:basis-full">
        <p className="break-words">
          {name}
          {l.current && <span className="text-zinc-500"> · {t.logins.thisDevice}</span>}
        </p>
        <p className="text-xs text-zinc-500">
          {t.logins.since[l.method]({ date: dateTime(l.createdAt) })} · {t.logins.lastUsed({ date: dateTime(l.lastSeenAt) })}
          {l.deviceId && ` · ${t.logins.notified}`}
        </p>
      </div>
      {l.deviceId && (
        <button type="button" disabled={busy} aria-label={t.logins.muteOne({ name })} onClick={() => onChange(() => api.removeDevice(l.deviceId!))} className="text-zinc-500 underline">
          {t.logins.mute}
        </button>
      )}
      {!l.current && (
        <button type="button" disabled={busy} aria-label={t.logins.endOne({ name })} onClick={() => onChange(() => api.endLogin(l.id))} className="text-zinc-500 underline">
          {t.login.logOut}
        </button>
      )}
    </li>
  );
}
