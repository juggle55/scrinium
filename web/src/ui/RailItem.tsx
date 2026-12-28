import type { ComponentProps } from "react";
import { Count } from "./Count";
import { Icon } from "./Icon";
import type { IconName } from "./icons.ts";
import { tones, type Tone } from "./tones.ts";

type Props = Omit<ComponentProps<"button">, "children"> & {
  /** Shown on hover, and what screen readers say. */
  label: string;
  icon: IconName;
  tone?: Tone;
  /** The one that is open. */
  current?: boolean;
  count?: number;
  countLabel?: string;
  /** While it does what it is for: the icon turns. */
  busy?: boolean;
  /** Something is wrong there. Part of what screen readers say, and shown on hover. */
  alert?: string;
};

/** An entry of the narrow bar on the left. The field behind the open one is faint, so there is a marker at the edge, too. */
export function RailItem({ label, icon, tone = "plain", current = false, count = 0, countLabel = "", busy = false, alert, className = "", ...rest }: Props) {
  return (
    <button
      type="button"
      aria-label={[label, count > 0 && countLabel, alert].filter(Boolean).join(", ")}
      title={alert ? `${label}\n${alert}` : label}
      aria-busy={busy || undefined}
      aria-current={current ? "page" : undefined}
      className={`group relative flex h-11 w-full shrink-0 items-center justify-center ${className}`}
      {...rest}
    >
      {current && <span aria-hidden className="absolute left-0 h-8 w-1 rounded-r-full bg-accent" />}
      <span className={`relative flex size-11 items-center justify-center rounded-rail group-disabled:opacity-40 ${tones[tone]} ${current ? "bg-selected" : "group-hover:bg-selected"}`}>
        <Icon name={icon} className={busy ? "animate-spin motion-reduce:animate-pulse" : ""} />
        {count > 0 && (
          <span className="absolute -top-1 -right-1.5">
            <Count small label="">
              {count}
            </Count>
          </span>
        )}
        {alert && <AlertMark />}
      </span>
    </button>
  );
}

/** At the corner of what has a problem. What it is has to be said in words, too. */
export const AlertMark = () => (
  <span aria-hidden className="absolute -right-1 -bottom-1 flex size-5 items-center justify-center rounded-full border-2 border-(--around,var(--surface-rail)) bg-danger text-11 leading-none font-bold text-on-danger">
    !
  </span>
);

/** A line between groups of entries. */
export const RailLine = () => <span aria-hidden className="h-px w-8 shrink-0 self-center bg-line-short" />;
