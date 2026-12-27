import test from 'node:test'
import assert from 'node:assert/strict'
import {
  acceptHandshake,
  createHandshakeInit,
  finishHandshake,
  messageSid,
  sessionDecrypt,
  sessionEncrypt,
  __secureTestHelpers,
} from '../src/lib/secure.js'

const PKCS8_PREFIX = Uint8Array.from([
  0x30, 0x2e, 0x02, 0x01, 0x00, 0x30, 0x05, 0x06, 0x03, 0x2b, 0x65, 0x70,
  0x04, 0x22, 0x04, 0x20,
])

function identityFromSeedHex(seedHex, publicHex) {
  const seed = __secureTestHelpers.fromHex(seedHex)
  const pkcs8 = new Uint8Array(PKCS8_PREFIX.length + 32)
  pkcs8.set(PKCS8_PREFIX, 0)
  pkcs8.set(seed, PKCS8_PREFIX.length)
  return { publicHex, privateB64: __secureTestHelpers.b64(pkcs8) }
}

const panel = identityFromSeedHex(
  '11'.repeat(32),
  'd04ab232742bb4ab3a1368bd4615e4e6d0224ab71a016baf8520a332c9778737',
)
const node = identityFromSeedHex(
  '22'.repeat(32),
  'a09aa5f47a6759802ff955f8dc2d2a14a5c99d23be97f864127ff9383455a4f0',
)

test('secure handshake matches Go key schedule vector', () => {
  const init = {
    v: 2,
    kind: 'hs_init',
    sid: '00112233445566778899aabbccddeeff',
    from: panel.publicHex,
    to: node.publicHex,
    eph: '07a37cbc142093c8b755dc1b10e86cb426374ad16aa853ed0bdfc0b2b86d1c7c',
    enc: 'c3a8d6d8ca28c03934db591f3cb3e6f5a7eff8b33a41398c45a95c2919270e1d',
    nonce: 'a'.repeat(32),
    ts: 1000,
  }
  const resp = {
    v: 2,
    kind: 'hs_resp',
    sid: init.sid,
    from: node.publicHex,
    to: panel.publicHex,
    eph: '5714769d116bf76436ae74bc793d2c30ad1903c59ac5273805c7e2698b410c36',
    enc: '8c6e9b4b6b3b0b3fbbff7b5b44e7913d1f8eae5cea6486dfe097a2685f4ed718',
    nonce: 'b'.repeat(32),
    ts: 1001,
  }
  const aEphPriv = new Uint8Array(32)
  for (let i = 0; i < 32; i++) aEphPriv[i] = i + 1
  const keys = __secureTestHelpers.deriveKeys(panel, init, resp, aEphPriv, true)
  assert.equal(keys.keyA2B, 'e827edf300fe1164f7c896be9d6bc36d09f9620f2daea60767d217492b513d6d')
  assert.equal(keys.keyB2A, 'f034908a92c3609cbd825398eb4e255df2572de4943fc16f4a0517896a72dc77')
  assert.equal(keys.nonceA2B, '2a4b8a5a')
  assert.equal(keys.nonceB2A, 'fe69143a')
  assert.equal(
    keys.confirm,
    'QYHseAKrZDFYtMS745Of6XoMMDnfPGO2s0YIkasZWYRzyLbvnfb7YULhyrlnJiCMYtVoNJSDyTQ3sFMzPZOIbgngwM6RCpVIndekcL4A++16Ai2vWeVGs42V1ga757yv1g==',
  )
})

test('secure session round-trips encrypted messages and rejects replay', async () => {
  const now = Math.floor(Date.now() / 1000)
  const { frame: init, pending } = createHandshakeInit(panel, node.publicHex, now)
  const { frame: resp, session: nodeSession } = acceptHandshake(node, init, now + 1)
  const panelSession = finishHandshake(panel, pending, resp)
  assert.equal(panelSession.sid, nodeSession.sid)

  const plain = new TextEncoder().encode('{"kind":"state_tip","node_id":"abc"}')
  const data = await sessionEncrypt(panelSession, 'yantr/state-tip', plain)
  assert.equal(messageSid(data), panelSession.sid)
  const got = await sessionDecrypt(nodeSession, 'yantr/state-tip', data)
  assert.equal(new TextDecoder().decode(got), new TextDecoder().decode(plain))
  await assert.rejects(() => sessionDecrypt(nodeSession, 'yantr/state-tip', data), /Replayed/)
  await assert.rejects(
    () => sessionDecrypt(nodeSession, 'yantr/state-other', data),
    /Decryption failed|Replayed/,
  )

  const reply = await sessionEncrypt(nodeSession, 'yantr/cmd', new TextEncoder().encode('cmd'))
  const decoded = await sessionDecrypt(panelSession, 'yantr/cmd', reply)
  assert.equal(new TextDecoder().decode(decoded), 'cmd')
})


test('secure session compresses large payloads and honors noCompress', async () => {
  const now = Math.floor(Date.now() / 1000)
  const { frame: init, pending } = createHandshakeInit(panel, node.publicHex, now)
  const { frame: resp, session: nodeSession } = acceptHandshake(node, init, now + 1)
  const panelSession = finishHandshake(panel, pending, resp)

  const big = new TextEncoder().encode('compressible-'.repeat(4000))
  const compressed = await sessionEncrypt(panelSession, 'yantr/state-data', big)
  const got = await sessionDecrypt(nodeSession, 'yantr/state-data', compressed)
  assert.equal(got.length, big.length)
  assert.equal(new TextDecoder().decode(got), new TextDecoder().decode(big))

  const raw = await sessionEncrypt(nodeSession, 'yantr/result-data', big, { noCompress: true })
  const gotRaw = await sessionDecrypt(panelSession, 'yantr/result-data', raw)
  assert.equal(gotRaw.length, big.length)
  assert.equal(new TextDecoder().decode(gotRaw), new TextDecoder().decode(big))
})
