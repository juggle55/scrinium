import { useQuery } from "@tanstack/react-query";
import { showDialog } from "../actions";
import { api, type TaskList } from "../api";
import { useFold } from "../closedLists";
import { useNow } from "../calendar/shown";
import { currentZone } from "../calendar/zone.ts";
import { t } from "../i18n";
import { Lock } from "../parts";
import { reloadShares, taskListsQuery, updateNow } from "../queries";
import { navigate, usePageState, usePath } from "../router";
import { besideForm } from "../place.ts";
import { byOwner } from "../shared.ts";
import { filled } from "../themes/data.ts";
import { Button } from "../ui/Button";
import { errorText } from "../ui/classes";
import { FolderRow } from "../ui/FolderRow";
import { Icon } from "../ui/Icon";
import { IconButton } from "../ui/IconButton";
import { Menu } from "../ui/Menu";
import { readTasks, viewPath, waitingToday, type TaskView } from "./tasks.ts";
import { openNew, useOpenTasks, type PageState } from "./useTasks.ts";

/** Above the lists, where the mail has "New message". */
export function NewTaskButton({ className }: { className?: string }) {
  const { view } = readTasks(besideForm(usePath()));
  const { form } = usePageState<PageState>() ?? {};
  const { lists } = useOpenTasks();
  return lists.some((l) => !l.readOnly) ? (
    <Button kind="main" icon="add" aria-keyshortcuts="c" disabled={!!form} onClick={() => openNew(view === "done" ? "today" : view)} className={`text-15 ${className}`}>
      {t.tasks.create}
    </Button>
  ) : null;
}

const views = [
  ["today", "calendar"],
  ["soon", "outbox"],
  ["all", "tasks"],
  ["done", "check"],
] as const;

/** By when tasks are due, and below that the lists. */
export function TaskColumn() {
  const { view } = readTasks(besideForm(usePath()));
  const { tasks } = useOpenTasks();
  const { data } = useQuery(taskListsQuery);
  const fold = useFold("tasks");
  const now = useNow();
  const waiting = waitingToday(tasks, now, currentZone());
  const own = data?.lists.filter((l) => !l.owner) ?? [];
  const lists = (title: string, items: TaskList[], owner?: string, note?: string) => {
    const { open, onToggle } = fold(owner);
    return (
      <section key={title} aria-label={title} className="pt-2">
        <div className="flex items-center justify-between">
          <h2 className="min-w-0 flex-1 text-13 font-semibold text-muted">
            <button type="button" aria-expanded={open} onClick={onToggle} className="flex min-h-11 w-full items-center gap-2 rounded-row px-2.5 text-left hover:bg-selected/50 max-md:min-h-12">
              <span className="min-w-0 flex-1 truncate" title={title}>
                {title}
              </span>
              <Icon name={open ? "chevronDown" : "chevronRight"} size={16} />
            </button>
          </h2>
          {!owner && data?.status && <IconButton icon="add" iconSize={18} label={t.taskList.create} tone="plain" onClick={() => showDialog({ kind: "taskList" })} />}
        </div>
        {note && <p className={`px-2.5 pb-1 text-12 ${errorText}`}>{note}</p>}
        {(open ? items : []).map((l) => (
          <ListRow key={l.id} list={l} current={view === l.id} />
        ))}
      </section>
    );
  };
  return (
    <>
      {views.map(([name, icon]) => (
        <FolderRow
          key={name}
          name={t.tasks.views[name]}
          icon={icon}
          tone="tasks"
          current={view === name}
          count={name === "today" ? waiting : 0}
          countLabel={t.tasks.waiting({ n: waiting })}
          onSelect={() => navigate(viewPath(name))}
        />
      ))}
      {(own.length > 0 || data?.status) && lists(t.taskList.lists, own)}
      {byOwner(data?.lists ?? []).map(({ owner, items }) => lists(t.received.fromOwner({ owner: owner.name }), items, owner.name, owner.stopped ? t.received.states.stoppedDav({ owner: owner.name }) : undefined))}
    </>
  );
}

function ListRow({ list: l, current }: { list: TaskList; current: boolean }) {
  const hide = () =>
    void updateNow(
      taskListsQuery.queryKey,
      (old) => ({ ...old, lists: old.lists.map((x) => (x.id === l.id ? { ...x, hidden: !l.hidden } : x)) }),
      () => (l.owner ? api.changeReceived(l.owner.shareId, { hidden: !l.hidden }).finally(reloadShares) : api.updateCalendar(l.id, { hidden: !l.hidden })),
    );
  return (
    <FolderRow
      name={l.name}
      color={filled(l.color).backgroundColor}
      current={current}
      count={l.open}
      countKind="quiet"
      countLabel={t.tasks.count({ n: l.open })}
      onSelect={() => navigate(viewPath(l.id satisfies TaskView))}
      menu={
        <Menu
          label={t.taskList.more({ name: l.name })}
          items={[
            ...(l.owner ? [] : [{ label: t.taskList.change, icon: "drafts" as const, onSelect: () => showDialog({ kind: "taskList", list: l }) }]),
            { label: l.hidden ? t.taskList.show : t.taskList.hide, icon: "tasks" as const, onSelect: hide },
          ]}
        >
          {(trigger) => <IconButton icon="more" iconSize={18} tone="plain" label={t.taskList.more({ name: l.name })} {...trigger} />}
        </Menu>
      }
    >
      {l.readOnly && <Lock label={t.davLogin.readOnly} />}
      {l.hidden && <span className="shrink-0 text-12 font-normal text-muted">{t.taskList.hidden}</span>}
    </FolderRow>
  );
}
