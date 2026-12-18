import { kvGet, kvSet } from './idb.js'
import { MAX_PERSISTED_AGE_MS } from './persistence.js'

export const GITHUB_REPO = 'besoeasy/yantr'
export const GITHUB_REPO_URL = `https://github.com/${GITHUB_REPO}`
export const GITHUB_CONTRIBUTORS_URL = `${GITHUB_REPO_URL}/graphs/contributors`
export const GITHUB_CACHE_KEY = 'yantr-github-showcase'
export const GITHUB_CACHE_TTL_MS = MAX_PERSISTED_AGE_MS
export const GITHUB_CACHE_DAYS = Math.round(GITHUB_CACHE_TTL_MS / (24 * 60 * 60 * 1000))

const GITHUB_API_BASE = `https://api.github.com/repos/${GITHUB_REPO}`
const GITHUB_HEADERS = { Accept: 'application/vnd.github+json' }

export function formatCompactCount(value) {
  const n = Number(value) || 0
  if (n >= 1000) {
    const k = n / 1000
    return `${Number.isInteger(k) || k >= 10 ? Math.round(k) : k.toFixed(1).replace(/\.0$/, '')}k`
  }
  return String(Math.round(n))
}

export function contributorBarWidth(contributions, maxContributions) {
  const count = Math.max(0, Number(contributions) || 0)
  const max = Math.max(1, Number(maxContributions) || 1)
  if (count === 0) return 0
  // Log scale keeps smaller contributors visually legible next to the maintainer.
  const ratio = Math.log10(count + 1) / Math.log10(max + 1)
  return Math.max(12, Math.min(100, Math.round(ratio * 100)))
}

export function normalizeRepo(raw) {
  if (!raw || typeof raw !== 'object' || !raw.full_name) return null
  return {
    fullName: String(raw.full_name),
    description: raw.description ? String(raw.description) : '',
    stars: Number(raw.stargazers_count) || 0,
    forks: Number(raw.forks_count) || 0,
    openIssues: Number(raw.open_issues_count) || 0,
    license: raw.license?.spdx_id && raw.license.spdx_id !== 'NOASSERTION'
      ? String(raw.license.spdx_id)
      : '',
    htmlUrl: raw.html_url ? String(raw.html_url) : GITHUB_REPO_URL,
  }
}

export function normalizeContributors(raw) {
  if (!Array.isArray(raw)) return []
  return raw
    .filter((item) => {
      if (!item?.login || !item?.avatar_url || !item?.html_url) return false
      if (item.type === 'Bot') return false
      if (String(item.login).toLowerCase().endsWith('[bot]')) return false
      return true
    })
    .map((item) => ({
      login: String(item.login),
      avatarUrl: String(item.avatar_url),
      htmlUrl: String(item.html_url),
      contributions: Number(item.contributions) || 0,
    }))
    .sort((a, b) => b.contributions - a.contributions || a.login.localeCompare(b.login))
}

async function fetchJson(url, fetchImpl) {
  const response = await fetchImpl(url, { headers: GITHUB_HEADERS })
  if (!response?.ok) {
    throw new Error(`GitHub API ${response?.status || 'error'}`)
  }
  return response.json()
}

export async function loadGithubShowcase({
  force = false,
  now = Date.now(),
  fetchImpl = globalThis.fetch,
} = {}) {
  const cached = await kvGet(GITHUB_CACHE_KEY, now)
  const hasValidCache = Boolean(
    cached && typeof cached === 'object' && (cached.repo || cached.contributors?.length),
  )
  if (!force && hasValidCache) {
    return {
      repo: cached.repo || null,
      contributors: Array.isArray(cached.contributors) ? cached.contributors : [],
      fetchedAt: Number(cached.fetchedAt) || 0,
      fromCache: true,
      error: '',
    }
  }

  if (typeof fetchImpl !== 'function') {
    return {
      repo: cached?.repo || null,
      contributors: Array.isArray(cached?.contributors) ? cached.contributors : [],
      fetchedAt: Number(cached?.fetchedAt) || 0,
      fromCache: hasValidCache,
      error: 'fetch unavailable',
    }
  }

  const [repoResult, contribResult] = await Promise.allSettled([
    fetchJson(GITHUB_API_BASE, fetchImpl),
    fetchJson(`${GITHUB_API_BASE}/contributors?per_page=100`, fetchImpl),
  ])

  const repo = repoResult.status === 'fulfilled' ? normalizeRepo(repoResult.value) : null
  const contributors =
    contribResult.status === 'fulfilled' ? normalizeContributors(contribResult.value) : []

  if (!repo && !contributors.length) {
    const reason =
      repoResult.status === 'rejected'
        ? repoResult.reason?.message
        : contribResult.status === 'rejected'
          ? contribResult.reason?.message
          : 'GitHub API unavailable'
    return {
      repo: cached?.repo || null,
      contributors: Array.isArray(cached?.contributors) ? cached.contributors : [],
      fetchedAt: Number(cached?.fetchedAt) || 0,
      fromCache: hasValidCache,
      error: String(reason || 'GitHub API unavailable'),
    }
  }

  const payload = {
    repo: repo || cached?.repo || null,
    contributors: contributors.length ? contributors : cached?.contributors || [],
    fetchedAt: now,
  }
  await kvSet(GITHUB_CACHE_KEY, payload, { now, ttlMs: GITHUB_CACHE_TTL_MS })
  return { ...payload, fromCache: false, error: '' }
}
