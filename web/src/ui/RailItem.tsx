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
  /** While it does what it is for: the icon turns. */
  busy?: boolean;
  /** Something is wrong with it. Part of what screen readers say, and shown on hover. */
  alert?: string;
};

/** An entry of the narrow bar on the left, or of the accounts on top of the drawer. */
export function RailItem({ label, icon, tone = "plain", children, current = false, inRow = false, count = 0, countLabel = "", busy = false, alert, className = "", ...rest }: Props) {
  return (
    <button
      type="button"
      aria-label={[label, count > 0 && countLabel, alert].filter(Boolean).join(", ")}
      title={alert ? `${label}\n${alert}` : label}
      aria-busy={busy || undefined}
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
        {children ?? (icon && <Icon name={icon} className={busy ? "animate-spin motion-reduce:animate-pulse" : ""} />)}
        {count > 0 && (
          <span className="absolute -top-1 -right-1.5">
            <Count small label="">
              {count}
            </Count>
          </span>
        )}
        {alert && (
          <span aria-hidden className="absolute -right-1 -bottom-1 flex size-5 items-center justify-center rounded-full border-2 border-(--around,var(--surface-rail)) bg-danger text-11 leading-none font-bold text-on-danger">
            !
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
