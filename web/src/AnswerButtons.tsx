import { useState, type ReactNode } from "react";
import { possibleSenders, senderLabel } from "./accounts.ts";
import type { Account, InvitationDecision } from "./api";
import { t } from "./i18n";
import { field, primaryButton, secondaryButton } from "./ui";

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
        <span className="shrink-0 text-zinc-500">{t.compose.from}</span>
        <select className={`${field} !mt-0`} value={value} onChange={(x) => onChange(Number(x.target.value))}>
          {!senders.some((s) => s.id === value) && <option value={value}>{accounts ? t.compose.chooseSender : ""}</option>}
          {senders.map((s) => (
            <option key={s.id} value={s.id}>
              {senderLabel(s)}
            </option>
          ))}
        </select>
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
    <button key="out" type="button" disabled={disabled} onClick={() => answer("declined", false)} className={stored ? secondaryButton : primaryButton}>
      {stored ? t.invitation.declineRemove : t.invitation.declineOut}
    </button>
  );
  const keep = (
    <button key="keep" type="button" disabled={disabled} onClick={() => answer("declined")} className={stored ? primaryButton : secondaryButton}>
      {t.invitation.declineKeep}
    </button>
  );
  return (
    <div className="space-y-2">
      {declining ? (
        <div role="group" aria-label={t.invitation.declineWhat} className="space-y-2">
          <p>{t.invitation.declineWhat}</p>
          <div className="flex flex-wrap gap-2">
            {stored ? [keep, leaveOut] : [leaveOut, keep]}
            <button type="button" onClick={() => setDeclining(false)} className={secondaryButton}>
              {t.cancel}
            </button>
          </div>
        </div>
      ) : (
        <div className="flex flex-wrap gap-2">
          {decisions.map((d) => (
            <button
              key={d}
              type="button"
              aria-pressed={status === d}
              disabled={disabled}
              onClick={() => (d === "declined" ? setDeclining(true) : answer(d))}
              className={status === d ? primaryButton : secondaryButton}
            >
              {status === d ? "✓ " : ""}
              {t.invitation.decisions[d]}
            </button>
          ))}
          {comment === undefined && (
            <button type="button" onClick={() => setComment("")} className="px-1 text-xs text-zinc-500 underline">
              {t.invitation.addComment}
            </button>
          )}
        </div>
      )}
      {comment !== undefined && (
        <textarea
          aria-label={t.invitation.comment}
          placeholder={t.invitation.comment}
          autoFocus
          maxLength={2000}
          rows={2}
          className={`${field} !mt-0`}
          value={comment}
          onChange={(e) => setComment(e.target.value)}
        />
      )}
      <p className="text-xs break-words text-zinc-500">
        {t.invitation.goesTo({ to })} {from}
      </p>
    </div>
  );
}
