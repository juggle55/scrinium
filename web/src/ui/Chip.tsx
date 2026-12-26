import type { ComponentProps } from "react";

type Props = ComponentProps<"button"> & {
  /** Whether it is chosen. Without it, it does something instead. */
  pressed?: boolean;
};

/**
 * A filter, or one of several views. It looks smaller than it is: the space above and
 * below belongs to it, too.
 */
export function Chip({ pressed, className = "", children, ...rest }: Props) {
  return (
    <button
      type="button"
      aria-pressed={pressed}
      className={`relative h-7.5 shrink-0 rounded-full border px-3 text-13 whitespace-nowrap before:absolute before:inset-x-0 before:-inset-y-2 disabled:opacity-50 max-md:h-8 max-md:px-3.5 max-md:before:-inset-y-2.5 ${
        pressed ? "border-0 bg-accent font-semibold text-on-accent" : "border-line-strong text-text enabled:hover:bg-selected/50"
      } ${className}`}
      {...rest}
    >
      {children}
    </button>
  );
}
