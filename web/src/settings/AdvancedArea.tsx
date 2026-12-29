import { useMutation, useQuery } from "@tanstack/react-query";
import { buttonOf } from "../accounts.ts";
import { api, type Account, type AccountPace } from "../api";
import { t } from "../i18n";
import { Failure } from "../parts";
import { accountsQuery, statusQuery, updateNow } from "../queries";
import { Avatar } from "../ui/Avatar";
import { Field, Select } from "../ui/Field";
import { allowedPaces, feedPaces, inForce } from "./pace.ts";
import { card, Section } from "./Section";
import { usePreferences } from "./usePreferences";

/** How often Scrinium looks for changes, and for which accounts that is different. */
export default function AdvancedArea() {
  const { preferences, save, failure } = usePreferences();
  const limit = useQuery(statusQuery).data?.minSyncMinutes;
  const accounts = useQuery(accountsQuery).data ?? [];
  if (!preferences || limit === undefined) {
    return null;
  }
  return (
    <>
      {failure && <Failure>{failure}</Failure>}
      <Section title={t.advanced.title} about={`${t.advanced.about}${limit > 1 ? ` ${t.advanced.limit({ every: t.advanced.limitEvery({ n: limit }) })}` : ""}`}>
        <Field label={t.advanced.folders} note={t.advanced.foldersNote}>
          <Pace value={preferences.syncFoldersMinutes} limit={limit} onChoose={(syncFoldersMinutes) => save({ syncFoldersMinutes })} />
        </Field>
        <Field label={t.advanced.dav} note={t.advanced.davNote}>
          <Pace value={preferences.syncDavMinutes} limit={limit} onChoose={(syncDavMinutes) => save({ syncDavMinutes })} />
        </Field>
        <Field label={t.advanced.feeds} note={t.advanced.feedsNote}>
          <Select className="max-w-80" value={preferences.syncFeedsMinutes} onChange={(e) => save({ syncFeedsMinutes: Number(e.target.value) })}>
            {feedPaces.map((n) => (
              <option key={n} value={n}>
                {n === 0 ? t.advanced.asInFile : t.advanced.every({ n })}
              </option>
            ))}
          </Select>
        </Field>
      </Section>
      {accounts.length > 0 && (
        <Section title={t.advanced.accounts} about={t.advanced.accountsAbout}>
          <ul className="space-y-3">
            {accounts.map((a) => (
              <OfAccount key={a.id} account={a} limit={limit} />
            ))}
          </ul>
        </Section>
      )}
    </>
  );
}

function Pace({ value, limit, first, onChoose }: { value: number; limit: number; /** What 0 is called. */ first?: string; onChoose: (minutes: number) => void }) {
  return (
    <Select className="max-w-80" value={inForce(value, limit)} onChange={(e) => onChoose(Number(e.target.value))}>
      {first && <option value={0}>{first}</option>}
      {allowedPaces(limit).map((n) => (
        <option key={n} value={n}>
          {t.advanced.every({ n })}
        </option>
      ))}
    </Select>
  );
}

function OfAccount({ account, limit }: { account: Account; limit: number }) {
  const { id, name, mail, dav, syncFoldersMinutes, syncDavMinutes } = account;
  const { mutate, error } = useMutation({
    mutationFn: (change: Partial<AccountPace>) =>
      updateNow(
        accountsQuery.queryKey,
        (old) => old.map((a) => (a.id === id ? { ...a, ...change } : a)),
        () => api.setPace(id, { syncFoldersMinutes, syncDavMinutes, ...change }),
      ),
  });
  return (
    <li className={card}>
      <fieldset className="min-w-0">
        <legend className="float-left mb-3 flex w-full items-center gap-2.5 text-15 font-semibold">
          <Avatar {...buttonOf(account)} size={24} />
          <span className="min-w-0 truncate">{name}</span>
        </legend>
        <div className="clear-both grid gap-4 md:grid-cols-2">
          {mail && (
            <Field label={t.advanced.folders}>
              <Pace value={syncFoldersMinutes} limit={limit} first={t.advanced.asForAll} onChoose={(minutes) => mutate({ syncFoldersMinutes: minutes })} />
            </Field>
          )}
          {dav && (
            <Field label={t.advanced.dav}>
              <Pace value={syncDavMinutes} limit={limit} first={t.advanced.asForAll} onChoose={(minutes) => mutate({ syncDavMinutes: minutes })} />
            </Field>
          )}
        </div>
      </fieldset>
      {error && <Failure>{t.notSaved({ reason: error.message })}</Failure>}
    </li>
  );
}
