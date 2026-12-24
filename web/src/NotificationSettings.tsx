import { useState } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { api, type Account, type NotifyDetail } from "./api";
import { fullDateTime } from "./format";
import { t } from "./i18n";
import { notificationState, turnOn } from "./notifications";
import { Failure } from "./parts";
import { notificationsQuery, preferencesQuery } from "./queries";
import { queryClient } from "./session";
import { field, primaryButton, secondaryButton } from "./ui";

const reload = () => queryClient.invalidateQueries({ queryKey: notificationsQuery.queryKey });

/** Whether this device shows new mail, and for all devices, which and how much. */
export default function NotificationSettings({ accounts }: { accounts: Account[] }) {
  const settings = useQuery(notificationsQuery).data;
  const preferences = useQuery(preferencesQuery).data;
  const [tested, setTested] = useState(false);
  const change = useMutation({
    mutationFn: (action: () => Promise<unknown>) => action(),
    onMutate: () => setTested(false),
    onSettled: reload,
  });
  if (!settings?.publicKey || !preferences) {
    return null; // without a secret key, a warning is at the top of the page
  }
  const state = notificationState(settings);
  const current = settings.devices.find((d) => d.current);
  const run = (action: () => Promise<unknown>) => change.mutate(action);

  return (
    <section className="space-y-3 pt-6">
      <h2 className="text-base font-semibold">{t.notifications.title}</h2>
      <p className="text-sm text-zinc-500">{t.notifications.about}</p>
      {state !== "off" && <p className="text-sm">{t.notifications.states[state]}</p>}
      {state === "off" && (
        <button type="button" disabled={change.isPending} onClick={() => run(() => turnOn(settings.publicKey))} className={primaryButton}>
          {t.notifications.turnOn}
        </button>
      )}
      {state === "on" && current && (
        <div className="flex flex-wrap gap-2">
          <button
            type="button"
            disabled={change.isPending}
            onClick={() => run(() => api.testNotification().then(() => setTested(true)))}
            className={secondaryButton}
          >
            {t.notifications.test}
          </button>
          <button type="button" disabled={change.isPending} onClick={() => run(() => api.removeDevice(current.id))} className={secondaryButton}>
            {t.notifications.turnOff}
          </button>
        </div>
      )}
      {tested && (
        <p role="status" className="text-sm text-green-700 dark:text-green-400">
          ✓ {t.notifications.testSent}
        </p>
      )}
      {change.isError && <Failure>{t.thatFailed({ reason: change.error.message })}</Failure>}

      {settings.devices.length > 0 && (
        <>
          {accounts.length > 0 && (
            <fieldset className="space-y-1 text-sm">
              <legend className="font-medium">{t.notifications.accounts}</legend>
              {accounts.map((a) => (
                <label key={a.id} className="flex items-center gap-2">
                  <input
                    type="checkbox"
                    checked={!settings.silent.includes(a.id)}
                    disabled={change.isPending}
                    onChange={(e) => {
                      const { checked } = e.target;
                      run(() => api.setAccountNotify(a.id, checked));
                    }}
                  />
                  <span className="min-w-0 break-words">
                    {a.displayName}
                    {!a.enabled && <span className="text-zinc-500"> ({t.notifications.paused})</span>}
                  </span>
                </label>
              ))}
            </fieldset>
          )}
          <label className="block text-sm font-medium">
            {t.notifications.detail}
            <select
              className={`${field} block max-w-80 font-normal`}
              value={preferences.notifyDetail}
              disabled={change.isPending}
              onChange={(e) => {
                const notifyDetail = e.target.value as NotifyDetail;
                run(async () => queryClient.setQueryData(preferencesQuery.queryKey, await api.updatePreferences({ notifyDetail })));
              }}
            >
              {(Object.keys(t.notifications.details) as NotifyDetail[]).map((d) => (
                <option key={d} value={d}>
                  {t.notifications.details[d]}
                </option>
              ))}
            </select>
          </label>
          <p className="text-sm text-zinc-500">{t.notifications.detailNote}</p>
          {(
            [
              ["reminders", t.notifications.reminders, t.notifications.remindersNote],
              ["unreadBadge", t.notifications.badge, t.notifications.badgeNote],
            ] as const
          ).map(([key, label, note]) => (
            <div key={key} className="text-sm">
              <label className="flex items-center gap-2">
                <input
                  type="checkbox"
                  checked={preferences[key]}
                  disabled={change.isPending}
                  onChange={(e) => {
                    const { checked } = e.target;
                    run(async () => queryClient.setQueryData(preferencesQuery.queryKey, await api.updatePreferences({ [key]: checked })));
                  }}
                />
                {label}
              </label>
              <p className="pl-5 text-zinc-500">{note}</p>
            </div>
          ))}
          <h3 className="text-sm font-medium">{t.notifications.devices}</h3>
          <ul className="divide-y divide-zinc-200 rounded-md border border-zinc-200 text-sm dark:divide-zinc-800 dark:border-zinc-800">
            {settings.devices.map((d) => {
              const name = d.name || t.notifications.unnamed;
              return (
                <li key={d.id} className="flex items-center gap-2 px-3 py-1.5">
                  <span className="min-w-0 flex-1 break-words">
                    {name}
                    <span className="text-zinc-500">
                      {d.current && ` · ${t.notifications.thisDevice}`} · {t.notifications.since({ date: fullDateTime(d.createdAt) })}
                    </span>
                  </span>
                  <button
                    type="button"
                    aria-label={t.notifications.removeDevice({ name })}
                    disabled={change.isPending}
                    onClick={() => run(() => api.removeDevice(d.id))}
                    className="px-1 text-zinc-500 underline"
                  >
                    {t.notifications.remove}
                  </button>
                </li>
              );
            })}
          </ul>
          <p className="text-sm text-zinc-500">{t.notifications.note}</p>
        </>
      )}
    </section>
  );
}
