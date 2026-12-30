import { useId, useState, type ReactNode } from "react";
import { visibleDays } from "../calendar/dates.ts";
import { ShownTheme, themes, type Shown } from "../themes";
import { palette } from "../themes/data.ts";
import { tokens, tokenNames } from "../themes/tokens.ts";
import { AccountMark } from "../ui/AccountMark";
import { AccountRow } from "../ui/AccountRow";
import { Attachment } from "../ui/Attachment";
import { Avatar } from "../ui/Avatar";
import { Button, LinkButton } from "../ui/Button";
import { Chip } from "../ui/Chip";
import { ColorCheck } from "../ui/ColorCheck";
import { ColumnPart } from "../ui/ColumnPart";
import { Count } from "../ui/Count";
import { CreateButton } from "../ui/CreateButton";
import { Divider } from "../ui/Divider";
import { Dot } from "../ui/Dot";
import { EntryRow } from "../ui/EntryRow";
import { Check, Field, Input, Select, TextArea } from "../ui/Field";
import { FolderRow } from "../ui/FolderRow";
import { Icon } from "../ui/Icon";
import { IconButton } from "../ui/IconButton";
import { icons, type IconName } from "../ui/icons.ts";
import { symbols } from "../ui/symbols.ts";
import { Menu } from "../ui/Menu";
import { MessageRow } from "../ui/MessageRow";
import { PersonRow } from "../ui/PersonRow";
import { RailItem } from "../ui/RailItem";
import { PasswordField } from "../ui/PasswordField";
import { SearchField } from "../ui/SearchField";
import { SmallMonth } from "../ui/SmallMonth";
import { drawingFile, providerDrawings } from "../ui/providers.ts";
import { SwipeRow } from "../ui/SwipeRow";
import { SplitButton } from "../ui/SplitButton";
import { Tag } from "../ui/Tag";
import { Toolbar, ToolbarGroup } from "../ui/Toolbar";
import sample from "./sample.json";
import { accounts, AccountsOpen, Actions, Filters, Folders, more, plum, scenes } from "./Scenes";

// /dev/ui shows every block with its states, in every theme and mode. It needs no
// server and no login.
//   ?theme=neutral&mode=dark   only one of them
//   ?scene=phone-list          one of the pictures in docs/ui, put together from blocks

const none = () => {};
const { actions, folders, messages, parts } = sample;

function Look({ look, children, className = "" }: { look: Shown; children: ReactNode; className?: string }) {
  return (
    <ShownTheme value={look}>
      <div data-scene data-theme={look.theme} data-mode={look.mode} className={`bg-surface-list text-14 text-text ${className}`}>
        {children}
      </div>
    </ShownTheme>
  );
}

export default function Blocks() {
  const query = new URLSearchParams(window.location.search);
  const looks = themes
    .flatMap((theme) => (["light", "dark"] as const).map((mode) => ({ theme, mode })))
    .filter(({ theme, mode }) => (query.get("theme") ?? theme) === theme && (query.get("mode") ?? mode) === mode);
  const scene = scenes[query.get("scene") as keyof typeof scenes];
  if (scene) {
    return <Look look={looks[0]}>{scene}</Look>;
  }
  return (
    <main>
      {looks.map((look) => (
        <Look key={look.theme + look.mode} look={look} className="p-6">
          <h1 className="mb-4 text-26 font-semibold">
            {look.theme}, {look.mode}
          </h1>
          <Gallery />
          <div className="mt-6 flex flex-wrap gap-4 max-md:hidden">
            {(["phone-list", "phone-menu", "phone-message"] as const).map((name) => (
              <iframe key={name} title={name} src={`/dev/ui?scene=${name}&theme=${look.theme}&mode=${look.mode}`} className="h-211 w-97.5 border border-line-strong" />
            ))}
          </div>
        </Look>
      ))}
    </main>
  );
}

function Part({ title, on = "bg-surface-list", children, className = "" }: { title: string; on?: string; children: ReactNode; className?: string }) {
  return (
    <section className={`min-w-0 rounded-card border border-line p-4 ${on} ${className}`}>
      <h2 className="mb-3 text-label font-semibold text-muted uppercase">{title}</h2>
      {children}
    </section>
  );
}

/** A week in view, with events on some days and on today. */
function Month() {
  const [month, setMonth] = useState("2026-12-01");
  const [day, setDay] = useState("2026-12-24");
  const events = new Map([["2026-12-01", 1], ["2026-12-22", 2], ["2026-12-24", 3], ["2027-01-01", 1]]);
  return <SmallMonth month={month} onMonth={setMonth} day={day} today="2026-12-24" inView={visibleDays("week", day, 1, false)} events={events} firstWeekday={1} onSelect={setDay} />;
}

