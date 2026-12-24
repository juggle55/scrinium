import { useState } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { api, type Account, type NotifyDetail } from "./api";
import { t } from "./i18n";
import { notificationState, turnOn } from "./notifications";
import { Failure } from "./parts";
import { notificationsQuery, preferencesQuery, reloadLogins } from "./queries";
import { queryClient } from "./session";
import { field, primaryButton, secondaryButton } from "./ui";

/** Whether this device shows new mail, and for all devices, which and how much. */
export default function NotificationSettings({ accounts }: { accounts: Account[] }) {
  const settings = useQuery(notificationsQuery).data;
  const preferences = useQuery(preferencesQuery).data;
  const [tested, setTested] = useState(false);
  const change = useMutation({
    mutationFn: (action: () => Promise<unknown>) => action(),
    onMutate: () => setTested(false),
    onSettled: reloadLogins,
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
            onClick={() => run(() => api.testDevice().then(() => setTested(true)))}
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
                      run(() => api.setAccountNotify(a.id, { notify: checked }));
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
          <p className="text-sm text-zinc-500">{t.notifications.note}</p>
        </>
      )}
    </section>
  );
}
