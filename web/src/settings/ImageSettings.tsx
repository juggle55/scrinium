import { useState } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import type { MailAccount } from "../accounts.ts";
import { api } from "../api";
import { t } from "../i18n";
import { Failure } from "../parts";
import { mailAccountsQuery, imageSendersQuery, reloadAccounts } from "../queries";
import { queryClient } from "../session";
import { Button } from "../ui/Button";
import { IconButton } from "../ui/IconButton";
import { card, Section } from "./Section";

/** Whose images are loaded without asking, and which mail servers say who a sender really is. */
export default function ImageSettings() {
  const accounts = useQuery(mailAccountsQuery).data ?? [];
  const senders = useQuery(imageSendersQuery).data ?? [];
  const remove = useMutation({
    mutationFn: (address: string) => api.deleteImageSender({ address }),
    onSettled: () => queryClient.invalidateQueries({ queryKey: imageSendersQuery.queryKey }),
  });
  if (accounts.length === 0) {
    return null;
  }
  return (
    <Section title={t.imageSettings.title} about={t.imageSettings.about}>
      <ul className="space-y-3">
        {accounts.map((a) => (
          <AuthServer key={a.id} account={a} />
        ))}
      </ul>
      {senders.length > 0 && (
        <>
          <h3 className="pt-1 font-medium">{t.imageSettings.senders}</h3>
          <ul className="max-h-72 divide-y divide-line-soft overflow-y-auto rounded-card border border-line">
            {senders.map((address) => (
              <li key={address} className="flex items-center gap-2 pl-4">
                <span className="min-w-0 flex-1 break-words">{address}</span>
                <IconButton icon="close" iconSize={18} tone="plain" label={t.compose.remove({ name: address })} disabled={remove.isPending} onClick={() => remove.mutate(address)} />
              </li>
            ))}
          </ul>
        </>
      )}
      {remove.isError && <Failure>{t.thatFailed({ reason: remove.error.message })}</Failure>}
    </Section>
  );
}

const serverName = (server: string) => (server === "-" ? t.imageSettings.unnamed : server);

/** Finds the name of an account's mail server. Only the user can say that it is right. */
function AuthServer({ account }: { account: MailAccount }) {
  const [asked, setAsked] = useState(false);
  const find = useQuery({ queryKey: ["authServer", account.id], queryFn: () => api.getAuthServer(account.id), enabled: asked, gcTime: 0, retry: false });
  const set = useMutation({
    mutationFn: (server: string) => api.setAuthServer(account.id, { server }),
    onSuccess: () => setAsked(false),
    onSettled: () => reloadAccounts(),
  });
  const found = find.data;
  return (
    <li className={`space-y-3 ${card}`}>
      <div className="flex flex-wrap items-center gap-x-3 gap-y-2">
        <span className="min-w-0 flex-1 @max-lg:basis-full">
          <span className="font-semibold">{account.name}</span>
          <span className="block break-words text-muted">
            {account.mail.authServer ? t.imageSettings.trusted({ server: serverName(account.mail.authServer) }) : t.imageSettings.notTrusted}
          </span>
        </span>
        {account.mail.authServer ? (
          <Button disabled={set.isPending} onClick={() => set.mutate("")}>
            {t.imageSettings.stop}
          </Button>
        ) : (
          !asked && (
            <Button onClick={() => setAsked(true)}>{t.imageSettings.check}</Button>
          )
        )}
      </div>
      {asked && find.isFetching && <p className="text-muted">{t.imageSettings.checking}</p>}
      {asked && find.isError && <Failure>{t.thatFailed({ reason: find.error.message })}</Failure>}
      {asked && found && !find.isFetching && (
        <div className="space-y-3">
          {found.server ? (
            <>
              <p className="break-words">{t.imageSettings.found({ server: serverName(found.server), named: found.named, all: found.messages })}</p>
              <div className="flex flex-wrap gap-2">
                <Button disabled={set.isPending} onClick={() => set.mutate(found.server)}>
                  {t.imageSettings.confirm}
                </Button>
                <Button onClick={() => setAsked(false)}>{t.cancel}</Button>
              </div>
            </>
          ) : (
            <p>{t.imageSettings.notFound({ all: found.messages })}</p>
          )}
        </div>
      )}
      {set.isError && <Failure>{t.thatFailed({ reason: set.error.message })}</Failure>}
    </li>
  );
}
