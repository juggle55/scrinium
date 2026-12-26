import { useMemo } from "react";
import { useQuery } from "@tanstack/react-query";
import { currentZone } from "../calendar/zone.ts";
import { taskListsQuery, tasksQuery } from "../queries";
import { navigate } from "../router";

import { ofShownLists, taskPath, viewPath, type TaskView } from "./tasks.ts";

/** Whether there is a list for tasks: one's own, or one that someone shares. Without one, nothing says that there could be. */
export const useHasTasks = () => (useQuery(taskListsQuery).data?.lists.length ?? 0) > 0;

/** What there is to do in the lists that are not hidden. */
export function useOpenTasks(enabled = true) {
  const lists = useQuery({ ...taskListsQuery, enabled }).data?.lists;
  const tasks = useQuery({ ...tasksQuery(currentZone()), enabled: enabled && !!lists?.length }).data;
  // Without enabled, there can still be some from another page.
  return useMemo(() => ({ lists: lists ?? [], tasks: enabled && tasks && lists ? ofShownLists(tasks, lists) : [] }), [lists, tasks, enabled]);
}

/** What the form for a new task begins with. It belongs to an entry in the history: "back" closes it. */
export type NewState = {
  title?: string;
  url?: string;
  listId?: number;
  parentId?: number;
  /** Due today. */
  today?: boolean;
};
export type PageState = { form?: NewState; /** Input that was not saved, see taskKeeper. */ restore?: number; /** It was opened from the search or a message, where closing it leads back to. */ back?: boolean };

export const openNew = (view: TaskView, form: NewState = {}) => navigate(viewPath(view), { state: { form } satisfies PageState });
export const openTask = (view: TaskView, id: number, state: PageState | null = null, replace = false) => navigate(taskPath(view, id), { replace, state });

