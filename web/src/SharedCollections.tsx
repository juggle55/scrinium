import { api, type CollectionOwner } from "./api";
import CollectionList from "./CollectionList";
import { t, type CollectionTexts } from "./i18n";
import { reloadShares } from "./queries";
import { byOwner } from "./shared.ts";

type Item = { id: number; name: string; hidden: boolean; readOnly: boolean; owner?: CollectionOwner };

type Props<T extends Item> = {
  texts: CollectionTexts;
  /** All of them. One's own are left out. */
  items: T[];
  color?: (item: T) => string;
  /** Shows at once that something is hidden, or there again. */
  hideNow: (item: T, hidden: boolean, save: () => Promise<unknown>) => Promise<unknown>;
};

/** The calendars or address books that others share, below one's own, by whose they are. */
export function SharedCollections<T extends Item>({ texts, items, color, hideNow }: Props<T>) {
  return byOwner(items).map(({ owner, items }) => (
    <CollectionList
      key={owner.name}
      title={t.received.fromOwner({ owner: owner.name })}
      note={owner.stopped ? t.received.states.stoppedDav({ owner: owner.name }) : undefined}
      texts={texts}
      items={items}
      color={color}
      onHide={(item, hidden) => hideNow(item, hidden, () => api.changeReceived(item.owner!.shareId, { hidden })).finally(reloadShares)}
    />
  ));
}
