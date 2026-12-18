import { test } from 'node:test'
import assert from 'node:assert/strict'
import {
  contributorBarWidth,
  formatCompactCount,
  GITHUB_CACHE_KEY,
  GITHUB_CACHE_TTL_MS,
  loadGithubShowcase,
  normalizeContributors,
  normalizeRepo,
} from '../src/lib/github.js'
import { kvGet, resetPanelMemoryStore } from '../src/lib/idb.js'

const SAMPLE_REPO = {
  full_name: 'besoeasy/yantr',
  description: "One command, and you're self-hosting.",
  stargazers_count: 224,
  forks_count: 28,
  open_issues_count: 2,
  license: { spdx_id: 'Apache-2.0' },
  html_url: 'https://github.com/besoeasy/yantr',
}

const SAMPLE_CONTRIBUTORS = [
  {
    login: 'alice',
    type: 'User',
    contributions: 10,
    avatar_url: 'https://avatars.githubusercontent.com/u/1?v=4',
    html_url: 'https://github.com/alice',
  },
  {
    login: 'Copilot',
    type: 'Bot',
    contributions: 12,
    avatar_url: 'https://avatars.githubusercontent.com/in/1143301?v=4',
    html_url: 'https://github.com/apps/copilot-swe-agent',
  },
  {
    login: 'opencode-agent[bot]',
    type: 'User',
    contributions: 5,
    avatar_url: 'https://avatars.githubusercontent.com/u/2?v=4',
    html_url: 'https://github.com/apps/opencode',
  },
  {
    login: 'besoeasy',
    type: 'User',
    contributions: 2690,
    avatar_url: 'https://avatars.githubusercontent.com/u/3?v=4',
    html_url: 'https://github.com/besoeasy',
  },
]

test('normalizeRepo and normalizeContributors filter bots and sort descending', () => {
  const repo = normalizeRepo(SAMPLE_REPO)
  assert.equal(repo.fullName, 'besoeasy/yantr')
  assert.equal(repo.stars, 224)
  assert.equal(repo.forks, 28)
  assert.equal(repo.license, 'Apache-2.0')

  const contributors = normalizeContributors(SAMPLE_CONTRIBUTORS)
  assert.deepEqual(
    contributors.map((c) => c.login),
    ['besoeasy', 'alice'],
  )
})

test('formatCompactCount and contributorBarWidth produce readable values', () => {
  assert.equal(formatCompactCount(224), '224')
  assert.equal(formatCompactCount(1000), '1k')
  assert.equal(formatCompactCount(2690), '2.7k')
  assert.equal(contributorBarWidth(0, 100), 0)
  assert.equal(contributorBarWidth(2690, 2690), 100)
  assert.ok(contributorBarWidth(1, 2690) >= 12)
  assert.ok(contributorBarWidth(16, 2690) > contributorBarWidth(1, 2690))
})

test('loadGithubShowcase caches in IndexedDB store for 7 days and respects expiry', async () => {
  resetPanelMemoryStore()
  let calls = 0
  const fetchImpl = async (url) => {
    calls++
    return {
      ok: true,
      status: 200,
      json: async () => (url.includes('/contributors') ? SAMPLE_CONTRIBUTORS : SAMPLE_REPO),
    }
  }

  const t0 = 1_700_000_000_000
  const first = await loadGithubShowcase({ now: t0, fetchImpl })
  assert.equal(first.fromCache, false)
  assert.equal(calls, 2)
  assert.equal(first.repo.stars, 224)
  assert.equal(first.contributors.length, 2)

  // Inside 7-day TTL: served from cache with zero API calls.
  const cached = await loadGithubShowcase({
    now: t0 + GITHUB_CACHE_TTL_MS - 1000,
    fetchImpl,
  })
  assert.equal(cached.fromCache, true)
  assert.equal(calls, 2)

  // Expired after 7 days: evicted and re-fetched.
  assert.equal(await kvGet(GITHUB_CACHE_KEY, t0 + GITHUB_CACHE_TTL_MS + 1), null)
  const refreshed = await loadGithubShowcase({
    now: t0 + GITHUB_CACHE_TTL_MS + 1,
    fetchImpl,
  })
  assert.equal(refreshed.fromCache, false)
  assert.equal(calls, 4)

  // Manual force refresh keeps cached data when GitHub fails.
  const failingFetch = async () => ({ ok: false, status: 403 })
  const fallback = await loadGithubShowcase({
    force: true,
    now: t0 + GITHUB_CACHE_TTL_MS + 5000,
    fetchImpl: failingFetch,
  })
  assert.equal(fallback.repo.stars, 224)
  assert.equal(fallback.contributors.length, 2)
  assert.equal(fallback.fromCache, true)
  assert.match(fallback.error, /403/)
})
