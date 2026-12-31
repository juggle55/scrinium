import type { ReactNode } from "react";
import { useRestOpensDrawer } from "./dragging";
import { MenuButton } from "./frame/MenuButton";
import { t } from "./i18n";
import { layoutOf } from "./place.ts";
import { openDrawer, useDrawer } from "./router";
import { useScreen } from "./screen";
import { Icon } from "./ui/Icon";

type Props = {
  title: string;
  /** Next to the title, or below it on phones. */
  detail?: string;
  /** A message is open, whose subject is the heading of the page then. */
  below?: boolean;
  /** What the title opens where there is no column: the folders, unless it is something else. */
  opens?: string;
  /** At the end of the line with the title. */
  actions?: ReactNode;
  /** Below the title. On phones, only the actions are there. */
  children?: ReactNode;
};

/** The top of a list. Where the folders have no column, the title or the menu opens them. */
export function ListHead({ title, detail, below = false, opens = t.frame.folders, actions, children }: Props) {
  const screen = useScreen();
  const open = useDrawer();
  const rest = useRestOpensDrawer();
  const { column } = layoutOf(screen, "mail");
  const Heading = below ? "h2" : "h1";
  if (screen === "phone") {
    return (
      <header data-bar className="flex h-15 shrink-0 items-center border-b border-line bg-surface-side px-3.5 box-content">
        <MenuButton />
        <div className="ml-1 min-w-0 flex-1">
          <Heading className="truncate text-18 leading-[1.375rem] font-bold">{title}</Heading>
          {detail && <p className="truncate text-12 text-muted">{detail}</p>}
        </div>
        {/* Without anything in it, it would only pull the title over the edge. */}
        <div className="-mr-2 flex shrink-0 empty:hidden">{actions}</div>
      </header>
    );
  }
  return (
    <header data-bar className="@container shrink-0 pt-2.5">
      <div className="mb-1 flex min-h-11 items-center gap-2.5 px-4.5">
        <Heading className={`min-w-0 truncate text-20 font-bold ${column ? "" : "-ml-2"}`}>
          {column ? (
            title
          ) : (
            <button {...rest} type="button" data-menu aria-haspopup="dialog" aria-expanded={open} title={opens} onClick={openDrawer} className="flex h-11 max-w-full items-center gap-1.5 rounded-control px-2 hover:bg-selected/50">
              <span className="truncate">{title}</span>
              <Icon name="chevronDown" size={16} />
            </button>
          )}
        </Heading>
        {/* In a narrow list there is only room for the title. The rail has the account and the number. */}
        {detail && <span className="min-w-0 flex-1 truncate pt-1 text-13 text-muted @max-[20rem]:sr-only">{detail}</span>}
        {actions && <div className="-mr-2 ml-auto flex shrink-0 empty:hidden">{actions}</div>}
      </div>
      {children}
    </header>
  );
}
