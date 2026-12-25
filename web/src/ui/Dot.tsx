import { useShades } from "../themes";

type Props = {
  /** The colour of an account. Without it, the dot is the one for unread messages. */
  color?: string;
  /** In pixels. */
  size?: number;
  /** For screen readers, if nothing around it says the same. */
  label?: string;
  className?: string;
};

/** A dot for an account, in a shade that can be seen on every surface, or for what is unread. */
export function Dot({ color, size = 8, label, className = "" }: Props) {
  const shades = useShades();
  return (
    <span
      {...(label ? { role: "img", "aria-label": label, title: label } : { "aria-hidden": true })}
      className={`inline-block shrink-0 rounded-full ${color === undefined ? "bg-unread" : ""} ${className}`}
      style={{ width: size, height: size, backgroundColor: color === undefined ? undefined : shades(color).dot }}
    />
  );
}
