import { api, type AddressBook } from "../api";
import CollectionDialog from "../CollectionDialog";
import { useLocked } from "../davStatus";
import { t } from "../i18n";
import { reloadContacts } from "../queries";
import { useForNew } from "../useShares";

/** Creates an address book, or changes and deletes one. */
export default function AddressBookDialog({ addressBook, accountId }: { addressBook?: AddressBook; accountId?: number }) {
  const before = { name: addressBook?.name ?? "", readOnly: !!addressBook?.readOnly };
  const accounts = useForNew(accountId);
  const locked = useLocked(addressBook?.accountId);
  return (
    <CollectionDialog
      texts={t.addressBook}
      before={before}
      serverReadOnly={addressBook?.serverReadOnly}
      locked={locked}
      accounts={addressBook ? undefined : accounts}
      onSave={({ name }, changed, accountId) =>
        addressBook
          ? api.updateAddressBook(addressBook.id, changed)
          : api.createAddressBook({ accountId, name })
      }
      onRemove={addressBook && ((name) => api.deleteAddressBook(addressBook.id, { name }))}
      share={addressBook && { kind: "addressbook", id: addressBook.id, name: addressBook.name }}
      exportUrl={addressBook && api.exportAddressBookUrl(addressBook.id)}
      onChanged={reloadContacts}
    />
  );
}
