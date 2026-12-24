// Talking to the browser about passkeys. The server checks everything.

import { api, type PasskeyAssertion, type PasskeyRequest } from "./api";
import { t } from "./i18n";

/** Whether this browser can use passkeys here. Without https, it does not offer them. */
export const passkeysSupported = () => window.isSecureContext && "PublicKeyCredential" in window && "credentials" in navigator;

const toText = (data: ArrayBuffer) =>
  btoa(Array.from(new Uint8Array(data), (b) => String.fromCharCode(b)).join(""))
    .replaceAll("+", "-")
    .replaceAll("/", "_")
    .replace(/=+$/, "");

const toBytes = (text: string) => Uint8Array.from(atob(text.replaceAll("-", "+").replaceAll("_", "/")), (c) => c.charCodeAt(0));

const known = (ids: string[]) => ids.map((id) => ({ type: "public-key" as const, id: toBytes(id) }));

/** How long the device waits for the user. The server forgets the challenge after five minutes. */
const patience = 4 * 60_000;

async function use(request: PasskeyRequest, options: Pick<CredentialRequestOptions, "mediation" | "signal"> = {}): Promise<PasskeyAssertion> {
  const credential = (await navigator.credentials.get({
    ...options,
    publicKey: {
      challenge: toBytes(request.challenge),
      rpId: request.rpId,
      allowCredentials: known(request.allowed),
      userVerification: "required",
      timeout: patience,
    },
  })) as PublicKeyCredential;
  const response = credential.response as AuthenticatorAssertionResponse;
  return {
    id: toText(credential.rawId),
    clientData: toText(response.clientDataJSON),
    authenticatorData: toText(response.authenticatorData),
    signature: toText(response.signature),
    userHandle: response.userHandle ? toText(response.userHandle) : "",
  };
}

export const loginWithPasskey = async () => api.loginPasskey(await use(await api.askPasskey()));

/** Lets the browser suggest passkeys in the field for the name, until the signal comes. */
export async function suggestPasskeys(signal: AbortSignal) {
  if (!(await PublicKeyCredential.isConditionalMediationAvailable?.())) {
    return undefined;
  }
  const request = await api.askPasskey();
  return signal.aborted ? undefined : api.loginPasskey(await use(request, { mediation: "conditional", signal }));
}

export const confirmWithPasskey = async () => api.confirm({ passkey: await use(await api.askConfirmation()) });

export async function addPasskey(name: string) {
  const request = await api.askNewPasskey();
  const credential = (await navigator.credentials.create({
    publicKey: {
      challenge: toBytes(request.challenge),
      rp: { id: request.rpId, name: "Scrinium" },
      user: { id: toBytes(request.userHandle), name: request.userName, displayName: request.userName },
      pubKeyCredParams: request.algorithms.map((alg) => ({ type: "public-key", alg })),
      excludeCredentials: known(request.existing),
      // The passkey has to know whose it is, because nobody enters a name.
      authenticatorSelection: { residentKey: "required", requireResidentKey: true, userVerification: "required" },
      attestation: "none",
      timeout: patience,
    },
  })) as PublicKeyCredential;
  const response = credential.response as AuthenticatorAttestationResponse;
  const publicKey = response.getPublicKey();
  if (!publicKey) {
    throw new Error(t.passkeys.unknownKind);
  }
  await api.addPasskey({
    name,
    passkey: {
      id: toText(credential.rawId),
      clientData: toText(response.clientDataJSON),
      authenticatorData: toText(response.getAuthenticatorData()),
      publicKey: toText(publicKey),
      algorithm: response.getPublicKeyAlgorithm(),
    },
  });
}

/** What browsers say themselves is in their own words, and usually long. */
export function explainPasskeyError(err: Error): string {
  switch (err.name) {
    case "NotAllowedError": // cancelled, too late, or there is none: they do not tell which
      return t.passkeys.cancelled;
    case "InvalidStateError":
      return t.passkeys.already;
    case "SecurityError":
      return t.passkeys.wrongAddress;
    default:
      return err.message;
  }
}
