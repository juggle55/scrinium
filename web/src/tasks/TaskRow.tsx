import type { Task, TaskList } from "../api";
import { filled } from "../themes/data.ts";
import { t } from "../i18n";
import { Dot } from "../ui/Dot";
import { Icon } from "../ui/Icon";
import { shortDue } from "./format.ts";
import { isOverdue } from "./tasks.ts";

const circle = { high: "border-danger", medium: "border-warning", low: "border-muted", "": "border-muted" };

type TickProps = {
  title: string;
  done: boolean;
  priority: Task["priority"];
  disabled?: boolean;
  /** In the calendar there is only room for a small one. */
  small?: boolean;
  /** That of the list, instead of one for the priority. */
  color?: string;
  onTick: () => void;
};

/** The circle that says whether a task is done, and changes that. */
export function Tick({ title, done, priority, disabled, small = false, color, onTick }: TickProps) {
  return (
    <button
      type="button"
      role="checkbox"
      aria-checked={done}
      aria-label={(done ? t.tasks.uncheck : t.tasks.check)({ title })}
      disabled={disabled}
      onClick={onTick}
      className={`flex shrink-0 items-center justify-center rounded-full disabled:opacity-50 ${small ? "h-full w-5" : "size-11 max-md:size-12"}`}
    >
      <span style={{ borderColor: color }} className={`flex items-center justify-center rounded-full ${small ? "size-3.5 border-[1.5px] border-current" : `size-5.5 border-2 ${done ? "border-tasks bg-tasks text-surface-list" : circle[priority]}`}`}>
        {done && <Icon name="check" size={small ? 10 : 14} />}
      </span>
    </button>
  );
}

type Props = {
  task: Task;
  list?: TaskList;
  /** It is right below the task that it belongs to. */
  below?: boolean;
  /** The title of that one, if it is somewhere else. */
  parent?: string;
  /** The page is about one list. */
  oneList?: boolean;
  /** It is being ticked off, or opened again. */
  marked?: boolean;
  current: boolean;
  now: number;
  timeZone: string;
  onOpen: () => void;
  onTick: () => void;
};

/** One line: what there is to do, and below it when, where and how urgent it is. All of it is plain text. */
export function TaskRow({ task: x, list, below = false, parent, oneList = false, marked, current, now, timeZone, onOpen, onTick }: Props) {
  const done = marked ?? x.done;
  const title = x.busy ? t.tasks.private : x.title;
  const overdue = !done && isOverdue(x, now, timeZone);
  const day = x.due && shortDue(x, timeZone);
  const details = [
    x.done && x.doneAt ? t.tasks.doneOn({ date: shortDue({ due: x.doneAt, allDay: false }, timeZone) }) : day && (overdue ? t.tasks.overdueOn : t.tasks.dueOn)({ date: day }),
    x.repeats && t.tasks.repeats,
    x.priority === "high" ? t.tasks.highPriority : x.priority === "medium" && t.tasks.mediumPriority,
    parent && t.tasks.below({ title: parent }),
  ].filter(Boolean);
  return (
    <li
      data-task={x.id}
      className={`flex items-start gap-1 rounded-row pr-2 ${below ? "ml-8" : ""} ${current ? "bg-selected" : "hover:bg-selected/50"}`}
    >
      <Tick title={title} done={done} priority={x.priority} disabled={x.busy || !list || list.readOnly || marked !== undefined} onTick={onTick} />
      <button type="button" disabled={x.busy} aria-current={current ? "true" : undefined} onClick={onOpen} className="flex min-h-11 min-w-0 flex-1 flex-col self-stretch py-2.5 text-left focus-visible:-outline-offset-2 max-md:min-h-12">
        <span className={`max-w-full text-15 break-words max-md:text-16 ${done ? "text-muted line-through" : x.busy ? "italic" : "font-medium"}`}>{title}</span>
        {(details.length > 0 || (!oneList && list) || x.hasNotes) && (
          <span className={`flex max-w-full min-w-0 flex-wrap items-center gap-x-2 text-13 ${overdue ? "text-danger" : "text-muted"}`}>
            {details.length > 0 && <span className="break-words">{details.join(" · ")}</span>}
            {!oneList && list && (
              <span className="flex min-w-0 items-center gap-1.5 text-muted">
                <Dot color={filled(list.color).backgroundColor} />
                <span className="truncate">{list.owner ? t.received.label({ name: list.name, owner: list.owner.name }) : list.name}</span>
              </span>
            )}
            {x.hasNotes && <Icon name="drafts" size={13} label={t.tasks.notes} className="text-muted" />}
          </span>
        )}
      </button>
    </li>
  );
}
