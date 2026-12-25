import { useState, type FormEvent } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { closeDialog } from "./actions";
import { api } from "./api";
import { t } from "./i18n";
import { Buttons, Modal } from "./Modal";
import { Failure, Labelled } from "./parts";
import { confirmWithPasskey, explainPasskeyError, passkeysSupported } from "./passkeys";
import { passkeysQuery } from "./queries";
import { field, primaryButton, secondaryButton } from "./ui/classes";

/** Asks who is there, before something that would let someone else in for good. */
export default function ConfirmIdentity({ run }: { run: () => void }) {
  const [password, setPassword] = useState("");
  const settings = useQuery(passkeysQuery).data;
  const confirm = useMutation({
    mutationFn: (way: () => Promise<unknown>) => way(),
    onSuccess: () => {
      closeDialog();
      run();
    },
    onError: () => setPassword(""),
  });
  const withPasskey = !settings?.problem && passkeysSupported() && settings?.passkeys.some((p) => !p.elsewhere);
  return (
    <Modal title={t.confirm.title}>
      <form
        className="space-y-4"
        onSubmit={(e: FormEvent) => {
          e.preventDefault();
          confirm.mutate(() => api.confirm({ password }));
        }}
      >
        <p className="text-14">{t.confirm.text}</p>
        {withPasskey && (
          <button type="button" disabled={confirm.isPending} onClick={() => confirm.mutate(confirmWithPasskey)} className={`w-full ${secondaryButton}`}>
            {t.confirm.passkey}
          </button>
        )}
        <Labelled label={t.password}>
          <input
            className={field}
            type="password"
            autoComplete="current-password"
            autoFocus
            required
            value={password}
            onChange={(e) => setPassword(e.target.value)}
          />
        </Labelled>
        {confirm.isError && <Failure>{explainPasskeyError(confirm.error)}</Failure>}
        <Buttons>
          <button type="submit" disabled={confirm.isPending} className={primaryButton}>
            {t.confirm.go}
          </button>
        </Buttons>
      </form>
    </Modal>
  );
}
