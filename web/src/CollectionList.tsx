import { useMutation } from "@tanstack/react-query";
import { t, type CollectionTexts } from "./i18n";
import { Lock } from "./parts";
import { errorText } from "./ui/classes";
import { Icon } from "./ui/Icon";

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

const iconButton = "shrink-0 rounded-control p-1.5 text-muted hover:bg-selected/50 hover:text-text";

/** Calendars or address books in the sidebar, to hide, show and change them. */
export default function CollectionList<T extends Item>({ title, texts, items, color, onHide, onCreate, onChange }: Props<T>) {
  const hide = useMutation({ mutationFn: ({ item, hidden }: { item: T; hidden: boolean }) => onHide(item, hidden) });
  return (
    <section aria-label={title} className="pt-4">
      <div className="flex items-center justify-between pr-1 pl-3">
        <h2 className="text-12 font-medium text-muted">{title}</h2>
        <button type="button" aria-label={texts.create} title={texts.create} onClick={onCreate} className={iconButton}>
          <Icon name="add" size={16} />
        </button>
      </div>
      {items.map((item) => (
        <div key={item.id} className="flex items-center rounded-control pr-1 text-14 hover:bg-selected/50">
          <label className="flex min-w-0 flex-1 cursor-pointer items-center gap-2 py-1 pl-3">
            <input type="checkbox" checked={!item.hidden} onChange={(e) => hide.mutate({ item, hidden: !e.target.checked })} />
            {color && <span className="h-2.5 w-2.5 shrink-0 rounded-full" style={{ backgroundColor: color(item) }} />}
            <span className={`min-w-0 truncate ${item.hidden ? "text-muted" : ""}`} title={item.name}>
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
            <Icon name="drafts" size={14} />
          </button>
        </div>
      ))}
      {hide.isError && (
        <p role="alert" className={`px-3 py-1 text-12 ${errorText}`}>
          {t.notSaved({ reason: hide.error.message })}
        </p>
      )}
    </section>
  );
}
