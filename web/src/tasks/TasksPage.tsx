import { useMemo, useRef, useState, type FormEvent, type ReactNode } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { notify, showDialog } from "../actions";
import { api, type Task, type TaskList } from "../api";
import { today } from "../calendar/dates.ts";
import { formatDay } from "../calendar/format.ts";
import { useNow } from "../calendar/shown";
import { currentZone } from "../calendar/zone.ts";
import { say, t } from "../i18n";
import { ListHead } from "../ListHead";
import { insteadOfForm } from "../drafts";
import { layoutOf } from "../place.ts";
import { reloadTasks, taskListsQuery, tasksQuery } from "../queries";
import { navigate, usePageState } from "../router";
import { useScreen } from "../screen";
import { areaPath } from "../settings/areas.ts";
import { collectionLabel } from "../sharing";
import { useShortcuts } from "../shortcuts";
import { Button } from "../ui/Button";
import { errorBox, warningBox } from "../ui/classes";
import { Input, Select } from "../ui/Field";
import { FloatingButton } from "../ui/FloatingButton";
import { IconButton } from "../ui/IconButton";
import { tick, undoable, useMarked } from "./edit.ts";
import TaskForm, { lastList, rememberList } from "./TaskForm";
import { TaskRow } from "./TaskRow";
import { groupsOf, ofShownLists, taskPath, viewPath, type Group, type TaskView } from "./tasks.ts";
import { openNew, openTask, type PageState } from "./useTasks.ts";

type Props = { view: TaskView; /** The open task. */ id?: number; /** The form for a message, in the place of the task. */ writing?: ReactNode };

/** So many are drawn at first, and with each click on "more". */
const part = 200;

