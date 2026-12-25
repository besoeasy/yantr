<script setup>
import { computed } from 'vue'
import { RouterLink, RouterView, useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import {
  DoorOpen,
  KeyRound,
  LayoutGrid,
  Moon,
  Server,
  SlidersHorizontal,
  Sun,
} from '@lucide/vue'
import { formatLatency } from './lib/latency.js'
import { state } from './composables/useDashboard.js'
import { theme, toggleTheme } from './composables/useTheme.js'
import IdentityGate from './components/IdentityGate.vue'
import LanguagePicker from './components/LanguagePicker.vue'

const route = useRoute()
const { t } = useI18n()
const relayStatusTitle = computed(() => {
  if (state.relayError) return t('app.relayError', { error: state.relayError })
  if (!state.relayConnected) return t('app.relayWaiting')
  return Number.isFinite(state.relayLatencyMs)
    ? t('app.relayConnectedLatency', { latency: formatLatency(state.relayLatencyMs) })
    : t('app.relayMeasuringLatency')
})
</script>

<template>
  <IdentityGate v-if="!state.identity" />
  <div v-else class="shell">
    <aside class="sidebar">
      <nav class="sidebar-nav" :aria-label="t('app.mainNav')">
        <RouterLink
          to="/nodes"
          :class="['shell-icon', { active: route.meta.nav === 'nodes' }]"
        >
          <Server :size="19" />
          <span class="sidebar-tip">{{ t('app.nodes') }}</span>
        </RouterLink>
        <RouterLink
          to="/templates"
          :class="['shell-icon', { active: route.meta.nav === 'templates' }]"
          :title="t('app.templates')"
          :aria-label="t('app.templates')"
        >
          <LayoutGrid :size="19" />
          <span class="sidebar-tip">{{ t('app.templates') }}</span>
        </RouterLink>
        <RouterLink
          to="/key"
          :class="['shell-icon', { active: route.meta.nav === 'key' }]"
          :title="t('app.panelKey')"
          :aria-label="t('app.panelKey')"
        >
          <KeyRound :size="19" />
          <span class="sidebar-tip">{{ t('app.panelKey') }}</span>
        </RouterLink>
        <RouterLink
          to="/settings"
          :class="['shell-icon', { active: route.meta.nav === 'settings' }]"
        >
          <SlidersHorizontal :size="19" />
          <span class="sidebar-tip">{{ t('app.settings') }}</span>
        </RouterLink>
      </nav>

      <div class="sidebar-divider" aria-hidden="true" />

      <div class="sidebar-actions">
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
        <LanguagePicker />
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
          to="/templates"
          :class="['shell-icon', { active: route.meta.nav === 'templates' }]"
          :title="t('app.templates')"
          :aria-label="t('app.templates')"
        >
          <LayoutGrid :size="16" />
        </RouterLink>
        <RouterLink
          to="/key"
          :class="['shell-icon', { active: route.meta.nav === 'key' }]"
          :title="t('app.panelKey')"
          :aria-label="t('app.panelKey')"
        >
          <KeyRound :size="16" />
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
      </div>
    </header>

    <main class="content">
      <RouterView />
    </main>
  </div>
</template>
