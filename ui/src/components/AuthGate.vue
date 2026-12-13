<script setup>
import { computed, onMounted, onUnmounted, ref, watch, nextTick } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  Copy, Check, LoaderCircle, Eye, EyeOff, AlertTriangle,
  Download, ArrowLeft
} from '@lucide/vue'
import { useNotification } from '../composables/useNotification'
import { useYantrAuth } from '../composables/useYantrAuth'
import { derivePrivateKey, getPublicKey } from '../utils/crypto.js'
import { copyText } from '../utils/clipboard.js'

const { t } = useI18n()
const toast = useNotification()
const { authState, loginYantr, setupYantrAdmin } = useYantrAuth()

const password = ref('')
const pin = ref('')
const passwordConfirm = ref('')
const pinConfirm = ref('')
const showPassword = ref(false)
const showPin = ref(false)
const submitting = ref(false)
const localError = ref('')
const passwordInput = ref(null)
const confirmPasswordInput = ref(null)

const isSetup = computed(() => !authState.configured)

// ─── Strength indicator ──────────────────────────────────────────────────────
const strength = computed(() => {
  const pw = password.value
  const p = pin.value
  if (!pw || !p) {
    return { label: t('authGate.strengthEmpty'), score: 0, bar: '', textColor: 'yantra-text-secondary' }
  }
  let score = 0
  if (pw.length >= 8) score += 1
  if (pw.length >= 12) score += 1
  if (/[A-Z]/.test(pw) && /[0-9]/.test(pw)) score += 1
  if (/[^A-Za-z0-9]/.test(pw)) score += 1
  if (p.length >= 4) score += 1

  if (score <= 2) return { label: t('authGate.strengthWeak'), score: 1, bar: 'yantra-auth__bar--weak', textColor: 'yantra-text-danger' }
  if (score <= 3) return { label: t('authGate.strengthFair'), score: 2, bar: 'yantra-auth__bar--fair', textColor: 'yantra-text-warn' }
  if (score <= 4) return { label: t('authGate.strengthGood'), score: 3, bar: 'yantra-auth__bar--good', textColor: 'yantra-text-accent' }
  return { label: t('authGate.strengthStrong'), score: 4, bar: 'yantra-auth__bar--strong', textColor: 'yantra-text-ok' }
})

// ─── Random key generator ───────────────────────────────────────────────────
function generateRandomSecret() {
  const chars = 'abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789!@#$%^&*()'
  let pw = ''
  const array = new Uint8Array(16)
  crypto.getRandomValues(array)
  for (let i = 0; i < 16; i++) {
    pw += chars[array[i] % chars.length]
  }
  let p = ''
  const pinArray = new Uint8Array(6)
  crypto.getRandomValues(pinArray)
  for (let i = 0; i < 6; i++) {
    p += (pinArray[i] % 10).toString()
  }
  password.value = pw
  pin.value = p
  passwordConfirm.value = pw
  pinConfirm.value = p
  showPassword.value = true
  showPin.value = true
  toast.success(t('authGate.messages.generated'))
}

// ─── Live public key derivation ───────────────────────────────────────────────
const derivedPublicKey = ref('')
const derivingKey = ref(false)
const copied = ref(false)
let deriveTimer = null

watch([password, pin], ([pw, p]) => {
  derivedPublicKey.value = ''
  clearTimeout(deriveTimer)
  if (!isSetup.value || !pw || !p) return
  deriveTimer = setTimeout(async () => {
    derivingKey.value = true
    try {
      const priv = await derivePrivateKey(pw, p)
      derivedPublicKey.value = getPublicKey(priv)
    } catch {
      derivedPublicKey.value = ''
    } finally {
      derivingKey.value = false
    }
  }, 250)
})

const formattedPublicKey = computed(() => {
  if (!derivedPublicKey.value) return ''
  return derivedPublicKey.value.match(/.{1,8}/g)?.join(' ') || derivedPublicKey.value
})


async function copyPublicKey() {
  if (!derivedPublicKey.value) return
  if (!(await copyText(derivedPublicKey.value))) return
  copied.value = true
  toast.success(t('authGate.messages.publicKeyCopied'))
  setTimeout(() => { copied.value = false }, 2000)
}

