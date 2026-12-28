import { icons, type IconName } from "./icons.ts";

/** Lines are 1.8 units, and thicker where there is little to see. */
const strokes: Partial<Record<IconName, number>> = { back: 2.2, chevronDown: 2.2, chevronRight: 2.2, more: 2.6 };

type Props = {
  name: IconName;
  /** In pixels: 20, 18 in lists, 16 for arrows. */
  size?: number;
  /** How thick the lines are, in units, where the usual is too thin. */
  stroke?: number;
  /** For a set star. */
  filled?: boolean;
  /** For screen readers. Without it, what is around the icon has to say it. */
  label?: string;
  className?: string;
};

/** A drawing of lines in the colour of the text around it. */
export function Icon({ name, size = 20, stroke, filled = false, label, className = "" }: Props) {
  return (
    <svg
      {...(label ? { role: "img", "aria-label": label } : { "aria-hidden": true })}
      viewBox="0 0 24 24"
      width={size}
      height={size}
      fill={filled ? "currentColor" : "none"}
      stroke="currentColor"
      strokeWidth={stroke ?? strokes[name] ?? (size < 14 ? 2.4 : 1.8)}
      strokeLinecap="round"
      strokeLinejoin="round"
      className={`shrink-0 ${className}`}
    >
      <path d={icons[name]} />
    </svg>
  );
}
