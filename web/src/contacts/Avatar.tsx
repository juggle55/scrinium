import type { Contact } from "../api";
import { Avatar } from "../ui/Avatar";
import { initials } from "./contacts.ts";
import { usePhotoUrl } from "./known";

type Props = {
  contact: Pick<Contact, "id" | "name" | "firstName" | "lastName" | "hasPhoto">;
  /** The first mail address, for the colour: messages from there have the same. */
  address?: string;
  /** In pixels. */
  size: number;
  /** Changes with the contact, so that a new photo is loaded. */
  version?: string;
  /** Another photo than the one that is stored. */
  src?: string;
  /** For screen readers. Without it, the photo is only decoration. */
  label?: string;
};

/** The photo of a contact, or the initials. */
export default function ContactAvatar({ contact, address, size, version, src, label }: Props) {
  const photoUrl = usePhotoUrl();
  const photo = src ?? (contact.hasPhoto ? photoUrl(contact.id, version) : undefined);
  return <Avatar initials={initials(contact)} name={address?.toLowerCase() || contact.name} photo={photo} label={label} size={size} />;
}
