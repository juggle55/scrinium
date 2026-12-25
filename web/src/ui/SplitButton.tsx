import { buttonKinds } from "./Button";
import { Icon } from "./Icon";
import type { IconName } from "./icons.ts";
import { Menu, type MenuItem } from "./Menu";

type Props = {
  icon?: IconName;
  children: string;
  onClick: () => void;
  disabled?: boolean;
  shortcut?: string;
  /** Other ways to do the same. Without any, it is an ordinary button. */
  items: MenuItem[];
  /** The name of the menu and of the arrow that opens it. */
  menuLabel: string;
  /** Which edge the menu is at. */
  align?: "left" | "right";
  className?: string;
};

/** The main button of a page, with an arrow for other ways: "New message", "Send". */
export function SplitButton({ icon, children, onClick, disabled, shortcut, items, menuLabel, align, className = "" }: Props) {
  const half = `flex min-h-11 items-center justify-center font-semibold disabled:opacity-50 max-md:min-h-12 ${buttonKinds.main}`;
  return (
    <Menu items={items} label={menuLabel} align={align} className={className}>
      {(trigger) => (
        <>
          <button
            type="button"
            disabled={disabled}
            aria-keyshortcuts={shortcut}
            onClick={onClick}
            className={`${half} min-w-0 flex-1 gap-2 px-4 text-15 ${items.length > 0 ? "rounded-l-control pr-3" : "rounded-control"}`}
          >
            {icon && <Icon name={icon} size={18} />}
            <span className="truncate">{children}</span>
          </button>
          {items.length > 0 && (
            <button
              type="button"
              disabled={disabled}
              aria-label={menuLabel}
              title={menuLabel}
              {...trigger}
              className={`${half} relative w-11 shrink-0 rounded-r-control before:absolute before:inset-y-2.5 before:left-0 before:w-px before:bg-on-accent/30 max-md:w-12`}
            >
              <Icon name="chevronDown" size={16} />
            </button>
          )}
        </>
      )}
    </Menu>
  );
}
