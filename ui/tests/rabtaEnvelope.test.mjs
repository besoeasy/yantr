import { test } from 'node:test'
import assert from 'node:assert/strict'
import { ed25519 } from '@noble/curves/ed25519.js'
import {
  MAX_EVENT_BYTES,
  decryptEnvelope,
  encryptEnvelope,
  publishEvent,
  sharedSecret,
} from '../src/lib/rabta.js'

const seedA = Uint8Array.from({ length: 32 }, (_, i) => i + 1)
const seedB = Uint8Array.from({ length: 32 }, (_, i) => i + 33)
const pubB = ed25519.getPublicKey(seedB)

test('encryptEnvelope compresses plaintext into v2 padded buckets and round-trips', async () => {
  const shared = sharedSecret(seedA, pubB)
  const text = JSON.stringify({ hello: 'yantr', repeated: 'a'.repeat(4000) })
  const payload = await encryptEnvelope(shared, text)
  assert.equal(payload.v, 2)
  const ctBytes = Uint8Array.from(atob(payload.ciphertext), (c) => c.charCodeAt(0))
  assert.equal(ctBytes.length, 512 + 16)

  const plain = await decryptEnvelope(shared, payload)
  assert.equal(new TextDecoder().decode(plain), text)

  await assert.rejects(() => decryptEnvelope(shared, { ...payload, v: 1 }), /Unsupported/)
})

test('publishEvent rejects envelopes larger than MAX_EVENT_BYTES without calling fetch', async () => {
  const originalFetch = globalThis.fetch
  let calls = 0
  globalThis.fetch = async () => {
    calls++
    return new Response('{}', { status: 201 })
  }
  try {
    await assert.rejects(
      () =>
        publishEvent(['https://relay.test'], {
          id: 'big',
          data: { ciphertext: 'x'.repeat(MAX_EVENT_BYTES) },
        }),
      /limit/,
    )
    assert.equal(calls, 0)
  } finally {
    globalThis.fetch = originalFetch
  }
})
