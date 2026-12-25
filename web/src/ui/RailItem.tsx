import type { ComponentProps, ReactNode } from "react";
import { Count } from "./Count";
import { Icon } from "./Icon";
import type { IconName } from "./icons.ts";
import { tones, type Tone } from "./tones.ts";

type Props = Omit<ComponentProps<"button">, "children"> & {
  /** Shown on hover, and what screen readers say. For an account, its name and address. */
  label: string;
  /** An icon, or an Avatar as children. */
  icon?: IconName;
  tone?: Tone;
  children?: ReactNode;
  /** The one that is open. */
  current?: boolean;
  /** Without the marker at the edge, for the row in the drawer. */
  inRow?: boolean;
  count?: number;
  countLabel?: string;
};

/** An entry of the narrow bar on the left, or of the accounts on top of the drawer. */
export function RailItem({ label, icon, tone = "plain", children, current = false, inRow = false, count = 0, countLabel = "", className = "", ...rest }: Props) {
  return (
    <button
      type="button"
      aria-label={count > 0 ? `${label}, ${countLabel}` : label}
      title={label}
      aria-current={current ? "page" : undefined}
      className={`group relative flex shrink-0 items-center justify-center ${inRow ? "size-12" : "h-11 w-full"} ${className}`}
      {...rest}
    >
      {current && !inRow && <span aria-hidden className="absolute left-0 h-8 w-1 rounded-r-full bg-accent" />}
      <span
        className={`relative flex size-11 items-center justify-center ${children ? "rounded-full" : "rounded-rail"} ${
          current && !children ? "bg-accent text-on-accent" : `${tones[tone]} group-hover:bg-selected group-disabled:opacity-40`
        } ${current && children && inRow ? "ring-2 ring-accent" : ""}`}
      >
        {children ?? (icon && <Icon name={icon} />)}
        {count > 0 && (
          <span className="absolute -top-1 -right-1.5">
            <Count small label="">
              {count}
            </Count>
          </span>
        )}
      </span>
    </button>
  );
}

/** A line between groups of entries. */
export const RailLine = ({ inRow = false }: { inRow?: boolean }) => (
  <span aria-hidden className={`shrink-0 self-center bg-line-short ${inRow ? "h-8 w-px" : "h-px w-8"}`} />
);
