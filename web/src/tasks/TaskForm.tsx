import { useEffect, useRef, useState, type ReactNode } from "react";
import { useMutation } from "@tanstack/react-query";
import { notify } from "../actions";
import { api, type Task, type TaskDetails, type TaskList } from "../api";
import { ReminderField } from "../calendar/ReminderField";
import { DateInput, Repetition, TimeZone } from "../calendar/TimeFields";
import { today } from "../calendar/dates.ts";
import { formatDay, longDay } from "../calendar/format.ts";
import { describeReminder, describeRule, sayRule } from "../calendar/words.ts";
import { toRule } from "../calendar/form.ts";
import { currentZone } from "../calendar/zone.ts";
import type { Attempt, Compared } from "../Decision";
import { locale, say, t } from "../i18n";
import { FormPanel, NotLoaded, NotSaved, PanelForm, type Close } from "../PanelForm";
import { reloadTasks, taskKey } from "../queries";
import { navigate } from "../router";
import { queryClient } from "../session";
import { sameAccount } from "../shared.ts";
import { useCollectionLabel } from "../davStatus";
import { Button, LinkButton } from "../ui/Button";
import { Check, Field, Input, Select, TextArea } from "../ui/Field";
import { IconButton } from "../ui/IconButton";
import { useLoadedOnce } from "../useLoadedOnce";
import { useUnsaved } from "../unsaved";
import { refusalOf, removeTask, taskKeeper, tick, undoable, type Input as Entered } from "./edit.ts";
import { changes, isDirty, newValues, settled, toNewTask, toValues, type Values } from "./form.ts";
import { messageOf } from "./message.ts";
import type { NewState } from "./useTasks.ts";

type Props = {
  /** The task to change. Without it, there is a new one. */
  id?: number;
  form?: NewState;
  /** Input that was not saved, see taskKeeper. */
  restore?: number;
  /** All of them, also those without the right to write. */
  lists: TaskList[];
  /** What there is to do, for choosing what a task belongs to. */
  open?: Task[];
  onDone: () => void;
  onRestore: (id: number) => void;
};

/** Where the last new task went, until the page is loaded again. */
let last = 0;
export const lastList = () => last;
export const rememberList = (id: number) => (last = id);

/** A task with everything about it, which can be changed right there. */
export default function TaskForm(props: Props) {
  const { id, form, restore, lists } = props;
  const timeZone = currentZone();
  const present = today(Date.now(), timeZone);
  // Asked for once: another form that is left takes its place there.
  const [restored] = useState(() => taskKeeper.get(restore));
  // The version that the form begins with. What happens meanwhile shows when saving.
  const query = useLoadedOnce({ queryKey: [...taskKey, id, timeZone], queryFn: () => api.getTask(id!, { timeZone }), enabled: id !== undefined && !restored, retry: false });
  const task = restored?.task ?? query.data;
  const close = useRef(() => props.onDone());
  const list = task && lists.find((l) => l.id === task.listId);
  const readOnly = !!task && (!list || list.readOnly);

  let body: ReactNode = null;
  if (restored) {
    body = <Fields {...props} close={close} input={restored} readOnly={false} />;
  } else if (id === undefined) {
    const writable = lists.filter((l) => !l.readOnly);
    const into = writable.find((l) => l.id === (form?.listId ?? last)) ?? writable.find((l) => !l.hidden && !l.owner) ?? writable[0];
    if (into) {
      const values = newValues(into.id, present, timeZone, { title: form?.title ?? "", url: form?.url ?? "", parentId: form?.parentId ?? 0, hasDue: !!form?.today });
      // What it begins with is no input that could be lost, but for a message it is.
      body = <Fields {...props} close={close} input={{ before: values, values }} readOnly={false} />;
    }
  } else if (query.data) {
    const values = toValues(query.data, present, timeZone);
    body = <Fields key={query.data.etag} {...props} close={close} input={{ before: values, values, task: query.data }} readOnly={readOnly} />;
  } else if (query.error) {
    body = <NotLoaded error={query.error} gone={t.tasks.gone} />;
  }
  return (
    <FormPanel
      label={id === undefined ? t.tasks.create : t.tasks.what}
      back={t.tasks.back}
      shortcut="Escape"
      close={close}
      actions={
        task &&
        !readOnly && (
          <IconButton
            icon="trash"
            tone="danger"
            label={t.delete}
            onClick={async () => {
              if (await removeTask(task)) {
                props.onDone();
              }
            }}
          />
        )
      }
    >
      {body}
    </FormPanel>
  );
}

type FieldsProps = Props & { input: Entered; readOnly: boolean; close: Close };

