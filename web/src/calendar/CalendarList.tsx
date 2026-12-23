import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { showDialog } from "../actions";
import { api } from "../api";
import { t } from "../i18n";
import { Icon } from "../parts";
import { calendarsQuery } from "../queries";
import { errorText } from "../ui";
import { colors } from "./words.ts";

type Data = Awaited<ReturnType<typeof api.calendars>>;

const iconButton = "shrink-0 rounded-md p-1.5 text-zinc-500 hover:bg-zinc-200 hover:text-zinc-900 dark:hover:bg-zinc-700 dark:hover:text-zinc-100";

/** The calendars in the sidebar, to hide, show and change them. */
export default function CalendarList() {
  const queryClient = useQueryClient();
  const { data } = useQuery(calendarsQuery);
  const hide = useMutation({
    mutationFn: ({ id, hidden }: { id: number; hidden: boolean }) => api.updateCalendar(id, { hidden }),
    onMutate: async ({ id, hidden }) => {
      await queryClient.cancelQueries({ queryKey: calendarsQuery.queryKey });
      queryClient.setQueryData<Data>(
        calendarsQuery.queryKey,
        (old) => old && { ...old, calendars: old.calendars.map((c) => (c.id === id ? { ...c, hidden } : c)) },
      );
    },
    onSettled: () => queryClient.invalidateQueries({ queryKey: calendarsQuery.queryKey }),
  });
  if (!data?.status) {
    return null; // no login
  }
  return (
    <section aria-label={t.calendar.calendars} className="pt-4">
      <div className="flex items-center justify-between pr-1 pl-3">
        <h2 className="text-xs font-medium text-zinc-500">{t.calendar.calendars}</h2>
        <button
          type="button"
          aria-label={t.calendar.create}
          title={t.calendar.create}
          onClick={() => showDialog({ kind: "calendar" })}
          className={iconButton}
        >
          <Icon path="M12 5v14M5 12h14" className="h-4 w-4" />
        </button>
      </div>
      {data.calendars.map((c) => (
        <div key={c.id} className="flex items-center rounded-md pr-1 text-sm hover:bg-zinc-200/60 dark:hover:bg-zinc-800">
          <label className="flex min-w-0 flex-1 cursor-pointer items-center gap-2 py-1 pl-3">
            <input
              type="checkbox"
              checked={!c.hidden}
              onChange={(e) => hide.mutate({ id: c.id, hidden: !e.target.checked })}
            />
            <span
              className="h-2.5 w-2.5 shrink-0 rounded-full"
              style={{ backgroundColor: colors(c.color).backgroundColor }}
            />
            <span className={`min-w-0 truncate ${c.hidden ? "text-zinc-500" : ""}`} title={c.name}>
              {c.name}
            </span>
          </label>
          {!c.readOnly && (
            <button
              type="button"
              aria-label={t.calendar.changeOne(c.name)}
              title={t.calendar.change}
              onClick={() => showDialog({ kind: "calendar", calendar: c })}
              className={iconButton}
            >
              <Icon path="M4 20h4L19 9l-4-4L4 16v4z" className="h-3.5 w-3.5" />
            </button>
          )}
        </div>
      ))}
      {hide.isError && (
        <p role="alert" className={`px-3 py-1 text-xs ${errorText}`}>
          {t.calendar.notSaved(hide.error.message)}
        </p>
      )}
    </section>
  );
}
