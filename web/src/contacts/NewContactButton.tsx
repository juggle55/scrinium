import { useQuery } from "@tanstack/react-query";
import { t } from "../i18n";
import { addressBooksQuery } from "../queries";
import { useCollections } from "../useShares";
import { usePageState } from "../router";
import { Button } from "../ui/Button";
import { openForm, type PageState } from "./edit.ts";

/** Opens the form for a new contact. Missing if there is no address book to write into. */
export function useNewContact(): (() => void) | undefined {
  const login = useCollections("addressbook");
  const books = useQuery({ ...addressBooksQuery, enabled: login }).data?.addressBooks;
  return login && books?.some((b) => !b.readOnly) ? () => openForm({}) : undefined;
}

/** Above the address books, where the mail has "New message". */
export function NewContactButton({ className }: { className?: string }) {
  const create = useNewContact();
  const { form } = usePageState<PageState>() ?? {};
  return create ? (
    <Button kind="main" icon="add" aria-keyshortcuts="c" disabled={!!form && form.edit === undefined} onClick={create} className={`text-15 ${className}`}>
      {t.contactForm.create}
    </Button>
  ) : null;
}
