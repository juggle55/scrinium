import { useQuery } from "@tanstack/react-query";
import { t } from "../i18n";
import { addressBooksQuery } from "../queries";
import { useCollections } from "../useShares";
import { usePageState } from "../router";
import { CreateButton } from "../ui/CreateButton";
import { openForm, type PageState } from "./edit.ts";

/** Opens the form for a new contact. Missing if there is no address book to write into. */
export function useNewContact(): (() => void) | undefined {
  const login = useCollections("addressbook");
  const books = useQuery({ ...addressBooksQuery, enabled: login }).data?.addressBooks;
  return login && books?.some((b) => !b.readOnly) ? () => openForm({}) : undefined;
}

/** On top of the rail, where the mail has "New message". */
export function NewContactButton() {
  const create = useNewContact();
  const { form } = usePageState<PageState>() ?? {};
  return create ? (
    <CreateButton icon="add" label={t.contactForm.create} shortcut="c" tabIndex={-1} disabled={!!form && form.edit === undefined} onClick={create} />
  ) : null;
}
