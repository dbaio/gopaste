// Checks that the browser's encryption (src/lib/crypto.ts) matches the Go
// one (internal/seal) byte for byte, on the vectors the Go tests generate.
// Run with: npm test (Node 22.18+ runs TypeScript as is).
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { test } from 'node:test';
import {
  ITERATIONS,
  accessKey,
  decodeKey,
  decodeManifest,
  deriveKeys,
  encodeManifest,
  fromB64url,
  newSeed,
  open,
  seal,
  toB64url,
} from '../src/lib/crypto.ts';

interface Vector {
  name: string;
  seed: string;
  password: string;
  access: string;
  password_proof?: string;
  nonce: string;
  aad: string;
  plaintext: string;
  blob: string;
}

const file = JSON.parse(readFileSync(new URL('../../internal/seal/testdata/vectors.json', import.meta.url), 'utf8')) as {
  iterations: number;
  vectors: Vector[];
};

test('same PBKDF2 rounds as Go', () => assert.equal(file.iterations, ITERATIONS));

for (const v of file.vectors) {
  test(`vector: ${v.name}`, async () => {
    const seed = decodeKey(v.seed);
    assert.ok(seed);
    const keys = await deriveKeys(seed, v.password);
    assert.equal(toB64url(keys.access), v.access);
    assert.equal(toB64url(await accessKey(seed)), v.access);
    assert.equal(keys.password ? toB64url(keys.password) : undefined, v.password_proof);

    const plain = fromB64url(v.plaintext);
    assert.equal(toB64url(await seal(keys, plain, v.aad, fromB64url(v.nonce))), v.blob);
    assert.deepEqual(await open(keys, fromB64url(v.blob), v.aad), plain);
    await assert.rejects(open(keys, fromB64url(v.blob), v.aad + 'x'));
  });
}

test('manifests round-trip, padded', async () => {
  const m = encodeManifest({ text: 'olá ⚡', files: [{ name: 'a.txt', type: 'text/plain', size: 2 }], mask: true });
  assert.equal(m.length % 256, 0);
  assert.deepEqual(decodeManifest(m), { v: 1, text: 'olá ⚡', files: [{ name: 'a.txt', type: 'text/plain', size: 2 }], mask: true });
  assert.equal(encodeManifest({ text: '' }).length, 256);
  assert.throws(() => decodeManifest(new TextEncoder().encode('{"v":2,"text":""}')));
});

test('keys', () => {
  const seed = newSeed();
  assert.deepEqual(decodeKey(toB64url(seed)), seed);
  for (const bad of ['', toB64url(seed).slice(1), toB64url(seed) + 'A', toB64url(seed).replace(/./, '+')]) {
    assert.equal(decodeKey(bad), null, bad);
  }
});
