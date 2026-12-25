import { useState, type ReactNode } from "react";
import { possibleSenders, senderLabel } from "./accounts.ts";
import type { Account, InvitationDecision } from "./api";
import { t } from "./i18n";
import { Button } from "./ui/Button";
import { Select, TextArea } from "./ui/Field";

export type Answer = { decision: InvitationDecision; keep: boolean; comment: string };

type Props = {
  /** The answer until now, see Attendee. */
  status?: string;
  /** Whether the event is in the calendar: then a declined one stays by default. */
  stored: boolean;
  disabled: boolean;
  /** Who gets the answer, and from which address. */
  to: string;
  from: ReactNode;
  onAnswer: (answer: Answer) => void;
};

/** Asks which address the answer comes from, if the invitation does not say it, or if nothing can be sent from there. */
export function AnswerFrom({ reason, accounts, value, onChange }: { reason: string; accounts?: Account[]; value: number; onChange: (senderId: number) => void }) {
  const senders = possibleSenders(accounts, value);
  return (
    <div className="space-y-2">
      <p className="break-words">{reason}</p>
      <label className="flex items-center gap-2">
        <span className="shrink-0 text-muted">{t.compose.from}</span>
        <Select value={value} onChange={(x) => onChange(Number(x.target.value))}>
          {!senders.some((s) => s.id === value) && <option value={value}>{accounts ? t.compose.chooseSender : ""}</option>}
          {senders.map((s) => (
            <option key={s.id} value={s.id}>
              {senderLabel(s)}
            </option>
          ))}
        </Select>
      </label>
    </div>
  );
}

const decisions = ["accepted", "tentative", "declined"] as const;

/** Accept, maybe or decline, with a comment. Declining asks what happens to the event. */
export default function AnswerButtons({ status, stored, disabled, to, from, onAnswer }: Props) {
  const [comment, setComment] = useState<string>();
  const [declining, setDeclining] = useState(false);
  const answer = (decision: InvitationDecision, keep = true) => {
    setDeclining(false);
    onAnswer({ decision, keep, comment: comment ?? "" });
  };
  const leaveOut = (
    <Button key="out" kind={stored ? "plain" : "main"} disabled={disabled} onClick={() => answer("declined", false)}>
      {stored ? t.invitation.declineRemove : t.invitation.declineOut}
    </Button>
  );
  const keep = (
    <Button key="keep" kind={stored ? "main" : "plain"} disabled={disabled} onClick={() => answer("declined")}>
      {t.invitation.declineKeep}
    </Button>
  );
  return (
    <div className="space-y-2">
      {declining ? (
        <div role="group" aria-label={t.invitation.declineWhat} className="space-y-2">
          <p>{t.invitation.declineWhat}</p>
          <div className="flex flex-wrap gap-2">
            {stored ? [keep, leaveOut] : [leaveOut, keep]}
            <Button onClick={() => setDeclining(false)}>{t.cancel}</Button>
          </div>
        </div>
      ) : (
        <div className="flex flex-wrap gap-2">
          {decisions.map((d) => (
            <Button
              key={d}
              kind={status === d ? "main" : "plain"}
              aria-pressed={status === d}
              disabled={disabled}
              onClick={() => (d === "declined" ? setDeclining(true) : answer(d))}
            >
              {status === d ? "✓ " : ""}
              {t.invitation.decisions[d]}
            </Button>
          ))}
          {comment === undefined && (
            <button type="button" onClick={() => setComment("")} className="min-h-11 px-1 text-13 text-muted underline max-md:min-h-12">
              {t.invitation.addComment}
            </button>
          )}
        </div>
      )}
      {comment !== undefined && (
        <TextArea
          aria-label={t.invitation.comment}
          placeholder={t.invitation.comment}
          autoFocus
          maxLength={2000}
          rows={2}
          value={comment}
          onChange={(e) => setComment(e.target.value)}
        />
      )}
      <p className="text-12 break-words text-muted">
        {t.invitation.goesTo({ to })} {from}
      </p>
    </div>
  );
}
