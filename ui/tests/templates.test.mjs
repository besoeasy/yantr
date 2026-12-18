import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync, readdirSync } from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { parse } from 'yaml'

const uiDir = path.dirname(fileURLToPath(import.meta.url))
const templatesDir = path.resolve(uiDir, '..', 'public', 'templates')
const index = JSON.parse(readFileSync(path.join(templatesDir, 'index.json'), 'utf8'))

test('index.json lists every app with the metadata the catalog needs', () => {
  assert.ok(Array.isArray(index) && index.length > 0)
  const slugs = new Set()
  for (const entry of index) {
    assert.match(entry.slug, /^[a-z0-9-]+$/)
    assert.ok(!slugs.has(entry.slug), `duplicate slug ${entry.slug}`)
    slugs.add(entry.slug)
    for (const key of ['name', 'tag', 'description', 'icon', 'website']) {
      assert.equal(typeof entry[key], 'string', `${entry.slug} is missing ${key}`)
      assert.ok(entry[key].length > 0, `${entry.slug} has an empty ${key}`)
    }
    // Most apps expose ports, but outbound-only ones such as cloudflared do not.
    if (entry.ports !== undefined) {
      assert.ok(Array.isArray(entry.ports), `${entry.slug} ports is not a list`)
    }
    assert.equal(entry.file, `${entry.slug}.yml`)
    assert.ok(entry.file.endsWith('.yml'))
  }
})

test('every indexed template has a compose file and every file is indexed', () => {
  const files = readdirSync(templatesDir)
    .filter((file) => file.endsWith('.yml'))
    .sort()
  assert.deepEqual(files, index.map((entry) => entry.file).sort())
  for (const entry of index) {
    const content = readFileSync(path.join(templatesDir, entry.file), 'utf8')
    assert.match(content, /^services:/m, `${entry.file} has no services block`)
    assert.match(content, /^x-yantr:/m, `${entry.file} has no x-yantr block`)
  }
})

test('index.json metadata matches each compose x-yantr block', () => {
  for (const entry of index) {
    const doc = parse(readFileSync(path.join(templatesDir, entry.file), 'utf8'))
    const meta = doc['x-yantr'] || {}
    assert.equal(entry.name, meta.name, `${entry.slug} name differs from x-yantr`)
    assert.equal(entry.description, meta.description || '', `${entry.slug} description differs`)
    assert.equal(entry.website, meta.website || '', `${entry.slug} website differs`)
    assert.deepEqual(entry.notes || [], meta.notes || [], `${entry.slug} notes differ`)
    assert.deepEqual(entry.envGenerators || {}, meta.env_generators || {}, `${entry.slug} env generators differ`)
  }
})

function publishedPorts(service) {
  return (service?.ports || []).map((entry) => {
    if (entry && typeof entry === 'object') return { target: String(entry.target), proto: entry.protocol || 'tcp' }
    const [spec, proto = 'tcp'] = String(entry).split('/')
    return { target: spec.split(':').pop(), proto }
  })
}

function coversPort(target, port) {
  if (/^\d+-\d+$/.test(target)) {
    const [low, high] = target.split('-').map(Number)
    return port >= low && port <= high
  }
  return Number(target) === port
}

test('every service has an image and every x-yantr port is published', () => {
  for (const entry of index) {
    const doc = parse(readFileSync(path.join(templatesDir, entry.file), 'utf8'))
    const services = doc.services || {}
    for (const [name, service] of Object.entries(services)) {
      assert.ok(service?.image, `${entry.slug}: service ${name} has no image`)
    }
    for (const port of doc['x-yantr']?.ports || []) {
      const proto = String(port.protocol || 'HTTP').toUpperCase()
      const wanted = proto === 'UDP' ? 'udp' : 'tcp'
      const published = publishedPorts(services[port.service])
      assert.ok(
        published.some((p) => coversPort(p.target, port.port) && p.proto === wanted),
        `${entry.slug}: ${port.service} does not publish ${proto} ${port.port}`,
      )
    }
  }
})

test('template env generators reference keys the compose file declares', () => {
  for (const entry of index) {
    if (!entry.envGenerators) continue
    const content = readFileSync(path.join(templatesDir, entry.file), 'utf8')
    for (const key of Object.keys(entry.envGenerators)) {
      assert.ok(content.includes(key), `${entry.file} generates ${key} but never uses it`)
    }
  }
})
