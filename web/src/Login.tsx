import { useState, type FormEvent } from "react";
import { useMutation } from "@tanstack/react-query";
import { api, ApiError } from "./api";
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
          User name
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
          Password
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
          <p role="alert" className="text-sm text-red-700 dark:text-red-300">
            {errorText(login.error)}
          </p>
        )}
        <button
          type="submit"
          disabled={login.isPending}
          className={`w-full ${primaryButton}`}
        >
          {login.isPending ? "Logging in…" : "Log in"}
        </button>
      </form>
    </main>
  );
}

function errorText(err: Error): string {
  if (!(err instanceof ApiError)) {
    return "Can't reach the Scrinium server.";
  }
  switch (err.status) {
    case 401:
      return "Wrong user name or password.";
    case 429:
      return `Too many failed attempts. Try again in ${err.retryAfterSeconds ?? 60} seconds.`;
    default:
      return `Login failed: ${err.message}`;
  }
}
