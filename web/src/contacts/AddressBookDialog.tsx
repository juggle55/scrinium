import { api, type AddressBook } from "../api";
import CollectionDialog from "../CollectionDialog";
import { t } from "../i18n";
import { reloadContacts } from "../queries";

/** Creates an address book, or renames and deletes one. */
export default function AddressBookDialog({ addressBook }: { addressBook?: AddressBook }) {
  return (
    <CollectionDialog
      texts={t.addressBook}
      before={{ name: addressBook?.name ?? "" }}
      onSave={({ name }) => (addressBook ? api.updateAddressBook(addressBook.id, { name }) : api.createAddressBook({ name }))}
      onRemove={addressBook && ((name) => api.deleteAddressBook(addressBook.id, { name }))}
      exportUrl={addressBook && api.exportAddressBookUrl(addressBook.id)}
      onChanged={reloadContacts}
    />
  );
}
