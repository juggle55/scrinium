import { useQuery } from "@tanstack/react-query";
import type { ReactNode } from "react";
import { possibleSenders, senderLabel } from "../accounts.ts";
import { showDialog } from "../actions";
import { NewEventButton } from "../calendar/CalendarColumn";
import { NewContactButton } from "../contacts/NewContactButton";
import { t } from "../i18n";
import type { Place } from "../place.ts";
import { mailAccountsQuery, templatesQuery } from "../queries";
import { NewTaskButton } from "../tasks/TaskColumn";
import { CreateButton } from "../ui/CreateButton";
import { Dot } from "../ui/Dot";
import { useWrite } from "../write";

/** What the part is for: a new message, event, task or contact. */
export function Create({ place, chosen }: { place: Place; chosen: number }): ReactNode {
  switch (place.part) {
    case "mail":
      return <NewMessageButton chosen={chosen} />;
    case "calendar":
      return <NewEventButton />;
    case "tasks":
      return <NewTaskButton />;
    case "contacts":
      return <NewContactButton />;
    case "settings":
      return null;
  }
}

/** A new message, from the usual address or another one. Missing if there is nothing to send from. */
function NewMessageButton({ chosen }: { chosen: number }): ReactNode {
  const accounts = useQuery(mailAccountsQuery).data;
  const { sender, write, isPending, isError } = useWrite(chosen);
  const hasTemplates = (useQuery(templatesQuery).data?.length ?? 0) > 0;
  if (sender === undefined) {
    return null;
  }
  const senders = possibleSenders(accounts, 0);
  return (
    <CreateButton
      icon="compose"
      label={isError ? t.pages.newMessageFailed : t.pages.newMessage}
      shortcut="c"
      tabIndex={-1}
      disabled={isPending}
      onClick={() => write()}
      items={[
        ...(senders.length > 1
          ? senders.map((s) => ({
              label: senderLabel(s),
              mark: <Dot color={accounts?.find((a) => a.id === s.accountId)?.color ?? ""} />,
              onSelect: () => write({ accountId: s.accountId, senderId: s.id }),
            }))
          : []),
        ...(hasTemplates ? [{ label: t.templates.start, icon: "template" as const, group: true, onSelect: () => showDialog({ kind: "pickTemplate", onPick: (template) => write(undefined, template) }) }] : []),
      ]}
      menuLabel={t.frame.writeFrom}
    />
  );
}
