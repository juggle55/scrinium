import { showDialog } from "../actions";
import { api, type Calendar } from "../api";
import CollectionDialog from "../CollectionDialog";
import { useLocked } from "../davStatus";
import { t } from "../i18n";
import { reloadCalendar } from "../queries";
import { filled, palette } from "../themes/data.ts";
import { useForNew } from "../useShares";

/** Creates a calendar, or changes and deletes one. */
export default function CalendarDialog({ calendar, accountId }: { calendar?: Calendar; accountId?: number }) {
  const before = { name: calendar?.name ?? "", color: calendar ? filled(calendar.color).backgroundColor : palette[0], readOnly: !!calendar?.readOnly };
  const accounts = useForNew(accountId);
  const locked = useLocked(calendar?.accountId);
  return (
    <CollectionDialog
      texts={t.calendar}
      before={before}
      serverReadOnly={calendar?.serverReadOnly}
      locked={locked}
      accounts={calendar ? undefined : accounts}
      readOnlyEnds={calendar?.invitations ? t.calendar.invitationsEnd : undefined}
      onSave={({ name, color = before.color }, changed, accountId) =>
        calendar
          ? api.updateCalendar(calendar.id, changed)
          : api.createCalendar({ accountId, name, color })
      }
      onRemove={calendar && ((name) => api.deleteCalendar(calendar.id, { name }))}
      share={calendar && { kind: "calendar", id: calendar.id, name: calendar.name }}
      exportUrl={calendar && api.exportCalendarUrl(calendar.id)}
      onChanged={reloadCalendar}
      instead={calendar ? undefined : { label: t.subscription.instead, run: () => showDialog({ kind: "subscription" }) }}
    />
  );
}
