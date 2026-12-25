import type { ReactNode, Ref } from "react";
import { t } from "../i18n";
import { useScreen } from "../screen";
import { IconButton } from "../ui/IconButton";
import { Toolbar, ToolbarGroup } from "../ui/Toolbar";

type Props = {
  ref?: Ref<HTMLElement>;
  /** What it is, for screen readers, and on phones as its heading. */
  label: string;
  /** It is what the page is about, and takes all the room there is. Otherwise it is next to that, 400 px wide. */
  main?: boolean;
  /** Where closing it leads, such as "Back to the calendar". */
  back: string;
  onClose: () => void;
  /** How computers offer that: with a cross at the end, an arrow at the start, or not at all. Phones always have the arrow. */
  exit?: "cross" | "arrow" | "none";
  /** The shortcut that does the same. */
  shortcut?: string;
  /** Buttons at the start of the bar, and on phones at its end. */
  actions?: ReactNode;
  /** The name also shows on computers. */
  named?: boolean;
  /** Its name is the heading of the page, next to the page only on phones. Otherwise something in it is. */
  heads?: boolean;
  /** Space at the bottom that something covers, in pixels. */
  covered?: number;
  children: ReactNode;
};

/** An event, a contact or a form: next to the page, in its place, or on all of a phone. */
export function Panel({ ref, label, main = false, back, onClose, exit = "cross", shortcut, actions, named = false, heads = false, covered = 0, children }: Props) {
  const phone = useScreen() === "phone";
  const Name = (phone || main) && heads ? "h1" : "h2";
  const Region = main ? "main" : "aside";
  const bare = exit === "none" && !actions;
  const arrow = <IconButton icon="back" label={back} shortcut={shortcut} onClick={onClose} />;
  return (
    <Region
      ref={ref}
      tabIndex={-1}
      aria-label={label}
      data-panel
      style={{ paddingBottom: covered || undefined }}
      className={`flex min-h-0 w-full min-w-0 flex-col bg-surface-read text-14 outline-none max-md:text-15 ${main ? "flex-1" : "border-line lg:box-border lg:w-100 lg:shrink-0 lg:border-l"}`}
    >
      {phone ? (
        <header data-bar className="box-content flex h-15 shrink-0 items-center border-b border-line bg-surface-side px-1.5">
          {arrow}
          <Name tabIndex={-1} className="ml-1 min-w-0 flex-1 truncate text-15 font-semibold outline-none">{label}</Name>
          {actions}
        </header>
      ) : bare ? (
        <header data-bar className="box-content flex h-15 shrink-0 items-center border-b border-line px-6 wide:px-10">
          <Name tabIndex={-1} className="min-w-0 truncate text-20 font-bold outline-none">
            {label}
          </Name>
        </header>
      ) : (
        <Toolbar label={label}>
          {exit === "arrow" && <ToolbarGroup>{arrow}</ToolbarGroup>}
          {named && <Name tabIndex={-1} className="min-w-0 truncate pl-2.5 text-16 font-bold outline-none wide:pl-1">{label}</Name>}
          {actions && <ToolbarGroup>{actions}</ToolbarGroup>}
          {exit === "cross" && <IconButton icon="close" label={t.close} shortcut={shortcut} onClick={onClose} className="ml-auto" />}
        </Toolbar>
      )}
      {children}
    </Region>
  );
}
