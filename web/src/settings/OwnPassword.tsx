import { useState, type FormEvent } from "react";
import { useMutation } from "@tanstack/react-query";
import { api, ApiError, type User } from "../api";
import { t } from "../i18n";
import { NewPassword, nothingChosen } from "../NewPassword";
import { Failure } from "../parts";
import { reloadLogins } from "../queries";
import { leave } from "../router";
import { Button } from "../ui/Button";
import { Field, Input } from "../ui/Field";
import { useAskFirst } from "../unsaved";
import { Section } from "./Section";

/** What users change themselves. */
export function OwnPassword({ user }: { user: User }) {
  const [state, setState] = useState<"changing" | "changed">();
  return (
    <Section title={t.password} about={state !== "changing" && t.ownPassword.about}>
      {state === "changing" ? (
        <PasswordForm user={user} onDone={(changed) => setState(changed ? "changed" : undefined)} />
      ) : (
        <>
          {state === "changed" && (
            <p role="status" className="text-success">
              ✓ {t.ownPassword.changed}
            </p>
          )}
          <Button icon="lock" onClick={() => setState("changing")}>
            {t.ownPassword.change}
          </Button>
        </>
      )}
    </Section>
  );
}

function PasswordForm({ user, onDone }: { user: User; onDone: (changed: boolean) => void }) {
  const [old, setOld] = useState("");
  const [chosen, setChosen] = useState(nothingChosen);
  const saved = useAskFirst(old + chosen.password + chosen.again !== "", t.ownPassword.discardText);
  const change = useMutation({
    mutationFn: () => api.changePassword({ old, new: chosen.password }),
    onSuccess: () => {
      saved();
      onDone(true);
    },
    onError: (err) => {
      if (err instanceof ApiError && err.code === "wrongPassword") {
        setOld("");
      }
    },
    onSettled: reloadLogins,
    gcTime: 0,
  });
  return (
    <form
      onSubmit={(e: FormEvent) => {
        e.preventDefault();
        change.mutate();
      }}
      className="max-w-80 space-y-4"
    >
      <Field label={t.ownPassword.old}>
        <Input type="password" name="password" autoComplete="current-password" required autoFocus value={old} onChange={(e) => setOld(e.target.value)} />
      </Field>
      <NewPassword user={user.name} value={chosen} onChange={setChosen} labels={{ first: t.ownPassword.new, again: t.ownPassword.again }} />
      {change.isError && <Failure>{explain(change.error)}</Failure>}
      <div className="flex flex-wrap gap-2">
        <Button kind="main" type="submit" disabled={change.isPending}>
          {t.ownPassword.change}
        </Button>
        <Button onClick={() => leave(() => onDone(false))}>{t.cancel}</Button>
      </div>
    </form>
  );
}

const explain = (err: Error) => (err instanceof ApiError && err.status === 429 ? t.login.wait({ seconds: err.retryAfterSeconds ?? 60 }) : err.message);
