import { api, type AddressBook } from "../api";
import CollectionDialog from "../CollectionDialog";
import { t } from "../i18n";
import { reloadContacts } from "../queries";

/** Creates an address book, or changes and deletes one. */
export default function AddressBookDialog({ addressBook }: { addressBook?: AddressBook }) {
  const before = { name: addressBook?.name ?? "", readOnly: !!addressBook?.readOnly };
  return (
    <CollectionDialog
      texts={t.addressBook}
      before={before}
      serverReadOnly={addressBook?.serverReadOnly}
      onSave={({ name, readOnly }) =>
        addressBook
          ? api.updateAddressBook(addressBook.id, { ...(name !== before.name && { name }), ...(readOnly !== before.readOnly && { readOnly }) })
          : api.createAddressBook({ name })
      }
      onRemove={addressBook && ((name) => api.deleteAddressBook(addressBook.id, { name }))}
      share={addressBook && { kind: "addressbook", id: addressBook.id, name: addressBook.name }}
      exportUrl={addressBook && api.exportAddressBookUrl(addressBook.id)}
      onChanged={reloadContacts}
    />
  );
}
