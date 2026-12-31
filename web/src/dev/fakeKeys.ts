// The part of the made-up API that has the keys for encrypted mail, see fakeApi.ts.

import type { Draft, KeyAddress, KeyFile, KeyList, KeyOffer, KeyPassphrase, KeyVerified, MessageDetail, NewKey, NewOtherKeys, OtherKey, OwnKey, Protection } from "../apiTypes.ts";
import { day, now, refused, text } from "./fakeData.ts";

/** What the tests can choose, see Options in fakeApi.ts. */
type Surroundings = {
  /** The user's own key: none, or whether it is open. */
  keys?: "locked" | "unlocked";
  otherKeys: string[];
  /** Messages with an envelope. Those that are encrypted can only be read once the key is open. */
  protections: Record<number, Protection>;
  offers: Record<number, KeyOffer>;
  secretKey: boolean;
  unconfirmed: () => boolean;
  changed: () => void;
};

/** The passphrase that opens the key. */
const passphrase = "correct horse battery";
const print = (n: number) => `${n}`.repeat(4).padStart(40, "0123456789ABCDEF");
export const publicKey = "-----BEGIN PGP PUBLIC KEY BLOCK-----\n\nmade up\n-----END PGP PUBLIC KEY BLOCK-----\n";

export function fakeKeys({ keys, otherKeys, protections, offers, secretKey, unconfirmed, changed }: Surroundings) {
  let last = 0;
  const own: OwnKey[] = [];
  const make = (addresses: string[], unlocked: boolean) => own.unshift({ id: ++last, fingerprint: print(last), addresses, createdAt: new Date(now - day).toISOString(), expires: "", unlocked, public: publicKey });
  if (keys) {
    make(["robin@example.org"], keys === "unlocked");
  }
  const others: OtherKey[] = [];
  const add = (address: string, source: OtherKey["source"], fingerprint = print(++last)) => {
    const known = others.find((k) => k.address === address);
    if (known) {
      Object.assign(known, { fingerprint, source, verified: false });
    } else {
      others.push({ id: ++last, address, fingerprint, source, verified: false, addedAt: new Date(now).toISOString(), usable: true });
    }
  };
  otherKeys.forEach((address) => add(address, "file"));
  const list = (): KeyList => ({ own: own.map((k) => ({ ...k })), others: others.map((k) => ({ ...k })).sort((a, b) => a.address.localeCompare(b.address)), ...(!secretKey && { problem: text("noKey", "Scrinium has no secret key.") }) });
  const done = () => (changed(), list());
  const open = () => own.some((k) => k.unlocked);
  const another = (address: string) => refused(409, { error: [{ code: "keyChanged", text: `There is another key for ${address} already.`, values: { address, before: "11111111", now: "22222222" } }] });
  const unlockFirst = () => refused(403, { error: text("unlockFirst", "Enter the passphrase of your key first.") });

  /** The answer of a route, or undefined if there is none. */
  function answer(method: string, path: string, _query: URLSearchParams, body: unknown): unknown {
    const id = Number(path.split("/").find((part) => /^\d+$/.test(part)));
    switch (`${method} ${path.replace(/\/\d+(?=\/|$)/g, "/#")}`) {
      case "GET /keys": return list();
      case "POST /keys": make((body as NewKey).addresses, true); return done();
      case "POST /keys/import":
        if (!(body as KeyFile).key.includes("PRIVATE KEY")) {
          return refused(400, { error: text("noKeyInFile", "There is no such key in it.") });
        }
        make(["old@example.org"], true);
        return done();
      case "POST /keys/unlock":
        if ((body as KeyPassphrase).passphrase !== passphrase) {
          return refused(400, { error: text("wrongPassphrase", "The passphrase does not fit.") });
        }
        own.forEach((k) => (k.unlocked = true));
        changed();
        return null;
      case "POST /keys/lock": own.forEach((k) => (k.unlocked = false)); changed(); return null;
      case "GET /keys/#/backup": return unconfirmed() ? refused(403, { error: text("confirmFirst", "Confirm first who you are.") }) : { key: "-----BEGIN PGP PRIVATE KEY BLOCK-----" };
      case "DELETE /keys/#":
        if (unconfirmed()) {
          return refused(403, { error: text("confirmFirst", "Confirm first who you are.") });
        }
        own.splice(own.findIndex((k) => k.id === id), 1);
        changed();
        return null;
      case "POST /keys/others": {
        const { key, messageId, replace } = body as NewOtherKeys;
        if (messageId) {
          if (offers[messageId].another && !replace) {
            return another("the sender");
          }
          delete offers[messageId];
          add("anna.bennett@example.org", "mail");
          return done();
        }
        if (!key?.includes("PUBLIC KEY")) {
          return refused(400, { error: text("noKeyInFile", "There is no such key in it.") });
        }
        if (others.some((k) => k.address === "file@example.org") && !replace) {
          return another("file@example.org");
        }
        add("file@example.org", "file");
        return done();
      }
      case "POST /keys/others/search": {
        const { address } = body as KeyAddress;
        if (address.startsWith("nobody")) {
          return refused(404, { error: text("keyNotPublished", "The domain does not publish a key.") });
        }
        add(address, "domain");
        return done();
      }
      case "PATCH /keys/others/#": Object.assign(others.find((k) => k.id === id)!, body as KeyVerified); changed(); return null;
      case "DELETE /keys/others/#": others.splice(others.findIndex((k) => k.id === id), 1); changed(); return null;
    }
    return undefined;
  }

  const closed = (id: number) => protections[id]?.state === "locked" && !open();
  return {
    answer,
    closed,
    unlockFirst,
    /** What the server refuses until the key is open. */
    mustUnlock: (d: Draft) => d.sign && !open(),
    /** Whether an answer starts encrypted. */
    secret: (id?: number) => !!id && !!protections[id]?.state,
    /** A message with what is known about its envelope. */
    protect(m: MessageDetail): MessageDetail {
      const p = protections[m.id];
      const out = { ...m, ...(offers[m.id] && !closed(m.id) && { senderKey: offers[m.id] }) };
      if (!p) {
        return out;
      }
      if (closed(m.id) || (p.state !== "" && p.state !== "locked" && p.state !== "open")) {
        return { ...out, text: "", earlierText: "", html: "", attachments: [], protection: { state: p.state, signature: "", verified: false } };
      }
      return { ...out, protection: { ...p, state: p.state === "" ? "" : "open" } };
    },
  };
}
