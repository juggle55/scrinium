import { useMutation, useQuery } from "@tanstack/react-query";
import { AccountSections } from "../AccountSections";
import { showDialog } from "../actions";
import { api, type Calendar } from "../api";
import { useFold } from "../closedLists";
import { fullDateTime } from "../format";
import { t } from "../i18n";
import { Lock } from "../parts";
import { calendarsQuery, reloadShares, updateNow } from "../queries";
import { navigate } from "../router";
import { areaPath } from "../settings/areas.ts";
import { AccountRow } from "../ui/AccountRow";
import { errorText } from "../ui/classes";
import { ColorCheck } from "../ui/ColorCheck";
import { ColumnPart } from "../ui/ColumnPart";
import { IconButton } from "../ui/IconButton";
import { useCanCreate } from "../useShares";

/** Shows a calendar or hides it, at once and in the server. */
function hide({ id, birthdays, owner }: Calendar, hidden: boolean): Promise<unknown> {
  const save = () =>
    owner ? api.changeReceived(owner.shareId, { hidden }).finally(reloadShares) : birthdays ? api.updateBirthdays({ hidden }) : api.updateCalendar(id, { hidden });
  return updateNow(calendarsQuery.queryKey, (old) => ({ ...old, calendars: old.calendars.map((c) => (c.id === id ? { ...c, hidden } : c)) }), save);
}

function change(calendar: Calendar) {
  if (calendar.birthdays) {
    navigate(areaPath("calendar"));
  } else {
    showDialog({ kind: calendar.subscription ? "subscription" : "calendar", calendar });
  }
}

/** The calendars, below the small month: by account, then those that need none, then what others share. */
export default function CalendarList() {
  const { data } = useQuery(calendarsQuery);
  const canCreate = useCanCreate();
  const fold = useFold("calendar")();
  const save = useMutation({ mutationFn: ({ calendar, hidden }: { calendar: Calendar; hidden: boolean }) => hide(calendar, hidden) });
  if (!data) {
    return null;
  }
  const row = (c: Calendar) => <CalendarRow key={c.id} calendar={c} onHide={(hidden) => save.mutate({ calendar: c, hidden })} />;
  const others = data.calendars.filter((c) => c.accountId === null && !c.owner);
  return (
    <>
      <AccountSections
        kind="calendar"
        items={data.calendars}
        statuses={data.statuses}
        row={row}
        create={{ label: t.calendar.create, run: (accountId) => showDialog({ kind: "calendar", accountId }) }}
      >
        {/* Without an account, this is all that someone can add. With one, the dialog for a new calendar leads there, too. */}
        {(others.length > 0 || !canCreate) && (
          <ColumnPart title={t.calendar.others} quiet>
            <AccountRow
              name={t.calendar.others}
              title={t.calendar.others}
              icon="calendar"
              {...fold}
              action={<IconButton icon="add" iconSize={18} tone="plain" label={t.subscription.create} onClick={() => showDialog({ kind: "subscription" })} />}
            />
            {fold.open && others.map(row)}
          </ColumnPart>
        )}
      </AccountSections>
      {save.isError && (
        <p role="alert" className={`px-2.5 py-1 text-12 ${errorText}`}>
          {t.notSaved({ reason: save.error.message })}
        </p>
      )}
    </>
  );
}

function CalendarRow({ calendar: c, onHide }: { calendar: Calendar; onHide: (hidden: boolean) => void }) {
  return (
    <div>
      <div className="flex items-center rounded-row pl-15 hover:bg-selected/50 max-md:pl-15.5">
        <ColorCheck color={c.color} checked={!c.hidden} onChange={(shown) => onHide(!shown)} className="flex-1">
          <span className="min-w-0 truncate" title={c.name}>
            {c.name}
          </span>
        </ColorCheck>
        {c.readOnly && <Lock label={t.collections.readOnly} />}
        {c.owner ? c.readOnly && <span className="w-3" /> : <IconButton icon="drafts" iconSize={16} label={t.calendar.changeOne({ name: c.name })} tone="plain" onClick={() => change(c)} />}
      </div>
      {c.subscription?.lastError && <p className={`pr-2.5 pb-1 pl-22 text-12 ${errorText}`}>{t.subscription.outdated({ time: fullDateTime(c.subscription.lastSuccess) })}</p>}
    </div>
  );
}
