import { useEffect, useRef, useState, type FormEvent } from "react";
import { useMutation } from "@tanstack/react-query";
import { notify } from "./actions";
import { api, ApiError, type PasskeyLogin } from "./api";
import { t } from "./i18n";
import { Failure } from "./parts";
import { explainPasskeyError, loginWithPasskey, passkeysSupported, suggestPasskeys } from "./passkeys";
import { setUser } from "./session";
import { field, primaryButton, secondaryButton } from "./ui/classes";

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
  const [name, setName] = useState("");
  const [password, setPassword] = useState("");
  const login = useMutation({
    mutationFn: () => api.login({ name: name.trim(), password }),
    onSuccess: setUser,
    onError: () => setPassword(""),
  });

  function submit(event: FormEvent) {
    event.preventDefault();
    passkey.forget();
    login.mutate();
  }

  return (
    <main className="flex h-full items-center justify-center p-6">
      <form onSubmit={submit} className="w-full max-w-xs space-y-4">
        <div className="flex items-center gap-2">
          <img src="/favicon.svg" alt="" className="h-8 w-8" />
          <h1 className="text-18 font-semibold tracking-tight">Scrinium</h1>
        </div>
        <label className="block text-14 font-medium">
          {t.userName}
          <input
            className={field}
            name="username"
            autoComplete="username webauthn"
            autoCapitalize="none"
            autoFocus
            required
            value={name}
            onChange={(e) => setName(e.target.value)}
          />
        </label>
        <label className="block text-14 font-medium">
          {t.password}
          <input
            className={field}
            name="password"
            type="password"
            autoComplete="current-password"
            required
            value={password}
            onChange={(e) => setPassword(e.target.value)}
          />
        </label>
        {(passkey.error ?? login.error) && (
          <Failure>
            {passkey.error ? explainPasskey(passkey.error) : explain(login.error!)}
          </Failure>
        )}
        <button
          type="submit"
          disabled={login.isPending}
          className={`w-full ${primaryButton}`}
        >
          {login.isPending ? t.login.loggingIn : t.login.logIn}
        </button>
        {passkey.possible && (
          <button
            type="button"
            disabled={passkey.pending || login.isPending}
            onClick={() => {
              login.reset();
              passkey.start();
            }}
            className={`w-full ${secondaryButton}`}
          >
            {t.login.passkey}
          </button>
        )}
      </form>
    </main>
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
