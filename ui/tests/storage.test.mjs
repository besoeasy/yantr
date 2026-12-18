import { test } from 'node:test'
import assert from 'node:assert/strict'
import {
  extraImageTags,
  filterByUse,
  filterResources,
  imageInUseLabel,
  isDanglingImage,
  isResourceRemovable,
  imagePrimaryName,
  imageSubtitle,
  imageTagsLabel,
  purgeNotice,
  resourceCounts,
  resourceKey,
  sortResources,
  summarizeResources,
} from '../src/lib/storage.js'

const images = [
  { id: 'a', short_id: 'aaaaaaaaaaaa', tags: ['nginx:alpine'], size_bytes: 100, in_use: true, used_by: ['web'] },
  { id: 'b', short_id: 'bbbbbbbbbbbb', tags: [], size_bytes: 40, in_use: false },
]
const volumes = [
  { name: 'data', size_bytes: 300, in_use: true },
  { name: 'spare', size_bytes: 50, in_use: false },
]

test('resourceCounts and filterByUse split used and unused items', () => {
  assert.deepEqual(resourceCounts(images), { all: 2, used: 1, unused: 1 })
  assert.equal(filterByUse(images, 'all').length, 2)
  assert.deepEqual(filterByUse(images, 'used').map((i) => i.id), ['a'])
  assert.deepEqual(filterByUse(images, 'unused').map((i) => i.id), ['b'])
  assert.deepEqual(resourceCounts(null), { all: 0, used: 0, unused: 0 })
})

test('filterResources searches tags, names and users after use filtering', () => {
  assert.deepEqual(
    filterResources(images, 'all', 'nginx').map((i) => i.id),
    ['a'],
  )
  assert.deepEqual(
    filterResources(images, 'all', 'web').map((i) => i.id),
    ['a'],
  )
  assert.deepEqual(
    filterResources(images, 'unused', 'nginx'),
    [],
  )
  assert.deepEqual(
    filterResources(volumes, 'used', 'data').map((v) => v.name),
    ['data'],
  )
  assert.equal(filterResources(images, 'all', '  ').length, 2)
})

test('dangling images are flagged even when only id is present', () => {
  assert.equal(isDanglingImage({ tags: [], dangling: true }), true)
  assert.equal(isDanglingImage({ tags: [] }), true)
  assert.equal(isDanglingImage({ tags: ['a:1'] }), false)
  assert.equal(isDanglingImage({ tags: ['a:1'], dangling: false }), false)
  assert.equal(isDanglingImage({ tags: [] , dangling: false }), false)
})

test('imageSubtitle shows extra tags or the short image id', () => {
  assert.equal(imageSubtitle({ tags: ['a:1', 'a:latest'], short_id: 'abcdef123456' }), 'also tagged a:latest')
  assert.equal(imageSubtitle({ tags: ['a:1'], short_id: 'abcdef123456' }), 'sha256:abcdef123456')
  assert.equal(imageSubtitle({ tags: [], id: 'sha256:1234567890abcdef' }), 'dangling · sha256:1234567890abcdef')
  assert.equal(imageSubtitle({ tags: [] }), '')
})

test('summarizeResources totals size and unused size', () => {
  assert.deepEqual(summarizeResources(images), {
    count: 2,
    usedCount: 1,
    unusedCount: 1,
    totalBytes: 140,
    unusedBytes: 40,
  })
  assert.deepEqual(summarizeResources(volumes), {
    count: 2,
    usedCount: 1,
    unusedCount: 1,
    totalBytes: 350,
    unusedBytes: 50,
  })
})

test('image labels pick the first tag or short id and describe use', () => {
  assert.equal(imagePrimaryName(images[0]), 'nginx:alpine')
  assert.equal(imagePrimaryName(images[1]), 'bbbbbbbbbbbb')
  assert.equal(imageTagsLabel(images[0]), 'nginx:alpine')
  assert.equal(imageTagsLabel({ tags: ['a:1', 'a:latest'] }), 'a:1, a:latest')
  assert.equal(extraImageTags({ tags: ['a:1', 'a:latest'] }), 'a:latest')
  assert.equal(extraImageTags(images[0]), '')
  assert.equal(imageInUseLabel(images[0]), 'web')
  assert.equal(imageInUseLabel(images[1]), 'Unused')
  assert.equal(imageInUseLabel({ in_use: true }), 'In use')
})

