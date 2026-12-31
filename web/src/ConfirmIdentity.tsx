import { useState, type FormEvent } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { closeDialog } from "./actions";
import { api, ApiError } from "./api";
import { t } from "./i18n";
import { Buttons, Modal } from "./Modal";
import { Failure } from "./parts";
import { confirmWithPasskey, explainPasskeyError, passkeysSupported } from "./passkeys";
import { passkeysQuery, secondFactorQuery } from "./queries";
import { Button } from "./ui/Button";
import { Field, Input } from "./ui/Field";

/** Asks who is there, before something that would let someone else in for good. */
export default function ConfirmIdentity({ run }: { run: () => void }) {
  const [password, setPassword] = useState("");
  const [code, setCode] = useState("");
  const settings = useQuery(passkeysQuery).data;
  const twoSteps = useQuery(secondFactorQuery).data?.on;
  const confirm = useMutation({
    mutationFn: (way: () => Promise<unknown>) => way(),
    onSuccess: () => {
      closeDialog();
      run();
    },
    onError: (err) => {
      setCode("");
      if (!(err instanceof ApiError && err.code === "wrongCode")) {
        setPassword("");
      }
    },
  });
  const withPasskey = !settings?.problem && passkeysSupported() && settings?.passkeys.some((p) => !p.elsewhere);
  return (
    <Modal title={t.confirm.title}>
      <form
        className="space-y-4"
        onSubmit={(e: FormEvent) => {
          e.preventDefault();
          confirm.mutate(() => api.confirm({ password, ...(twoSteps && { code }) }));
        }}
      >
        <p className="text-14">{t.confirm.text}</p>
        {withPasskey && (
          <Button disabled={confirm.isPending} onClick={() => confirm.mutate(confirmWithPasskey)} className="w-full">
            {t.confirm.passkey}
          </Button>
        )}
        <Field label={t.password}>
          <Input
            type="password"
            autoComplete="current-password"
            autoFocus
            required
            value={password}
            onChange={(e) => setPassword(e.target.value)}
          />
        </Field>
        {twoSteps && (
          <Field label={t.twoSteps.code} note={t.twoSteps.orRecovery}>
            <Input name="code" autoComplete="one-time-code" autoCapitalize="characters" spellCheck={false} required maxLength={40} value={code} onChange={(e) => setCode(e.target.value)} />
          </Field>
        )}
        {confirm.isError && <Failure>{explainPasskeyError(confirm.error)}</Failure>}
        <Buttons>
          <Button kind="main" type="submit" disabled={confirm.isPending}>
            {t.confirm.go}
          </Button>
        </Buttons>
      </form>
    </Modal>
  );
}
