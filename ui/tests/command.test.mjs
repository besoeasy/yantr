import { test } from 'node:test'
import assert from 'node:assert/strict'
import { highlightCommand } from '../src/lib/command.js'

test('highlightCommand marks urls and env assignments without losing text', () => {
  const command =
    'curl -fsSL https://raw.githubusercontent.com/besoeasy/yantr/main/install.sh | PUBLIC_KEY=abcd BOOTSTRAP_NODES="https://rabta.space,https://rabta.yantr.org" bash'
  const parts = highlightCommand(command)
  assert.equal(parts.map((p) => p.text).join(''), command)
  assert.deepEqual(
    parts.map((p) => [p.kind, p.text]),
    [
      ['plain', 'curl -fsSL '],
      ['url', 'https://raw.githubusercontent.com/besoeasy/yantr/main/install.sh'],
      ['plain', ' | '],
      ['env', 'PUBLIC_KEY'],
      ['op', '='],
      ['val', 'abcd'],
      ['plain', ' '],
      ['env', 'BOOTSTRAP_NODES'],
      ['op', '='],
      ['val', '"https://rabta.space,https://rabta.yantr.org"'],
      ['plain', ' bash'],
    ],
  )
})

test('highlightCommand handles commands with no url or env vars', () => {
  assert.deepEqual(highlightCommand(''), [])
  assert.deepEqual(highlightCommand('echo hello'), [{ kind: 'plain', text: 'echo hello' }])
})