test('purgeNotice summarizes removals and failures', () => {
  assert.equal(
    purgeNotice({ count: 2, freed_bytes: 1024 }, 'image'),
    'Removed 2 unused images (1.0 KB freed)',
  )
  assert.equal(purgeNotice({ count: 1, freed_bytes: 0 }, 'volume'), 'Removed 1 unused volume')
  assert.equal(
    purgeNotice({ count: 1, freed_bytes: 10, errors: [{ name: 'old:1', error: 'busy' }] }, 'image'),
    'Removed 1 unused image (10 B freed) · 1 failed (old:1: busy)',
  )
  assert.equal(purgeNotice({ count: 0 }, 'volume'), 'No unused volumes removed')
})

test('filterResources supports dangling-only images and sorts by column', () => {
  const list = [
    { id: 'old', tags: ['z:1'], size_bytes: 300, in_use: true, created: 300 },
    { id: 'dangling', tags: [], size_bytes: 20, in_use: false, created: 100 },
    { id: 'new', tags: ['a:1'], size_bytes: 100, in_use: true, created: 200 },
  ]
  assert.deepEqual(
    filterResources(list, 'all', '', { danglingOnly: true }).map((i) => i.id),
    ['dangling'],
  )
  assert.deepEqual(
    filterResources(list, 'used', '', { danglingOnly: true }).map((i) => i.id),
    [],
  )
  assert.deepEqual(sortResources(list, 'images', 'name').map((i) => i.id), ['new', 'dangling', 'old'])
  assert.deepEqual(sortResources(list, 'images', 'name', 'desc').map((i) => i.id), ['old', 'dangling', 'new'])
  assert.deepEqual(sortResources(list, 'images', 'size', 'desc').map((i) => i.id), ['old', 'new', 'dangling'])
  assert.deepEqual(sortResources(list, 'images', 'size').map((i) => i.id), ['dangling', 'new', 'old'])
  assert.deepEqual(sortResources(list, 'images', 'state', 'desc').map((i) => i.id), ['new', 'old', 'dangling'])
  assert.deepEqual(sortResources(list, 'images', 'created', 'desc').map((i) => i.id), ['old', 'new', 'dangling'])
  assert.deepEqual(sortResources(list, 'images', '').map((i) => i.id), ['old', 'dangling', 'new'])
})

test('isResourceRemovable and resourceKey cover images and volumes', () => {
  assert.equal(isResourceRemovable({ id: 'x', in_use: false }, 'images'), true)
  assert.equal(isResourceRemovable({ id: 'x', in_use: true }, 'images'), false)
  assert.equal(isResourceRemovable({ name: 'v', in_use: false }, 'volumes'), true)
  assert.equal(isResourceRemovable({ name: 'v', in_use: false, is_browsing: true }, 'volumes'), false)
  assert.equal(resourceKey({ id: 'sha256:abc' }, 'images'), 'sha256:abc')
  assert.equal(resourceKey({ name: 'data' }, 'volumes'), 'data')
  const vols = [
    { name: 'b', size_known: true, size_bytes: 10, in_use: true, created_at: '2024-01-02T00:00:00Z' },
    { name: 'a', size_known: true, size_bytes: 30, in_use: false, created_at: '2024-01-03T00:00:00Z' },
  ]
  assert.deepEqual(sortResources(vols, 'volumes', 'size', 'desc').map((v) => v.name), ['a', 'b'])
  assert.deepEqual(sortResources(vols, 'volumes', 'created', 'asc').map((v) => v.name), ['b', 'a'])
  assert.deepEqual(sortResources(vols, 'volumes', 'name').map((v) => v.name), ['a', 'b'])
})
