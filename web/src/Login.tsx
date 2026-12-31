import { useEffect, useRef, useState, type FormEvent } from "react";
import { useMutation } from "@tanstack/react-query";
import { notify } from "./actions";
import { api, ApiError, type PasskeyLogin } from "./api";
import { CodeStep } from "./CodeStep";
import { Fields, Front, Problem } from "./Front";
import { t } from "./i18n";
import { explainPasskeyError, loginWithPasskey, passkeysSupported, suggestPasskeys } from "./passkeys";
import { farewell, setUser } from "./session";
import { Button } from "./ui/Button";
import { Field, Input } from "./ui/Field";
import { PasswordField } from "./ui/PasswordField";

/** Less than the server remembers a challenge. */
const renewal = 4 * 60_000;

function enter({ user, copied }: PasskeyLogin) {
  setUser(user);
  if (copied) {
    notify(t.passkeys.copiedNow, true);
  }
}

/**
 * Logging in with a passkey: with the button, or with what the browser suggests
 * in the field for the name. A browser does only one of them at a time.
 */
function usePasskeyLogin() {
  const [possible, setPossible] = useState(passkeysSupported);
  const [error, setError] = useState<Error>();
  const [round, setRound] = useState(0);
  const suggestions = useRef<AbortController>(undefined);
  const button = useMutation({ mutationFn: loginWithPasskey, onSuccess: enter, onError: setError, onSettled: () => setRound((n) => n + 1) });
  useEffect(() => {
    if (!possible) {
      return;
    }
    const controller = new AbortController();
    suggestions.current = controller;
    const timer = window.setTimeout(() => setRound((n) => n + 1), renewal);
    suggestPasskeys(controller.signal).then(
      (login) => login && enter(login),
      (err: Error) => {
        if (controller.signal.aborted || err.name === "NotAllowedError") {
          return; // nobody has asked for it
        }
        if (err instanceof ApiError && err.status === 409) {
          setPossible(false); // not at this address
        } else if (err instanceof ApiError) {
          // Not again at once: a device that answers by itself would run into the limit.
          setError(err);
        }
      },
    );
    return () => {
      window.clearTimeout(timer);
      controller.abort();
    };
  }, [possible, round]);
  return {
    possible,
    error,
    pending: button.isPending,
    start: () => {
      suggestions.current?.abort();
      setError(undefined);
      button.mutate();
    },
    forget: () => setError(undefined),
  };
}

export default function Login() {
  const passkey = usePasskeyLogin();
  const said = farewell.use();
  const [name, setName] = useState("");
  const [password, setPassword] = useState("");
  const [shown, setShown] = useState(false);
  /** Set after the right password, if a code is needed, too. */
  const [ticket, setTicket] = useState<string>();
  const [over, setOver] = useState<Error>();
  const login = useMutation({
    mutationFn: () => api.login({ name: name.trim(), password }),
    onSuccess: ({ user, ticket }) => (user ? setUser(user) : setTicket(ticket)),
    onSettled: () => setPassword(""),
  });

  function submit(event: FormEvent) {
    event.preventDefault();
    setShown(false);
    passkey.forget();
    setOver(undefined);
    login.mutate();
  }

  const error = passkey.error ? explainPasskey(passkey.error) : login.error ? explain(login.error) : over?.message;
  if (ticket) {
    return (
      <CodeStep
        ticket={ticket}
        onDone={setUser}
        onBack={(err) => {
          setTicket(undefined);
          setOver(err);
        }}
      />
    );
  }
  return (
    <Front title={t.login.logIn} about={t.login.about} quiet note={t.login.noAccess}>
      <form onSubmit={submit} className="space-y-4">
        {said && <p role="status">{said}</p>}
        <Fields failed={!!error}>
          <Field label={t.userName}>
            <Input
              name="username"
              autoComplete="username webauthn"
              autoCapitalize="none"
              autoFocus
              required
              value={name}
              onChange={(e) => setName(e.target.value)}
            />
          </Field>
          <PasswordField
            label={t.password}
            name="password"
            autoComplete="current-password"
            required
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            shown={shown}
            onShow={setShown}
          />
        </Fields>
        {error && <Problem>{error}</Problem>}
        <Button kind="main" type="submit" disabled={login.isPending} className="w-full">
          {login.isPending ? t.login.loggingIn : t.login.logIn}
        </Button>
        {passkey.possible && (
          <>
            <p className="flex items-center gap-3 text-13 text-muted before:h-px before:flex-1 before:bg-line after:h-px after:flex-1 after:bg-line">{t.login.or}</p>
            <Button
              icon="key"
              disabled={passkey.pending || login.isPending}
              onClick={() => {
                login.reset();
                setOver(undefined);
                passkey.start();
              }}
              className="w-full"
            >
              {t.login.passkey}
            </Button>
          </>
        )}
      </form>
    </Front>
  );
}

const explainPasskey = (err: Error) => (err instanceof ApiError ? (err.status === 401 ? t.login.wrongPasskey : explain(err)) : explainPasskeyError(err));

function explain(err: Error): string {
  if (!(err instanceof ApiError)) {
    return t.noServer;
  }
  switch (err.status) {
    case 401:
      return t.login.wrong;
    case 429:
      return t.login.wait({ seconds: err.retryAfterSeconds ?? 60 });
    default:
      return t.login.failed({ reason: err.message });
  }
}
