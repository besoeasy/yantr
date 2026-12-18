<script setup>
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { RouterLink, RouterView, useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import {
  Check,
  Copy,
  DoorOpen,
  Download,
  KeyRound,
  Moon,
  Plus,
  Search,
  Server,
  SlidersHorizontal,
  Sun,
  X,
} from '@lucide/vue'
import { copyText } from './lib/clipboard.js'
import { encryptBackup } from './lib/keys.js'
import { formatLatency, latencyTone } from './lib/latency.js'
import { timeAgo } from './lib/time.js'
import {
  state,
  fingerprint,
  restoreMachine,
  installCommand,
  relayEmpty,
} from './composables/useDashboard.js'
import {
  shell,
  openBackupModal,
  closeBackupModal,
  closeAddModal,
} from './composables/useShell.js'
import { theme, toggleTheme } from './composables/useTheme.js'
import IdentityGate from './components/IdentityGate.vue'
import CommandPalette from './components/CommandPalette.vue'
import LanguagePicker from './components/LanguagePicker.vue'

const route = useRoute()
const { t } = useI18n()
const relayLatencyLabel = computed(() => {
  if (!state.relayConnected || state.relayError) return '—'
  return formatLatency(state.relayLatencyMs)
})
const relayLatencyTone = computed(() => {
  if (!state.relayConnected || state.relayError) return 'none'
  return latencyTone(state.relayLatencyMs)
})
const relayStatusTitle = computed(() => {
  if (state.relayError) return t('app.relayError', { error: state.relayError })
  if (!state.relayConnected) return t('app.relayWaiting')
  return Number.isFinite(state.relayLatencyMs)
    ? t('app.relayConnectedLatency', { latency: formatLatency(state.relayLatencyMs) })
    : t('app.relayMeasuringLatency')
})
const copied = ref(false)
const paletteOpen = ref(false)
const backupCopied = ref(false)
const backupRevealed = ref(false)
const generatedAt = ref('')
const backupPassword = ref('')
const backupPasswordConfirm = ref('')
const backupEncryptError = ref('')
const backupEncrypting = ref(false)
const encryptedDone = ref(false)

watch(
  () => shell.showBackup,
  (open) => {
    if (!open) return
    backupRevealed.value = false
    backupCopied.value = false
    backupPassword.value = ''
    backupPasswordConfirm.value = ''
    backupEncryptError.value = ''
    encryptedDone.value = false
    generatedAt.value = new Date().toISOString()
  },
)

function backupText() {
  const identity = state.identity
  if (!identity) return ''
  return [
    t('app.backupHeader'),
    t('app.backupPublicKey', { key: identity.publicHex }),
    t('app.backupFingerprint', { fingerprint: fingerprint(identity.publicHex) }),
    t('app.backupGenerated', { time: generatedAt.value || new Date().toISOString() }),
    '',
    t('app.backupPrivateKey'),
    identity.privateB64,
    '',
    t('app.backupWarning'),
    '',
  ].join('\n')
}

async function copyBackup() {
  if (await copyText(state.identity.privateB64)) {
    backupCopied.value = true
    setTimeout(() => (backupCopied.value = false), 1500)
  }
}

function triggerDownload(text, filename) {
  const blob = new Blob([text], { type: 'text/plain;charset=utf-8' })
  const url = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.download = filename
  document.body.appendChild(link)
  link.click()
  link.remove()
  setTimeout(() => URL.revokeObjectURL(url), 1000)
}

function downloadBackup() {
  const fp = fingerprint(state.identity.publicHex).replace(' ', '')
  triggerDownload(backupText(), `yantr-key-${fp}.txt`)
}

async function downloadEncryptedBackup() {
  backupEncryptError.value = ''
  encryptedDone.value = false
  const password = backupPassword.value
  if (password.length < 8) {
    backupEncryptError.value = t('app.passwordTooShort')
    return
  }
  if (password !== backupPasswordConfirm.value) {
    backupEncryptError.value = t('app.passwordMismatch')
    return
  }
  backupEncrypting.value = true
  try {
    const text = await encryptBackup(
      state.identity.privateB64,
      password,
      state.identity.publicHex,
    )
    const fp = fingerprint(state.identity.publicHex).replace(' ', '')
    triggerDownload(text, `yantr-key-${fp}-encrypted.txt`)
    backupPassword.value = ''
    backupPasswordConfirm.value = ''
    encryptedDone.value = true
  } catch (err) {
    backupEncryptError.value = err?.message || t('app.encryptFailed')
  } finally {
    backupEncrypting.value = false
  }
}

async function copyCommand() {
  if (await copyText(installCommand())) {
    copied.value = true
    setTimeout(() => (copied.value = false), 1500)
  }
}

function onKeydown(event) {
  if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 'k') {
    event.preventDefault()
    paletteOpen.value = !paletteOpen.value
    return
  }
  if (event.key !== 'Escape') return
  if (paletteOpen.value) paletteOpen.value = false
  else if (shell.showBackup) closeBackupModal()
  else if (shell.showAdd) closeAddModal()
}

