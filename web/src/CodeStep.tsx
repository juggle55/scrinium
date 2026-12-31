import { useState, type FormEvent } from "react";
import { useMutation } from "@tanstack/react-query";
import { notify } from "./actions";
import { api, ApiError, type User } from "./api";
import { Fields, Front, Problem } from "./Front";
import { t } from "./i18n";
import { Button } from "./ui/Button";
import { Field, Input } from "./ui/Field";

type Props = {
  /** What the server has given out for the right password. */
  ticket: string;
  onDone: (user: User) => void;
  /** Back to the password. With an error, the login has to begin again. */
  onBack: (error?: Error) => void;
};

/** The second step of a login: a code from an app, or a recovery code. */
export function CodeStep({ ticket, onDone, onBack }: Props) {
  const [recovery, setRecovery] = useState(false);
  const [code, setCode] = useState("");
  const login = useMutation({
    mutationFn: () => api.loginCode({ ticket, code }),
    onSuccess: ({ user, codesLeft }) => {
      onDone(user);
      if (codesLeft !== undefined) {
        notify(t.twoSteps.codeUsed({ n: codesLeft }), codesLeft === 0);
      }
    },
    onError: (err) => {
      setCode("");
      if (err instanceof ApiError && err.code === "loginOver") {
        onBack(err);
      }
    },
    gcTime: 0,
  });
  return (
    <Front title={recovery ? t.twoSteps.recoveryTitle : t.twoSteps.stepTitle}>
      <p>{recovery ? t.twoSteps.recoveryText : t.twoSteps.stepText}</p>
      <form
        onSubmit={(e: FormEvent) => {
          e.preventDefault();
          login.mutate();
        }}
        className="space-y-4"
      >
        <Fields failed={login.isError}>
          {/* A new field for the other kind, because phones do not change their keyboard. */}
          <Field key={String(recovery)} label={recovery ? t.twoSteps.recoveryCode : t.twoSteps.code}>
            <CodeInput recovery={recovery} autoFocus value={code} onChange={setCode} />
          </Field>
        </Fields>
        {login.isError && <Problem>{explain(login.error)}</Problem>}
        <Button kind="main" type="submit" disabled={login.isPending} className="w-full">
          {login.isPending ? t.login.loggingIn : t.login.logIn}
        </Button>
        <div className="flex flex-wrap gap-2 *:flex-1">
          <Button
            onClick={() => {
              setRecovery(!recovery);
              setCode("");
              login.reset();
            }}
          >
            {recovery ? t.twoSteps.useApp : t.twoSteps.useRecovery}
          </Button>
          <Button onClick={() => onBack()}>{t.twoSteps.back}</Button>
        </div>
      </form>
    </Front>
  );
}

type CodeInputProps = { recovery?: boolean; autoFocus?: boolean; value: string; onChange: (code: string) => void };

/** The field for a code. */
export const CodeInput = ({ recovery = false, autoFocus = false, value, onChange }: CodeInputProps) => (
  <Input
    name={recovery ? "recovery-code" : "code"}
    autoComplete={recovery ? "off" : "one-time-code"}
    inputMode={recovery ? "text" : "numeric"}
    autoCapitalize="characters"
    spellCheck={false}
    required
    autoFocus={autoFocus}
    maxLength={40}
    value={value}
    onChange={(e) => onChange(e.target.value)}
  />
);

export const explain = (err: Error) => (err instanceof ApiError && err.status === 429 ? t.login.wait({ seconds: err.retryAfterSeconds ?? 60 }) : err.message);
