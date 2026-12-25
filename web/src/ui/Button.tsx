import type { ComponentProps, ReactNode } from "react";
import { Icon } from "./Icon";
import type { IconName } from "./icons.ts";

/** Also for the two halves of a SplitButton. */
export const buttonKinds = {
  main: "bg-accent text-on-accent not-disabled:hover:bg-accent/90",
  plain: "border border-line-strong text-text not-disabled:hover:bg-selected/50 not-disabled:active:bg-selected",
  danger: "bg-danger text-on-danger not-disabled:hover:bg-danger/90",
};

type Look = {
  /** main: what the page is for, at most one of them. danger: deletes for good. */
  kind?: keyof typeof buttonKinds;
  icon?: IconName;
};

const look = (kind: keyof typeof buttonKinds, className: string) =>
  `inline-flex min-h-11 items-center justify-center gap-2 rounded-control px-4 text-14 font-semibold disabled:opacity-50 max-md:min-h-12 max-md:text-15 ${buttonKinds[kind]} ${className}`;

const Content = ({ icon, children }: { icon?: IconName; children: ReactNode }) => (
  <>
    {icon && <Icon name={icon} size={18} />}
    {children}
  </>
);

export function Button({ kind = "plain", icon, className = "", children, ...rest }: ComponentProps<"button"> & Look) {
  return (
    <button type="button" className={look(kind, className)} {...rest}>
      <Content icon={icon}>{children}</Content>
    </button>
  );
}

/** Looks the same, and is a link, such as one that calls a number. */
export function LinkButton({ kind = "plain", icon, className = "", children, ...rest }: ComponentProps<"a"> & Look) {
  return (
    <a className={look(kind, className)} {...rest}>
      <Content icon={icon}>{children}</Content>
    </a>
  );
}