function Fields({ id, lists, open = [], onDone, onRestore, input, readOnly, close }: FieldsProps) {
  const label = useCollectionLabel();
  const timeZone = currentZone();
  // The first values stay, even if the page draws this again with others.
  const [first] = useState(input);
  const [v, setValues] = useState(input.values);
  const set = (patch: Partial<Values>) => setValues((old) => ({ ...old, ...patch }));
  const task = first.task;
  const writable = lists.filter((l) => !l.readOnly);
  const choices = task ? sameAccount(readOnly ? lists : writable, task.listId) : writable;
  const list = lists.find((l) => l.id === v.listId);
  const parents = open.filter((x) => x.listId === v.listId && x.id !== id && !x.busy && !isBelow(open, x, id));

  const save = useMutation({
    mutationFn: ({ etag = task?.etag, anew = false }: Attempt) =>
      task && !anew ? api.updateTask(task.id, { ...changes(first.before, v), etag }, { timeZone }) : api.createTask(toNewTask(v), { timeZone }),
    onSuccess: async ({ task: now, warning, undo }) => {
      if (!task) {
        rememberList(now.listId);
      }
      await reloadTasks();
      done();
      const text = task ? t.tasks.saved : t.tasks.created;
      notify(warning ? `${text}. ${say(warning)}` : text, !!warning, undoable(undo));
    },
  });
  const { leave, cancel } = useUnsaved({
    keeper: taskKeeper,
    input: { ...first, values: v },
    dirty: !readOnly && (task ? isDirty(first.before, v) : v.title.trim() !== "" || v.notes.trim() !== ""),
    saving: save.isPending,
    texts: t.tasks,
    onRestore,
  });
  const done = () => {
    leave();
    void queryClient.invalidateQueries({ queryKey: taskKey });
    onDone();
  };
  useEffect(() => {
    close.current = () => cancel(onDone);
  });
  const refusal = refusalOf(save.error);
  const message = messageOf(v.url);
  const keep = first.before.unit === "keep";
  return (
    <PanelForm
      onSave={() => {
        if (task && !isDirty(first.before, v)) {
          done();
        } else {
          save.mutate({});
        }
      }}
      onCancel={() => cancel(onDone)}
      saving={save.isPending}
      blocked={!!refusal || !v.title.trim()}
      readOnly={readOnly}
    >
      {((task && !readOnly) || v.url) && (
        <div className="flex flex-wrap gap-2">
          {task && !readOnly && (
            <Button
              icon={task.done ? "refresh" : "check"}
              disabled={isDirty(first.before, v)}
              onClick={() => {
                void tick(task);
                done();
              }}
            >
              {task.done ? t.tasks.openAgain : t.tasks.markDone}
            </Button>
          )}
          {message ? (
            <Button icon="envelope" onClick={() => navigate(message, { state: { back: true } })}>
              {t.tasks.showMessage}
            </Button>
          ) : (
            v.url && (
              <LinkButton icon="link" href={v.url} target="_blank" rel="noopener noreferrer" title={v.url}>
                {t.tasks.link}
              </LinkButton>
            )
          )}
        </div>
      )}
      <fieldset disabled={readOnly} className="space-y-4">
        <Field label={t.tasks.what}>
          <Input autoFocus={!task} required maxLength={250} value={v.title} onChange={(e) => set({ title: e.target.value })} />
        </Field>
        <Check checked={v.hasDue} onChange={(e) => set({ hasDue: e.target.checked })}>
          {t.tasks.hasDue}
        </Check>
        {v.hasDue && (
          <>
            <div className="flex items-end gap-2">
              <div className="min-w-0 flex-1">
                <Field label={t.tasks.due}>
                  <DateInput value={v.startDay} onChange={(startDay) => set({ startDay, ...(!task && { weekdays: [(new Date(`${startDay}T12:00Z`).getUTCDay() + 6) % 7] }) })} />
                </Field>
              </div>
              {!v.allDay && <Input type="time" required aria-label={t.tasks.dueTime} value={v.time} onChange={(e) => e.target.value && set({ time: e.target.value })} className="!w-32" />}
            </div>
            <Check checked={v.allDay} onChange={(e) => set({ allDay: e.target.checked })}>
              {t.tasks.allDay}
            </Check>
            {!v.allDay && v.timeZone !== timeZone && <TimeZone value={v.timeZone} known={[first.before.timeZone, timeZone]} onChange={(zone) => set({ timeZone: zone })} />}
            {list?.noRepeats && v.unit === "" ? (
              <p className="text-13 text-muted">{t.tasks.noRepeats}</p>
            ) : (
              <Repetition v={v} set={set} rule={task?.recurrence ?? ""} keep={keep} timeZone={timeZone} />
            )}
            <ReminderField
              value={v.reminder}
              before={first.before.reminder}
              onChange={(reminder) => set({ reminder })}
              {...(v.allDay && { choices: onTheDay, say: sayOnTheDay })}
            />
          </>
        )}
        <Field label={t.tasks.priority}>
          <Select value={v.priority} onChange={(e) => set({ priority: e.target.value as Values["priority"] })}>
            {(["", "high", "medium", "low"] as const).map((p) => (
              <option key={p} value={p}>
                {t.tasks.priorities[p || "none"]}
              </option>
            ))}
          </Select>
        </Field>
        <Field label={t.tasks.list}>
          <Select value={v.listId} onChange={(e) => set({ listId: Number(e.target.value), parentId: 0 })}>
            {choices.map((l) => (
              <option key={l.id} value={l.id}>
                {label(l)}
              </option>
            ))}
          </Select>
        </Field>
        {(parents.length > 0 || v.parentId !== 0) && v.listId === (task?.listId ?? v.listId) && (
          <Field label={t.tasks.parent}>
            <Select value={v.parentId} onChange={(e) => set({ parentId: Number(e.target.value) })}>
              <option value={0}>{t.tasks.noParent}</option>
              {v.parentId !== 0 && !parents.some((x) => x.id === v.parentId) && <option value={v.parentId}>{t.form.keepReminder}</option>}
              {parents.map((x) => (
                <option key={x.id} value={x.id}>
                  {x.title}
                </option>
              ))}
            </Select>
          </Field>
        )}
        <Field label={t.tasks.notes}>
          <TextArea rows={6} value={v.notes} onChange={(e) => set({ notes: e.target.value })} />
        </Field>
      </fieldset>
      <NotSaved
        save={save}
        refusal={refusal}
        goneText={t.tasks.goneText}
        onKeep={() => {
          void reloadTasks();
          done();
        }}
        compare={(current) => compare(first.before, settled(v), current, lists, timeZone)}
      />
    </PanelForm>
  );
}