function downloadKeyBackup() {
  if (!derivedPublicKey.value) return
  const backupData = `=====================================================
YANTR ED25519 ADMIN IDENTITY BACKUP
=====================================================
Generated: ${new Date().toISOString()}

PUBLIC KEY:
${derivedPublicKey.value}

ENVIRONMENT VARIABLE:
YANTR_ADMIN_PUBLIC_KEY=${derivedPublicKey.value}

CRITICAL NOTICE:
Yantr uses stateless Ed25519 authentication derived from
your Password and PIN. Your private key is NEVER stored
on the server or database. If lost, your account cannot be recovered.
=====================================================
`
  const blob = new Blob([backupData], { type: 'text/plain;charset=utf-8' })
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = `yantr-admin-key-${derivedPublicKey.value.slice(0, 8)}.txt`
  a.click()
  URL.revokeObjectURL(url)
  toast.success(t('authGate.messages.backupDownloaded'))
}

// ─── Steps ───────────────────────────────────────────────────────────────────
const activeTab = ref(0)

const stepHeading = computed(() => [
  t('authGate.setupHeading'),
  t('authGate.confirmHeading'),
  t('authGate.keyHeading'),
][activeTab.value])

const stepSubtitle = computed(() => [
  t('authGate.setupSubtitle'),
  t('authGate.confirmSubtitle'),
  t('authGate.keySubtitle'),
][activeTab.value])

function goToStep(stepIndex) {
  if (!isSetup.value) return
  if (stepIndex === 1) {
    if (!password.value || !pin.value) {
      localError.value = t('authGate.errors.fillBoth')
      return
    }
    if (password.value.length < 8) {
      localError.value = t('authGate.errors.passwordTooShort')
      return
    }
    localError.value = ''
    activeTab.value = 1
    nextTick(() => confirmPasswordInput.value?.focus())
  } else if (stepIndex === 2) {
    if (password.value !== passwordConfirm.value) {
      localError.value = t('authGate.errors.passwordMismatch')
      return
    }
    if (pin.value !== pinConfirm.value) {
      localError.value = t('authGate.errors.pinMismatch')
      return
    }
    localError.value = ''
    activeTab.value = 2
  } else {
    localError.value = ''
    activeTab.value = 0
  }
}

function handleFormSubmit() {
  if (!isSetup.value) {
    submit()
    return
  }
  if (activeTab.value === 0) {
    goToStep(1)
  } else if (activeTab.value === 1) {
    goToStep(2)
  } else if (activeTab.value === 2) {
    submit()
  }
}

function validate() {
  if (!String(password.value).trim()) return t('authGate.errors.passwordRequired')
  if (!String(pin.value).trim()) return t('authGate.errors.pinRequired')
  if (isSetup.value) {
    if (password.value !== passwordConfirm.value) return t('authGate.errors.passwordMismatch')
    if (pin.value !== pinConfirm.value) return t('authGate.errors.pinMismatch')
  }
  return ''
}

async function submit() {
  const errorMessage = validate()
  if (errorMessage) {
    localError.value = errorMessage
    return
  }

  submitting.value = true
  localError.value = ''

  try {
    const payload = {
      password: password.value,
      pin: pin.value,
    }
    if (isSetup.value) {
      await setupYantrAdmin(payload)
      toast.success(t('authGate.messages.setupComplete'))
    } else {
      await loginYantr(payload)
      toast.success(t('authGate.messages.loginComplete'))
    }
  } catch (error) {
    localError.value = error.message || t('authGate.errors.generic')
  } finally {
    submitting.value = false
  }
}

onMounted(() => {
  nextTick(() => passwordInput.value?.focus())
})

onUnmounted(() => {
  clearTimeout(deriveTimer)
})
</script>