/** The tasks of one view, and the open one with this id. */
export default function TasksPage({ view, id, writing }: Props) {
  const screen = useScreen();
  const phone = screen === "phone";
  const { column, beside } = layoutOf(screen, "tasks");
  const now = useNow();
  const timeZone = currentZone();
  const listsQuery = useQuery(taskListsQuery);
  const { data: known, error: listsError } = listsQuery;
  const lists = known?.lists;
  const done = view === "done";
  const query = useQuery({ ...tasksQuery(timeZone, done), enabled: !!lists?.length });
  const { form, restore, back } = usePageState<PageState>() ?? {};
  const marked = useMarked();
  const [limit, setLimit] = useState({ view, n: part });
  const most = limit.view === view ? limit.n : part;

  const all = query.data;
  const groups = useMemo(() => {
    const list = all && lists ? (typeof view === "number" ? all : ofShownLists(all, lists)) : [];
    return groupsOf(view, list, now, timeZone);
  }, [all, lists, view, now, timeZone]);
  const rows = groups.flatMap((g) => g.rows.map((r) => r.task));
  const titles = useMemo(() => new Map(all?.map((x) => [x.id, x.title])), [all]);

  const open = id !== undefined || !!form || restore !== undefined || !!writing;
  // A new one is an entry of its own in the history, often with the same address.
  const close = () => (back || id === undefined ? window.history.back() : navigate(viewPath(view)));
  const show = (next: Task, replace = id !== undefined) => openTask(view, next.id, back ? { back } : null, replace);
  const step = (direction: 1 | -1) => {
    const list = rows.filter((x) => !x.busy);
    const at = list.findIndex((x) => x.id === id);
    const next = list[at < 0 ? 0 : at + direction];
    if (next) {
      if (writing) {
        navigate(taskPath(view, next.id), insteadOfForm());
      } else {
        show(next);
      }
    }
  };
  const chosen = typeof view === "number" ? lists?.find((l) => l.id === view) : undefined;
  const writable = lists?.filter((l) => !l.readOnly) ?? [];
  const create = writable.length > 0 && (!chosen || !chosen.readOnly) ? () => openNew(done ? "today" : view, { ...(chosen && { listId: chosen.id }), ...(view === "today" && { today: true }) }) : undefined;
  const current = rows.find((x) => x.id === id);
  useShortcuts({
    ...(!form && !writing && { j: () => step(1), k: () => step(-1) }),
    ...(create && !form && !writing && { c: create }),
    ...(current && !writing && !lists?.find((l) => l.id === current.listId)?.readOnly && { e: () => void tick(current) }),
    ...(id !== undefined && !form && !writing && { Escape: close }),
  });

  const status = known?.status;
  const title = typeof view === "number" ? (chosen ? collectionLabel(chosen) : t.tasks.title) : t.tasks.views[view];
  const error = query.error ?? listsError;
  const loading = !known || (lists!.length > 0 && !all);
  const count = loading ? (error ? "" : t.loading) : t.tasks.count({ n: rows.length });
  let left = most;
  const below = open && !beside;
  return (
    <>
      <main data-tasks aria-label={t.tasks.title} className={`relative min-h-0 min-w-0 flex-1 flex-col bg-surface-list ${below ? "hidden" : "flex"}`}>
        <ListHead
          title={title}
          detail={count}
          opens={t.taskList.lists}
          actions={!phone && !column && create && <IconButton icon="add" label={t.tasks.create} shortcut="c" disabled={!!form} onClick={create} />}
        />
        <p role="status" className="sr-only">
          {count}
        </p>
        {error && (
          <p role="alert" className={`${errorBox} mx-4.5 my-2 max-md:mx-3.5`}>
            {t.tasks.failed({ reason: error.message })}
          </p>
        )}
        {status?.lastError && (
          <p role="status" className={`${warningBox} mx-4.5 my-2 py-2 max-md:mx-3.5`}>
            {say(status.lastError)} {t.tasks.outdated}{" "}
            {status.state === "stopped" && (
              <button type="button" onClick={() => navigate(areaPath("calendar"))} className="underline">
                {t.openSettings}
              </button>
            )}
          </p>
        )}
        {known && lists!.length === 0 ? (
          <div className="space-y-4 p-6 text-center text-14">
            <p className="text-muted">{t.tasks.noList}</p>
            {status ? (
              <Button kind="main" onClick={() => showDialog({ kind: "taskList" })}>
                {t.tasks.createFirst}
              </Button>
            ) : (
              <Button kind="main" onClick={() => navigate(areaPath("calendar"))}>
                {t.openSettings}
              </Button>
            )}
          </div>
        ) : (
          <>
            {!done && create && <QuickAdd lists={chosen ? [chosen] : writable} due={view === "today" ? today(now, timeZone) : undefined} />}
            <div className={`min-h-0 flex-1 overflow-y-auto px-2 pb-4 max-md:px-1 ${phone && create ? "pb-22" : ""}`}>
              <div className="max-w-3xl">
                {!loading && lists && writable.length === 0 && <p className="px-3 py-3 text-14 text-muted">{t.tasks.noWritable}</p>}
                {!loading && rows.length === 0 && !error && <p className="p-6 text-center text-14 text-muted">{t.tasks.none[typeof view === "number" ? "list" : view]}</p>}
                {groups.map((g) => {
                  const shown = g.rows.slice(0, Math.max(0, left));
                  left -= g.rows.length;
                  return (
                    shown.length > 0 && (
                      <section key={g.day ?? g.kind} aria-label={headingOf(g) ?? title}>
                        {headingOf(g) && (
                          <h2 className={`sticky top-0 z-10 bg-surface-list px-3 pt-3 pb-1 text-13 font-semibold ${g.kind === "overdue" ? "text-danger" : "text-muted"}`}>{headingOf(g)}</h2>
                        )}
                        <ul>
                          {shown.map(({ task: x, below }) => (
                            <TaskRow
                              key={x.id}
                              task={x}
                              below={below}
                              parent={below ? undefined : titles.get(x.parentId)}
                              list={lists?.find((l) => l.id === x.listId)}
                              oneList={typeof view === "number"}
                              marked={marked.get(x.id)}
                              current={x.id === id}
                              now={now}
                              timeZone={timeZone}
                              onOpen={() => show(x)}
                              onTick={() => void tick(x)}
                            />
                          ))}
                        </ul>
                      </section>
                    )
                  );
                })}
                {rows.length > most && (
                  <div className="p-3 text-center">
                    <Button onClick={() => setLimit({ view, n: most + part })}>{t.tasks.showMore({ n: String(Math.min(part, rows.length - most)) })}</Button>
                  </div>
                )}
              </div>
            </div>
          </>
        )}
        {phone && create && !open && (
          <FloatingButton icon="add" data-floating aria-keyshortcuts="c" onClick={create}>
            {t.tasks.create}
          </FloatingButton>
        )}
      </main>
      {writing ||
        ((form || restore !== undefined || id !== undefined) && lists && (
          <TaskForm
            key={`${id ?? "new"} ${JSON.stringify(form)} ${restore}`}
            id={id}
            form={form}
            restore={restore}
            lists={lists}
            open={all && !done ? all : undefined}
            onDone={close}
            onRestore={(restore) => navigate(id === undefined ? viewPath(view) : taskPath(view, id), { state: { form, restore, ...(back && { back }) } satisfies PageState })}
          />
        ))}
    </>
  );
}