/** For a day without a time: at nine o'clock on that day, the evening before, or the morning before. */
const onTheDay = [-9 * 3600, 6 * 3600, 15 * 3600];

function sayOnTheDay(seconds: number): string {
  const at = new Date(Date.UTC(2024, 0, 8) - seconds * 1000);
  const days = Math.round((Date.UTC(2024, 0, 8) - Date.UTC(at.getUTCFullYear(), at.getUTCMonth(), at.getUTCDate())) / 86_400_000);
  const time = new Intl.DateTimeFormat(locale, { timeStyle: "short", timeZone: "UTC" }).format(at);
  return days === 0 ? t.tasks.remindOnDay({ time }) : days === 1 ? t.tasks.remindDayBefore({ time }) : describeReminder(seconds);
}

/** Whether x belongs to the task with this id, however far. */
function isBelow(open: Task[], x: Task, id?: number): boolean {
  const seen = new Set<number>();
  for (let at: Task | undefined = x; at && !seen.has(at.id); at = open.find((o) => o.id === at!.parentId)) {
    if (at.id === id) {
      return true;
    }
    seen.add(at.id);
  }
  return false;
}

/** Everything that either side has changed. */
function compare(before: Values, mine: Values, current: TaskDetails, lists: TaskList[], timeZone: string): Compared[] {
  const theirs = toValues(current, before.startDay, timeZone);
  const day = (d: string) => formatDay(d, longDay);
  const rows: [string, (v: Values, rule: string) => string][] = [
    [t.tasks.what, (v) => v.title],
    [t.tasks.due, (v) => (!v.hasDue ? t.tasks.noDue : v.allDay ? day(v.startDay) : `${day(v.startDay)}, ${v.time}`)],
    [t.form.repeat, (v, rule) => (v.unit === "" ? t.form.units.none : v.unit === "keep" ? describeRule(rule, timeZone, day) : sayRule(toRule(v, day)))],
    [t.form.reminder, (v) => (v.reminder === "none" ? t.form.noReminder : v.reminder === "keep" ? t.form.keepReminder : (v.allDay ? sayOnTheDay : describeReminder)(v.reminder))],
    [t.tasks.priority, (v) => t.tasks.priorities[v.priority || "none"]],
    [t.tasks.list, (v) => lists.find((l) => l.id === v.listId)?.name ?? ""],
    [t.tasks.notes, (v) => v.notes.trim()],
  ];
  return rows.map(([label, show]) => {
    const [old, there, own] = [show(before, ""), show(theirs, current.recurrence), show(mine, "")];
    return { label, before: old, there, after: own !== old ? own : there };
  });
}
