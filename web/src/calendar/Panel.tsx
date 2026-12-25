import type { ReactNode, Ref } from "react";
import { t } from "../i18n";
import { useScreen } from "../screen";
import { IconButton } from "../ui/IconButton";
import { Toolbar, ToolbarGroup } from "../ui/Toolbar";

type Props = {
  ref?: Ref<HTMLElement>;
  /** What it is, for screen readers, and on phones as its heading. */
  label: string;
  /** Leads back to the calendar. */
  onClose: () => void;
  /** The shortcut that does the same. */
  shortcut?: string;
  /** Buttons at the start of the bar. */
  actions?: ReactNode;
  /** The name also shows on computers. */
  named?: boolean;
  /** Its name is the heading of the page on phones. Otherwise something in it is. */
  heads?: boolean;
  /** Space at the bottom that something covers, in pixels. */
  covered?: number;
  children: ReactNode;
};

/** An event or its form: next to the calendar, in its place, or on all of a phone. */
export function Panel({ ref, label, onClose, shortcut, actions, named = false, heads = false, covered = 0, children }: Props) {
  const phone = useScreen() === "phone";
  const Name = phone && heads ? "h1" : "h2";
  return (
    <aside
      ref={ref}
      tabIndex={-1}
      aria-label={label}
      data-panel
      style={{ paddingBottom: covered || undefined }}
      className="flex min-h-0 w-full min-w-0 flex-col border-line bg-surface-read text-14 outline-none max-md:text-15 lg:box-border lg:w-100 lg:shrink-0 lg:border-l"
    >
      {phone ? (
        <header data-bar className="box-content flex h-15 shrink-0 items-center border-b border-line bg-surface-side px-1.5">
          <IconButton icon="back" label={t.calendar.back} shortcut={shortcut} onClick={onClose} />
          <Name className="ml-1 min-w-0 flex-1 truncate text-15 font-semibold">{label}</Name>
          {actions}
        </header>
      ) : (
        <Toolbar label={label}>
          {named && <h2 className="min-w-0 truncate pl-2.5 text-16 font-bold wide:pl-1">{label}</h2>}
          {actions && <ToolbarGroup>{actions}</ToolbarGroup>}
          <IconButton icon="close" label={t.close} shortcut={shortcut} onClick={onClose} className="ml-auto" />
        </Toolbar>
      )}
      {children}
    </aside>
  );
}
