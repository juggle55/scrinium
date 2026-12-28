import { useRef, type PointerEvent } from "react";
import { Icon } from "./Icon";
import type { IconName } from "./icons.ts";
import { Menu, type MenuItem } from "./Menu";

type Props = {
  icon: IconName;
  /** What it creates. */
  label: string;
  onClick: () => void;
  disabled?: boolean;
  shortcut?: string;
  /** Other ways to do the same. Without any, there is no arrow. */
  items?: MenuItem[];
  menuLabel?: string;
  /** In the rail, only one button is a stop for the Tab key. */
  tabIndex?: number;
};

/** How long a finger has to stay, in milliseconds. */
const longPress = 500;

/**
 * On top of the rail: creates what the open part is for. A small arrow, a right click and a long press open
 * the menu with other ways. The arrow is small because the other two need no aim.
 */
export function CreateButton({ icon, label, onClick, disabled, shortcut, items = [], menuLabel = "", tabIndex }: Props) {
  const timer = useRef(0);
  const held = useRef(false);
  const more = items.length > 0;
  return (
    <Menu items={items} label={menuLabel} align="left" className="mx-auto w-11 shrink-0">
      {(trigger) => {
        const open = () => !trigger["aria-expanded"] && trigger.onClick();
        const press = (e: PointerEvent) => {
          held.current = false;
          window.clearTimeout(timer.current);
          // Not every phone and tablet says "contextmenu" by itself.
          if (more && !disabled && e.pointerType === "touch") {
            timer.current = window.setTimeout(() => {
              held.current = true;
              open();
            }, longPress);
          }
        };
        const release = () => window.clearTimeout(timer.current);
        return (
          <>
            <button
              type="button"
              aria-label={label}
              title={shortcut ? `${label} (${shortcut})` : label}
              aria-keyshortcuts={shortcut}
              disabled={disabled}
              tabIndex={tabIndex}
              onPointerDown={press}
              onPointerUp={release}
              onPointerLeave={release}
              onPointerCancel={release}
              onContextMenu={(e) => {
                if (more && !disabled) {
                  e.preventDefault();
                  release();
                  held.current ||= (e.nativeEvent as globalThis.PointerEvent).pointerType === "touch";
                  open();
                }
              }}
              onClick={() => {
                // The end of a long press is no click.
                if (!held.current) {
                  onClick();
                }
                held.current = false;
              }}
              className="flex size-11 touch-manipulation items-center justify-center rounded-rail bg-accent text-on-accent select-none [-webkit-touch-callout:none] not-disabled:hover:bg-accent/90 disabled:opacity-50"
            >
              <Icon name={icon} />
            </button>
            {more && (
              <button
                type="button"
                aria-label={menuLabel}
                title={menuLabel}
                disabled={disabled}
                tabIndex={tabIndex}
                {...trigger}
                data-also // for the tests: what is larger next to it does the same
                className="absolute -right-1.5 -bottom-1.5 flex size-6 items-center justify-center rounded-full border border-line-strong bg-surface-raised text-text hover:bg-selected disabled:opacity-50"
              >
                <Icon name="chevronDown" size={12} />
              </button>
            )}
          </>
        );
      }}
    </Menu>
  );
}
