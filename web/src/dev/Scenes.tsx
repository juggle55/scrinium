import { useState } from "react";
import { palette } from "../themes/data.ts";
import { Attachment } from "../ui/Attachment";
import { Avatar } from "../ui/Avatar";
import { BottomBar } from "../ui/BottomBar";
import { Chip } from "../ui/Chip";
import { Drawer, DrawerContent } from "../ui/Drawer";
import { FloatingButton } from "../ui/FloatingButton";
import { FolderRow } from "../ui/FolderRow";
import { IconButton } from "../ui/IconButton";
import type { IconName } from "../ui/icons.ts";
import type { MenuItem } from "../ui/Menu";
import { MessageRow } from "../ui/MessageRow";
import { RailItem, RailLine } from "../ui/RailItem";
import { SearchField } from "../ui/SearchField";
import { SplitButton } from "../ui/SplitButton";
import { Tag } from "../ui/Tag";
import { Toolbar, ToolbarGroup } from "../ui/Toolbar";
import type { Tone } from "../ui/tones.ts";
import sample from "./sample.json";

// The pictures in docs/ui, put together from the blocks, to compare the two. This is
// not how the pages are built: they come with tasks 38 and later.

const none = () => {};
const { actions, folders, messages, parts } = sample;
export const accounts = sample.accounts.map((a) => ({ ...a, color: palette[a.color] }));
/** Of the person in the pictures. */
const plum = palette[3];
const kinds: [keyof typeof folders, IconName, Tone][] = [["starred", "starred", "starred"], ["sent", "sent", "sent"], ["drafts", "drafts", "drafts"], ["archive", "archive", "archive"], ["trash", "trash", "trash"]];

export const more: MenuItem[] = [
  { label: actions.move, icon: "move", onSelect: none },
  { label: actions.original, icon: "envelope", onSelect: none },
  { label: actions.junk, icon: "junk", tone: "junk", shortcut: "!", onSelect: none, group: true },
];

function Accounts({ inRow = false }: { inRow?: boolean }) {
  return (
    <>
      <RailItem inRow={inRow} icon="inbox" label={sample.allAccounts} current count={inRow ? 0 : 12} countLabel={sample.unread} />
      {accounts.map((a) => (
        <RailItem key={a.name} inRow={inRow} label={`${a.name}, ${a.address}`}>
          <Avatar initials={a.name[0]} color={a.color} size={inRow ? 44 : 40} />
        </RailItem>
      ))}
      <RailLine inRow={inRow} />
      <RailItem inRow={inRow} label="Anna Bennett">
        <Avatar initials="AB" color={plum} size={inRow ? 44 : 40} shared />
      </RailItem>
    </>
  );
}

export function Folders() {
  const [open, setOpen] = useState(true);
  return (
    <div>
      <FolderRow name={folders.inbox} icon="inbox" tone="inbox" count={12} countKind="badge" countLabel={sample.unread} current open={open} onToggle={() => setOpen(!open)} onSelect={none} />
      {open && (
        <div>
          {accounts.map((a) => (
            <FolderRow key={a.name} name={a.name} color={a.color} count={a.unread} depth={1} onSelect={none} />
          ))}
        </div>
      )}
      {kinds.map(([kind, icon, tone]) => (
        <FolderRow key={kind} name={folders[kind]} icon={icon} tone={tone} count={kind === "drafts" ? 1 : 0} countKind="quiet" onToggle={none} onSelect={none} />
      ))}
    </div>
  );
}

export const Filters = () => sample.filters.map((name, i) => <Chip key={name} pressed={i === 0}>{name}</Chip>);

export const Rows = ({ current = -1 }: { current?: number }) =>
  messages.map(({ account, ...m }, i) => <MessageRow key={m.from} {...m} account={accounts[account]} current={i === current} onOpen={none} />);

export const Actions = () => (
  <>
    <ToolbarGroup>
      <IconButton icon="reply" label={actions.reply} shortcut="r" />
      <IconButton icon="replyAll" label={actions.replyAll} shortcut="a" />
      <IconButton icon="forward" label={actions.forward} shortcut="f" />
    </ToolbarGroup>
    <ToolbarGroup>
      <IconButton icon="starred" label={actions.star} shortcut="s" tone="starred" />
    </ToolbarGroup>
  </>
);

const Body = () => (
  <div className="space-y-3.5 text-reading max-md:space-y-3 max-md:leading-[25px]">
    {sample.body.map((p) => (
      <p key={p} className="whitespace-pre-line">{p}</p>
    ))}
  </div>
);

