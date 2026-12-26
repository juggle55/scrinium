import { useShades } from "../themes";
import { Dot } from "./Dot";
import { Icon } from "./Icon";

type Props = {
  color: string;
  children: string;
  /** It belongs to someone else, who shares it. */
  shared?: boolean;
  /** More than there is room for. Screen readers get it instead of the name. */
  title?: string;
  className?: string;
};

/** The name of an account above a message, in its colour. */
export function Tag({ color, children, shared = false, title, className = "" }: Props) {
  return (
    <span
      className={`inline-flex h-6 max-w-40 items-center gap-1.5 rounded-full px-2.5 text-12 font-semibold max-md:h-6.5 ${className}`}
      style={useShades()(color).tag}
      title={title}
    >
      {shared ? <Icon name="shared" size={12} /> : <Dot color={color} />}
      <span aria-hidden={!!title} className="truncate">
        {children}
      </span>
      {title && <span className="sr-only">{title}</span>}
    </span>
  );
}
