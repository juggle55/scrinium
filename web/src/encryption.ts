// The keys for encrypted mail, without the browser.

import type { KeyList, OtherKey, OwnKey } from "./apiTypes.ts";
import { takePeople } from "./people.ts";

/** A fingerprint in groups, as people compare it. */
export const inFours = (fingerprint: string) => fingerprint.match(/.{1,4}/g)?.join(" ") ?? "";

/** The user's key for an address, the newest first. */
export const ownKeyFor = (keys: KeyList | undefined, address: string | undefined): OwnKey | undefined =>
  address ? keys?.own.find((k) => k.addresses.includes(address.toLowerCase())) : undefined;

/** Those of the recipients for whom nothing can be encrypted. What is still being typed does not count. */
export function withoutKey(keys: KeyList, ...typed: string[]): string[] {
  const all = typed.flatMap((text) => takePeople(text, true).people.map((p) => p.addr.toLowerCase()));
  const known = (address: string) => keys.others.some((k: OtherKey) => k.address === address && k.usable) || !!ownKeyFor(keys, address);
  return [...new Set(all)].filter((address) => !known(address));
}