function Computer() {
  return (
    <div className="flex h-225 w-360 overflow-hidden bg-surface-list">
      <div className="flex w-16 shrink-0 flex-col items-center gap-1.5 border-r border-line bg-surface-rail pt-3 pb-3 box-content [&>span]:my-1">
        <RailItem icon="refresh" label={actions.refresh} />
        <RailLine />
        <Accounts />
        <div className="flex-1" />
        <RailItem icon="calendar" tone="calendar" label={parts.calendar} />
        <RailItem icon="contacts" tone="contacts" label={parts.contacts} />
        <RailLine />
        <RailItem icon="settings" label={parts.settings} />
      </div>
      <div className="w-68 shrink-0 border-r border-line bg-surface-side px-3 pt-3">
        <div className="mb-1.5 flex items-center">
          <span className="flex-1 pl-2 text-center text-16 font-bold">Scrinium</span>
          <IconButton icon="menu" label={actions.menu} />
        </div>
        <SplitButton icon="compose" onClick={none} items={accounts.map((a) => ({ label: a.address, onSelect: none }))} menuLabel={sample.from} className="mb-3.5">
          {sample.newMessage}
        </SplitButton>
        <Folders />
      </div>
      <div className="w-100 shrink-0 border-r border-line pt-4.5">
        <div className="mb-3 flex items-baseline gap-2.5 px-4.5">
          <h2 className="text-20 font-bold">{folders.inbox}</h2>
          <span className="text-13 text-muted">{sample.unread}</span>
        </div>
        <SearchField label={sample.search} className="mx-4.5" />
        <div className="mt-3 mb-3 flex gap-1.5 px-4.5">
          <Filters />
        </div>
        <div className="space-y-0.5 px-2">
          <Rows current={0} />
        </div>
      </div>
      <div className="min-w-0 flex-1 bg-surface-read">
        <Toolbar label={actions.original} more={more}>
          <Actions />
          <ToolbarGroup>
            <IconButton icon="archive" label={actions.archive} shortcut="e" tone="archive" />
            <IconButton icon="junk" label={actions.junk} shortcut="!" tone="junk" />
            <IconButton icon="trash" label={actions.delete} shortcut="#" tone="danger" />
          </ToolbarGroup>
        </Toolbar>
        <div className="px-10 pt-7">
          <h1 className="text-26 font-bold">{messages[0].subject}</h1>
          <div className="mt-5.5 mb-5.5 flex gap-3">
            <Avatar initials="AB" color={plum} size={42} />
            <div className="min-w-0 flex-1">
              <p className="text-14 leading-[19px]">
                <b>Anna Bennett</b> <span className="text-muted">&lt;{sample.address}&gt;</span>
              </p>
              <p className="text-13 text-muted">{sample.to}</p>
            </div>
            <div className="flex flex-col items-end gap-1">
              <span className="text-13 text-muted">{sample.today}</span>
              <Tag color={accounts[0].color}>{accounts[0].name}</Tag>
            </div>
          </div>
          <Body />
          <Attachment name={sample.file} size={sample.fileSize} href="#" className="mt-5.5 w-52.5" />
        </div>
      </div>
    </div>
  );
}

const PhoneBar = () => (
  <BottomBar
    label={sample.allAccounts}
    parts={[
      { part: "mail", icon: "inbox", label: parts.mail, current: true, count: 12, countLabel: sample.unread, onSelect: none },
      { part: "calendar", icon: "calendar", label: parts.calendar, current: false, onSelect: none },
      { part: "contacts", icon: "contacts", label: parts.contacts, current: false, onSelect: none },
    ]}
  />
);

function PhoneList({ menu = false }: { menu?: boolean }) {
  const [open, setOpen] = useState(menu);
  const look = document.querySelector<HTMLElement>("[data-scene]")?.dataset;
  return (
    <div className="flex h-dvh flex-col bg-surface-list">
      <div className="flex h-15 shrink-0 items-center border-b border-line bg-surface-side px-1.5 box-content">
        <IconButton icon="menu" label={actions.menu} onClick={() => setOpen(true)} />
        <div className="ml-1 min-w-0 flex-1">
          <h1 className="text-18 leading-[22px] font-bold">{folders.inbox}</h1>
          <p className="truncate text-12 text-muted">
            {sample.allAccounts} · {sample.unread}
          </p>
        </div>
        <IconButton icon="search" label={sample.search} />
      </div>
      <div className="relative min-h-0 flex-1 overflow-hidden">
        <div className="flex gap-1.5 overflow-x-auto px-3.5 py-2.5">
          <Filters />
        </div>
        <Rows />
        <FloatingButton icon="compose">{sample.write}</FloatingButton>
      </div>
      <PhoneBar />
      {open && (
        <div data-theme={look?.theme} data-mode={look?.mode}>
          <Drawer label={actions.menu} onClose={() => setOpen(false)}>
            <DrawerContent
              title="Scrinium"
              label={sample.allAccounts}
              onClose={() => setOpen(false)}
              accounts={<Accounts inRow />}
              foot={<FolderRow name={parts.settings} icon="settings" tone="plain" onSelect={none} />}
            >
              <Folders />
            </DrawerContent>
          </Drawer>
        </div>
      )}
    </div>
  );
}

function PhoneMessage() {
  return (
    <div className="flex h-dvh flex-col bg-surface-read">
      <div className="flex h-15 shrink-0 items-center border-b border-line bg-surface-side px-1.5 box-content">
        <IconButton icon="back" label={actions.back} />
        <h2 className="ml-1 min-w-0 flex-1 truncate text-15 font-semibold">{folders.inbox}</h2>
        <Tag color={accounts[0].color}>{accounts[0].name}</Tag>
        <IconButton icon="more" label={actions.menu} />
      </div>
      <div className="min-h-0 flex-1 overflow-y-auto px-5 pt-4.5">
        <h1 className="text-22 font-bold">{messages[0].subject}</h1>
        <div className="mt-4.5 mb-5 flex gap-3">
          <Avatar initials="AB" color={plum} size={40} />
          <div className="min-w-0 flex-1 text-13 text-muted">
            <p className="-mt-0.5 text-15 leading-5 font-bold text-text">Anna Bennett</p>
            <p>{sample.address}</p>
            <p>{sample.to}</p>
          </div>
          <span className="text-12 text-muted">{messages[0].time}</span>
        </div>
        <Body />
        <Attachment name={sample.file} size={sample.fileSize} href="#" className="mt-4.5" />
      </div>
      <Toolbar label={actions.original} bottom>
        <Actions />
        <ToolbarGroup>
          <IconButton icon="archive" label={actions.archive} tone="archive" />
          <IconButton icon="trash" label={actions.delete} tone="danger" />
        </ToolbarGroup>
      </Toolbar>
    </div>
  );
}

/** By the names of the pictures. */
export const scenes = { desktop: <Computer />, "phone-list": <PhoneList />, "phone-menu": <PhoneList menu />, "phone-message": <PhoneMessage /> };
