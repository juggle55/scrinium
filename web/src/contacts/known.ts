import { useMemo } from "react";
import { useQuery } from "@tanstack/react-query";
import { api, type ContactDetails } from "../api";
import { contactsQuery } from "../queries";
import { createStore } from "../store";
import { useCollections } from "../useShares";
import { findByAddress } from "./contacts.ts";

/** Versions of contacts that were changed here, by their id. */
const changed = createStore<Record<number, string>>({});
/** Photos of this contact are loaded again, also where nobody knows its version. */
export const photoChanged = ({ id, etag }: Pick<ContactDetails, "id" | "etag">) => changed.set({ ...changed.get(), [id]: etag });

/** The browser keeps a photo as long as its address stays the same. What is behind the "#" stays in the browser. */
export function usePhotoUrl() {
  const versions = changed.use();
  return (id: number, version = versions[id]) => api.getContactPhotoUrl(id) + (version ? `#${encodeURIComponent(version)}` : "");
}

/** The address of the photo that the contact with this mail address has. */
export function usePhoto(addr: string): string | undefined {
  const login = useCollections("addressbook");
  const photoUrl = usePhotoUrl();
  const contacts = useQuery({ ...contactsQuery, enabled: login && addr !== "" }).data;
  const contact = useMemo(() => (addr && contacts ? findByAddress(contacts, addr) : undefined), [contacts, addr]);
  return contact?.hasPhoto ? photoUrl(contact.id) : undefined;
}
