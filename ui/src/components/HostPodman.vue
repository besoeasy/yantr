<script setup>
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { TriangleAlert } from '@lucide/vue'
import { podmanSecurityChips } from '../lib/machineMetrics.js'

const props = defineProps({
  host: { type: Object, required: true },
  podman: { type: Object, default: null },
})

const { t } = useI18n()

const securityChips = computed(() => podmanSecurityChips(props.podman?.security_options))

function autoUpdateLabel(value) {
  const v = String(value || '').trim().toLowerCase()
  if (!v) return '—'
  if (v === 'off' || v === 'disabled' || v === 'false' || v === '0') return t('machine.host.autoUpdateOff')
  if (v === 'registry') return t('machine.host.autoUpdateRegistry')
  return v
}

const podmanRows = computed(() => {
  const h = props.host
  const p = props.podman || {}
  return [
    { label: t('machine.host.version'), value: p.version || h.podman_version || '—', mono: true },
    { label: t('machine.host.apiVersion'), value: p.api_version || '—', mono: true },
    { label: t('machine.host.socket'), value: p.socket_path || '—', mono: true, wide: true },
    { label: t('machine.host.hostSocket'), value: h.host_podman_socket || '—', mono: true, wide: true },
    { label: t('machine.host.autoUpdate'), value: autoUpdateLabel(h.auto_update), mono: true },
    { label: t('machine.host.storageDriver'), value: p.driver || '—', mono: true },
    {
      label: t('machine.host.rootless'),
      value: p.rootless != null ? (p.rootless ? t('machine.host.yes') : t('machine.host.no')) : '—',
    },
    { label: t('machine.host.cgroup'), value: [p.cgroup_manager, p.cgroup_version].filter(Boolean).join(' · ') || '—' },
    { label: t('machine.host.eventLogger'), value: p.event_logger || '—', mono: true },
    { label: t('machine.host.database'), value: p.database_backend || '—', mono: true },
    { label: t('machine.host.networkBackend'), value: p.network_backend || '—', mono: true },
    { label: t('machine.host.containers'), value: p.containers != null ? String(p.containers) : '—' },
    { label: t('machine.host.images'), value: p.images != null ? String(p.images) : '—' },
    { label: t('machine.host.rootDir'), value: p.root_dir || '—', mono: true, wide: true },
    { label: t('machine.host.runRoot'), value: p.run_root || '—', mono: true, wide: true },
  ]
})
</script>

<template>
  <div v-if="!host.podman_ok" class="mv-alert">
    <TriangleAlert :size="15" />
    <div>
      <strong>{{ t('machine.auto.edc83a59') }}</strong>
      <p>{{ host.podman_error || t('machine.host.podmanSocketFallback') }}</p>
    </div>
  </div>
  <dl v-else class="mv-kv">
    <div
      v-for="row in podmanRows"
      :key="row.label"
      :class="{ wide: row.wide }"
    >
      <dt>{{ row.label }}</dt>
      <dd :class="{ mono: row.mono }">{{ row.value }}</dd>
    </div>
  </dl>
  <div v-if="host.podman_ok && podman" class="mv-chip-row">
    <span :class="['pill', podman.seccomp_enabled ? 'ok' : '']"> {{ t('machine.auto.fa7cb1c0') }} {{ podman.seccomp_enabled ? t('machine.host.on') : t('machine.host.off') }}
    </span>
    <span :class="['pill', podman.selinux_enabled ? 'ok' : '']"> {{ t('machine.auto.dd5c47ec') }} {{ podman.selinux_enabled ? t('machine.host.on') : t('machine.host.off') }}
    </span>
    <span :class="['pill', podman.apparmor_enabled ? 'ok' : '']"> {{ t('machine.auto.d482c406') }} {{ podman.apparmor_enabled ? t('machine.host.on') : t('machine.host.off') }}
    </span>
    <span
      v-for="chip in securityChips"
      :key="chip"
      class="chip"
    >
      {{ chip }}
    </span>
  </div>
  <p v-if="host.podman_ok && !podman" class="mv-note"> {{ t('machine.auto.4aa3cf07') }} </p>
</template>
