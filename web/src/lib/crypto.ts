// End-to-end encryption, exactly as internal/seal does it in Go (the scheme
// is described there). The key lives in the link's #fragment, which browsers
// never send to the server: what reaches the server is ciphertext, and
// proofs that the caller has the link (and the password).
//
// No imports, and only syntax Node can strip: scripts/crypto.test.ts runs
// this file as it is against the Go test vectors.

export type Bytes = Uint8Array<ArrayBuffer>;

export const SEED_SIZE = 32;
export const ITERATIONS = 600_000;
export const NONCE_SIZE = 12;
export const OVERHEAD = NONCE_SIZE + 16;
export const MANIFEST_AAD = 'gopaste/v1 manifest';
export const fileAAD = (i: number): string => `gopaste/v1 file ${i}`;
const PADDING = 256;

const utf8 = new TextEncoder();

export interface Keys {
  access: Bytes; // shows the server the link
  password: Bytes | null; // shows the server the password
  key: CryptoKey; // AES-256-GCM
}

export interface FileInfo {
  name: string;
  type?: string;
  size: number;
}

export interface Manifest {
  v: 1;
  text: string;
  files?: FileInfo[];
  mask?: boolean; // hide the text until the recipient asks to see it
}

/** Browsers only offer crypto.subtle on https:// pages (and localhost). */
export const canEncrypt = (): boolean => !!globalThis.crypto?.subtle;

function subtle(): SubtleCrypto {
  if (!canEncrypt()) throw new Error('Encryption needs a secure page: open this site over https://');
  return crypto.subtle;
}

export function randomBytes(n: number): Bytes {
  return crypto.getRandomValues(new Uint8Array(n));
}

export const newSeed = (): Bytes => randomBytes(SEED_SIZE);

async function hkdf(ikm: Bytes, info: string): Promise<Bytes> {
  const base = await subtle().importKey('raw', ikm, 'HKDF', false, ['deriveBits']);
  const bits = await subtle().deriveBits({ name: 'HKDF', hash: 'SHA-256', salt: new Uint8Array(0), info: utf8.encode(info) }, base, 256);
  return new Uint8Array(bits);
}

async function pbkdf2(password: string, salt: Bytes): Promise<Bytes> {
  const base = await subtle().importKey('raw', utf8.encode(password.normalize('NFC')), 'PBKDF2', false, ['deriveBits']);
  const bits = await subtle().deriveBits({ name: 'PBKDF2', hash: 'SHA-256', salt, iterations: ITERATIONS }, base, 256);
  return new Uint8Array(bits);
}

/** The access key alone: cheap, for looking a secret up before opening it. */
export const accessKey = (seed: Bytes): Promise<Bytes> => hkdf(seed, 'gopaste/v1 access');

/** All the keys of a seed and a password ("" for none). The password costs 600 000 PBKDF2 rounds. */
export async function deriveKeys(seed: Bytes, password = ''): Promise<Keys> {
  if (seed.length !== SEED_SIZE) throw new Error('malformed key');
  const access = await accessKey(seed);
  let ikm = seed;
  let proof: Bytes | null = null;
  if (password !== '') {
    const pw = await pbkdf2(password, seed);
    ikm = new Uint8Array(seed.length + pw.length);
    ikm.set(seed);
    ikm.set(pw, seed.length);
    proof = await hkdf(pw, 'gopaste/v1 password');
  }
  const raw = await hkdf(ikm, 'gopaste/v1 encryption');
  const key = await subtle().importKey('raw', raw, 'AES-GCM', false, ['encrypt', 'decrypt']);
  return { access, password: proof, key };
}

/** Encrypts plain for its role (MANIFEST_AAD or fileAAD(i)): nonce, then ciphertext and tag. */
export async function seal(keys: Keys, plain: Bytes, aad: string, nonce: Bytes = randomBytes(NONCE_SIZE)): Promise<Bytes> {
  const ct = new Uint8Array(await subtle().encrypt({ name: 'AES-GCM', iv: nonce, additionalData: utf8.encode(aad) }, keys.key, plain));
  const out = new Uint8Array(NONCE_SIZE + ct.length);
  out.set(nonce);
  out.set(ct, NONCE_SIZE);
  return out;
}

export async function open(keys: Keys, blob: Bytes, aad: string): Promise<Bytes> {
  if (blob.length < OVERHEAD) throw new Error('The secret could not be decrypted');
  try {
    const plain = await subtle().decrypt(
      { name: 'AES-GCM', iv: blob.subarray(0, NONCE_SIZE), additionalData: utf8.encode(aad) },
      keys.key,
      blob.subarray(NONCE_SIZE),
    );
    return new Uint8Array(plain);
  } catch {
    throw new Error('The secret could not be decrypted');
  }
}

/** The manifest as JSON, padded with spaces to a multiple of 256 bytes so a short secret's length doesn't show. */
export function encodeManifest(m: Omit<Manifest, 'v'>): Bytes {
  const body: Manifest = { v: 1, text: m.text };
  if (m.files?.length) body.files = m.files;
  if (m.mask) body.mask = true;
  const raw = utf8.encode(JSON.stringify(body));
  const out = new Uint8Array(Math.max(1, Math.ceil(raw.length / PADDING)) * PADDING).fill(0x20);
  out.set(raw);
  return out;
}

export function decodeManifest(b: Bytes): Manifest {
  const m = JSON.parse(new TextDecoder().decode(b)) as Manifest;
  if (m?.v !== 1 || typeof m.text !== 'string') throw new Error('This secret was made by a newer version');
  return m;
}

export function toB64url(b: Uint8Array): string {
  let s = '';
  for (let i = 0; i < b.length; i += 0x8000) s += String.fromCharCode(...b.subarray(i, i + 0x8000));
  return btoa(s).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '');
}

/** Standard base64, as Go's JSON encodes []byte. */
export function fromB64(s: string): Bytes {
  const bin = atob(s);
  const out = new Uint8Array(bin.length);
  for (let i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i);
  return out;
}

export const fromB64url = (s: string): Bytes => fromB64(s.replace(/-/g, '+').replace(/_/g, '/'));

/** A seed or proof from a link or the server: exactly 32 bytes, unpadded base64url. */
export function decodeKey(s: string): Bytes | null {
  if (!/^[A-Za-z0-9_-]{43}$/.test(s)) return null;
  try {
    const b = fromB64url(s);
    return b.length === SEED_SIZE ? b : null;
  } catch {
    return null;
  }
}
