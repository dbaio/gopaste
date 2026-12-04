// Passwords to read out or type: no 0/O, 1/l/I. 16 characters from 56 is
// about 93 bits.
const ALPHABET = 'ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789';

export function generatePassword(groups = 4, size = 4): string {
  const out: string[] = [];
  const limit = 256 - (256 % ALPHABET.length); // no modulo bias
  while (out.length < groups * size) {
    for (const b of crypto.getRandomValues(new Uint8Array(32))) {
      if (b < limit && out.length < groups * size) out.push(ALPHABET[b % ALPHABET.length]);
    }
  }
  const parts: string[] = [];
  for (let i = 0; i < out.length; i += size) parts.push(out.slice(i, i + size).join(''));
  return parts.join('-');
}