function headingOf({ kind, day }: Group): string | undefined {
  if (day) {
    return formatDay(day, { weekday: "long", day: "numeric", month: "long" });
  }
  return kind === "all" || kind === "day" ? undefined : t.tasks.groups[kind];
}

/** One line, and Enter. Everything else can be said later. */
function QuickAdd({ lists, due }: { lists: TaskList[]; /** In "Today", a new one is due today. */ due?: string }) {
  const [title, setTitle] = useState("");
  const [listId, setListId] = useState(0);
  const input = useRef<HTMLInputElement>(null);
  const list = lists.find((l) => l.id === (listId || lastList())) ?? lists.find((l) => !l.hidden && !l.owner) ?? lists[0];
  const add = useMutation({
    scope: { id: "newTasks" }, // one after the other: nobody waits before typing the next one
    mutationFn: ({ title, listId }: { title: string; listId: number }) => api.createTask({ listId, title, ...(due && { due: { at: due, allDay: true, timeZone: "" } }) }, { timeZone: currentZone() }),
    onSuccess: ({ undo, warning, task }) => {
      rememberList(task.listId);
      void reloadTasks();
      if (warning) {
        notify(say(warning), true, undoable(undo));
      }
    },
    onError: (err, { title }) => {
      // Nothing that was typed is lost, also if the next one is there already.
      setTitle((now) => now || title);
      notify(t.tasks.notAdded({ title, reason: err.message }), true);
    },
  });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (title.trim()) {
      add.mutate({ title: title.trim(), listId: list.id });
      setTitle("");
      input.current?.focus();
    }
  };
  return (
    <form onSubmit={submit} className="flex w-full max-w-3xl shrink-0 flex-wrap gap-2 px-4.5 py-2.5 max-md:px-3.5">
      <Input ref={input} aria-label={t.tasks.add} placeholder={t.tasks.add} maxLength={250} autoComplete="off" enterKeyHint="done" value={title} onChange={(e) => setTitle(e.target.value)} className="!w-auto min-w-36 flex-1" />
      {lists.length > 1 && (
        <Select aria-label={t.tasks.addInto} value={list.id} onChange={(e) => setListId(Number(e.target.value))} className="!w-40 max-md:!w-30">
          {lists.map((l) => (
            <option key={l.id} value={l.id}>
              {collectionLabel(l)}
            </option>
          ))}
        </Select>
      )}
      <Button type="submit" icon="add" aria-label={t.tasks.adding} disabled={!title.trim()} className="shrink-0 max-md:!px-3.5">
        <span className="max-md:hidden">{t.tasks.adding}</span>
      </Button>
    </form>
  );
}
