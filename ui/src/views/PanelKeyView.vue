<script setup>
import { onBeforeUnmount, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  Check,
  Copy,
  Download,
  Eye,
  EyeOff,
  KeyRound,
  Lock,
  LogOut,
  ShieldCheck,
} from '@lucide/vue'
import { copyText } from '../lib/clipboard.js'
import { encryptBackup } from '../lib/keys.js'
import { fingerprint, forgetIdentity, state } from '../composables/useDashboard.js'

const { t } = useI18n()

const publicCopied = ref(false)
const privateCopied = ref(false)
const privateRevealed = ref(false)
const backupPassword = ref('')
const backupPasswordConfirm = ref('')
const backupEncryptError = ref('')
const backupEncrypting = ref(false)
const encryptedDone = ref(false)

let publicCopyTimer = null
let privateCopyTimer = null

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

function backupText() {
  const identity = state.identity
  if (!identity) return ''
  return [
    t('app.backupHeader'),
    t('app.backupPublicKey', { key: identity.publicHex }),
    t('app.backupFingerprint', { fingerprint: fingerprint(identity.publicHex) }),
    t('app.backupGenerated', { time: new Date().toISOString() }),
    '',
    t('app.backupPrivateKey'),
    identity.privateB64,
    '',
    t('app.backupWarning'),
    '',
  ].join('\n')
}

async function copyPublicKey() {
  if (!state.identity?.publicHex) return
  if (await copyText(state.identity.publicHex)) {
    publicCopied.value = true
    clearTimeout(publicCopyTimer)
    publicCopyTimer = setTimeout(() => (publicCopied.value = false), 1500)
  }
}

async function copyPrivateKey() {
  if (!state.identity?.privateB64) return
  if (await copyText(state.identity.privateB64)) {
    privateCopied.value = true
    clearTimeout(privateCopyTimer)
    privateCopyTimer = setTimeout(() => (privateCopied.value = false), 1500)
  }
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

function signOut() {
  if (!window.confirm(t('settings.signOutConfirm'))) return
  forgetIdentity()
}

onBeforeUnmount(() => {
  clearTimeout(publicCopyTimer)
  clearTimeout(privateCopyTimer)
})
</script>

<template>
  <div class="page settings-page key-page">
    <header class="settings-hero">
      <h2>{{ t('app.panelKey') }}</h2>
      <p>
        {{ t('app.panelIdentity', { fingerprint: fingerprint(state.identity.publicHex) }) }}
      </p>
    </header>

    <section class="settings-group" :aria-label="t('settings.panelKey')">
      <div class="settings-group-body">
        <div id="key-public" class="card settings-card">
          <div class="card-head settings-card-head">
            <div class="settings-card-title">
              <span class="tile"><ShieldCheck :size="15" /></span>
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
                <Check v-if="publicCopied" :size="12" />
                <Copy v-else :size="12" />
                {{ publicCopied ? t('app.copied') : t('app.copy') }}
              </button>
            </div>
          </div>
          <p class="muted">{{ t('settings.panelKeyCopy') }}</p>
          <pre class="key-block">{{ state.identity.publicHex }}</pre>
        </div>

        <div id="key-backup" class="card settings-card">
          <div class="card-head settings-card-head">
            <div class="settings-card-title">
              <span class="tile"><KeyRound :size="15" /></span>
              <div>
                <h3>{{ t('app.backupTitle') }}</h3>
                <p class="muted tiny">{{ t('app.backupCopy') }}</p>
              </div>
            </div>
            <button
              type="button"
              class="ghost small"
              @click="privateRevealed = !privateRevealed"
            >
              <EyeOff v-if="privateRevealed" :size="12" />
              <Eye v-else :size="12" />
              {{ privateRevealed ? t('app.close') : t('app.revealKey') }}
            </button>
          </div>

          <template v-if="privateRevealed">
            <pre class="key-block private-key-block">{{ state.identity.privateB64 }}</pre>
            <div class="modal-actions">
              <button type="button" class="ghost small" @click="copyPrivateKey">
                <Check v-if="privateCopied" :size="12" />
                <Copy v-else :size="12" />
                {{ privateCopied ? t('app.copied') : t('app.copyKey') }}
              </button>
              <button type="button" class="primary small" @click="downloadBackup">
                <Download :size="12" />
                {{ t('app.downloadBackup') }}
              </button>
            </div>

            <div class="backup-encrypt">
              <div>
                <strong class="key-encrypt-title">
                  <Lock :size="12" />
                  {{ t('app.protectCopy') }}
                </strong>
                <p class="muted tiny">{{ t('app.protectCopyHint') }}</p>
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
          </template>
          <div v-else class="key-hidden">
            <p class="muted tiny">{{ t('app.revealHint') }}</p>
            <button type="button" class="ghost small" @click="privateRevealed = true">
              <Eye :size="12" />
              {{ t('app.revealKey') }}
            </button>
          </div>
        </div>
      </div>
    </section>

    <section class="settings-group" :aria-label="t('settings.thisBrowser')">
      <div id="key-browser" class="card settings-card settings-danger-card">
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
      </div>
    </section>
  </div>
</template>