<template>
  <div class="yantra-auth">
    <!-- The door: one quiet column. The wordmark and the step sit on a
         hairline above the form; nothing else competes with the fields. -->
    <section class="yantra-auth__form">
      <div class="yantra-auth__topbar">
        <span class="yantra-auth__wordmark">YANTR</span>
        <span class="yantra-auth__steptext">
          {{
            isSetup
              ? `${t('authGate.setupEyebrow')} · ${t('authGate.stepOf', { n: activeTab + 1 })}`
              : t('authGate.loginEyebrow')
          }}
        </span>
      </div>

      <div class="yantra-auth__panel">

        <div v-if="authState.booting" class="anim-stagger">
          <span class="yantra-auth__eyebrow">{{ t('authGate.bootingTitle') }}</span>
          <div class="yantra-auth__booting">
            <LoaderCircle class="yantra-auth__spinner yantra-text-accent" />
            <span>{{ t('authGate.bootingState') }}</span>
          </div>
        </div>

        <form v-else @submit.prevent="handleFormSubmit">
          <!-- Sign in -->
          <div v-if="!isSetup" key="login" class="anim-stagger">
            <h2 class="yantra-auth__title">{{ t('authGate.loginHeading') }}</h2>
            <p class="yantra-auth__sub">{{ t('authGate.loginSubtitle') }}</p>

            <div class="yantra-auth__field">
              <label class="yantra-auth__label" for="yantr-password">{{ t('authGate.password') }}</label>
              <div class="yantra-auth__control">
                <input
                  id="yantr-password"
                  ref="passwordInput"
                  v-model="password"
                  :type="showPassword ? 'text' : 'password'"
                  autocomplete="current-password"
                  :placeholder="t('authGate.passwordPlaceholder')"
                  class="yantra-input"
                />
                <button
                  type="button"
                  class="yantra-auth__eye"
                  :aria-label="showPassword ? t('authGate.hidePassword') : t('authGate.showPassword')"
                  :aria-pressed="showPassword"
                  @click="showPassword = !showPassword"
                >
                  <EyeOff v-if="showPassword" class="yantra-auth__icon" />
                  <Eye v-else class="yantra-auth__icon" />
                </button>
              </div>

              <div v-if="password || pin" class="yantra-auth__strengthline">
                <span>{{ t('authGate.strengthTitle') }}</span>
                <span class="yantra-auth__bars" aria-hidden="true">
                  <span
                    v-for="i in 4"
                    :key="i"
                    class="yantra-auth__bar"
                    :class="i <= strength.score ? strength.bar : ''"
                  />
                </span>
                <span :class="strength.textColor">{{ strength.label }}</span>
              </div>
            </div>

            <div class="yantra-auth__field">
              <div class="yantra-auth__label">
                <label for="yantr-pin">{{ t('authGate.pin') }}</label>
                <span class="yantra-auth__hint">{{ t('authGate.pinHint') }}</span>
              </div>
              <div class="yantra-auth__control">
                <input
                  id="yantr-pin"
                  v-model="pin"
                  :type="showPin ? 'text' : 'password'"
                  inputmode="numeric"
                  autocomplete="off"
                  :placeholder="t('authGate.pinPlaceholder')"
                  class="yantra-input"
                />
                <button
                  type="button"
                  class="yantra-auth__eye"
                  :aria-label="showPin ? t('authGate.hidePin') : t('authGate.showPin')"
                  :aria-pressed="showPin"
                  @click="showPin = !showPin"
                >
                  <EyeOff v-if="showPin" class="yantra-auth__icon" />
                  <Eye v-else class="yantra-auth__icon" />
                </button>
              </div>
            </div>

            <div
              v-if="localError || authState.error"
              class="yantra-auth__error"
              role="alert"
            >
              <AlertTriangle class="yantra-auth__icon yantra-text-danger" />
              <span>{{ localError || authState.error }}</span>
            </div>

            <button
              type="submit"
              :disabled="submitting || !password || !pin"
              class="yantra-cta yantra-auth__submit"
            >
              <LoaderCircle v-if="submitting" class="yantra-auth__spinner" />
              <span>{{ submitting ? t('authGate.working') : t('authGate.loginAction') }}</span>
            </button>

            <p class="yantra-auth__trustline">{{ t('authGate.proofLocal') }}</p>

          </div>

          <!-- First run: credentials → confirm → key -->
          <div v-else :key="`setup-${activeTab}`" class="anim-stagger">
            <h2 class="yantra-auth__title">{{ stepHeading }}</h2>
            <p class="yantra-auth__sub">{{ stepSubtitle }}</p>

            <div class="yantra-auth__steps" aria-hidden="true">
              <span
                class="yantra-auth__steps-fill"
                :style="{ width: `${((activeTab + 1) / 3) * 100}%` }"
              />
            </div>

            <!-- Step 1 · credentials -->
            <template v-if="activeTab === 0">
              <div class="yantra-auth__field">
                <div class="yantra-auth__label">
                  <label for="yantr-password">{{ t('authGate.password') }}</label>
                </div>
                <div class="yantra-auth__control">
                  <input
                    id="yantr-password"
                    ref="passwordInput"
                    v-model="password"
                    :type="showPassword ? 'text' : 'password'"
                    autocomplete="new-password"
                    :placeholder="t('authGate.passwordPlaceholder')"
                    class="yantra-input"
                  />
                  <button
                    type="button"
                    class="yantra-auth__eye"
                    :aria-label="showPassword ? t('authGate.hidePassword') : t('authGate.showPassword')"
                    :aria-pressed="showPassword"
                    @click="showPassword = !showPassword"
                  >
                    <EyeOff v-if="showPassword" class="yantra-auth__icon" />
                    <Eye v-else class="yantra-auth__icon" />
                  </button>
                </div>
              </div>

              <div class="yantra-auth__field">
                <div class="yantra-auth__label">
                  <label for="yantr-pin">{{ t('authGate.pin') }}</label>
                  <span class="yantra-auth__hint">{{ t('authGate.pinHint') }}</span>
                </div>
                <div class="yantra-auth__control">
                  <input
                    id="yantr-pin"
                    v-model="pin"
                    :type="showPin ? 'text' : 'password'"
                    inputmode="numeric"
                    autocomplete="off"
                    :placeholder="t('authGate.pinPlaceholder')"
                    class="yantra-input"
                  />
                  <button
                    type="button"
                    class="yantra-auth__eye"
                    :aria-label="showPin ? t('authGate.hidePin') : t('authGate.showPin')"
                    :aria-pressed="showPin"
                    @click="showPin = !showPin"
                  >
                    <EyeOff v-if="showPin" class="yantra-auth__icon" />
                    <Eye v-else class="yantra-auth__icon" />
                  </button>
                </div>
              </div>

              <div
                v-if="localError || authState.error"
                class="yantra-auth__error"
                role="alert"
              >
                <AlertTriangle class="yantra-auth__icon yantra-text-danger" />
                <span>{{ localError || authState.error }}</span>
              </div>

              <button
                type="button"
                class="yantra-auth__ghost"
                @click="generateRandomSecret"
              >
                <span>{{ t('authGate.autoGenerate') }}</span>
              </button>

              <button type="submit" class="yantra-cta yantra-auth__submit">
                <span>{{ t('authGate.continueAction') }}</span>
              </button>

              <p class="yantra-auth__trustline">{{ t('authGate.proofLocal') }}</p>
            </template>

            <!-- Step 2 · confirm -->
            <template v-else-if="activeTab === 1">
              <div class="yantra-auth__error yantra-auth__error--warn">
                <AlertTriangle class="yantra-auth__icon yantra-text-warn" />
                <span>{{ t('authGate.confirmWarning') }}</span>
              </div>

              <div class="yantra-auth__field">
                <div class="yantra-auth__label">
                  <label for="yantr-password-confirm">{{ t('authGate.passwordConfirm') }}</label>
                  <span
                    v-if="passwordConfirm && password === passwordConfirm"
                    class="yantra-auth__hint yantra-auth__hint--ok"
                  >
                    {{ t('authGate.matches') }}
                  </span>
                </div>
                <input
                  id="yantr-password-confirm"
                  ref="confirmPasswordInput"
                  v-model="passwordConfirm"
                  type="password"
                  autocomplete="off"
                  :placeholder="t('authGate.passwordConfirmPlaceholder')"
                  class="yantra-input yantra-auth__bare"
                />
              </div>

              <div class="yantra-auth__field">
                <div class="yantra-auth__label">
                  <label for="yantr-pin-confirm">{{ t('authGate.pinConfirm') }}</label>
                  <span
                    v-if="pinConfirm && pin === pinConfirm"
                    class="yantra-auth__hint yantra-auth__hint--ok"
                  >
                    {{ t('authGate.matches') }}
                  </span>
                </div>
                <input
                  id="yantr-pin-confirm"
                  v-model="pinConfirm"
                  type="password"
                  inputmode="numeric"
                  autocomplete="off"
                  :placeholder="t('authGate.pinConfirmPlaceholder')"
                  class="yantra-input yantra-auth__bare"
                />
              </div>

              <div
                v-if="localError"
                class="yantra-auth__error"
                role="alert"
              >
                <AlertTriangle class="yantra-auth__icon yantra-text-danger" />
                <span>{{ localError }}</span>
              </div>

              <div class="yantra-auth__actions">
                <button type="button" class="yantra-auth__back" @click="goToStep(0)">
                  <ArrowLeft class="yantra-auth__icon" />
                  <span>{{ t('authGate.backAction') }}</span>
                </button>
                <button
                  type="submit"
                  :disabled="!passwordConfirm || !pinConfirm || password !== passwordConfirm || pin !== pinConfirm"
                  class="yantra-cta yantra-auth__submit"
                >
                  <span>{{ t('authGate.reviewAction') }}</span>
                </button>
              </div>
            </template>

            <!-- Step 3 · the key -->
            <template v-else>
              <div class="yantra-auth__keylabelrow">
                <span>{{ t('authGate.generatedKey') }}</span>
                <span>{{
                  derivedPublicKey
                    ? t('authGate.fingerprint', { key: derivedPublicKey.slice(0, 8) })
                    : 'Ed25519'
                }}</span>
              </div>

              <div v-if="derivedPublicKey" class="yantra-auth__keyactions">
                <button type="button" class="yantra-btn yantra-auth__keyaction" @click="copyPublicKey">
                  <Check v-if="copied" class="yantra-auth__icon yantra-text-ok" />
                  <Copy v-else class="yantra-auth__icon" />
                  <span>{{ copied ? t('authGate.messages.publicKeyCopied') : t('authGate.copyKey') }}</span>
                </button>
                <button type="button" class="yantra-btn yantra-auth__keyaction" @click="downloadKeyBackup">
                  <Download class="yantra-auth__icon" />
                  <span>{{ t('authGate.downloadKey') }}</span>
                </button>
              </div>

              <div v-if="derivingKey" class="yantra-auth__booting">
                <LoaderCircle class="yantra-auth__spinner yantra-text-accent" />
                <span>{{ t('authGate.computingKey') }}</span>
              </div>
              <div v-else-if="derivedPublicKey" class="yantra-auth__well">
                {{ formattedPublicKey }}
              </div>
              <p v-else class="yantra-auth__keynote">{{ t('authGate.keyPending') }}</p>

              <p v-if="derivedPublicKey" class="yantra-auth__keynote">
                <strong>{{ t('authGate.backupLead') }}</strong>
                <code class="yantra-inline-code">{{ t('authGate.backupVariable') }}</code>
                {{ t('authGate.backupTail') }}
              </p>

              <div
                v-if="localError || authState.error"
                class="yantra-auth__error"
                role="alert"
              >
                <AlertTriangle class="yantra-auth__icon yantra-text-danger" />
                <span>{{ localError || authState.error }}</span>
              </div>

              <p class="yantra-auth__foot">
                <AlertTriangle class="yantra-auth__icon" />
                <span>{{ t('authGate.noRecovery') }}</span>
              </p>

              <div class="yantra-auth__actions">
                <button type="button" class="yantra-auth__back" @click="goToStep(1)">
                  <ArrowLeft class="yantra-auth__icon" />
                  <span>{{ t('authGate.backAction') }}</span>
                </button>
                <button
                  type="submit"
                  :disabled="submitting || !derivedPublicKey"
                  class="yantra-cta yantra-auth__submit"
                >
                  <LoaderCircle v-if="submitting" class="yantra-auth__spinner" />
                  <span>{{ submitting ? t('authGate.working') : t('authGate.setupAction') }}</span>
                </button>
              </div>
            </template>
          </div>
        </form>
      </div>
    </section>
  </div>
</template>
