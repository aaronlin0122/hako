import { m } from '@/paraglide/messages';

/**
 * Browser side of passkeys. The server sends options in WebAuthn's JSON form
 * and takes the credential back as PublicKeyCredential.toJSON(); the
 * browser's own JSON helpers do the conversion.
 */

/** Whether this browser, on this page, can use passkeys at all. */
export function passkeysSupported(): boolean {
  return (
    window.isSecureContext &&
    typeof PublicKeyCredential !== 'undefined' &&
    typeof PublicKeyCredential.parseCreationOptionsFromJSON === 'function'
  );
}

/** Ask the authenticator for a new passkey. */
export async function createPasskey(options: Record<string, unknown>): Promise<Record<string, unknown>> {
  const publicKey = PublicKeyCredential.parseCreationOptionsFromJSON(
    options as unknown as PublicKeyCredentialCreationOptionsJSON,
  );
  return answer(await navigator.credentials.create({ publicKey }));
}

/** Ask the authenticator to sign in with one of its passkeys. */
export async function signInWithPasskey(options: Record<string, unknown>): Promise<Record<string, unknown>> {
  const publicKey = PublicKeyCredential.parseRequestOptionsFromJSON(
    options as unknown as PublicKeyCredentialRequestOptionsJSON,
  );
  return answer(await navigator.credentials.get({ publicKey }));
}

function answer(cred: Credential | null): Record<string, unknown> {
  if (!(cred instanceof PublicKeyCredential)) throw new DOMException('no credential', 'NotAllowedError');
  return cred.toJSON() as unknown as Record<string, unknown>;
}

/**
 * A message for an error the browser raised: empty when the user just
 * cancelled, undefined when the error came from somewhere else.
 */
export function passkeyError(err: unknown): string | undefined {
  if (!(err instanceof DOMException)) return undefined;
  if (err.name === 'NotAllowedError' || err.name === 'AbortError') return '';
  if (err.name === 'InvalidStateError') return m.passkey_already_here();
  return m.passkey_unsupported();
}
