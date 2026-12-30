import { useEffect, useRef } from "react";
import { useQuery } from "@tanstack/react-query";
import { closeDialog, notify } from "./actions";
import { api, type Provider, type SignInCode as Code } from "./api";
import { copy } from "./copy";
import { shortDate } from "./format";
import { say, t } from "./i18n";
import { Buttons, Modal } from "./Modal";
import { reloadAccounts } from "./queries";
import { Button, LinkButton } from "./ui/Button";
import { errorBox } from "./ui/classes";

export type CodeToEnter = {
  provider: Provider;
  code: Code;
  /** The account that the user has to choose there. */
  email: string;
  onSignedIn?: () => void;
};

/** How often to ask whether the code was entered. The server asks the provider less often if it wants that. */
const pause = 2000;

/** A code that the user enters on a page of the provider. It asks until that has happened, and closing it gives up. */
export default function SignInCode({ provider: { name }, code: { code, page, expires }, email, onSignedIn }: CodeToEnter) {
  const asked = useQuery({
    queryKey: ["signInByCode", code],
    queryFn: api.signInByCode,
    // Without an answer, it goes on: the network may be back in a moment. The result comes only once.
    refetchInterval: ({ state }) => (state.data && !state.data.waiting ? false : pause),
    refetchIntervalInBackground: true, // the user is on the other page
    refetchOnWindowFocus: ({ state }) => !state.data || !!state.data.waiting,
    refetchOnReconnect: false,
    gcTime: 0,
    retry: false,
  });
  const result = asked.data?.waiting ? undefined : asked.data;
  const done = !!result && !result.error;
  const signedIn = useRef(onSignedIn);
  useEffect(() => {
    if (done) {
      void reloadAccounts();
      closeDialog();
      signedIn.current?.();
      notify(t.settings.signedIn);
    }
  }, [done]);

  const title = t.account.signInWith({ provider: name });
  if (result?.error) {
    return (
      <Modal title={title} stays>
        <p role="alert" className={errorBox}>
          {t.settings.signInFailed({ reason: say(result.error) })}
        </p>
        <Buttons close={t.close} />
      </Modal>
    );
  }
  return (
    <Modal title={title} stays>
      <p>{t.signInCode.what({ provider: name, email })}</p>
      <p data-code translate="no" className="rounded-control border border-line-strong bg-surface p-3 text-center font-mono text-22 tracking-widest break-all select-all">
        {code}
      </p>
      <div className="flex flex-wrap gap-2">
        <LinkButton kind="main" autoFocus href={page} target="_blank" rel="noreferrer" className="grow whitespace-nowrap">
          {t.signInCode.open({ provider: name })}
        </LinkButton>
        <Button icon="copy" onClick={() => void copy(code, t.signInCode.copied)}>
          {t.signInCode.copy}
        </Button>
      </div>
      <p role="status" className="text-14">
        {asked.isError ? t.signInCode.noAnswer({ reason: asked.error.message }) : t.signInCode.waiting({ time: shortDate(expires) })}
      </p>
      <p className="text-13 text-muted">{t.signInCode.warning}</p>
      <Buttons />
    </Modal>
  );
}
