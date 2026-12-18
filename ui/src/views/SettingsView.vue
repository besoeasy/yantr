<script setup>
import { computed, onBeforeUnmount, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  Check,
  Copy,
  EyeOff,
  KeyRound,
  LogOut,
  Moon,
  Palette,
  RadioTower,
  Sun,
  WifiOff,
} from '@lucide/vue'
import { copyText } from '../lib/clipboard.js'
import {
  fingerprint,
  forgetIdentity,
  restoreMachine,
  state,
} from '../composables/useDashboard.js'
import { openBackupModal } from '../composables/useShell.js'
import { timeAgo } from '../lib/time.js'
import { setTheme, theme } from '../composables/useTheme.js'
import { SUPPORTED_LOCALES } from '../i18n/locales.js'
import { setLocale } from '../i18n/index.js'
import SettingsRelayCard from '../components/SettingsRelayCard.vue'
import SettingsLocalRabtaCard from '../components/SettingsLocalRabtaCard.vue'

const { t, locale } = useI18n()

const activeSection = ref('settings-relay')
const keyCopied = ref(false)
let copyTimer = null

const sections = computed(() => [
  {
    id: 'settings-relay',
    label: t('settings.relay'),
    icon: RadioTower,
    dot: state.relayError ? 'err' : state.relayConnected ? 'on' : '',
  },
  { id: 'settings-local-rabta', label: t('settings.localRabta.nav'), icon: WifiOff },
  { id: 'settings-appearance', label: t('settings.appearance'), icon: Palette },
  { id: 'settings-key', label: t('settings.panelKey'), icon: KeyRound },
  {
    id: 'settings-hidden',
    label: t('settings.hiddenNodes'),
    icon: EyeOff,
    count: state.ignored.length || null,
  },
  { id: 'settings-browser', label: t('settings.thisBrowser'), icon: LogOut, danger: true },
])

function jumpTo(id) {
  activeSection.value = id
  const el = document.getElementById(id)
  if (el) el.scrollIntoView({ behavior: 'smooth', block: 'start' })
}

async function copyPublicKey() {
  if (!state.identity?.publicHex) return
  if (await copyText(state.identity.publicHex)) {
    keyCopied.value = true
    clearTimeout(copyTimer)
    copyTimer = setTimeout(() => (keyCopied.value = false), 1500)
  }
}

function signOut() {
  const ok = window.confirm(t('settings.signOutConfirm'))
  if (!ok) return
  forgetIdentity()
}

onBeforeUnmount(() => clearTimeout(copyTimer))
</script>

