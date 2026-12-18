import { test } from 'node:test'
import assert from 'node:assert/strict'
import {
  decryptBackup,
  encryptBackup,
  generateIdentity,
  isEncryptedBackup,
  restoreIdentity,
} from '../src/lib/keys.js'

test('Argon2id backup round-trips and restores the exact Ed25519 identity', async () => {
  const identity = await generateIdentity()
  const backup = await encryptBackup(identity.privateB64, 'correct horse battery staple', identity.publicHex)

  assert.equal(isEncryptedBackup(backup), true)
  assert.match(backup, /^yantr encrypted backup v2$/m)
  assert.match(backup, /^kdf: argon2id$/m)
  assert.match(backup, /^m: 19456$/m)
  assert.match(backup, /^t: 2$/m)
  assert.match(backup, /^p: 1$/m)

  const decrypted = await decryptBackup(backup, 'correct horse battery staple')
  assert.equal(decrypted, identity.privateB64)

  const restored = await restoreIdentity(backup, 'correct horse battery staple')
  assert.deepEqual(restored, identity)

  await assert.rejects(
    () => decryptBackup(backup, 'wrong password here'),
    /Wrong password or corrupted backup file/,
  )
})

test('decryptBackup rejects tampered Argon2id parameters and unknown KDFs', async () => {
  const identity = await generateIdentity()
  const backup = await encryptBackup(identity.privateB64, 'strong-passphrase', identity.publicHex)

  await assert.rejects(
    () => decryptBackup(backup.replace(/^m: 19456$/m, 'm: 999999'), 'strong-passphrase'),
    /Invalid backup parameter: m/,
  )
  await assert.rejects(
    () => decryptBackup(backup.replace(/^t: 2$/m, 't: 50'), 'strong-passphrase'),
    /Invalid backup parameter: t/,
  )
  await assert.rejects(
    () => decryptBackup(backup.replace(/^p: 1$/m, 'p: 8'), 'strong-passphrase'),
    /Invalid backup parameter: p/,
  )
  await assert.rejects(
    () => decryptBackup(backup.replace(/^kdf: argon2id$/m, 'kdf: pbkdf2'), 'strong-passphrase'),
    /Unsupported backup KDF/,
  )
})
