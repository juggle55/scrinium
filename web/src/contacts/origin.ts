import { useCallback } from "react";
import { useQuery } from "@tanstack/react-query";
import { buttonOf } from "../accounts.ts";
import type { AddressBook } from "../api";
import { addressBooksQuery, davAccountsQuery } from "../queries";
import { colorOf } from "../ui/Avatar";
import { initials } from "./contacts.ts";

/** Whose contacts are in an address book: those of an account, or of someone who shares them. */
export type BookOrigin = { /** The same for all address books of one. */ key: string; name: string; initials: string; symbol?: string; picture?: string; color: string; book: AddressBook };

/** Finds whose an address book is. */
export function useBookOrigin(): (id: number) => BookOrigin | undefined {
  const accounts = useQuery(davAccountsQuery).data;
  const books = useQuery(addressBooksQuery).data?.addressBooks;
  return useCallback(
    (id) => {
      const book = books?.find((b) => b.id === id);
      if (book?.owner) {
        const { name } = book.owner;
        return { key: `of ${name}`, name, initials: initials({ name, firstName: "", lastName: "" }), color: colorOf(name), book };
      }
      const account = accounts?.find((a) => a.id === book?.accountId);
      return book && account && { key: `in ${account.id}`, name: account.name, ...buttonOf(account), book };
    },
    [accounts, books],
  );
}
