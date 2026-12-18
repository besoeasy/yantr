<script setup>
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { FolderOpen, LoaderCircle, TriangleAlert, X } from '@lucide/vue'
import { validateBrowserAuth } from '../lib/volumes.js'
import { libErrorText } from '../lib/volumeErrors.js'

const { t } = useI18n()

const props = defineProps({
  open: { type: Boolean, default: false },
  volume: { type: String, default: '' },
  username: { type: String, default: '' },
  password: { type: String, default: '' },
  starting: { type: Boolean, default: false },
  error: { type: String, default: '' },
})

const emit = defineEmits(['close', 'submit', 'update:username', 'update:password'])

const authCheck = computed(() => validateBrowserAuth(props.username, props.password))
const canSubmit = computed(() => !!props.volume && !props.starting && authCheck.value.ok)
</script>

<template>
  <div v-if="open" class="modal-backdrop" @click.self="emit('close')">
    <div
      class="modal vol-modal"
      role="dialog"
      aria-modal="true"
      aria-labelledby="vol-modal-title"
    >
      <div class="modal-head">
        <div class="modal-title">
          <div class="tile"><FolderOpen :size="17" /></div>
          <div>
            <h2 id="vol-modal-title">{{ t('volumes.browseDialogTitle', { volume }) }}</h2>
            <p class="muted tiny">{{ t('volumes.browseDialogDesc') }}</p>
          </div>
        </div>
        <button
          type="button"
          class="icon-btn"
          :aria-label="t('volumes.close')"
          @click="emit('close')"
        >
          <X :size="14" />
        </button>
      </div>

      <div class="vol-auth-grid">
        <label class="field">
          <span>{{ t('volumes.usernameOptional') }}</span>
          <input
            :value="username"
            type="text"
            autocomplete="off"
            spellcheck="false"
            :placeholder="t('volumes.leaveBlankNoSignIn')"
            @input="emit('update:username', $event.target.value)"
          />
        </label>
        <label class="field">
          <span>{{ t('volumes.passwordOptional') }}</span>
          <input
            :value="password"
            type="password"
            autocomplete="new-password"
            :placeholder="t('volumes.leaveBlankNoSignIn')"
            @input="emit('update:password', $event.target.value)"
          />
        </label>
      </div>

      <p v-if="authCheck.error && (username || password)" class="error">
        {{ libErrorText(t, authCheck.error) }}
      </p>
      <p v-else-if="!username.trim() && !password" class="vol-warn">
        <TriangleAlert :size="12" />
        <span>{{ t('volumes.noSignInWarning') }}</span>
      </p>
      <p v-if="error" class="banner error-banner">{{ error }}</p>

      <div class="modal-actions">
        <button type="button" class="ghost small" :disabled="starting" @click="emit('close')">
          {{ t('volumes.cancel') }}
        </button>
        <button type="button" class="primary small" :disabled="!canSubmit" @click="emit('submit')">
          <LoaderCircle v-if="starting" :size="11" class="spin" />
          {{ starting ? t('volumes.starting') : t('volumes.startBrowsing') }}
        </button>
      </div>
    </div>
  </div>
</template>
