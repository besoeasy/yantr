<script setup>
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { DoorOpen, KeyRound, Lock, ShieldCheck, Upload } from '@lucide/vue'
import { state, createIdentity, recoverIdentity, fingerprint } from '../composables/useDashboard.js'
import { isEncryptedBackup, parsePrivateKeyInput } from '../lib/keys.js'
import LanguagePicker from './LanguagePicker.vue'

const { t } = useI18n()
const mode = ref('welcome')
const privateKey = ref('')
const password = ref('')
const busy = ref(false)
const encrypted = computed(() => isEncryptedBackup(privateKey.value))

async function loadBackupFile(event) {
  const file = event.target?.files?.[0]
  if (!file) return
  try {
    const text = await file.text()
    privateKey.value = isEncryptedBackup(text) ? text.trim() : parsePrivateKeyInput(text)
    password.value = ''
  } catch (err) {
    state.identityError = err?.message || t('gate.readFileFailed')
  }
  if (event.target) event.target.value = ''
}

async function generate() {
  busy.value = true
  await createIdentity()
  busy.value = false
}

async function recover() {
  busy.value = true
  const ok = await recoverIdentity(privateKey.value, password.value)
  busy.value = false
  if (ok) {
    privateKey.value = ''
    password.value = ''
  }
}

function backToWelcome() {
  mode.value = 'welcome'
  password.value = ''
  state.identityError = ''
}
</script>

<template>
  <div class="gate">
    <div class="gate-card">
      <div class="gate-head">
        <div class="gate-brand">
          <div class="gate-mark"><DoorOpen :size="20" /></div>
          <div>
            <h2>yantr</h2>
            <p>{{ t('gate.panelIdentity') }}</p>
          </div>
        </div>
        <LanguagePicker />
      </div>

      <template v-if="mode === 'welcome'">
        <p class="gate-copy">{{ t('gate.copy') }}</p>
        <button class="primary wide gate-btn" :disabled="busy" @click="generate">
          <KeyRound :size="14" />
          {{ busy ? t('gate.generating') : t('gate.createKey') }}
        </button>
        <button class="ghost wide gate-btn" :disabled="busy" @click="mode = 'restore'">
          <Upload :size="14" />
          {{ t('gate.restoreFromBackup') }}
        </button>
        <div class="gate-divider">{{ t('gate.howItWorks') }}</div>
        <div class="secure-list">
          <div class="secure-item">
            <ShieldCheck :size="13" />
            <span>{{ t('gate.secureSign') }}</span>
          </div>
          <div class="secure-item">
            <Lock :size="13" />
            <span>{{ t('gate.secureTrust') }}</span>
          </div>
          <div class="secure-item">
            <KeyRound :size="13" />
            <span>{{ t('gate.secureBackup') }}</span>
          </div>
        </div>
      </template>

      <template v-else>
        <p class="gate-copy">{{ t('gate.restoreCopy') }}</p>
        <label class="field">
          <span>{{ t('gate.privateKeyLabel') }}</span>
          <textarea
            v-model="privateKey"
            rows="4"
            class="mono"
            placeholder="MC4CAQAwBQYDK2VwBCIE…"
            spellcheck="false"
          />
        </label>
        <label class="field">
          <span>{{ t('gate.chooseBackup') }}</span>
          <input type="file" accept=".txt,text/plain" @change="loadBackupFile" />
        </label>
        <label v-if="encrypted" class="field">
          <span>{{ t('gate.backupPassword') }}</span>
          <input
            v-model="password"
            type="password"
            autocomplete="current-password"
            :placeholder="t('gate.backupPasswordPlaceholder')"
          />
        </label>
        <p v-if="state.identityError" class="error">{{ state.identityError }}</p>
        <button
          class="primary wide gate-btn"
          :disabled="busy || !privateKey.trim() || (encrypted && !password)"
          @click="recover"
        >
          <KeyRound :size="14" />
          {{ busy ? t('gate.restoring') : encrypted ? t('gate.decryptRestore') : t('gate.restoreKey') }}
        </button>
        <button class="ghost wide gate-btn" :disabled="busy" @click="backToWelcome">
          {{ t('gate.back') }}
        </button>
      </template>

      <p v-if="state.identityError && mode === 'welcome'" class="error">{{ state.identityError }}</p>
      <p v-if="state.identity" class="muted tiny gate-active">
        {{ t('gate.activeKey', { fingerprint: fingerprint(state.identity.publicHex) }) }}
      </p>
    </div>
  </div>
</template>
