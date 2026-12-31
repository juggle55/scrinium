import type { ReactNode } from "react";
import { useQuery } from "@tanstack/react-query";
import { act, putAway, showDialog, type Target } from "./actions";
import type { Mailbox, WaitingMessage } from "./api";
import { pickedTime } from "./format";
import { t } from "./i18n";
import { askToRemind, followUp, stopWaiting, useAway, type AwayEntry } from "./later";
import { mailboxesQuery } from "./queries";
import { Button } from "./ui/Button";
import { Icon } from "./ui/Icon";
import type { IconName } from "./ui/icons.ts";

/** Asks for another time for something that is away. */
const askForTime = (messages: Target[]) => showDialog({ kind: "putAway", onPick: (at) => void putAway(messages, at) });

/** Back to where it was, or to the inbox if nobody knows. */
export function bringBack({ accountId, homeId, members }: AwayEntry, mailboxes: Mailbox[] | undefined) {
  const home = mailboxes?.find((b) => b.id === homeId) ?? mailboxes?.find((b) => b.accountId === accountId && b.role === "inbox");
  if (home) {
    void act(members, "move", { mailboxId: home.id });
  }
}

/** When something comes back, and what can be done about it. */
export function AwayButtons({ entry }: { entry: AwayEntry }) {
  const mailboxes = useQuery(mailboxesQuery).data;
  return (
    <>
      <Button onClick={() => askForTime(entry.members)}>{entry.dueAt ? t.putAway.otherTime : t.putAway.setTime}</Button>
      {/* Where it goes is only known with the folders. */}
      <Button disabled={!mailboxes} onClick={() => bringBack(entry, mailboxes)}>{t.putAway.bringBack}</Button>
    </>
  );
}

export function WaitingButtons({ message: { id, reminded } }: { message: WaitingMessage }) {
  return (
    <>
      <Button kind={reminded ? "main" : "plain"} icon="reply" onClick={() => void followUp(id)}>
        {t.awaiting.followUp}
      </Button>
      <Button onClick={() => askToRemind(id)}>{t.awaiting.otherTime}</Button>
      <Button onClick={() => void stopWaiting(id)}>{t.awaiting.stop}</Button>
    </>
  );
}

export const awayText = ({ dueAt }: AwayEntry) => (dueAt ? t.putAway.comesBack({ time: pickedTime(dueAt) }) : t.putAway.noTimeText);
export const waitingText = ({ dueAt, reminded }: WaitingMessage) => (reminded ? t.awaiting.reminded : t.awaiting.waits({ time: pickedTime(dueAt) }));

function Line({ icon, text, className = "", children }: { icon: IconName; text: string; className?: string; children: ReactNode }) {
  return (
    <div data-later className={`flex flex-wrap items-center gap-x-3 gap-y-2 text-14 ${className}`}>
      <span className="flex min-w-52 flex-1 items-center gap-2.5">
        <Icon name={icon} size={18} />
        <span className="min-w-0">{text}</span>
      </span>
      <span className="flex flex-wrap gap-2">{children}</span>
    </div>
  );
}

/** Above an open message or conversation that is put away. */
export function AwayLine({ messages }: { messages: Target[] }) {
  const entry = useAway().find((e) => e.members.some((m) => messages.some((x) => x.id === m.id)));
  return entry ? (
    <Line icon="outbox" text={awayText(entry)} className="shrink-0 border-b border-line bg-surface-side px-5 py-2 md:px-6 wide:px-10">
      <AwayButtons entry={entry} />
    </Line>
  ) : null;
}

/** In a message that waits for an answer. */
export const WaitingLine = ({ message }: { message: WaitingMessage }) => (
  <Line icon="bell" text={waitingText(message)} className="mx-5 mb-4 rounded-control border border-line px-4 py-2.5 md:mx-6 wide:mx-10">
    <WaitingButtons message={message} />
  </Line>
);
