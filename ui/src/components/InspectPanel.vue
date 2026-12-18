<script setup>
import { useI18n } from 'vue-i18n'
import { computed, ref, watch } from 'vue'
const { t, locale } = useI18n()

const props = defineProps({
  data: { type: Object, default: null },
  error: { type: String, default: '' },
  loading: { type: Boolean, default: false },
})

const reveal = ref(false)

watch(
  () => props.data,
  () => {
    reveal.value = false
  },
)

const command = computed(() => {
  const d = props.data
  if (!d) return ''
  const parts = [...(Array.isArray(d.entrypoint) ? d.entrypoint : []), ...(Array.isArray(d.command) ? d.command : [])]
  return parts.join(' ')
})

const envRows = computed(() => {
  const list = Array.isArray(props.data?.env) ? props.data.env : []
  return list
    .filter(Boolean)
    .map((entry) => {
      const idx = entry.indexOf('=')
      const key = idx <= 0 ? entry : entry.slice(0, idx)
      const value = idx <= 0 ? '' : entry.slice(idx + 1)
      const sensitive = /(PASS|SECRET|TOKEN|KEY|CREDENTIAL|PRIVATE)/i.test(key)
      return {
        key,
        value,
        sensitive,
        display: sensitive && !reveal.value ? '••••••••' : value,
      }
    })
})

const hasSensitive = computed(() => envRows.value.some((row) => row.sensitive))

function formatTime(raw) {
  if (!raw) return '—'
  const date = new Date(raw)
  if (Number.isNaN(date.getTime()) || date.getFullYear() < 1971) return '—'
  return date.toLocaleString(locale.value)
}

function formatPort(pm) {
  const proto = pm.protocol || 'tcp'
  if (pm.host_port) return `${pm.host_ip || '0.0.0.0'}:${pm.host_port} → ${pm.container_port}/${proto}`
  return `${pm.container_port}/${proto}`
}

</script>

<template>
  <div class="inspect-panel">
    <p v-if="loading" class="muted tiny">{{ t('inspect.auto.33ce4174') }}</p>
    <p v-else-if="error" class="error">{{ error }}</p>
    <template v-else-if="data">
      <dl class="stats-grid">
        <div>
          <dt>{{ t('inspect.auto.a7250206') }}</dt>
          <dd>
            {{ data.state || '—' }}
            <template v-if="data.health"> · {{ data.health }}</template>
          </dd>
        </div>
        <div>
          <dt>{{ t('inspect.auto.50e19fda') }}</dt>
          <dd class="mono inspect-wrap">{{ data.image || '—' }}</dd>
        </div>
        <div>
          <dt>{{ t('inspect.auto.5823449e') }}</dt>
          <dd>{{ [data.stack, data.service].filter(Boolean).join(' / ') || '—' }}</dd>
        </div>
        <div>
          <dt>{{ t('inspect.auto.53ebc572') }}</dt>
          <dd>
            {{ data.network_mode || '—' }}
            <template v-if="data.ip_address"> · {{ data.ip_address }}</template>
          </dd>
        </div>
        <div>
          <dt>{{ t('inspect.auto.faa9e7e7') }}</dt>
          <dd>{{ formatTime(data.started_at) }}</dd>
        </div>
        <div>
          <dt>{{ t('inspect.auto.81727bc2') }}</dt>
          <dd>{{ data.restart_count ?? 0 }}</dd>
        </div>
      </dl>

      <section class="inspect-section">
        <div class="inspect-section-head">
          <h3>{{ t('inspect.auto.8901895f') }}</h3>
        </div>
        <pre class="inspect-code">{{ command || '—' }}</pre>
      </section>

      <section class="inspect-section">
        <div class="inspect-section-head">
          <h3>{{ t('inspect.auto.d443a118') }} <span class="count">{{ envRows.length }}</span></h3>
          <button
            v-if="hasSensitive"
            type="button"
            class="ghost small"
            @click="reveal = !reveal"
          >
            {{ reveal ? t('inspect.hideValues') : t('inspect.showValues') }}
          </button>
        </div>
        <p v-if="!envRows.length" class="muted tiny">{{ t('inspect.auto.6b838fa1') }}</p>
        <div v-else class="inspect-list">
          <div v-for="row in envRows" :key="row.key" class="inspect-env-row">
            <span class="inspect-env-key" :title="row.key">{{ row.key }}</span>
            <span class="inspect-env-value" :title="row.sensitive && !reveal ? t('inspect.hiddenSensitive') : row.display">
              {{ row.display }}
            </span>
          </div>
        </div>
      </section>

      <section class="inspect-section">
        <div class="inspect-section-head">
          <h3>{{ t('inspect.auto.9516ba19') }} <span class="count">{{ (data.mounts || []).length }}</span></h3>
        </div>
        <p v-if="!(data.mounts || []).length" class="muted tiny">{{ t('inspect.auto.69dfe424') }}</p>
        <div v-else class="inspect-list">
          <div v-for="(m, i) in data.mounts" :key="i" class="inspect-row">
            <div class="inspect-mount-main">
              <code>{{ m.destination }}</code>
              <span class="muted tiny inspect-wrap">{{ m.name || m.source || m.type }}</span>
            </div>
            <div class="inspect-row-tags">
              <span class="pill">{{ m.type }}</span>
              <span v-if="m.read_only" class="pill">ro</span>
            </div>
          </div>
        </div>
      </section>

      <section class="inspect-section">
        <div class="inspect-section-head">
          <h3>{{ t('inspect.auto.16c2eb4d') }} <span class="count">{{ (data.ports || []).length }}</span></h3>
        </div>
        <p v-if="!(data.ports || []).length" class="muted tiny">{{ t('inspect.auto.425ed99f') }}</p>
        <div v-else class="inspect-list">
          <div v-for="(pm, i) in data.ports" :key="i" class="inspect-row">
            <code>{{ formatPort(pm) }}</code>
          </div>
        </div>
      </section>
    </template>
  </div>
</template>
