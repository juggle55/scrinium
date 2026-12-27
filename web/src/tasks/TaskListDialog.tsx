import { api, type TaskList } from "../api";
import CollectionDialog from "../CollectionDialog";
import { t } from "../i18n";
import { reloadCalendar } from "../queries";
import { navigate } from "../router";
import { filled, palette } from "../themes/data.ts";
import { viewPath } from "./tasks.ts";

/** Creates a list of tasks, or changes and deletes one. */
export default function TaskListDialog({ list }: { list?: TaskList }) {
  const before = { name: list?.name ?? "", color: list ? filled(list.color).backgroundColor : palette[4], readOnly: !!list?.readOnly };
  return (
    <CollectionDialog
      texts={t.taskList}
      before={before}
      serverReadOnly={list?.serverReadOnly}
      onSave={({ name, color = before.color, readOnly }) =>
        list
          ? api.updateCalendar(list.id, { ...(name !== before.name && { name }), ...(color !== before.color && { color }), ...(readOnly !== before.readOnly && { readOnly }) })
          : api.createTaskList({ name, color })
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
