<script setup>
import { computed, onBeforeUnmount, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  ArrowUpRight,
  Check,
  Copy,
  HardDrive,
  Plus,
  ShieldCheck,
  Terminal,
  WifiOff,
} from '@lucide/vue'
import { state } from '../composables/useDashboard.js'
import { copyText } from '../lib/clipboard.js'
import { normalizeRelayList } from '../lib/relaySync.js'

const RABTA_REPO_URL = 'https://github.com/besoeasy/rabta'
const LOCAL_RABTA_URL = 'http://127.0.0.1:3232'
const RABTA_IMAGE = 'ghcr.io/besoeasy/rabta:latest'

const { t } = useI18n()

const runtime = ref('podman')
const copied = ref(false)
let copyTimer = null

const runCommand = computed(() => {
  const bin = runtime.value === 'docker' ? 'docker' : 'podman'
  return [
    `${bin} run -d \\`,
    '  --name rabta \\',
    '  --restart unless-stopped \\',
    '  -p 127.0.0.1:3232:3232 \\',
    '  -v rabta-data:/data \\',
    '  -e STORAGE=20GB \\',
    `  ${RABTA_IMAGE}`,
  ].join('\n')
})

const hasLocalRelay = computed(() =>
  normalizeRelayList(state.relay).some((url) => url === LOCAL_RABTA_URL),
)

async function copyCommand() {
  if (await copyText(runCommand.value)) {
    copied.value = true
    clearTimeout(copyTimer)
    copyTimer = setTimeout(() => (copied.value = false), 1500)
  }
}

function addLocalRelay() {
  const list = normalizeRelayList(state.relay)
  if (list.includes(LOCAL_RABTA_URL)) return
  state.relay = [...list, LOCAL_RABTA_URL].join(',')
}

onBeforeUnmount(() => clearTimeout(copyTimer))
</script>

<template>
  <section id="settings-local-rabta" class="card settings-card lrabta-card">
    <div class="lrabta-backdrop" aria-hidden="true" />

    <div class="card-head settings-card-head lrabta-head">
      <div class="settings-card-title">
        <span class="tile lrabta-tile"><WifiOff :size="15" /></span>
        <div>
          <div class="lrabta-title-row">
            <h3>{{ t('settings.localRabta.title') }}</h3>
            <span class="lrabta-badge">{{ t('settings.localRabta.badge') }}</span>
          </div>
          <p class="muted tiny">{{ t('settings.localRabta.subtitle') }}</p>
        </div>
      </div>

      <a
        :href="RABTA_REPO_URL"
        target="_blank"
        rel="noopener noreferrer"
        class="ghost small lrabta-repo-btn"
      >
        <svg viewBox="0 0 24 24" width="12" height="12" fill="currentColor" aria-hidden="true">
          <path
            d="M12 2C6.477 2 2 6.484 2 12.017c0 4.425 2.865 8.18 6.839 9.504.5.092.682-.217.682-.483 0-.237-.008-.868-.013-1.703-2.782.605-3.369-1.343-3.369-1.343-.454-1.158-1.11-1.466-1.11-1.466-.908-.62.069-.608.069-.608 1.003.07 1.53 1.032 1.53 1.032.892 1.53 2.341 1.088 2.91.832.092-.647.35-1.088.636-1.338-2.22-.253-4.555-1.113-4.555-4.951 0-1.093.39-1.988 1.029-2.688-.103-.253-.446-1.272.098-2.65 0 0 .84-.27 2.75 1.026A9.564 9.564 0 0 1 12 6.844a9.59 9.59 0 0 1 2.504.337c1.909-1.296 2.747-1.027 2.747-1.027.546 1.379.202 2.398.1 2.651.64.7 1.028 1.595 1.028 2.688 0 3.848-2.339 4.695-4.566 4.943.359.309.678.92.678 1.855 0 1.338-.012 2.419-.012 2.747 0 .268.18.58.688.482A10.02 10.02 0 0 0 22 12.017C22 6.484 17.522 2 12 2Z"
          />
        </svg>
        besoeasy/rabta
        <ArrowUpRight :size="12" aria-hidden="true" />
      </a>
    </div>

    <div class="lrabta-features">
      <div class="lrabta-chip">
        <WifiOff :size="12" aria-hidden="true" />
        <span>{{ t('settings.localRabta.featureOffline') }}</span>
      </div>
      <div class="lrabta-chip">
        <ShieldCheck :size="12" aria-hidden="true" />
        <span>{{ t('settings.localRabta.featureSigned') }}</span>
      </div>
      <div class="lrabta-chip">
        <HardDrive :size="12" aria-hidden="true" />
        <span>{{ t('settings.localRabta.featureStorage') }}</span>
      </div>
    </div>

    <div class="lrabta-cmd-wrap">
      <div class="lrabta-cmd-bar">
        <span class="lrabta-cmd-label">
          <Terminal :size="11" aria-hidden="true" />
          {{ t('settings.localRabta.quickStart') }}
        </span>
        <div class="lrabta-cmd-tools">
          <div class="mv-seg mv-seg-mini" role="tablist" :aria-label="t('settings.localRabta.runtimeAria')">
            <button
              type="button"
              role="tab"
              :aria-selected="runtime === 'podman'"
              :class="{ active: runtime === 'podman' }"
              @click="runtime = 'podman'"
            >
              Podman
            </button>
            <button
              type="button"
              role="tab"
              :aria-selected="runtime === 'docker'"
              :class="{ active: runtime === 'docker' }"
              @click="runtime = 'docker'"
            >
              Docker
            </button>
          </div>
          <button type="button" class="ghost small lrabta-copy" @click="copyCommand">
            <Check v-if="copied" :size="11" />
            <Copy v-else :size="11" />
            {{ copied ? t('app.copied') : t('app.copy') }}
          </button>
        </div>
      </div>
      <pre class="lrabta-pre"><code>{{ runCommand }}</code></pre>
    </div>

    <div class="lrabta-foot">
      <p class="muted tiny lrabta-hint">
        <i18n-t keypath="settings.localRabta.healthHint">
          <template #url><code class="inline-code">{{ LOCAL_RABTA_URL }}/api/v1/health</code></template>
        </i18n-t>
      </p>
      <button
        type="button"
        :class="['small', hasLocalRelay ? 'ghost' : 'primary']"
        :disabled="hasLocalRelay"
        @click="addLocalRelay"
      >
        <Check v-if="hasLocalRelay" :size="12" />
        <Plus v-else :size="12" />
        {{ hasLocalRelay ? t('settings.localRabta.addedLocal') : t('settings.localRabta.addLocal') }}
      </button>
    </div>
  </section>
</template>
