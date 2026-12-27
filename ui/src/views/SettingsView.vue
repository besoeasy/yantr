<script setup>
import { useI18n } from 'vue-i18n'
import {
  Check,
  EyeOff,
  Moon,
  Palette,
  Sun,
} from '@lucide/vue'
import {
  fingerprint,
  restoreMachine,
  state,
} from '../composables/useDashboard.js'
import { timeAgo } from '../lib/time.js'
import { setTheme, theme } from '../composables/useTheme.js'
import { SUPPORTED_LOCALES } from '../i18n/locales.js'
import { setLocale } from '../i18n/index.js'
import SettingsRelayCard from '../components/SettingsRelayCard.vue'
import SettingsLocalRabtaCard from '../components/SettingsLocalRabtaCard.vue'
import SettingsCacheCard from '../components/SettingsCacheCard.vue'

const { t, locale } = useI18n()
</script>

<template>
  <div class="page settings-page">
    <header class="settings-hero">
      <h2>{{ t('settings.title') }}</h2>
      <p>{{ t('settings.subtitle') }}</p>
    </header>

    <section class="settings-group" :aria-label="t('settings.relay')">
      <div class="settings-group-body">
        <SettingsRelayCard />
        <SettingsLocalRabtaCard />
        <SettingsCacheCard />
      </div>
    </section>

    <section class="settings-group" :aria-label="t('settings.appearance')">
      <div id="settings-appearance" class="card settings-card">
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
      </div>
    </section>

    <section class="settings-group" :aria-label="t('settings.hiddenNodes')">
      <div id="settings-hidden" class="card settings-card">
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
      </div>
    </section>
  </div>
</template>
