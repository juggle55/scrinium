import { useState, type FormEvent } from "react";
import { useMutation } from "@tanstack/react-query";
import { api, ApiError } from "./api";
import { Fields, Front, Problem } from "./Front";
import { t } from "./i18n";
import { welcome } from "./Invite";
import { NewPassword, nothingChosen } from "./NewPassword";
import { Marked } from "./parts";
import { useFragment } from "./router";
import { farewell, needsSetup, setUser } from "./session";
import { Button } from "./ui/Button";
import { Field, Input } from "./ui/Field";

/** In place of the login while there is no user: creates the first one, with the code from the log of the server. */
export default function Setup() {
  // The link in the log has the code after the "#", which browsers do not send.
  const linked = /^#([\w-]{12,16})$/.exec(useFragment())?.[1] ?? "";
  const [typed, setCode] = useState<string>();
  const code = typed ?? linked;
  const [name, setName] = useState("");
  const [chosen, setChosen] = useState(nothingChosen);
  const create = useMutation({
    mutationFn: () => api.setUp({ code, name: name.trim(), password: chosen.password }),
    onSuccess: (user) => {
      needsSetup.set(false);
      welcome();
      setUser(user);
    },
    onError: (err) => {
      if (err instanceof ApiError && err.code === "setupOver") {
        farewell.set(err.message); // the login says why it is there
        needsSetup.set(false);
      }
    },
    gcTime: 0,
  });
  return (
    <Front title={t.setup.title}>
      <p>{t.setup.text}</p>
      <form
        onSubmit={(e: FormEvent) => {
          e.preventDefault();
          create.mutate();
        }}
        className="space-y-4"
      >
        <Fields failed={create.isError}>
          <Field label={t.setup.code} note={<Marked text={t.setup.codeNote} />}>
            <Input name="setup-code" autoComplete="off" autoCapitalize="characters" spellCheck={false} required maxLength={40} autoFocus={!linked} value={code} onChange={(e) => setCode(e.target.value)} />
          </Field>
          <Field label={t.userName} note={t.setup.nameNote}>
            <Input name="username" autoComplete="username" autoCapitalize="none" spellCheck={false} required maxLength={64} autoFocus={!!linked} value={name} onChange={(e) => setName(e.target.value)} />
          </Field>
          <NewPassword value={chosen} onChange={setChosen} labels={{ first: t.joining.password, again: t.joining.again }} />
        </Fields>
        {create.isError && <Problem>{explain(create.error)}</Problem>}
        <Button kind="main" type="submit" disabled={create.isPending} className="w-full">
          {t.setup.go}
        </Button>
      </form>
    </Front>
  );
}

function explain(err: Error): string {
  if (!(err instanceof ApiError)) {
    return t.noServer;
  }
  return err.status === 429 ? t.login.wait({ seconds: err.retryAfterSeconds ?? 60 }) : err.message;
}
