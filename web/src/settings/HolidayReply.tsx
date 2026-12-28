import { useState } from "react";
import { useNow } from "../calendar/shown";
import type { HolidayReply as Reply, RulesPage } from "../api";
import type { MailAccount } from "../accounts.ts";
import { currentZone } from "../calendar/zone.ts";
import { t } from "../i18n";
import { Failure } from "../parts";
import { leave } from "../router";
import { replyText, same, stateOf } from "../rules.ts";
import { toField } from "../sendLater.ts";
import { Button } from "../ui/Button";
import { Field, Input, Select, TextArea } from "../ui/Field";
import { useAskFirst } from "../unsaved";
import { useSaveRules, useStoring, whyNot } from "./saveRules";
import { card, Section } from "./Section";

/** What everyone gets who writes while the user is away. */
export default function HolidayReply({ account, page: { reply, features } }: { account: MailAccount; page: RulesPage }) {
  const [editing, setEditing] = useState(false);
  const now = useNow();
  const save = useSaveRules(account.id);
  const storing = useStoring(account.id);
  if (!features.reply) {
    return (
      <Section title={t.away.heading}>
        <p className="text-muted">{t.away.unsupported}</p>
      </Section>
    );
  }
  const state = stateOf(reply, now);
  return (
    <Section title={t.away.heading} about={t.away.about}>
      {editing ? (
        <div className={card}>
          <ReplyForm account={account} reply={reply} running={state === "on" || state === "planned"} canEnd={features.period} onClose={() => setEditing(false)} />
        </div>
      ) : (
        <div className={`space-y-3 ${card}`}>
          <div className="space-y-1">
            <p role="status" className="font-medium">
              {replyText(reply, now)}
            </p>
            {reply.subject && <p className="[overflow-wrap:anywhere]">{reply.subject}</p>}
            {reply.text && <p className="line-clamp-4 [overflow-wrap:anywhere] whitespace-pre-wrap text-muted">{reply.text}</p>}
          </div>
          {save.isError && <Failure>{whyNot(save.error)}</Failure>}
          <div className="flex flex-wrap gap-2">
            <Button disabled={storing} onClick={() => leave(() => setEditing(true))}>{reply.text ? t.away.change : t.away.write}</Button>
            {reply.on && (
              <Button disabled={storing} onClick={() => save.mutate({ atOnce: true, change: (c) => ({ ...c, reply: { ...c.reply, on: false } }) })}>
                {t.away.switchOff}
              </Button>
            )}
          </div>
        </div>
      )}
    </Section>
  );
}

const usual = 7;
const choices = [1, 3, usual, 14, 30];

type FormProps = {
  account: MailAccount;
  reply: Reply;
  /** It goes out already, or will. Otherwise, the form switches it on. */
  running: boolean;
  /** The server can begin and end it by itself. */
  canEnd: boolean;
  onClose: () => void;
};

function ReplyForm({ account, reply, running, canEnd, onClose }: FormProps) {
  // The times of the last holiday are over, but its text may fit again.
  const [before] = useState<Reply>(() => ({ ...reply, days: reply.days || usual, ...(!running && { from: undefined, until: undefined }) }));
  const [next, setNext] = useState(before);
  const saved = useAskFirst(!same(next, before), t.away.discardText);
  const save = useSaveRules(account.id);
  const change = (patch: Partial<Reply>) => {
    setNext((old) => ({ ...old, ...patch }));
    save.reset();
  };
  /** A field for a time of the browser's zone. It is stored as a moment. */
  const moment = (key: "from" | "until", label: string, note: string) => (
    <Field label={label} note={note}>
      <Input
        type="datetime-local"
        value={next[key] ? toField(new Date(next[key])) : ""}
        min={key === "until" ? toField(new Date()) : undefined}
        onChange={({ target: { value } }) => change({ [key]: value ? new Date(value).toISOString() : undefined })}
      />
    </Field>
  );
  return (
    <form
      aria-label={t.away.heading}
      className="space-y-4"
      onSubmit={(e) => {
        e.preventDefault();
        save.mutate(
          { change: (c) => ({ ...c, reply: { ...next, on: true } }) },
          {
            onSuccess: () => {
              saved();
              onClose();
            },
          },
        );
      }}
    >
      {canEnd ? (
        <>
          <div className="grid grid-cols-1 gap-4 @lg:grid-cols-2">
            {moment("from", t.away.from, t.away.fromNote)}
            {moment("until", t.away.to, t.away.toNote)}
          </div>
          <p className="text-13 text-muted">{t.later.zone({ zone: currentZone() })}</p>
        </>
      ) : (
        <p className="text-muted">{t.away.noPeriod}</p>
      )}
      <Field label={t.away.subject} note={t.away.subjectNote}>
        <Input maxLength={200} value={next.subject} onChange={(e) => change({ subject: e.target.value })} />
      </Field>
      <Field label={t.away.text}>
        <TextArea required autoFocus rows={7} maxLength={10_000} value={next.text} onChange={(e) => change({ text: e.target.value })} />
      </Field>
      <Field label={t.away.days} className="max-w-72">
        <Select value={next.days} onChange={(e) => change({ days: Number(e.target.value) })}>
          {[...new Set([...choices, before.days])].sort((a, b) => a - b).map((n) => (
            <option key={n} value={n}>
              {t.away.after({ n })}
            </option>
          ))}
        </Select>
      </Field>
      {save.isError && <Failure>{whyNot(save.error)}</Failure>}
      <div className="flex flex-wrap justify-end gap-2">
        <Button onClick={() => leave(onClose)}>{t.cancel}</Button>
        <Button kind="main" type="submit" disabled={save.isPending}>
          {save.isPending ? t.saving : running ? t.save : t.away.switchOn}
        </Button>
      </div>
    </form>
  );
}
