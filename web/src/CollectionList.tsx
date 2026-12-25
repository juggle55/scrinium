import { useMutation } from "@tanstack/react-query";
import { t, type CollectionTexts } from "./i18n";
import { Lock } from "./parts";
import { errorText } from "./ui/classes";
import { Dot } from "./ui/Dot";
import { Check } from "./ui/Field";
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
  onCreate: () => void;
  onChange: (item: T) => void;
};

/** Calendars or address books in the column, to hide, show and change them. */
export default function CollectionList<T extends Item>({ title, texts, items, color, onHide, onCreate, onChange }: Props<T>) {
  const hide = useMutation({ mutationFn: ({ item, hidden }: { item: T; hidden: boolean }) => onHide(item, hidden) });
  return (
    <section aria-label={title} className="pt-2">
      <div className="flex items-center justify-between pl-2.5">
        <h2 className="text-13 font-semibold text-muted">{title}</h2>
        <IconButton icon="add" iconSize={18} label={texts.create} tone="plain" onClick={onCreate} />
      </div>
      {items.map((item) => (
        <div key={item.id} className="flex items-center rounded-row pl-2.5 hover:bg-selected/50">
          <Check checked={!item.hidden} onChange={(e) => hide.mutate({ item, hidden: !e.target.checked })} className="flex-1">
            {color && <Dot color={color(item)} size={10} />}
            <span className={`min-w-0 truncate ${item.hidden ? "text-muted" : ""}`} title={item.name}>
              {item.name}
            </span>
          </Check>
          {item.readOnly && <Lock label={t.davLogin.readOnly} />}
          <IconButton icon="drafts" iconSize={16} label={texts.changeOne({ name: item.name })} tone="plain" onClick={() => onChange(item)} />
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
