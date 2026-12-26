import { useMutation } from "@tanstack/react-query";
import { t, type CollectionTexts } from "./i18n";
import { Lock } from "./parts";
import { errorText } from "./ui/classes";
import { Dot } from "./ui/Dot";
import { Check } from "./ui/Field";
import { Icon } from "./ui/Icon";
import { IconButton } from "./ui/IconButton";

type Item = { id: number; name: string; hidden: boolean; readOnly: boolean };

type Props<T extends Item> = {
  title: string;
  texts: CollectionTexts;
  items: T[];
  /** The colour of those that have one. */
  color?: (item: T) => string;
  /** Shows the result at once, and what the server says later. */
  onHide: (item: T, hidden: boolean) => Promise<unknown>;
  /** Both are missing for what others share. */
  onCreate?: () => void;
  onChange?: (item: T) => void;
  /** What is wrong with one, below its name. */
  trouble?: (item: T) => string | undefined;
  /** Below the title, also while the list is closed. */
  note?: string;
  /** The title opens and closes the list. */
  fold: { open: boolean; onToggle: () => void };
};

/** Calendars or address books in the column, to hide, show and change them. */
export default function CollectionList<T extends Item>({ title, texts, items, color, onHide, onCreate, onChange, trouble, note, fold }: Props<T>) {
  const hide = useMutation({ mutationFn: ({ item, hidden }: { item: T; hidden: boolean }) => onHide(item, hidden) });
  const { open, onToggle } = fold;
  return (
    <section aria-label={title} className="pt-2">
      <div className="flex items-center justify-between">
        <h2 className="min-w-0 flex-1 text-13 font-semibold text-muted">
          <button type="button" aria-expanded={open} onClick={onToggle} className="flex min-h-11 w-full items-center gap-2 rounded-row px-2.5 text-left hover:bg-selected/50 max-md:min-h-12">
            <span className="min-w-0 flex-1 truncate" title={title}>
              {title}
            </span>
            <Icon name={open ? "chevronDown" : "chevronRight"} size={16} />
          </button>
        </h2>
        {onCreate && <IconButton icon="add" iconSize={18} label={texts.create} tone="plain" onClick={onCreate} />}
      </div>
      {note && <p className={`px-2.5 pb-1 text-12 ${errorText}`}>{note}</p>}
      {(open ? items : []).map((item) => (
        <div key={item.id}>
          <div className="flex items-center rounded-row pl-2.5 hover:bg-selected/50">
            <Check checked={!item.hidden} onChange={(e) => hide.mutate({ item, hidden: !e.target.checked })} className="flex-1">
              {color && <Dot color={color(item)} size={10} />}
              <span className={`min-w-0 truncate ${item.hidden ? "text-muted" : ""}`} title={item.name}>
                {item.name}
              </span>
            </Check>
            {item.readOnly && <Lock label={t.davLogin.readOnly} />}
            {onChange ? (
              <IconButton icon="drafts" iconSize={16} label={texts.changeOne({ name: item.name })} tone="plain" onClick={() => onChange(item)} />
            ) : (
              item.readOnly && <span className="w-3" />
            )}
          </div>
          {trouble?.(item) && <p className={`pr-2.5 pb-1 pl-9 text-12 ${errorText}`}>{trouble(item)}</p>}
        </div>
      ))}
      {hide.isError && (
        <p role="alert" className={`px-2.5 py-1 text-12 ${errorText}`}>
          {t.notSaved({ reason: hide.error.message })}
        </p>
      )}
    </section>
  );
}
