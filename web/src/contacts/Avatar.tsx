import { useState } from "react";
import { api, type Contact } from "../api";
import { initials } from "./contacts.ts";

type Props = {
  contact: Pick<Contact, "id" | "name" | "firstName" | "lastName" | "hasPhoto">;
  /** Class names for the size. */
  size: string;
  /** Changes with the contact, so that a new photo is loaded. */
  version?: string;
  /** For screen readers. Without it, the photo is only decoration. */
  label?: string;
};

/** The photo of a contact, or the initials. */
export default function Avatar({ contact, size, version = "", label = "" }: Props) {
  const src = api.getContactPhotoUrl(contact.id) + (version && `#${encodeURIComponent(version)}`);
  const [failed, setFailed] = useState("");
  const shape = `${size} shrink-0 rounded-full bg-selected`;
  return contact.hasPhoto && failed !== src ? (
    <img key={src} src={src} alt={label} decoding="async" onError={() => setFailed(src)} className={`${shape} object-cover`} />
  ) : (
    <span aria-hidden className={`${shape} flex items-center justify-center font-medium text-text`}>
      {initials(contact)}
    </span>
  );
}
