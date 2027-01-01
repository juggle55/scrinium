import { useState, type ReactNode } from "react";
import type { Target } from "./actions";
import { useLogin } from "./calendar/shown";
import { hideToday, useTodayHidden } from "./calendar/todayHidden";
import { CommandsContext, viewItems, type Commands } from "./commands.ts";
import { t } from "./i18n";
import { AwayLine } from "./LaterLines";
import { layoutOf } from "./place.ts";
import { OriginTag } from "./OriginTag";
import { useScreen } from "./screen";
import { junkItem, putAwayItem, tagItem, type MessageActions, type Offered } from "./SelectionBar";
import type { Origin } from "./shared.ts";
import { taskFrom } from "./tasks/fromMessage.ts";
import { TagLine } from "./TagLine";
import { useHasTasks } from "./tasks/useTasks.ts";
import { Button } from "./ui/Button";
import { IconButton } from "./ui/IconButton";
import { Menu, type MenuItem } from "./ui/Menu";
import { Toolbar, ToolbarGroup } from "./ui/Toolbar";

type Props = Offered & {
  /** The name of the list. */
  title: string;
  /** What the actions concern: the message, or those of the conversation in this folder. */
  messages: Target[];
  /** Whose mail it is. */
  origin?: Origin;
  /** What the button that closes it on phones is called. */
  back: string;
  onClose: () => void;
  does: MessageActions;
  children: ReactNode;
};

/** Around an open message: what can be done with it. On phones it fills the screen, with a bar on top and one at the bottom. */
export default function Reader({ title, messages, origin, back, onClose, does, changeable, seenChangeable, isJunk, canPutAway, children }: Props) {
  const screen = useScreen();
  const phone = screen === "phone";
  const hidden = useTodayHidden();
  const login = useLogin();
  const hasTasks = useHasTasks();
  const offersToday = hidden && login && layoutOf(screen, "mail", "message").today;
  const [commands, setCommands] = useState<Commands>();
  const loaded = messages.length > 0;
  const starred = loaded && messages.every((m) => m.flagged);

  const star = changeable && (
    <IconButton icon="starred" tone="starred" filled={starred} label={starred ? t.list.unflag : t.list.flag} shortcut="s" disabled={!loaded} onClick={() => does.toggleFlag(messages)} />
  );
  const archive = changeable && <IconButton icon="archive" tone="archive" label={t.archive} shortcut="e" disabled={!loaded} onClick={() => does.archive(messages)} />;
  const remove = changeable && <IconButton icon="trash" tone="danger" label={t.delete} shortcut="#" disabled={!loaded} onClick={() => does.remove(messages)} />;
  const answers = commands?.draft ? (
    <Button kind="main" icon="drafts" disabled={commands.busy} onClick={() => commands.run("goOn")}>
      {t.message.goOn}
    </Button>
  ) : (
    <>
      <IconButton icon="reply" label={t.message.reply} shortcut="r" disabled={!commands || commands.busy} onClick={() => commands?.run("reply")} />
      <IconButton icon="replyAll" label={t.message.replyAll} shortcut="a" disabled={!commands?.several || commands.busy} onClick={() => commands?.run("replyAll")} />
      <IconButton icon="forward" label={t.message.forward} shortcut="f" disabled={!commands || commands.busy} onClick={() => commands?.run("forward")} />
    </>
  );
  const unread = messages.some((m) => !m.seen);
  const more: MenuItem[] = [
    ...(loaded && seenChangeable ? [{ label: unread ? t.list.markAsRead : t.list.markAsUnread, icon: "envelope", shortcut: "u", onSelect: () => does.toggleSeen(messages) } satisfies MenuItem] : []),
    ...(loaded && changeable ? [{ label: t.move, icon: "move", shortcut: "v", onSelect: () => does.move(messages) } satisfies MenuItem, { ...tagItem(), onSelect: () => does.tag(messages) } satisfies MenuItem] : []),
    ...(loaded && canPutAway ? [{ ...putAwayItem(), onSelect: () => does.putAway(messages) } satisfies MenuItem] : []),
    ...(phone && loaded && changeable ? [{ ...junkItem(isJunk), onSelect: () => does.junk(messages) } satisfies MenuItem] : []),
    ...(commands ? viewItems(commands) : []),
    ...(loaded && hasTasks ? [{ label: t.tasks.fromMessage, icon: "tasks", tone: "tasks", group: true, onSelect: () => void taskFrom(messages[0]) } satisfies MenuItem] : []),
    ...(offersToday ? [{ label: t.calendar.showToday, icon: "calendar", tone: "calendar", group: true, onSelect: () => hideToday(false) } satisfies MenuItem] : []),
  ];

  return (
    <main aria-label={t.message.label} className="@container flex min-h-0 min-w-0 flex-1 flex-col bg-surface-read">
      {phone ? (
        <header data-bar className="box-content flex h-15 shrink-0 items-center border-b border-line bg-surface-side px-1.5">
          <IconButton icon="back" label={back} onClick={onClose} />
          <h2 className="ml-1 min-w-0 flex-1 truncate text-15 font-semibold">{title}</h2>
          {origin && <OriginTag origin={origin} className="max-w-[35vw]" />}
          <Menu items={more} label={t.blocks.more}>
            {(trigger) => <IconButton icon="more" label={t.blocks.more} disabled={more.length === 0} {...trigger} />}
          </Menu>
        </header>
      ) : (
        <Toolbar label={t.message.actions} more={more}>
          <ToolbarGroup>{answers}</ToolbarGroup>
          {changeable && <ToolbarGroup>{star}</ToolbarGroup>}
          {changeable && (
            <ToolbarGroup>
              {archive}
              {/* Where there is little room, it is only in the menu. */}
              {canPutAway && <IconButton icon="outbox" label={t.putAway.button} shortcut="z" className="@max-[34rem]:hidden" disabled={!loaded} onClick={() => does.putAway(messages)} />}
              <IconButton {...junkItem(isJunk)} disabled={!loaded} onClick={() => does.junk(messages)} />
              {remove}
            </ToolbarGroup>
          )}
        </Toolbar>
      )}
      <AwayLine messages={messages} />
      <TagLine messages={messages} onChange={changeable ? () => does.tag(messages) : undefined} />
      <CommandsContext value={setCommands}>{children}</CommandsContext>
      {phone && (
        <Toolbar label={t.message.actions} bottom>
          <ToolbarGroup>{answers}</ToolbarGroup>
          {changeable && (
            <ToolbarGroup>
              {star}
              {archive}
              {remove}
            </ToolbarGroup>
          )}
        </Toolbar>
      )}
    </main>
  );
}
