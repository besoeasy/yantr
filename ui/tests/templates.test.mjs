import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync, readdirSync } from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { parse } from 'yaml'

const uiDir = path.dirname(fileURLToPath(import.meta.url))
const templatesDir = path.resolve(uiDir, '..', 'public', 'templates')
const index = JSON.parse(readFileSync(path.join(templatesDir, 'index.json'), 'utf8'))

test('index.json is a flat array of unique compose filenames', () => {
  assert.ok(Array.isArray(index) && index.length > 0)
  const seen = new Set()
  for (const file of index) {
    assert.equal(typeof file, 'string', `expected string filename, got ${typeof file}`)
    assert.match(file, /^[a-z0-9-]+\.yml$/, `invalid filename ${file}`)
    assert.ok(!seen.has(file), `duplicate file ${file}`)
    seen.add(file)
  }
})

test('every indexed template has a compose file and every file is indexed', () => {
  const files = readdirSync(templatesDir)
    .filter((file) => file.endsWith('.yml'))
    .sort()
  assert.deepEqual(files, [...index].sort())
  for (const file of index) {
    const content = readFileSync(path.join(templatesDir, file), 'utf8')
    assert.match(content, /^services:/m, `${file} has no services block`)
    assert.match(content, /^x-yantr:/m, `${file} has no x-yantr block`)
  }
})

test('every template compose file has valid x-yantr catalog metadata', () => {
  for (const file of index) {
    const slug = file.replace(/\.yml$/, '')
    const doc = parse(readFileSync(path.join(templatesDir, file), 'utf8'))
    const meta = doc['x-yantr'] || {}
    for (const key of ['name', 'description', 'website']) {
      assert.equal(typeof meta[key], 'string', `${slug} is missing x-yantr.${key}`)
      assert.ok(meta[key].trim().length > 0, `${slug} has an empty x-yantr.${key}`)
    }
    assert.ok(Array.isArray(meta.tags), `${slug} x-yantr.tags must be a list`)
    assert.ok(meta.tags.length >= 1 && meta.tags.length <= 3, `${slug} x-yantr.tags must have 1-3 tags`)
    for (const tag of meta.tags) {
      assert.ok(typeof tag === 'string' && tag.trim().length > 0, `${slug} has an empty tag`)
    }
    if (meta.notes !== undefined) {
      assert.ok(Array.isArray(meta.notes), `${slug} x-yantr.notes must be a list`)
    }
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
  for (const file of index) {
    const slug = file.replace(/\.yml$/, '')
    const doc = parse(readFileSync(path.join(templatesDir, file), 'utf8'))
    const services = doc.services || {}
    for (const [name, service] of Object.entries(services)) {
      assert.ok(service?.image, `${slug}: service ${name} has no image`)
    }
    for (const port of doc['x-yantr']?.ports || []) {
      const proto = String(port.protocol || 'HTTP').toUpperCase()
      const wanted = proto === 'UDP' ? 'udp' : 'tcp'
      const published = publishedPorts(services[port.service])
      assert.ok(
        published.some((p) => coversPort(p.target, port.port) && p.proto === wanted),
        `${slug}: ${port.service} does not publish ${proto} ${port.port}`,
      )
    }
  }
})

test('template env generators reference keys the compose file declares', () => {
  for (const file of index) {
    const content = readFileSync(path.join(templatesDir, file), 'utf8')
    const doc = parse(content)
    const generators = doc['x-yantr']?.env_generators
    if (!generators) continue
    for (const key of Object.keys(generators)) {
      assert.ok(content.includes(key), `${file} generates ${key} but never uses it`)
    }
  }
})
