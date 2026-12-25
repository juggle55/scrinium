import { useMemo } from "react";
import { useQuery } from "@tanstack/react-query";
import { api } from "../api";
import { contactsQuery } from "../queries";
import { useCollections } from "../useShares";
import { findByAddress } from "./contacts.ts";

/** The address of the photo that the contact with this mail address has. */
export function usePhoto(addr: string): string | undefined {
  const login = useCollections("addressbook");
  const contacts = useQuery({ ...contactsQuery, enabled: login && addr !== "" }).data;
  return useMemo(() => {
    const contact = addr && contacts && findByAddress(contacts, addr);
    return contact && contact.hasPhoto ? api.getContactPhotoUrl(contact.id) : undefined;
  }, [contacts, addr]);
}
