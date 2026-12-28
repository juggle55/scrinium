import { useMutation } from "@tanstack/react-query";
import { FoldSection, type Fold } from "./FoldSection";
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
  /** The name to show, if it is not just that. */
  label?: (item: T) => string;
  /** The colour of those that have one. */
  color?: (item: T) => string;
  /** Shows the result at once, and what the server says later. */
  onHide: (item: T, hidden: boolean) => Promise<unknown>;
  /** Both are missing for what others share. */
  onCreate?: () => void;
  onChange?: (item: T) => void;
  /** What is wrong with one, below its name. */
  trouble?: (item: T) => string | undefined;
  /** What is wrong with all of them. */
  note?: string;
  fold: Fold;
};

/** Calendars or address books in the column, to hide, show and change them. */
export default function CollectionList<T extends Item>({ title, texts, items, label = (item) => item.name, color, onHide, onCreate, onChange, trouble, note, fold }: Props<T>) {
  const hide = useMutation({ mutationFn: ({ item, hidden }: { item: T; hidden: boolean }) => onHide(item, hidden) });
  return (
    <FoldSection
      title={title}
      fold={fold}
      create={onCreate && { label: texts.create, run: onCreate }}
      note={note}
      below={
        hide.isError && (
          <p role="alert" className={`px-2.5 py-1 text-12 ${errorText}`}>
            {t.notSaved({ reason: hide.error.message })}
          </p>
        )
      }
    >
      {items.map((item) => (
        <div key={item.id}>
          <div className="flex items-center rounded-row pl-2.5 hover:bg-selected/50">
            <Check checked={!item.hidden} onChange={(e) => hide.mutate({ item, hidden: !e.target.checked })} className="flex-1">
              {color && <Dot color={color(item)} size={10} />}
              <span className={`min-w-0 truncate ${item.hidden ? "text-muted" : ""}`} title={label(item)}>
                {label(item)}
              </span>
            </Check>
            {item.readOnly && <Lock label={t.collections.readOnly} />}
            {onChange ? (
              <IconButton icon="drafts" iconSize={16} label={texts.changeOne({ name: item.name })} tone="plain" onClick={() => onChange(item)} />
            ) : (
              item.readOnly && <span className="w-3" />
            )}
          </div>
          {trouble?.(item) && <p className={`pr-2.5 pb-1 pl-9 text-12 ${errorText}`}>{trouble(item)}</p>}
        </div>
      ))}
    </FoldSection>
  );
}
