import type { ComponentProps } from "react";
import { Icon } from "./Icon";
import type { IconName } from "./icons.ts";

/** Also for the two halves of a SplitButton. */
export const buttonKinds = {
  main: "bg-accent text-on-accent enabled:hover:bg-accent/90",
  plain: "border border-line-strong text-text enabled:hover:bg-selected/50 enabled:active:bg-selected",
  danger: "bg-danger text-on-danger enabled:hover:bg-danger/90",
};

type Props = ComponentProps<"button"> & {
  /** main: what the page is for, at most one of them. danger: deletes for good. */
  kind?: keyof typeof buttonKinds;
  icon?: IconName;
};

export function Button({ kind = "plain", icon, className = "", children, ...rest }: Props) {
  return (
    <button
      type="button"
      className={`inline-flex min-h-11 items-center justify-center gap-2 rounded-control px-4 text-14 font-semibold disabled:opacity-50 max-md:min-h-12 max-md:text-15 ${buttonKinds[kind]} ${className}`}
      {...rest}
    >
      {icon && <Icon name={icon} size={18} />}
      {children}
    </button>
  );
}