onMounted(() => window.addEventListener('keydown', onKeydown))
onBeforeUnmount(() => window.removeEventListener('keydown', onKeydown))
</script>

<template>
  <IdentityGate v-if="!state.identity" />
  <div v-else class="shell">
    <aside class="sidebar">
      <RouterLink to="/nodes" class="sidebar-brand" title="yantr" aria-label="yantr">
        <DoorOpen :size="18" />
      </RouterLink>

      <nav class="sidebar-nav" :aria-label="t('app.mainNav')">
        <RouterLink
          to="/nodes"
          :class="['shell-icon', { active: route.meta.nav === 'nodes' }]"
        >
          <Server :size="19" />
          <span class="sidebar-tip">{{ t('app.nodes') }}</span>
        </RouterLink>
        <RouterLink
          to="/settings"
          :class="['shell-icon', { active: route.meta.nav === 'settings' }]"
        >
          <SlidersHorizontal :size="19" />
          <span class="sidebar-tip">{{ t('app.settings') }}</span>
        </RouterLink>
      </nav>

      <span class="sidebar-spacer" />

      <div class="sidebar-actions">
        <button
          type="button"
          class="shell-icon"
          :title="t('app.commandPaletteShortcut')"
          :aria-label="t('app.commandPalette')"
          @click="paletteOpen = true"
        >
          <Search :size="17" />
          <span class="sidebar-tip">{{ t('app.commandPalette') }} <kbd>⌘K</kbd></span>
        </button>
        <RouterLink
          to="/settings"
          :class="['shell-status', { err: !!state.relayError }]"
          :title="relayStatusTitle"
          :aria-label="t('app.relayStatus', { status: relayStatusTitle })"
        >
          <span :class="['shell-status-dot', { on: state.relayConnected, err: !!state.relayError }]" />
          <span :class="['shell-latency', relayLatencyTone]">{{ relayLatencyLabel }}</span>
          <span class="sidebar-tip">{{ relayStatusTitle }}</span>
        </RouterLink>
        <LanguagePicker />
        <button
          type="button"
          class="shell-icon"
          :title="theme === 'dark' ? t('app.switchToLight') : t('app.switchToDark')"
          :aria-label="t('app.toggleTheme')"
          @click="toggleTheme"
        >
          <Sun v-if="theme === 'dark'" :size="17" />
          <Moon v-else :size="17" />
          <span class="sidebar-tip">
            {{ theme === 'dark' ? t('app.switchToLight') : t('app.switchToDark') }}
          </span>
        </button>
        <button
          type="button"
          class="shell-icon"
          :title="t('app.panelKey')"
          :aria-label="t('app.panelKey')"
          @click="openBackupModal"
        >
          <KeyRound :size="17" />
          <span class="sidebar-tip">{{ t('app.panelKey') }}</span>
        </button>
      </div>
    </aside>

    <header class="mobilebar">
      <RouterLink to="/nodes" class="mobilebar-brand" title="yantr" aria-label="yantr">
        <DoorOpen :size="16" />
        <span>yantr</span>
      </RouterLink>

      <nav class="mobilebar-nav" :aria-label="t('app.mainNav')">
        <RouterLink
          to="/nodes"
          :class="['shell-icon', { active: route.meta.nav === 'nodes' }]"
          :title="t('app.nodes')"
          :aria-label="t('app.nodes')"
        >
          <Server :size="16" />
        </RouterLink>
        <RouterLink
          to="/settings"
          :class="['shell-icon', { active: route.meta.nav === 'settings' }]"
          :title="t('app.settings')"
          :aria-label="t('app.settings')"
        >
          <SlidersHorizontal :size="16" />
        </RouterLink>
      </nav>

      <span class="mobilebar-spacer" />

      <div class="mobilebar-actions">
        <button
          type="button"
          class="shell-icon"
          :title="t('app.commandPaletteShortcut')"
          :aria-label="t('app.commandPalette')"
          @click="paletteOpen = true"
        >
          <Search :size="16" />
        </button>
        <RouterLink
          to="/settings"
          :class="['shell-icon mobilebar-status', { err: !!state.relayError }]"
          :title="relayStatusTitle"
          :aria-label="t('app.relayStatus', { status: relayStatusTitle })"
        >
          <span :class="['shell-status-dot', { on: state.relayConnected, err: !!state.relayError }]" />
        </RouterLink>
        <LanguagePicker />
        <button
          type="button"
          class="shell-icon"
          :title="theme === 'dark' ? t('app.switchToLight') : t('app.switchToDark')"
          :aria-label="t('app.toggleTheme')"
          @click="toggleTheme"
        >
          <Sun v-if="theme === 'dark'" :size="16" />
          <Moon v-else :size="16" />
        </button>
        <button
          type="button"
          class="shell-icon"
          :title="t('app.panelKey')"
          :aria-label="t('app.panelKey')"
          @click="openBackupModal"
        >
          <KeyRound :size="16" />
        </button>
      </div>
    </header>

    <main class="content">
      <RouterView />
    </main>

    <CommandPalette :open="paletteOpen" @close="paletteOpen = false" />

    <div v-if="shell.showAdd" class="modal-backdrop" @click.self="closeAddModal">
      <div class="modal">
        <div class="modal-head">
          <div class="modal-title">
            <div class="tile"><Plus :size="17" /></div>
            <div>
              <h2>{{ t('app.installNode') }}</h2>
              <p class="muted tiny">{{ t('app.installNodeSub') }}</p>
            </div>
          </div>
          <button type="button" class="icon-btn" :aria-label="t('app.close')" @click="closeAddModal">
            <X :size="14" />
          </button>
        </div>
        <p class="muted modal-copy">{{ t('app.installCopy') }}</p>

        <div class="cmd">
          <code>{{ installCommand() }}</code>
          <button type="button" class="ghost small" :disabled="relayEmpty" :title="relayEmpty ? t('app.setRelayFirst') : t('app.copyInstallCommand')" @click="copyCommand">
            <Check v-if="copied" :size="12" />
            <Copy v-else :size="12" />
            {{ copied ? t('app.copied') : t('app.copy') }}
          </button>
        </div>
        <p v-if="relayEmpty" class="banner error-banner">
          {{ t('app.noRelayBanner') }}
        </p>

        <div class="modal-note">
          <span class="muted">{{ t('app.panelFingerprint') }}</span>
          <code>{{ fingerprint(state.identity.publicHex) }}</code>
        </div>

        <div v-if="state.ignored.length" class="ignored-nodes">
          <h3>{{ t('app.hiddenNodes') }}</h3>
          <ul class="ignored-list">
            <li v-for="entry in state.ignored" :key="entry.key">
              <div class="ignored-node">
                <strong>{{ entry.name || fingerprint(entry.key) }}</strong>
                <span class="muted tiny">
                  <code :title="entry.key">{{ fingerprint(entry.key) }}</code>
                  <template v-if="entry.lastSeen"> · {{ t('app.lastSeen', { time: timeAgo(entry.lastSeen, state.now) }) }}</template>
                </span>
              </div>
              <button type="button" class="ghost small" @click="restoreMachine(entry.key)">{{ t('app.restore') }}</button>
            </li>
          </ul>
        </div>

        <div class="modal-actions">
          <button type="button" class="ghost small" @click="closeAddModal">{{ t('app.close') }}</button>
        </div>
      </div>
    </div>

    <div v-if="shell.showBackup" class="modal-backdrop" @click.self="closeBackupModal">
      <div class="modal">
        <div class="modal-head">
          <div class="modal-title">
            <div class="tile"><KeyRound :size="17" /></div>
            <div>
              <h2>{{ t('app.backupTitle') }}</h2>
              <p class="muted tiny">{{ t('app.panelIdentity', { fingerprint: fingerprint(state.identity.publicHex) }) }}</p>
            </div>
          </div>
          <button type="button" class="icon-btn" :aria-label="t('app.close')" @click="closeBackupModal">
            <X :size="14" />
          </button>
        </div>
        <p class="muted modal-copy">{{ t('app.backupCopy') }}</p>
        <template v-if="backupRevealed">
          <pre class="key-block private-key-block">{{ state.identity.privateB64 }}</pre>
        </template>
        <div v-else class="key-hidden">
          <p class="muted tiny">{{ t('app.revealHint') }}</p>
          <button type="button" class="ghost small" @click="backupRevealed = true">
            {{ t('app.revealKey') }}
          </button>
        </div>
        <div class="modal-actions">
          <button type="button" class="ghost small" :disabled="!backupRevealed" @click="copyBackup">
            <Check v-if="backupCopied" :size="12" />
            <Copy v-else :size="12" />
            {{ backupCopied ? t('app.copied') : t('app.copyKey') }}
          </button>
          <button type="button" class="primary small" :disabled="!backupRevealed" @click="downloadBackup">
            <Download :size="12" />
            {{ t('app.downloadBackup') }}
          </button>
          <button type="button" class="ghost small" @click="closeBackupModal">{{ t('app.close') }}</button>
        </div>
        <div v-if="backupRevealed" class="backup-encrypt">
          <div>
            <strong>{{ t('app.protectCopy') }}</strong>
            <p class="muted tiny">
              {{ t('app.protectCopyHint') }}
            </p>
          </div>
          <div class="backup-encrypt-fields">
            <label class="field">
              <span>{{ t('app.password') }}</span>
              <input
                v-model="backupPassword"
                type="password"
                autocomplete="new-password"
                :placeholder="t('app.passwordPlaceholder')"
              />
            </label>
            <label class="field">
              <span>{{ t('app.confirmPassword') }}</span>
              <input
                v-model="backupPasswordConfirm"
                type="password"
                autocomplete="new-password"
                :placeholder="t('app.repeatPassword')"
              />
            </label>
          </div>
          <p v-if="backupEncryptError" class="error">{{ backupEncryptError }}</p>
          <p v-else-if="encryptedDone" class="muted tiny">{{ t('app.encryptedDone') }}</p>
          <div class="modal-actions">
            <button
              type="button"
              class="ghost small"
              :disabled="backupEncrypting || !backupPassword"
              @click="downloadEncryptedBackup"
            >
              <Download :size="12" />
              {{ backupEncrypting ? t('app.encrypting') : t('app.downloadEncrypted') }}
            </button>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>
