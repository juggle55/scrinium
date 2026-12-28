import { api, type TaskList } from "../api";
import CollectionDialog from "../CollectionDialog";
import { useLocked } from "../davStatus";
import { t } from "../i18n";
import { reloadCalendar } from "../queries";
import { navigate } from "../router";
import { filled, palette } from "../themes/data.ts";
import { viewPath } from "./tasks.ts";
import { useForNew } from "../useShares";

/** Creates a list of tasks, or changes and deletes one. */
export default function TaskListDialog({ list, accountId }: { list?: TaskList; accountId?: number }) {
  const before = { name: list?.name ?? "", color: list ? filled(list.color).backgroundColor : palette[4], readOnly: !!list?.readOnly };
  const accounts = useForNew(accountId);
  const locked = useLocked(list?.accountId);
  return (
    <CollectionDialog
      texts={t.taskList}
      before={before}
      serverReadOnly={list?.serverReadOnly}
      locked={locked}
      accounts={list ? undefined : accounts}
      onSave={({ name, color = before.color }, changed, accountId) =>
        list
          ? api.updateCalendar(list.id, changed)
          : api.createTaskList({ accountId, name, color })
      }
      // One that also has events is deleted where these are.
      onRemove={
        list &&
        (async (name) => {
          await api.deleteCalendar(list.id, { name });
          if (window.location.pathname.startsWith(viewPath(list.id))) {
            navigate("/tasks/today", { replace: true });
          }
        })
      }
      share={list && { kind: "calendar", id: list.id, name: list.name }}
      exportUrl={list && api.exportCalendarUrl(list.id)}
      onChanged={reloadCalendar}
    />
  );
}
