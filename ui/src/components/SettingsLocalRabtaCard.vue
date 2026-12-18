<script setup>
import { useI18n } from 'vue-i18n'
import { ArrowUpRight, WifiOff } from '@lucide/vue'

const RABTA_REPO_URL = 'https://github.com/besoeasy/rabta'
const { t } = useI18n()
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
  </section>
</template>
