import type { ReactNode } from "react";
import { useQuery } from "@tanstack/react-query";
import type { Account } from "../api";
import { say, t } from "../i18n";
import { Failure } from "../parts";
import { accountStatusQuery, providersQuery, statusQuery } from "../queries";
import { useSignIn } from "../signIn";
import { Button } from "../ui/Button";

/** Why an account is not synced, and what helps. In its own form, the ways out are below. */
export function AccountTrouble({ account, inForm = false }: { account: Account; inForm?: boolean }) {
  const noKey = useQuery(statusQuery).data?.hasSecretKey === false;
  const sync = useQuery(accountStatusQuery(account.id)).data;
  const { provider } = account;
  const providers = useQuery({ ...providersQuery, enabled: !!provider });
  const signIn = useSignIn();
  const stopped = sync?.state === "stopped";
  const canSignIn = !!provider && !!providers.data?.some((p) => p.id === provider) && (account.needsSignIn || stopped);
  const said: ReactNode[] = [];
  if (account.authMethod === "password" && !account.hasPassword && !noKey) {
    said.push(
      <p key="password" className="text-warning">
        {t.passwordUnreadable} {inForm ? t.settings.passwordHere : t.settings.passwordAgain}
      </p>,
    );
  }
  if ((account.hasPassword || provider) && sync?.lastError) {
    said.push(
      <p key="sync" className="break-words text-danger">
        {say(sync.lastError)} {stopped && !provider && !inForm && t.settings.syncStopped}
      </p>,
    );
  }
  if (canSignIn && !inForm) {
    said.push(
      <Button key="signIn" kind="main" disabled={noKey || signIn.isPending} onClick={() => signIn.mutate({ provider, body: { accountId: account.id } })}>
        {t.settings.signInAgain}
      </Button>,
    );
  }
  if (signIn.isError) {
    said.push(<Failure key="failed">{t.thatFailed({ reason: signIn.error.message })}</Failure>);
  }
  return said.length > 0 && <div className="space-y-2">{said}</div>;
}
