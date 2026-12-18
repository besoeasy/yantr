<script setup>
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  ArrowUpRight,
  Ban,
  EyeOff,
  GitFork,
  Heart,
  Infinity as InfinityIcon,
  RefreshCw,
  Scale,
  Star,
  Users,
} from '@lucide/vue'
import {
  contributorBarWidth,
  formatCompactCount,
  GITHUB_CACHE_DAYS,
  GITHUB_CONTRIBUTORS_URL,
  GITHUB_REPO,
  GITHUB_REPO_URL,
  loadGithubShowcase,
} from '../lib/github.js'

const GITHUB_SPONSOR_URL = 'https://github.com/sponsors/besoeasy'
const { t } = useI18n()

const loading = ref(true)
const refreshing = ref(false)
const repo = ref(null)
const contributors = ref([])
const error = ref('')

const repoUrl = computed(() => repo.value?.htmlUrl || GITHUB_REPO_URL)
const repoName = computed(() => repo.value?.fullName || GITHUB_REPO)
const repoDesc = computed(() => repo.value?.description || t('community.defaultDescription'))
const maxContributions = computed(() => contributors.value[0]?.contributions || 1)
const visibleContributors = computed(() => contributors.value.slice(0, 24))

async function load(force = false) {
  if (force) refreshing.value = true
  else loading.value = true
  try {
    const result = await loadGithubShowcase({ force })
    repo.value = result.repo
    contributors.value = result.contributors
    error.value = result.error
  } finally {
    loading.value = false
    refreshing.value = false
  }
}

function contributionLabel(count) {
  if (count === 1) return t('community.contributionOne', { n: 1 })
  return t('community.contributionMany', { n: formatCompactCount(count) })
}

function avatarUrl(url) {
  if (!url) return ''
  return url.includes('?') ? `${url}&s=96` : `${url}?s=96`
}

onMounted(() => {
  void load(false)
})
</script>

