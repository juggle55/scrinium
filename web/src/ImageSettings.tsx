import { useState } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { api, type Account } from "./api";
import { t } from "./i18n";
import { Failure } from "./parts";
import { imageSendersQuery, reloadAccounts } from "./queries";
import { queryClient } from "./session";
import { secondaryButton } from "./ui";

/** Whose images are loaded without asking, and which mail servers say who a sender really is. */
export default function ImageSettings({ accounts }: { accounts: Account[] }) {
  const senders = useQuery(imageSendersQuery).data ?? [];
  const remove = useMutation({
    mutationFn: (address: string) => api.deleteImageSender({ address }),
    onSettled: () => queryClient.invalidateQueries({ queryKey: imageSendersQuery.queryKey }),
  });
  if (accounts.length === 0) {
    return null;
  }
  return (
    <section className="space-y-3 pt-6">
      <h2 className="text-base font-semibold">{t.imageSettings.title}</h2>
      <p className="text-sm text-zinc-500">{t.imageSettings.about}</p>
      <ul className="space-y-2">
        {accounts.map((a) => (
          <AuthServer key={a.id} account={a} />
        ))}
      </ul>
      {senders.length > 0 && (
        <>
          <h3 className="text-sm font-medium">{t.imageSettings.senders}</h3>
          <ul className="max-h-60 divide-y divide-zinc-200 overflow-y-auto rounded-md border border-zinc-200 text-sm dark:divide-zinc-800 dark:border-zinc-800">
            {senders.map((address) => (
              <li key={address} className="flex items-center gap-2 px-3 py-1.5">
                <span className="min-w-0 flex-1 break-words">{address}</span>
                <button
                  type="button"
                  aria-label={t.compose.remove({ name: address })}
                  disabled={remove.isPending}
                  onClick={() => remove.mutate(address)}
                  className="px-1 text-zinc-500 underline"
                >
                  {t.senders.remove}
                </button>
              </li>
            ))}
          </ul>
        </>
      )}
      {remove.isError && <Failure>{t.thatFailed({ reason: remove.error.message })}</Failure>}
    </section>
  );
}

const serverName = (server: string) => (server === "-" ? t.imageSettings.unnamed : server);

/** Finds the name of an account's mail server. Only the user can say that it is right. */
function AuthServer({ account }: { account: Account }) {
  const [asked, setAsked] = useState(false);
  const find = useQuery({ queryKey: ["authServer", account.id], queryFn: () => api.getAuthServer(account.id), enabled: asked, gcTime: 0, retry: false });
  const set = useMutation({
    mutationFn: (server: string) => api.setAuthServer(account.id, { server }),
    onSuccess: () => setAsked(false),
    onSettled: () => reloadAccounts(),
  });
  const found = find.data;
  return (
    <li className="space-y-2 rounded-md border border-zinc-200 p-3 text-sm dark:border-zinc-800">
      <div className="flex flex-wrap items-center gap-x-3 gap-y-2">
        <span className="min-w-0 flex-1 max-md:basis-full">
          <span className="font-medium">{account.displayName}</span>
          <span className="block break-words text-zinc-500">
            {account.authServer ? t.imageSettings.trusted({ server: serverName(account.authServer) }) : t.imageSettings.notTrusted}
          </span>
        </span>
        {account.authServer ? (
          <button type="button" disabled={set.isPending} onClick={() => set.mutate("")} className={secondaryButton}>
            {t.imageSettings.stop}
          </button>
        ) : (
          !asked && (
            <button type="button" onClick={() => setAsked(true)} className={secondaryButton}>
              {t.imageSettings.check}
            </button>
          )
        )}
      </div>
      {asked && find.isFetching && <p className="text-zinc-500">{t.imageSettings.checking}</p>}
      {asked && find.isError && <Failure>{t.thatFailed({ reason: find.error.message })}</Failure>}
      {asked && found && !find.isFetching && (
        <div className="space-y-2">
          {found.server ? (
            <>
              <p className="break-words">{t.imageSettings.found({ server: serverName(found.server), named: found.named, all: found.messages })}</p>
              <div className="flex flex-wrap gap-2">
                <button type="button" disabled={set.isPending} onClick={() => set.mutate(found.server)} className={secondaryButton}>
                  {t.imageSettings.confirm}
                </button>
                <button type="button" onClick={() => setAsked(false)} className={secondaryButton}>
                  {t.cancel}
                </button>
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