const line = "flex flex-wrap items-center gap-3";

/** Two parts with a line to pull between them. */
function Halves() {
  const [width, setWidth] = useState(160);
  return (
    <div className="flex h-24 border border-line">
      <div className="shrink-0 border-r border-line bg-surface-list" style={{ width }} />
      <Divider label={folders.own} hint={folders.own} value={width} min={80} max={240} onMove={setWidth} onDone={(to) => to && setWidth(to)} onReset={() => setWidth(160)} />
    </div>
  );
}

function Gallery() {
  const look = useId();
  return (
    <div className="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
      <Part title="Button, LinkButton, SplitButton" on="bg-surface-read" className="space-y-3">
        <div className={line}>
          <Button kind="main">{actions.send}</Button>
          <Button>{actions.cancel}</Button>
          <Button kind="danger" icon="trash">{actions.deleteForGood}</Button>
          <LinkButton icon="phone" href="#">{actions.reply}</LinkButton>
        </div>
        <div className={line}>
          <Button kind="main" disabled>{actions.send}</Button>
          <Button disabled>{actions.cancel}</Button>
          <Button kind="danger" disabled>{actions.deleteForGood}</Button>
        </div>
        <SplitButton icon="compose" onClick={none} menuLabel={sample.from} items={accounts.map((a) => ({ label: a.address, mark: <Dot color={a.color} />, onSelect: none }))}>
          {sample.newMessage}
        </SplitButton>
        <SplitButton onClick={none} menuLabel={actions.later} items={more} disabled>
          {actions.send}
        </SplitButton>
      </Part>
      <Part title="IconButton" on="bg-surface-read">
        <div className={line}>
          <IconButton icon="reply" label={actions.reply} shortcut="r" />
          <IconButton icon="starred" label={actions.star} tone="starred" />
          <IconButton icon="starred" label={actions.star} tone="starred" filled />
          <IconButton icon="starred" label={actions.star} tone="starred" pressed />
          <IconButton icon="trash" label={actions.delete} tone="danger" />
          <IconButton icon="archive" label={actions.archive} tone="archive" disabled />
          <IconButton icon="trash" label={actions.delete} kind="danger" />
        </div>
      </Part>
      <Part title="Chip, SearchField" className="space-y-3">
        <div className={line}>
          <Filters />
          <Chip pressed={false} disabled>{folders.own}</Chip>
          <Chip>{actions.delete}</Chip>
        </div>
        <SearchField label={sample.search} />
        <SearchField label={sample.search} defaultValue="Lisbon" />
      </Part>
      <Part title="Count, Dot, Tag" className="space-y-3">
        <div className={line}>
          <Count label={sample.unread}>{12}</Count>
          <Count label={sample.unread}>{1234}</Count>
          <Count small label={sample.unread}>{120}</Count>
          <Count kind="strong" label={sample.unread}>{8}</Count>
          <Count kind="quiet" label={sample.unread}>{1}</Count>
          <Dot />
          <Dot alert size={10} label={actions.delete} />
          {accounts.map((a) => <Dot key={a.name} color={a.color} size={10} />)}
        </div>
        <div className={line}>{accounts.map((a) => <Tag key={a.name} color={a.color}>{a.name}</Tag>)}</div>
      </Part>
      <Part title="CreateButton, RailItem" on="bg-surface-rail" className="space-y-3">
        <div className="flex w-60 flex-wrap gap-y-3 *:w-16">
          <div><CreateButton icon="compose" label={sample.newMessage} onClick={none} menuLabel={sample.from} items={accounts.map((a) => ({ label: a.address, mark: <Dot color={a.color} />, onSelect: none }))} /></div>
          <div><CreateButton icon="add" label={parts.calendar} onClick={none} /></div>
          <div><CreateButton icon="add" label={parts.contacts} onClick={none} disabled /></div>
          <RailItem icon="inbox" tone="mail" label={parts.mail} current count={12} countLabel={sample.unread} onClick={none} />
          <RailItem icon="inbox" tone="mail" label={parts.mail} alert={actions.delete} onClick={none} />
          <RailItem icon="calendar" tone="calendar" label={parts.calendar} onClick={none} />
          <RailItem icon="contacts" tone="contacts" label={parts.contacts} onClick={none} />
          <RailItem icon="refresh" label={actions.refresh} busy onClick={none} />
        </div>
      </Part>
      <Part title="Avatar, AccountMark" on="bg-surface-side" className="space-y-3">
        {[40, 32, 28].map((size) => (
          <div key={size} className={`${line} [--around:var(--surface-side)]`}>
            {accounts.map((a) => <Avatar key={a.name} initials={a.name[0]} color={a.color} size={size} />)}
            <Avatar initials="AB" color={plum} size={size} shared />
          </div>
        ))}
        {[40, 28, 20].map((size) => (
          <div key={size} className={line}>{Object.values(providerDrawings).map((d) => <Avatar key={d.path} initials="?" picture={`data:image/svg+xml,${encodeURIComponent(drawingFile(d))}`} color={palette[0]} size={size} />)}</div>
        ))}
        <div className={line}>{accounts.map((a) => <AccountMark key={a.name} name={a.name} initials={a.name[0]} color={a.color} />)}</div>
        {[28, 20].map((size) => (
          <div key={size} data-symbols={size} className="flex flex-wrap gap-1.5">
            {Object.keys(symbols).flatMap((name) => palette.map((color) => <Avatar key={name + color} initials="?" symbol={name} color={color} size={size} />))}
          </div>
        ))}
        <div data-symbols={32} className="flex flex-wrap gap-1.5">
          {Object.keys(symbols).flatMap((name) => palette.map((color) => <Avatar key={name + color} initials="?" symbol={name} color={color} size={32} shared={color === palette[0]} />))}
        </div>
      </Part>
      <Part title="AccountRow" on="bg-surface-side">
        <AccountsOpen />
        <AccountRow name={accounts[0].name} title={accounts[0].name} initials={accounts[0].name[0]} color={accounts[0].color} alert open onToggle={none} action={<IconButton icon="add" label={parts.calendar} iconSize={18} />}>
          <Icon name="lock" size={14} className="text-muted" />
        </AccountRow>
        <AccountRow name={accounts[1].name} title={accounts[1].name} initials={accounts[1].name[0]} color={accounts[1].color} faint count={3} countKind="quiet" open={false} onToggle={none} />
        <AccountRow name="Anna Bennett" title="Anna Bennett" initials="AB" shared open onToggle={none} />
        <AccountRow name={parts.calendar} title={parts.calendar} icon="calendar" open onToggle={none} />
      </Part>
      <Part title="ColumnPart, ColorCheck" on="bg-surface-side">
        <ColumnPart title={parts.calendar} action={<IconButton icon="add" label={parts.calendar} iconSize={18} />}>
          {accounts.map((a, i) => (
            <ColorCheck key={a.name} color={a.color} checked={i !== 1} onChange={none} className="px-2">
              <span className="truncate">{a.name}</span>
            </ColorCheck>
          ))}
        </ColumnPart>
        <ColumnPart title={parts.mail} fold={{ open: false, onToggle: none }}>
          {null}
        </ColumnPart>
      </Part>
      <Part title="Attachment" on="bg-surface-read" className="space-y-3">
        <Attachment name={sample.file} size={sample.fileSize} href="#" className="w-64" />
        <Attachment name={sample.file} size={sample.fileSize} progress={0.6} onRemove={none} className="w-64" />
      </Part>
      <Part title="FolderRow" on="bg-surface-side">
        <Folders />
        <FolderRow name={folders.junk} icon="junk" tone="junk" onSelect={none} />
        <FolderRow name={folders.own} icon="folder" count={3} depth={1} onSelect={none}>
          <Icon name="lock" size={14} className="ml-2 text-muted" />
        </FolderRow>
        <FolderRow
          name={folders.own}
          icon="folder"
          count={3}
          onSelect={none}
          menu={
            <Menu label={actions.menu} items={[{ label: actions.delete, icon: "trash", tone: "danger", onSelect: none }]}>
              {(trigger) => <IconButton icon="more" label={actions.menu} iconSize={16} {...trigger} />}
            </Menu>
          }
        />
        <FolderRow name={folders.archive} icon="archive" tone="archive" count={3} onSelect={none} menu={null} />
        {/* Something is above it that it would take. */}
        <FolderRow name={folders.own} icon="folder" onSelect={none} drop={{ over: true }} />
        <FolderRow
          name={folders.inbox}
          icon="inbox"
          tone="inbox"
          count={3}
          countKind="badge"
          onSelect={none}
          menu={
            <Menu label={actions.menu} items={[{ label: actions.delete, icon: "trash", tone: "danger", onSelect: none }]}>
              {(trigger) => <IconButton icon="more" label={actions.menu} iconSize={16} {...trigger} />}
            </Menu>
          }
        />
      </Part>
      <Part title="MessageRow" className="space-y-0.5">
        {messages.slice(0, 5).map(({ account, ...m }, i) => (
          <MessageRow
            key={m.from}
            {...m}
            account={accounts[account]}
            current={i === 1}
            messages={i === 3 ? 4 : 1}
            folder={i === 3 ? folders.archive : undefined}
            onOpen={none}
            check={i > 1 ? { checked: i === 2, always: i === 3, label: m.subject, onChange: none } : undefined}
          />
        ))}
      </Part>
      <Part title="SwipeRow" className="!px-0">
        {/* Only a finger moves it. */}
        <SwipeRow actions={() => ({ start: [{ label: actions.star, icon: "starred", look: "main", run: none }], end: [{ label: actions.archive, icon: "archive", run: none }, { label: actions.delete, icon: "trash", look: "danger", run: none }] })}>
          <MessageRow {...messages[0]} account={undefined} onOpen={none} />
        </SwipeRow>
      </Part>
      <Part title="EntryRow" className="!px-0">
        <EntryRow icon="envelope" name={parts.mail} detail={sample.messages[1].preview} alert={actions.delete} />
        <EntryRow icon="calendar" name={parts.calendar} />
        <EntryRow icon={<Avatar initials="AB" name="Anna Bennett" />} name="Anna Bennett" detail={sample.messages[1].preview} />
      </Part>
      <Part title="PersonRow" className="space-y-0.5">
        {accounts.map((a, i) => (
          <PersonRow key={a.name} name={a.name} detail={i < 2 ? a.address : undefined} current={i === 1} origin={i > 0 ? { name: a.name, initials: a.name[0], color: a.color } : undefined} onOpen={none}>
            <Avatar initials={a.name[0]} color={a.color} />
          </PersonRow>
        ))}
      </Part>
      <Part title="Field, Input, PasswordField, Select, TextArea, Check" on="bg-surface-read" className="space-y-3">
        <Field label={sample.from}>
          <Input defaultValue={accounts[0].address} />
        </Field>
        <Field label={sample.from}>
          <Input type="date" defaultValue="2026-12-24" disabled />
        </Field>
        <PasswordField label={sample.from} defaultValue="secret" shown={false} onShow={none} />
        <PasswordField label={sample.from} defaultValue="secret" shown onShow={none} />
        <Select aria-label={sample.from}>
          {accounts.map((a) => <option key={a.name}>{a.address}</option>)}
        </Select>
        <TextArea aria-label={sample.newMessage} rows={2} defaultValue={sample.body[0]} />
        <div className="flex gap-6">
          <Check defaultChecked>{folders.archive}</Check>
          <Check>{folders.junk}</Check>
          <Check disabled>{folders.own}</Check>
        </div>
        <Check defaultChecked note={sample.messages[1].preview}>{folders.archive}</Check>
        <div className="flex gap-6">
          <Check type="radio" name={look} defaultChecked>{folders.archive}</Check>
          <Check type="radio" name={look}>{folders.junk}</Check>
        </div>
        <Field label={sample.from} note={sample.messages[1].preview}>
          <Input />
        </Field>
      </Part>
      <Part title="SmallMonth" on="bg-surface-side">
        <Month />
      </Part>
      <Part title="Divider" on="bg-surface-read">
        <Halves />
      </Part>
      <Part title="Toolbar" on="bg-surface-read" className="space-y-3">
        <Toolbar label={actions.original} more={more}>
          <Actions />
          <ToolbarGroup>
            <IconButton icon="trash" label={actions.delete} tone="danger" />
          </ToolbarGroup>
        </Toolbar>
        <p className="text-danger">danger</p>
        <p className="text-warning">warning</p>
        <p className="text-success">success</p>
        <p className="text-accent underline">accent</p>
      </Part>
      <Part title="Icon" className="xl:col-span-3">
        <div className={line}>
          {(Object.keys(icons) as IconName[]).map((name) => (
            <span key={name} title={name} className="text-icon">
              <Icon name={name} />
            </span>
          ))}
        </div>
      </Part>
      <Part title="tokens.ts" className="xl:col-span-3">
        <ul className="grid gap-x-4 gap-y-2 text-12 sm:grid-cols-2 lg:grid-cols-4">
          {tokenNames.map((name) => (
            <li key={name} title={tokens[name]} className="flex items-center gap-2">
              <span className="size-6 shrink-0 rounded-row border border-line-strong" style={{ backgroundColor: `var(--${name})` }} />
              {name}
            </li>
          ))}
        </ul>
      </Part>
    </div>
  );
}
