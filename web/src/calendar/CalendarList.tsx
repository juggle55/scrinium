import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "../api";
import { t } from "../i18n";
import { calendarsQuery } from "../queries";
import { errorText } from "../ui";
import { colors } from "./words.ts";

type Data = Awaited<ReturnType<typeof api.calendars>>;

/** The calendars in the sidebar, to hide and show them. */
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
  if (!data?.calendars.length) {
    return null;
  }
  return (
    <section aria-label={t.calendar.calendars} className="pt-4">
      <h2 className="px-3 pb-1 text-xs font-medium text-zinc-500">{t.calendar.calendars}</h2>
      {data.calendars.map((c) => (
        <label
          key={c.id}
          className="flex cursor-pointer items-center gap-2 rounded-md px-3 py-1 text-sm hover:bg-zinc-200/60 dark:hover:bg-zinc-800"
        >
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
      ))}
      {hide.isError && (
        <p role="alert" className={`px-3 py-1 text-xs ${errorText}`}>
          {t.calendar.notSaved(hide.error.message)}
        </p>
      )}
    </section>
  );
}
