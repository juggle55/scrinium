import { useState, type FormEvent } from "react";
import { useMutation } from "@tanstack/react-query";
import { api, ApiError } from "./api";
import { t } from "./i18n";
import { Failure } from "./parts";
import { setUser } from "./session";
import { field, primaryButton } from "./ui";

export default function Login() {
  const [name, setName] = useState("");
  const [password, setPassword] = useState("");
  const login = useMutation({
    mutationFn: () => api.login(name.trim(), password),
    onSuccess: setUser,
    onError: () => setPassword(""),
  });

  function submit(event: FormEvent) {
    event.preventDefault();
    login.mutate();
  }

  return (
    <main className="flex h-full items-center justify-center p-6">
      <form onSubmit={submit} className="w-full max-w-xs space-y-4">
        <div className="flex items-center gap-2">
          <img src="/favicon.svg" alt="" className="h-8 w-8" />
          <h1 className="text-lg font-semibold tracking-tight">Scrinium</h1>
        </div>
        <label className="block text-sm font-medium">
          {t.userName}
          <input
            className={field}
            name="username"
            autoComplete="username"
            autoCapitalize="none"
            autoFocus
            required
            value={name}
            onChange={(e) => setName(e.target.value)}
          />
        </label>
        <label className="block text-sm font-medium">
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
        {login.isError && (
          <Failure>
            {explain(login.error)}
          </Failure>
        )}
        <button
          type="submit"
          disabled={login.isPending}
          className={`w-full ${primaryButton}`}
        >
          {login.isPending ? t.login.loggingIn : t.login.logIn}
        </button>
      </form>
    </main>
  );
}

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
