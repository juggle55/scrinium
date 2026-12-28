import { useMutation, useQuery } from "@tanstack/react-query";
import { showDialog } from "../actions";
import { api, type BirthdayReminder, type BirthdaySettings } from "../api";
import { SubscriptionState } from "../calendar/SubscriptionDialog";
import { t } from "../i18n";
import { Failure } from "../parts";
import { calendarsQuery, reloadCalendar, updateNow } from "../queries";
import { filled } from "../themes/data.ts";
import { Button } from "../ui/Button";
import { Dot } from "../ui/Dot";
import { Check, Field, Select } from "../ui/Field";
import { IconButton } from "../ui/IconButton";
import { Section } from "./Section";

const reminders: BirthdayReminder[] = ["", "day", "dayBefore"];

/** What needs no calendar server: the birthdays of the contacts, and calendars from an address. */
export default function OtherCalendars() {
  const { data, error } = useQuery(calendarsQuery);
  const change = useMutation({
    mutationFn: (now: Partial<BirthdaySettings>) =>
      updateNow(calendarsQuery.queryKey, (old) => ({ ...old, birthdays: { ...old.birthdays, ...now } }), () => api.updateBirthdays(now)),
    onSettled: reloadCalendar,
  });
  if (error) {
    return <Failure>{t.collections.calendarsFailed({ reason: error.message })}</Failure>;
  }
  if (!data) {
    return null;
  }
  const { birthdays } = data;
  const subscribed = data.calendars.filter((c) => c.subscription);
  return (
    <>
      <Section title={t.birthdays.title}>
        <Check checked={birthdays.shown} note={t.birthdays.note} onChange={(e) => change.mutate({ shown: e.target.checked })}>
          {t.birthdays.show}
        </Check>
        {birthdays.shown && (
          <Field label={t.birthdays.remind} className="max-w-80">
            <Select value={birthdays.remind} onChange={(e) => change.mutate({ remind: e.target.value as BirthdayReminder })}>
              {reminders.map((r) => (
                <option key={r} value={r}>
                  {t.birthdays.reminders[r || "none"]}
                </option>
              ))}
            </Select>
          </Field>
        )}
        {change.isError && <Failure>{t.notSaved({ reason: change.error.message })}</Failure>}
      </Section>
      <Section title={t.subscription.title} about={t.subscription.about}>
        {subscribed.length > 0 && (
          <ul className="space-y-1">
            {subscribed.map((c) => (
              <li key={c.id} className="flex items-start gap-2.5">
                <Dot color={filled(c.color).backgroundColor} size={10} className="mt-1.5" />
                <div className="min-w-0 flex-1">
                  <p className="text-14 break-words">{c.name}</p>
                  <SubscriptionState calendar={c} />
                </div>
                <IconButton icon="drafts" iconSize={18} tone="plain" label={t.calendar.changeOne({ name: c.name })} onClick={() => showDialog({ kind: "subscription", calendar: c })} />
              </li>
            ))}
          </ul>
        )}
        <Button icon="add" onClick={() => showDialog({ kind: "subscription" })}>
          {t.subscription.create}
        </Button>
      </Section>
    </>
  );
}
