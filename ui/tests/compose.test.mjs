import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync, readdirSync } from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { formatCompose, isComposeFormatted, lintCompose, requiredEnvVars } from '../src/lib/compose.js'

const uiDir = path.dirname(fileURLToPath(import.meta.url))
const templatesDir = path.resolve(uiDir, '..', 'public', 'templates')

const good = `x-yantr:
  name: "Demo"
  ports:
    - {port: 80, protocol: HTTP, show: true, label: "Web", service: web}
services:
  web:
    image: nginx:alpine
    ports:
      - "80"
`

test('a valid compose file lints clean', () => {
  const result = lintCompose(good)
  assert.equal(result.ok, true)
  assert.equal(result.errors, 0)
  assert.equal(result.warnings, 0)
  assert.deepEqual(result.issues, [])
})

test('every shipped template lints clean', () => {
  for (const file of readdirSync(templatesDir).filter((name) => name.endsWith('.yml'))) {
    const content = readFileSync(path.join(templatesDir, file), 'utf8')
    const result = lintCompose(content)
    assert.equal(result.ok, true, `${file}: ${JSON.stringify(result.issues)}`)
    assert.equal(result.warnings, 0, `${file}: ${JSON.stringify(result.issues)}`)
  }
})

test('syntax errors report the offending line and column', () => {
  const bad = 'services:\n  web:\n    image: nginx\n   ports: ["80"]\n'
  const result = lintCompose(bad)
  assert.equal(result.ok, false)
  assert.ok(result.errors >= 1)
  assert.equal(result.issues[0].line, 4)
})

test('empty input is an error', () => {
  const result = lintCompose('   \n')
  assert.equal(result.ok, false)
  assert.match(result.issues[0].message, /empty/i)
})

test('missing services and x-yantr are reported', () => {
  const noServices = lintCompose('x-yantr:\n  name: Demo\n')
  assert.ok(noServices.issues.some((i) => /services/.test(i.message)))
  const noMeta = lintCompose('services:\n  web:\n    image: nginx\n')
  assert.ok(noMeta.issues.some((i) => /x-yantr/.test(i.message)))
})

test('x-yantr validation mirrors the node rules', () => {
  const badPort = lintCompose(`x-yantr:
  name: Demo
  ports:
    - {port: 99999, protocol: FTP, show: verily, service: nope}
services:
  web:
    image: nginx
`)
  const messages = badPort.issues.map((i) => `${i.severity}:${i.message}`)
  assert.ok(messages.some((m) => m.startsWith('error:') && /out of range/.test(m)))
  assert.ok(messages.some((m) => m.startsWith('error:') && /unsupported protocol/.test(m)))
  assert.ok(messages.some((m) => m.startsWith('error:') && /unknown service/.test(m)))
  assert.ok(messages.some((m) => m.startsWith('warning:') && /show should be/.test(m)))
  assert.equal(badPort.ok, false)
})

test('duplicate ports, missing name and bad env generators are caught', () => {
  const result = lintCompose(`x-yantr:
  name: ""
  env_generators:
    PASSWORD: {length: 0, charset: rot13}
  ports:
    - {port: 80, protocol: HTTP, show: true, service: web}
    - {port: 80, protocol: http, show: false, service: web}
services:
  web:
    image: nginx
`)
  const messages = result.issues.map((i) => i.message)
  assert.ok(messages.some((m) => /x-yantr\.name/.test(m)))
  assert.ok(messages.some((m) => /duplicate port HTTP\/80/.test(m)))
  assert.ok(messages.some((m) => /length must be a positive integer/.test(m)))
  assert.ok(messages.some((m) => /unsupported charset/.test(m)))
  assert.ok(messages.some((m) => /no service environment references PASSWORD/.test(m)))
})

test('x-yantr.tags enforces 1-3 non-empty string tags when present', () => {
  const mk = (tagsLine) => `x-yantr:\n  name: Demo\n  ${tagsLine}\nservices:\n  web:\n    image: nginx\n`
  assert.equal(lintCompose(mk('tags: ["Simple"]')).ok, true)
  assert.equal(lintCompose(mk('tags: ["Simple", "Web", "Proxy"]')).ok, true)
  assert.ok(lintCompose(mk('tags: []')).issues.some((i) => /x-yantr\.tags must have 1-3 tags/.test(i.message)))
  assert.ok(lintCompose(mk('tags: ["A", "B", "C", "D"]')).issues.some((i) => /x-yantr\.tags must have 1-3 tags/.test(i.message)))
  assert.ok(lintCompose(mk('tags: ["A", ""]')).issues.some((i) => /x-yantr\.tags\[1\]/.test(i.message)))
  assert.ok(lintCompose(mk('tags: "Simple"')).issues.some((i) => /x-yantr\.tags must have 1-3 tags/.test(i.message)))
})

