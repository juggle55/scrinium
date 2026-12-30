import type { ComponentProps } from "react";
import { buttonKinds } from "./Button";
import { Icon } from "./Icon";
import type { IconName } from "./icons.ts";
import { tones, type Tone } from "./tones.ts";

type Props = Omit<ComponentProps<"button">, "children"> & {
  icon: IconName;
  /** What it does: its name for screen readers, and shown on hover. */
  label: string;
  /** The key that does the same, such as "e". */
  shortcut?: string;
  tone?: Tone;
  /** danger: red as a whole, next to buttons with words, for what deletes for good. */
  kind?: "danger";
  /** For a set star. */
  filled?: boolean;
  /** For something that is on or off. */
  pressed?: boolean;
  iconSize?: number;
};

/** A button that is only an icon. 44 px on computers, 48 on phones. */
export function IconButton({ icon, label, shortcut, tone = "text", kind, filled, pressed, iconSize, className = "", ...rest }: Props) {
  return (
    <button
      type="button"
      aria-label={label}
      title={shortcut ? `${label} (${shortcut})` : label}
      aria-keyshortcuts={shortcut}
      aria-pressed={pressed}
      className={`flex size-11 shrink-0 items-center justify-center rounded-control disabled:opacity-40 max-md:size-12 ${
        kind ? buttonKinds[kind] : `hover:bg-selected/50 active:bg-selected disabled:hover:bg-transparent aria-pressed:bg-selected ${tones[tone]}`
      } ${className}`}
      {...rest}
    >
      <Icon name={icon} size={iconSize} filled={filled} className={iconSize ? "" : "max-md:size-5.5"} />
    </button>
  );
}
