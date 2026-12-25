import { useShades } from "../themes";
import { Dot } from "./Dot";

/** The name of an account above a message, in its colour. */
export function Tag({ color, children, className = "" }: { color: string; children: string; className?: string }) {
  return (
    <span
      className={`inline-flex h-6 max-w-40 items-center gap-1.5 rounded-full px-2.5 text-12 font-semibold max-md:h-6.5 ${className}`}
      style={useShades()(color).tag}
    >
      <Dot color={color} />
      <span className="truncate">{children}</span>
    </span>
  );
}
