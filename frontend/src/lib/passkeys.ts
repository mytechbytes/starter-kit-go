// What the browser does with passkeys. The server speaks of binary values in base64url; the browser wants bytes.
import { msg, tr } from '@/lib/i18n'

type Json = Record<string, unknown>

const toBytes = (text: string) =>
  Uint8Array.from(atob(text.replace(/-/g, '+').replace(/_/g, '/')), (c) => c.charCodeAt(0))

const toText = (buffer: ArrayBuffer) =>
  btoa(String.fromCharCode(...new Uint8Array(buffer))).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '')

const named = (list: unknown) => (list as { id: string }[] | undefined)?.map((c) => ({ ...c, id: toBytes(c.id) }))

/** The options of a question, as navigator.credentials takes them. */
function asked(options: Json) {
  const key = options.publicKey as Json & { challenge: string; user?: { id: string } }
  return {
    ...key,
    challenge: toBytes(key.challenge),
    ...(key.user ? { user: { ...key.user, id: toBytes(key.user.id) } } : {}),
    ...(key.excludeCredentials ? { excludeCredentials: named(key.excludeCredentials) } : {}),
    ...(key.allowCredentials ? { allowCredentials: named(key.allowCredentials) } : {}),
  }
}

/** What the browser answered, with its bytes as text. */
function answered(credential: PublicKeyCredential) {
  const response = credential.response as AuthenticatorAttestationResponse & AuthenticatorAssertionResponse
  const out: Record<string, unknown> = { clientDataJSON: toText(response.clientDataJSON) }
  if (response.attestationObject) {
    out.attestationObject = toText(response.attestationObject)
    out.transports = response.getTransports?.() ?? []
  } else {
    out.authenticatorData = toText(response.authenticatorData)
    out.signature = toText(response.signature)
    if (response.userHandle) out.userHandle = toText(response.userHandle)
  }
  return {
    id: credential.id,
    rawId: toText(credential.rawId),
    type: credential.type,
    authenticatorAttachment: credential.authenticatorAttachment ?? undefined,
    clientExtensionResults: credential.getClientExtensionResults(),
    response: out,
  }
}

/** Why the browser did not answer, in words. */
function problem(error: unknown) {
  const name = error instanceof Error ? error.name : ''
  if (name === 'InvalidStateError') return new Error(tr(msg('This device has a passkey for your account already.')))
  // Cancelled, timed out and refused all look alike, on purpose.
  return new Error(tr(msg('The passkey was not used. Try again when you are ready.')))
}

async function answer(ask: () => Promise<Credential | null>) {
  let credential: Credential | null
  try {
    credential = await ask()
  } catch (error) {
    throw problem(error)
  }
  if (!credential) throw problem(undefined)
  return answered(credential as PublicKeyCredential)
}

/** Kept together so that a test can stand in for the browser. */
export const passkeys = {
  supported: () => typeof window.PublicKeyCredential === 'function' && navigator.credentials !== undefined,
  create: (options: Json) => answer(() => navigator.credentials.create({ publicKey: asked(options) as unknown as PublicKeyCredentialCreationOptions })),
  get: (options: Json) => answer(() => navigator.credentials.get({ publicKey: asked(options) as unknown as PublicKeyCredentialRequestOptions })),
}
