// The second factor: codes from an app, and recovery codes.

/** What an app reads in the QR code. Names have nothing that would need to be escaped, see ValidateName in internal/auth. See github.com/google/google-authenticator/wiki/Key-Uri-Format. */
export const appLink = (user: string, key: string) => `otpauth://totp/Scrinium:${user}?secret=${key}&issuer=Scrinium`;

/** For people who type the key. */
export const inGroups = (key: string) => key.match(/.{1,4}/g)?.join(" ") ?? "";

/** A file with recovery codes, for a link. */
export const asFile = (title: string, codes: string[]) => `data:text/plain;charset=utf-8,${encodeURIComponent(`${title}\n\n${codes.join("\n")}\n`)}`;
