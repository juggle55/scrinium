import { useState } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { api, type NotifyDetail } from "../api";
import { t } from "../i18n";
import { notificationState, turnOn } from "../notifications";
import { Failure, Marked } from "../parts";
import { mailAccountsQuery, notificationsQuery, reloadLogins, updateNow } from "../queries";
import { navigate } from "../router";
import { Button } from "../ui/Button";
import { warningBox } from "../ui/classes";
import { Check, Field, Select } from "../ui/Field";
import { areaPath } from "./areas.ts";
import { Section } from "./Section";
import { usePreferences } from "./usePreferences";

/** Whether this device shows new mail, and for all devices, which and how much. */
export default function NotificationArea() {
  const settings = useQuery(notificationsQuery).data;
  const accounts = useQuery(mailAccountsQuery).data ?? [];
  const { preferences, save, failure } = usePreferences();
  const [tested, setTested] = useState(false);
  const change = useMutation({
    mutationFn: (action: () => Promise<unknown>) => action(),
    onMutate: () => setTested(false),
    onSettled: reloadLogins,
  });
  const listen = useMutation({
    mutationFn: ({ id, notify }: { id: number; notify: boolean }) =>
      updateNow(
        notificationsQuery.queryKey,
        (old) => ({ ...old, silent: notify ? old.silent.filter((a) => a !== id) : [...old.silent, id] }),
        () => api.setAccountNotify(id, { notify }),
      ),
  });
  if (!settings || !preferences) {
    return null;
  }
  if (!settings.publicKey) {
    return (
      <p className={warningBox}>
        <Marked text={t.notifications.noKey} />
      </p>
    );
  }
  const state = notificationState(settings);
  const current = settings.devices.find((d) => d.current);
  const run = (action: () => Promise<unknown>) => change.mutate(action);

  return (
    <>
      <Section title={t.notifications.thisDevice} about={t.notifications.about}>
        {state !== "off" && <p>{t.notifications.states[state]}</p>}
        {state === "install" && <Button onClick={() => navigate(areaPath("app"))}>{t.notifications.howToInstall}</Button>}
        {state === "off" && (
          <Button kind="main" icon="bell" disabled={change.isPending} onClick={() => run(() => turnOn(settings.publicKey))}>
            {t.notifications.turnOn}
          </Button>
        )}
        {state === "on" && current && (
          <div className="flex flex-wrap gap-2">
            <Button disabled={change.isPending} onClick={() => run(() => api.testDevice().then(() => setTested(true)))}>
              {t.notifications.test}
            </Button>
            <Button disabled={change.isPending} onClick={() => run(() => api.removeDevice(current.id))}>
              {t.notifications.turnOff}
            </Button>
          </div>
        )}
        {tested && (
          <p role="status" className="text-success">
            ✓ {t.notifications.testSent}
          </p>
        )}
        {change.isError && <Failure>{t.thatFailed({ reason: change.error.message })}</Failure>}
      </Section>

      {settings.devices.length > 0 && (
        <Section title={t.notifications.allDevices}>
          {failure && <Failure>{failure}</Failure>}
          {accounts.length > 0 && (
            <fieldset className="min-w-0">
              <legend className="font-medium">{t.notifications.accounts}</legend>
              {accounts.map((a) => (
                <Check key={a.id} checked={!settings.silent.includes(a.id)} onChange={(e) => listen.mutate({ id: a.id, notify: e.target.checked })}>
                  <span className="min-w-0 break-words">
                    {a.name}
                    {!a.enabled && <span className="text-muted"> ({t.notifications.paused})</span>}
                  </span>
                </Check>
              ))}
              {listen.isError && <Failure>{t.notSaved({ reason: listen.error.message })}</Failure>}
            </fieldset>
          )}
          <Field label={t.notifications.detail} note={t.notifications.detailNote}>
            <Select className="max-w-80" value={preferences.notifyDetail} onChange={(e) => save({ notifyDetail: e.target.value as NotifyDetail })}>
              {(Object.keys(t.notifications.details) as NotifyDetail[]).map((d) => (
                <option key={d} value={d}>
                  {t.notifications.details[d]}
                </option>
              ))}
            </Select>
          </Field>
          <Check checked={preferences.reminders} note={t.notifications.remindersNote} onChange={(e) => save({ reminders: e.target.checked })}>
            {t.notifications.reminders}
          </Check>
          <Check checked={preferences.unreadBadge} note={t.notifications.badgeNote} onChange={(e) => save({ unreadBadge: e.target.checked })}>
            {t.notifications.badge}
          </Check>
          <p className="text-13 text-muted">{t.notifications.note}</p>
        </Section>
      )}
    </>
  );
}