<template>
  <div class="page settings-page">
    <header class="page-head">
      <div>
        <h2>{{ t('settings.title') }}</h2>
        <p class="page-sub">{{ t('settings.subtitle') }}</p>
      </div>
    </header>

    <div class="settings-layout">
      <nav class="settings-nav" :aria-label="t('settings.title')">
        <button
          v-for="item in sections"
          :key="item.id"
          type="button"
          :class="['settings-nav-item', { active: activeSection === item.id, danger: item.danger }]"
          @click="jumpTo(item.id)"
        >
          <component :is="item.icon" :size="14" />
          <span>{{ item.label }}</span>
          <span
            v-if="item.dot"
            :class="['shell-status-dot', item.dot]"
            aria-hidden="true"
          />
          <span v-else-if="item.count != null" class="settings-nav-count">{{ item.count }}</span>
        </button>
      </nav>

      <div class="settings-stack">
        <SettingsRelayCard />
        <SettingsLocalRabtaCard />

        <section id="settings-appearance" class="card settings-card">
          <div class="card-head settings-card-head">
            <div class="settings-card-title">
              <span class="tile"><Palette :size="15" /></span>
              <div>
                <h3>{{ t('settings.appearance') }}</h3>
                <p class="muted tiny">{{ t('settings.appearanceDesc') }}</p>
              </div>
            </div>
          </div>

          <div class="theme-choice" role="group" :aria-label="t('settings.themeAria')">
            <button
              type="button"
              :class="['theme-option', { active: theme === 'light' }]"
              @click="setTheme('light')"
            >
              <Sun :size="15" />
              <span>
                <strong>{{ t('settings.themeLight') }}</strong>
                <small>{{ t('settings.themeLightSub') }}</small>
              </span>
              <Check v-if="theme === 'light'" :size="13" />
            </button>
            <button
              type="button"
              :class="['theme-option', { active: theme === 'dark' }]"
              @click="setTheme('dark')"
            >
              <Moon :size="15" />
              <span>
                <strong>{{ t('settings.themeDark') }}</strong>
                <small>{{ t('settings.themeDarkSub') }}</small>
              </span>
              <Check v-if="theme === 'dark'" :size="13" />
            </button>
          </div>

          <div class="settings-divider" />

          <div class="settings-subhead">
            <strong>{{ t('language.title') }}</strong>
            <p class="muted tiny">{{ t('language.description') }}</p>
          </div>
          <div class="language-grid" role="radiogroup" :aria-label="t('language.label')">
            <button
              v-for="item in SUPPORTED_LOCALES"
              :key="item.code"
              type="button"
              role="radio"
              :aria-checked="item.code === locale"
              :class="['language-option', { active: item.code === locale }]"
              :lang="item.code"
              @click="setLocale(item.code)"
            >
              <span class="language-option-meta">
                <span class="language-option-native">{{ item.native }}</span>
                <span class="language-option-english">{{ item.english }}</span>
              </span>
              <Check v-if="item.code === locale" :size="13" class="language-option-check" />
            </button>
          </div>
        </section>

        <section id="settings-key" class="card settings-card">
          <div class="card-head settings-card-head">
            <div class="settings-card-title">
              <span class="tile"><KeyRound :size="15" /></span>
              <div>
                <h3>{{ t('settings.panelKey') }}</h3>
                <p class="muted tiny">
                  {{ t('settings.fingerprint') }}:
                  <code class="inline-code">{{ fingerprint(state.identity.publicHex) }}</code>
                </p>
              </div>
            </div>
            <div class="settings-key-actions">
              <button type="button" class="ghost small" @click="copyPublicKey">
                <Check v-if="keyCopied" :size="12" />
                <Copy v-else :size="12" />
                {{ keyCopied ? t('app.copied') : t('app.copy') }}
              </button>
              <button type="button" class="ghost small" @click="openBackupModal">
                <KeyRound :size="12" />
                {{ t('settings.backupPrivateKey') }}
              </button>
            </div>
          </div>
          <p class="muted">{{ t('settings.panelKeyCopy') }}</p>
          <pre class="key-block">{{ state.identity.publicHex }}</pre>
        </section>

        <section id="settings-hidden" class="card settings-card">
          <div class="card-head settings-card-head">
            <div class="settings-card-title">
              <span class="tile"><EyeOff :size="15" /></span>
              <div>
                <h3>{{ t('settings.hiddenNodes') }}</h3>
                <p class="muted tiny">
                  {{ state.ignored.length ? t('settings.hiddenNodesCopy') : t('settings.noHiddenNodes') }}
                </p>
              </div>
            </div>
          </div>
          <ul v-if="state.ignored.length" class="ignored-list">
            <li v-for="entry in state.ignored" :key="entry.key">
              <div class="ignored-node">
                <strong>{{ entry.name || fingerprint(entry.key) }}</strong>
                <span class="muted tiny">
                  <code :title="entry.key">{{ fingerprint(entry.key) }}</code>
                  <template v-if="entry.lastSeen">
                    · {{ t('settings.lastSeen', { time: timeAgo(entry.lastSeen, state.now) }) }}
                  </template>
                </span>
              </div>
              <button type="button" class="ghost small" @click="restoreMachine(entry.key)">
                {{ t('settings.restore') }}
              </button>
            </li>
          </ul>
        </section>

        <section id="settings-browser" class="card settings-card settings-danger-card">
          <div class="card-head settings-card-head">
            <div class="settings-card-title">
              <span class="tile settings-danger-tile"><LogOut :size="15" /></span>
              <div>
                <h3>{{ t('settings.thisBrowser') }}</h3>
                <p class="muted tiny">{{ t('settings.thisBrowserCopy') }}</p>
              </div>
            </div>
            <button type="button" class="ghost small danger" @click="signOut">
              <LogOut :size="12" />
              {{ t('settings.signOutClear') }}
            </button>
          </div>
        </section>
      </div>
    </div>
  </div>
</template>
