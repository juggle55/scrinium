import { useState, type FormEvent } from "react";
import { useMutation } from "@tanstack/react-query";
import { closeDialog } from "./actions";
import { api } from "./api";
import { t } from "./i18n";
import { Buttons, Modal } from "./Modal";
import { Failure } from "./parts";
import { reloadKeys } from "./queries";
import { Button } from "./ui/Button";
import { Field, Input } from "./ui/Field";

/** Asks for the passphrase of the user's key, and then goes on. */
export default function Passphrase({ run }: { run?: () => void }) {
  const [passphrase, setPassphrase] = useState("");
  const unlock = useMutation({
    mutationFn: () => api.unlockKeys({ passphrase }),
    onSuccess: () => {
      closeDialog();
      reloadKeys();
      run?.();
    },
    onError: () => setPassphrase(""),
    gcTime: 0,
  });
  return (
    <Modal title={t.encryption.unlockTitle}>
      <form
        className="space-y-4"
        onSubmit={(e: FormEvent) => {
          e.preventDefault();
          unlock.mutate();
        }}
      >
        <p className="text-14">{t.encryption.unlockText}</p>
        <Field label={t.encryption.passphrase}>
          <PassphraseInput autoFocus value={passphrase} onChange={setPassphrase} />
        </Field>
        {unlock.isError && <Failure>{unlock.error.message}</Failure>}
        <Buttons>
          <Button kind="main" type="submit" disabled={unlock.isPending}>
            {t.encryption.unlock}
          </Button>
        </Buttons>
      </form>
    </Modal>
  );
}

type InputProps = { autoFocus?: boolean; minLength?: number; value: string; onChange: (value: string) => void };

/** It is not the password of Scrinium, so browsers should not offer that, nor store this one in its place. */
export const PassphraseInput = ({ onChange, ...rest }: InputProps) => (
  <Input type="password" name="passphrase" autoComplete="off" data-1p-ignore data-bwignore required maxLength={1024} onChange={(e) => onChange(e.target.value)} {...rest} />
);