test('env generators count variable references in service values', () => {
  const result = lintCompose(`x-yantr:
  name: Demo
  env_generators:
    DB_PASSWORD: {length: 24, charset: alnum}
services:
  db:
    image: postgres
    environment:
      POSTGRES_PASSWORD: \${DB_PASSWORD}
`)
  assert.equal(result.warnings, 0, JSON.stringify(result.issues))
})

test('depends_on and unknown top-level keys are flagged', () => {
  const result = lintCompose(`x-yantr:
  name: Demo
services:
  web:
    image: nginx
    depends_on: [db]
service:
  db:
    image: postgres
`)
  assert.ok(result.issues.some((i) => i.severity === 'error' && /unknown service “db”/.test(i.message)))
  assert.ok(result.issues.some((i) => i.severity === 'warning' && /Unknown top-level key “service”/.test(i.message)))
})

test('format reindents to two spaces and is idempotent', () => {
  const messy = `x-yantr:
    name:   "Demo"
    ports:
        - {port: 80, protocol: HTTP, show: true, service: web}
services:
      web:
            image:   nginx:alpine
`
  const first = formatCompose(messy)
  assert.equal(first.formatted, true)
  assert.match(first.text, /^x-yantr:\n  name: "Demo"\n  ports:\n    - \{ port: 80, protocol: HTTP, show: true, service: web \}\nservices:\n  web:\n    image: nginx:alpine\n$/)
  const second = formatCompose(first.text)
  assert.equal(second.formatted, false)
  assert.equal(second.text, first.text)
  assert.equal(isComposeFormatted(first.text), true)
})

test('format keeps comments and rejects broken YAML', () => {
  const commented = '# stack header\nservices:\n    web:\n        image: nginx # pinned\n'
  const formatted = formatCompose(commented)
  assert.equal(formatted.formatted, true)
  assert.match(formatted.text, /^# stack header\nservices:\n  web:\n    image: nginx # pinned\n$/)
  const broken = formatCompose('services:\n  web: [unclosed\n')
  assert.equal(broken.formatted, false)
  assert.ok(broken.issues.errors > 0)
})

test('requiredEnvVars detects manual required refs and skips defaults, generators and agent vars', () => {
  const compose = `x-yantr:
  name: Demo
  env_generators:
    GENERATED_KEY: {length: 16, charset: alnum}
services:
  app:
    image: example/app:latest
    command: --token \${TUNNEL_TOKEN} --url \${PUBLIC_URL:?missing url} --mode \${MODE?missing mode}
    environment:
      GENERATED: \${GENERATED_KEY}
      WITH_DEFAULT: \${OPT_A:-fallback}
      WITH_DASH: \${OPT_B-fallback}
      WITH_ASSIGN: \${OPT_C:=fallback}
      WITH_ALT: \${OPT_D:+alt}
      WITH_PLUS: \${OPT_E+alt}
      NESTED_DEFAULT: \${OPT_F:-\${NESTED_FALLBACK}}
      ESCAPED: \$\${NOT_A_VAR}
      MIXED: \${BOTH_REQ:-default}:\${BOTH_REQ}
    volumes:
      - "\${HOST_PODMAN_SOCKET}:/var/run/docker.sock:ro"
      - "\${CONTAINER_HOST:-unix:///run/podman.sock}:/tmp/sock"
`
  assert.deepEqual(requiredEnvVars(compose), ['TUNNEL_TOKEN', 'PUBLIC_URL', 'MODE', 'BOTH_REQ'])
  assert.deepEqual(requiredEnvVars(compose, { generators: { MODE: { length: 8, charset: 'alnum' } } }), [
    'TUNNEL_TOKEN',
    'PUBLIC_URL',
    'BOTH_REQ',
  ])
  assert.deepEqual(requiredEnvVars(''), [])
  assert.deepEqual(requiredEnvVars('services: [broken'), [])

  // Shipped template sanity checks.
  const read = (file) => readFileSync(path.join(templatesDir, file), 'utf8')
  assert.deepEqual(requiredEnvVars(read('cloudflared.yml')), ['TUNNEL_TOKEN'])
  assert.deepEqual(requiredEnvVars(read('kaeso.yml')), ['KAESO_PUBLIC_URL'])
  assert.deepEqual(requiredEnvVars(read('glances.yml')), [])
  assert.deepEqual(requiredEnvVars(read('homarr.yml')), [])
  assert.deepEqual(requiredEnvVars(read('portainer.yml')), [])
})
