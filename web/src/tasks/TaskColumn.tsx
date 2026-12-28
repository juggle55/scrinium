import { useQuery } from "@tanstack/react-query";
import { AccountSections, inAccount } from "../AccountSections";
import { showDialog } from "../actions";
import { api, type TaskList } from "../api";
import { useNow } from "../calendar/shown";
import { currentZone } from "../calendar/zone.ts";
import { t } from "../i18n";
import { Lock } from "../parts";
import { reloadShares, taskListsQuery, updateNow } from "../queries";
import { navigate, usePageState, usePath } from "../router";
import { besideForm } from "../place.ts";
import { filled } from "../themes/data.ts";
import { CreateButton } from "../ui/CreateButton";
import { FolderRow } from "../ui/FolderRow";
import { IconButton } from "../ui/IconButton";
import { Menu } from "../ui/Menu";
import { readTasks, viewPath, waitingToday, type TaskView } from "./tasks.ts";
import { openNew, useOpenTasks, type PageState } from "./useTasks.ts";

/** On top of the rail, where the mail has "New message". */
export function NewTaskButton() {
  const { view } = readTasks(besideForm(usePath()));
  const { form } = usePageState<PageState>() ?? {};
  const { lists } = useOpenTasks();
  return lists.some((l) => !l.readOnly) ? (
    <CreateButton icon="add" label={t.tasks.create} shortcut="c" tabIndex={-1} disabled={!!form} onClick={() => openNew(view === "done" ? "today" : view)} />
  ) : null;
}

const views = [
  ["today", "calendar"],
  ["soon", "outbox"],
  ["all", "tasks"],
  ["done", "check"],
] as const;

/** By when tasks are due, and below that the lists of each account and of others. */
export function TaskColumn() {
  const { view } = readTasks(besideForm(usePath()));
  const { tasks } = useOpenTasks();
  const { data } = useQuery(taskListsQuery);
  const now = useNow();
  const waiting = waitingToday(tasks, now, currentZone());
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
      {data && (
        <div className="mt-3 border-t border-line pt-3">
          <AccountSections
            kind="tasks"
            items={data.lists}
            statuses={data.statuses}
            row={(l) => <ListRow key={l.id} list={l} current={view === l.id} />}
            create={{ label: t.taskList.create, run: (accountId) => showDialog({ kind: "taskList", accountId }) }}
          />
        </div>
      )}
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
      depth={inAccount}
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
      {l.readOnly && <Lock label={t.collections.readOnly} />}
      {l.hidden && <span className="shrink-0 text-12 font-normal text-muted">{t.taskList.hidden}</span>}
    </FolderRow>
  );
}
