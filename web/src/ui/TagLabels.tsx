import { useShades } from "../themes";

export type TagLook = { name: string; color: string };

const most = 2;

/** The tags of a message in a list: two of them, small, and how many more there are. */
export function TagLabels({ tags, more }: { tags: TagLook[]; /** For screen readers, how many are left out. */ more?: string }) {
  const shades = useShades();
  const rest = tags.length - most;
  return (
    <span className="flex min-w-0 shrink-0 items-center gap-1" title={tags.map((x) => x.name).join(", ")}>
      {tags.slice(0, most).map((x) => (
        <span key={x.name} data-tag={x.name} style={shades(x.color).tag} className="max-w-22 truncate rounded-full px-1.5 text-11 leading-4 font-semibold">
          {x.name}
        </span>
      ))}
      {rest > 0 && (
        <span className="text-11">
          <span aria-hidden={!!more}>+{rest}</span>
          {more && <span className="sr-only">{more}</span>}
        </span>
      )}
    </span>
  );
}
