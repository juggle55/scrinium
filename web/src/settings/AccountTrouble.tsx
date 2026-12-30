import type { ReactNode } from "react";
import { useQuery } from "@tanstack/react-query";
import type { Account, AccountStatus, DAVAccountStatus } from "../api";
import { say, t } from "../i18n";
import { Failure } from "../parts";
import { accountStatusQuery, addressBooksQuery, calendarsQuery, providersQuery, statusQuery } from "../queries";
import { useSignIn } from "../signIn";
import { Button } from "../ui/Button";

/** The state of the mail of an account. What was known before its mail was taken away does not count. */
export function useMailStatus({ id, mail }: Account): AccountStatus | undefined {
  const status = useQuery({ ...accountStatusQuery(id), enabled: !!mail }).data;
  return mail ? status : undefined;
}

/** The states of the calendars and the contacts of an account, as far as there are any. */
export function useDavStatus(account: Account): DAVAccountStatus[] {
  const enabled = !!account.dav;
  const calendars = useQuery({ ...calendarsQuery, enabled }).data;
  const books = useQuery({ ...addressBooksQuery, enabled }).data;
  return !enabled ? [] : [calendars, books].flatMap((x) => x?.statuses.filter((s) => s.accountId === account.id) ?? []);
}

/** Why an account is not synced, and what helps. In its own form, the ways out are below. */
export function AccountTrouble({ account, inForm = false }: { account: Account; inForm?: boolean }) {
  const { mail, dav } = account;
  const noKey = useQuery(statusQuery).data?.hasSecretKey === false;
  const sync = useMailStatus(account);
  const statuses = useDavStatus(account);
  const provider = mail?.provider;
  const providers = useQuery({ ...providersQuery, enabled: !!provider });
  const signIn = useSignIn();
  const stopped = sync?.state === "stopped";
  const at = providers.data?.find((p) => p.id === provider);
  const canSignIn = mail?.needsSignIn || stopped;
  const said: ReactNode[] = [];
  const unreadable = (mail?.authMethod === "password" && !mail.hasPassword) || (dav && !dav.mailLogin && !dav.hasPassword);
  if (unreadable && !noKey) {
    said.push(
      <p key="password" className="text-warning">
        {t.passwordUnreadable} {inForm ? t.settings.passwordHere : t.settings.passwordAgain}
      </p>,
    );
  }
  if ((mail?.hasPassword || provider) && sync?.lastError) {
    said.push(
      <p key="sync" className="break-words text-danger">
        {say(sync.lastError)} {stopped && !provider && !inForm && t.settings.syncStopped}
      </p>,
    );
  }
  if (dav?.hasPassword) {
    // Calendars and contacts often have the same trouble. Once is enough to say so.
    for (const text of new Set(statuses.filter((s) => s.lastError).map((s) => `${say(s.lastError)} ${s.state !== "stopped" ? t.collections.willRetry : inForm ? "" : t.collections.changeToContinue}`))) {
      said.push(
        <p key={text} className="break-words text-danger">
          {text}
        </p>,
      );
    }
  }
  if (mail && at && canSignIn && !inForm) {
    said.push(
      <Button key="signIn" kind="main" disabled={noKey || signIn.isPending} onClick={() => signIn.mutate({ provider: at, body: { accountId: account.id }, email: mail.email })}>
        {t.settings.signInAgain}
      </Button>,
    );
  }
  if (signIn.isError) {
    said.push(<Failure key="failed">{t.thatFailed({ reason: signIn.error.message })}</Failure>);
  }
  return said.length > 0 && <div className="space-y-2">{said}</div>;
}
