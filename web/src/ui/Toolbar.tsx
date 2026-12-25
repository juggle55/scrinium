import type { ReactNode } from "react";
import { t } from "../i18n";
import { moveFocus } from "./focus.ts";
import { IconButton } from "./IconButton";
import { Menu, type MenuItem } from "./Menu";

type Props = {
  /** What the buttons are about. */
  label: string;
  /** ToolbarGroups, and anything else that belongs into the bar. */
  children: ReactNode;
  /** What is behind the three dots at the end. */
  more?: MenuItem[];
  /** On phones, at the bottom: evenly spread, without lines. */
  bottom?: boolean;
  className?: string;
};

/** A bar of buttons above a message, a form or a view. The arrow keys move in it. */
export function Toolbar({ label, children, more = [], bottom = false, className = "" }: Props) {
  return (
    <div
      role="toolbar"
      aria-label={label}
      onKeyDown={moveFocus}
      data-bottom={bottom || undefined}
      className={`flex shrink-0 items-center border-line ${
        bottom ? "box-content h-17 justify-around border-t bg-surface-side px-2 pb-[env(safe-area-inset-bottom)] *:contents" : "box-content h-15 border-b px-1.5 wide:px-4"
      } ${className}`}
    >
      {children}
      {more.length > 0 && (
        <Menu items={more} label={t.blocks.more} above={bottom} className={bottom ? "!flex" : "ml-auto"}>
          {(trigger) => <IconButton icon="more" label={t.blocks.more} {...trigger} />}
        </Menu>
      )}
    </div>
  );
}

/** Buttons that belong together. There is a line between two groups. */
export const ToolbarGroup = ({ children }: { children: ReactNode }) => (
  <div className="flex shrink-0 items-center gap-1 not-first:before:mx-1 wide:not-first:before:mr-1.5 wide:not-first:before:ml-2.5 not-first:before:h-7 not-first:before:w-px not-first:before:bg-line-short in-data-bottom:before:!hidden">
    {children}
  </div>
);
