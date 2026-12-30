import type { ReactNode } from "react";
import { useShades } from "../themes";
import { readableOn } from "../themes/color.ts";
import { Icon } from "./Icon";

type Props = {
  /** As a server or a user has chosen it. The box gets a shade that can be seen. */
  color: string;
  checked: boolean;
  /** Only some of several have it. */
  mixed?: boolean;
  onChange: (checked: boolean) => void;
  autoFocus?: boolean;
  children: ReactNode;
  className?: string;
};

/** Something with a colour that is shown or hidden: a box in this colour, with a tick, or only its border. */
export function ColorCheck({ color, checked, mixed = false, autoFocus, onChange, children, className = "" }: Props) {
  const shade = useShades()(color).dot;
  return (
    <label className={`flex min-h-11 min-w-0 cursor-pointer items-center gap-2.5 text-14 max-md:min-h-12 max-md:gap-3 max-md:text-15 ${checked ? "" : "text-muted"} ${className}`}>
      <span className="relative flex size-4.5 shrink-0 max-md:size-5">
        <input
          type="checkbox"
          checked={checked}
          autoFocus={autoFocus}
          ref={(box) => {
            if (box) {
              box.indeterminate = mixed && !checked;
            }
          }}
          onChange={(e) => onChange(e.target.checked)}
          className="size-full cursor-pointer appearance-none rounded-[5px] border-2 forced-colors:appearance-auto"
          style={{ borderColor: shade, backgroundColor: checked ? shade : "transparent" }}
        />
        {mixed && !checked && <span aria-hidden className="pointer-events-none absolute inset-x-1 top-1/2 h-0.5 -translate-y-1/2" style={{ backgroundColor: shade }} />}
        {checked && (
          <span aria-hidden className="pointer-events-none absolute inset-0 flex items-center justify-center forced-colors:hidden" style={{ color: readableOn(shade) }}>
            <Icon name="check" size={12} />
          </span>
        )}
      </span>
      {children}
    </label>
  );
}
