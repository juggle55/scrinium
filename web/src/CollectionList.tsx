import { useMutation } from "@tanstack/react-query";
import { t, type CollectionTexts } from "./i18n";
import { Icon, Lock } from "./parts";
import { errorText } from "./ui";

type Item = { id: number; name: string; hidden: boolean; readOnly: boolean };

type Props<T extends Item> = {
  title: string;
  texts: CollectionTexts;
  items: T[];
  /** A CSS colour for those that have one. */
  color?: (item: T) => string;
  /** Shows the result at once, and what the server says later. */
  onHide: (item: T, hidden: boolean) => Promise<unknown>;
  onCreate: () => void;
  onChange: (item: T) => void;
};

const iconButton = "shrink-0 rounded-md p-1.5 text-zinc-500 hover:bg-zinc-200 hover:text-zinc-900 dark:hover:bg-zinc-700 dark:hover:text-zinc-100";

/** Calendars or address books in the sidebar, to hide, show and change them. */
export default function CollectionList<T extends Item>({ title, texts, items, color, onHide, onCreate, onChange }: Props<T>) {
  const hide = useMutation({ mutationFn: ({ item, hidden }: { item: T; hidden: boolean }) => onHide(item, hidden) });
  return (
    <section aria-label={title} className="pt-4">
      <div className="flex items-center justify-between pr-1 pl-3">
        <h2 className="text-xs font-medium text-zinc-500">{title}</h2>
        <button type="button" aria-label={texts.create} title={texts.create} onClick={onCreate} className={iconButton}>
          <Icon path="M12 5v14M5 12h14" className="h-4 w-4" />
        </button>
      </div>
      {items.map((item) => (
        <div key={item.id} className="flex items-center rounded-md pr-1 text-sm hover:bg-zinc-200/60 dark:hover:bg-zinc-800">
          <label className="flex min-w-0 flex-1 cursor-pointer items-center gap-2 py-1 pl-3">
            <input type="checkbox" checked={!item.hidden} onChange={(e) => hide.mutate({ item, hidden: !e.target.checked })} />
            {color && <span className="h-2.5 w-2.5 shrink-0 rounded-full" style={{ backgroundColor: color(item) }} />}
            <span className={`min-w-0 truncate ${item.hidden ? "text-zinc-500" : ""}`} title={item.name}>
              {item.name}
            </span>
          </label>
          {item.readOnly && <Lock label={t.davLogin.readOnly} />}
          <button
            type="button"
            aria-label={texts.changeOne({ name: item.name })}
            title={texts.change}
            onClick={() => onChange(item)}
            className={iconButton}
          >
            <Icon path="M4 20h4L19 9l-4-4L4 16v4z" className="h-3.5 w-3.5" />
          </button>
        </div>
      ))}
      {hide.isError && (
        <p role="alert" className={`px-3 py-1 text-xs ${errorText}`}>
          {t.notSaved({ reason: hide.error.message })}
        </p>
      )}
    </section>
  );
}