<template>
  <section class="gh-card" aria-labelledby="gh-showcase-title">
    <div class="gh-backdrop" aria-hidden="true" />

    <div class="gh-head">
      <div class="gh-brand">
        <a :href="repoUrl" target="_blank" rel="noopener noreferrer" class="gh-mark" :aria-label="repoName">
          <svg viewBox="0 0 24 24" width="18" height="18" fill="currentColor" aria-hidden="true">
            <path
              d="M12 2C6.477 2 2 6.484 2 12.017c0 4.425 2.865 8.18 6.839 9.504.5.092.682-.217.682-.483 0-.237-.008-.868-.013-1.703-2.782.605-3.369-1.343-3.369-1.343-.454-1.158-1.11-1.466-1.11-1.466-.908-.62.069-.608.069-.608 1.003.07 1.53 1.032 1.53 1.032.892 1.53 2.341 1.088 2.91.832.092-.647.35-1.088.636-1.338-2.22-.253-4.555-1.113-4.555-4.951 0-1.093.39-1.988 1.029-2.688-.103-.253-.446-1.272.098-2.65 0 0 .84-.27 2.75 1.026A9.564 9.564 0 0 1 12 6.844a9.59 9.59 0 0 1 2.504.337c1.909-1.296 2.747-1.027 2.747-1.027.546 1.379.202 2.398.1 2.651.64.7 1.028 1.595 1.028 2.688 0 3.848-2.339 4.695-4.566 4.943.359.309.678.92.678 1.855 0 1.338-.012 2.419-.012 2.747 0 .268.18.58.688.482A10.02 10.02 0 0 0 22 12.017C22 6.484 17.522 2 12 2Z"
            />
          </svg>
        </a>
        <div class="gh-title-wrap">
          <div class="gh-eyebrow">
            <span>{{ t('community.eyebrow') }}</span>
            <span v-if="repo?.license" class="gh-license">
              <Scale :size="10" aria-hidden="true" />
              {{ repo.license }}
            </span>
          </div>
          <h3 id="gh-showcase-title" class="gh-title">
            <a :href="repoUrl" target="_blank" rel="noopener noreferrer">
              {{ repoName }}
            </a>
          </h3>
          <p class="gh-desc">{{ repoDesc }}</p>
        </div>
      </div>

      <div class="gh-actions">
        <div v-if="repo" class="gh-stats" role="list">
          <a
            :href="`${repoUrl}/stargazers`"
            target="_blank"
            rel="noopener noreferrer"
            class="gh-stat"
            role="listitem"
            :title="`${repo.stars.toLocaleString()} ${t('community.starRepo').toLowerCase()}`"
          >
            <Star :size="12" aria-hidden="true" />
            <strong>{{ formatCompactCount(repo.stars) }}</strong>
          </a>
          <a
            :href="`${repoUrl}/forks`"
            target="_blank"
            rel="noopener noreferrer"
            class="gh-stat"
            role="listitem"
            :title="`${repo.forks.toLocaleString()} ${t('community.forks').toLowerCase()}`"
          >
            <GitFork :size="12" aria-hidden="true" />
            <strong>{{ formatCompactCount(repo.forks) }}</strong>
          </a>
          <a
            v-if="contributors.length"
            :href="GITHUB_CONTRIBUTORS_URL"
            target="_blank"
            rel="noopener noreferrer"
            class="gh-stat"
            role="listitem"
            :title="t('community.contributorCount', { n: contributors.length })"
          >
            <Users :size="12" aria-hidden="true" />
            <strong>{{ contributors.length }}</strong>
          </a>
        </div>

        <a :href="repoUrl" target="_blank" rel="noopener noreferrer" class="gh-cta">
          {{ t('community.viewRepo') }}
          <ArrowUpRight :size="13" aria-hidden="true" />
        </a>
      </div>
    </div>

    <div class="gh-fund">
      <div class="gh-fund-main">
        <span class="gh-fund-eyebrow">
          <Heart :size="10" aria-hidden="true" />
          {{ t('community.fundEyebrow') }}
        </span>
        <strong class="gh-fund-title">{{ t('community.fundTitle') }}</strong>
        <p class="gh-fund-copy">{{ t('community.fundCopy') }}</p>
        <div class="gh-fund-pillars">
          <span class="gh-fund-pillar">
            <Ban :size="11" aria-hidden="true" />
            {{ t('community.fundNoVc') }}
          </span>
          <span class="gh-fund-pillar">
            <EyeOff :size="11" aria-hidden="true" />
            {{ t('community.fundNoTracking') }}
          </span>
          <span class="gh-fund-pillar">
            <InfinityIcon :size="11" aria-hidden="true" />
            {{ t('community.fundNoPaid') }}
          </span>
        </div>
      </div>

      <a
        :href="GITHUB_SPONSOR_URL"
        target="_blank"
        rel="noopener noreferrer"
        class="gh-fund-cta"
      >
        <Heart :size="13" aria-hidden="true" class="gh-fund-heart" />
        <span>{{ t('community.fundCta') }}</span>
        <ArrowUpRight :size="13" aria-hidden="true" class="gh-fund-arrow" />
      </a>
    </div>

    <div class="gh-contrib">
      <div class="gh-contrib-head">
        <span class="gh-contrib-label">
          <Users :size="12" aria-hidden="true" />
          {{ t('community.contributors') }}
          <span v-if="contributors.length" class="gh-contrib-badge">{{ contributors.length }}</span>
        </span>
        <div class="gh-contrib-meta">
          <span v-if="contributors.length" class="gh-cache-note">
            {{ t('community.cachedDays', { days: GITHUB_CACHE_DAYS }) }}
          </span>
          <button
            type="button"
            class="gh-refresh"
            :disabled="loading || refreshing"
            :title="t('community.refresh')"
            :aria-label="t('community.refresh')"
            @click="load(true)"
          >
            <RefreshCw :size="11" :class="{ spin: refreshing }" aria-hidden="true" />
          </button>
          <a
            :href="GITHUB_CONTRIBUTORS_URL"
            target="_blank"
            rel="noopener noreferrer"
            class="gh-join-link"
          >
            {{ t('community.joinUs') }}
            <ArrowUpRight :size="11" aria-hidden="true" />
          </a>
        </div>
      </div>

      <div v-if="loading && !visibleContributors.length" class="gh-grid" aria-hidden="true">
        <div v-for="n in 8" :key="n" class="gh-person gh-skeleton">
          <span class="gh-avatar-skel" />
          <span class="gh-info-skel"><i /><b /></span>
        </div>
      </div>

      <div v-else-if="visibleContributors.length" class="gh-grid">
        <a
          v-for="person in visibleContributors"
          :key="person.login"
          :href="person.htmlUrl"
          target="_blank"
          rel="noopener noreferrer"
          class="gh-person"
          :title="`@${person.login} · ${person.contributions.toLocaleString()}`"
        >
          <img
            :src="avatarUrl(person.avatarUrl)"
            :alt="person.login"
            width="36"
            height="36"
            loading="lazy"
            class="gh-avatar"
          />
          <div class="gh-person-info">
            <span class="gh-login">@{{ person.login }}</span>
            <span class="gh-count">{{ contributionLabel(person.contributions) }}</span>
            <span class="gh-bar-track" aria-hidden="true">
              <i :style="{ width: `${contributorBarWidth(person.contributions, maxContributions)}%` }" />
            </span>
          </div>
        </a>
      </div>

      <p v-else-if="error" class="gh-fallback">{{ t('community.loadFailed') }}</p>
    </div>
  </section>
</template>
