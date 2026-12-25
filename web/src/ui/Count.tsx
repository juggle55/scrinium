type Props = {
  children: number;
  /** For screen readers: "12 unread". */
  label: string;
  /** badge: unread messages. strong: the same per account. quiet: a number that needs no attention. */
  kind?: "badge" | "strong" | "quiet";
  /** On top of an icon, where there is little room. */
  small?: boolean;
  className?: string;
};

const kinds = { badge: "rounded-full bg-count text-center text-on-count", strong: "", quiet: "font-normal text-muted" };

/** A number next to a name or on an icon. */
export function Count({ children, label, kind = "badge", small = false, className = "" }: Props) {
  const size = kind !== "badge" ? "text-12" : small ? "min-w-5 px-1 text-11 leading-4.5" : "min-w-9 px-2 text-12 leading-5";
  return (
    <span className={`shrink-0 font-bold tabular-nums ${kinds[kind]} ${size} ${className}`}>
      <span aria-hidden>{small && children > 99 ? "99+" : children}</span>
      <span className="sr-only">{label}</span>
    </span>
  );
}
