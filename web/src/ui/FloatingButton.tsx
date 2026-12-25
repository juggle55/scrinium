import type { ComponentProps } from "react";
import { Icon } from "./Icon";
import type { IconName } from "./icons.ts";

type Props = ComponentProps<"button"> & { icon: IconName; children: string };

/** On phones: what the page is for, above everything else. It needs a parent with "relative", which ends above the bar at the bottom. */
export function FloatingButton({ icon, children, className = "", ...rest }: Props) {
  return (
    <button
      type="button"
      className={`absolute right-4 bottom-4 z-10 flex h-14 items-center gap-2.5 rounded-card bg-accent px-5 text-15 font-semibold text-on-accent shadow-float disabled:opacity-50 ${className}`}
      {...rest}
    >
      <Icon name={icon} />
      {children}
    </button>
  );
}
