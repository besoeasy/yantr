<script setup>
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { Activity, Container, Cpu, HardDrive, Network } from '@lucide/vue'
import HostActivity from './HostActivity.vue'
import HostHardware from './HostHardware.vue'
import HostStorage from './HostStorage.vue'
import HostNetwork from './HostNetwork.vue'
import HostPodman from './HostPodman.vue'

const props = defineProps({
  snapshot: { type: Object, default: null },
  samples: { type: Array, default: () => [] },
  now: { type: Number, default: () => Date.now() },
})

const { t } = useI18n()

const host = computed(() => props.snapshot?.host || {})
const podman = computed(() => host.value.podman_info || null)

const hostLine = computed(() => {
  const h = host.value
  const parts = []
  if (h.os_name || h.os) parts.push(h.os_name || h.os)
  if (h.kernel) parts.push(h.kernel)
  if (h.arch) parts.push(h.arch)
  return parts.join(' · ') || t('machine.host.infoFallback')
})
</script>

<template>
  <section class="mv-host-details mv-reveal" style="--i: 8" :aria-label="t('machine.auto.dca507fe')">
    <div class="mv-sec-head">
      <div class="mv-title-row">
        <h3 class="mv-eyebrow">{{ t('machine.auto.dca507fe') }}</h3>
        <span class="mv-card-sub mv-inline-sub">{{ hostLine }}</span>
      </div>
      <span v-if="host.podman_ok" class="mv-state is-up">
        <span class="dot-live" /> {{ t('machine.auto.d5892c43') }}
      </span>
      <span v-else class="mv-state is-down">
        <span class="dot-idle" /> {{ t('machine.auto.6b28643a') }}
      </span>
    </div>

    <div class="mv-host-grid">
      <section class="mv-card mv-host-card">
        <header class="mv-card-head">
          <h3 class="mv-eyebrow mv-host-card-title">
            <Activity :size="12" />
            {{ t('machine.host.activity') }}
          </h3>
        </header>
        <HostActivity :samples="samples" :now="now" />
      </section>

      <section class="mv-card mv-host-card">
        <header class="mv-card-head">
          <h3 class="mv-eyebrow mv-host-card-title">
            <Network :size="12" />
            {{ t('machine.host.network') }}
          </h3>
        </header>
        <HostNetwork :host="host" :samples="samples" />
      </section>

      <section class="mv-card mv-host-card is-wide">
        <header class="mv-card-head">
          <h3 class="mv-eyebrow mv-host-card-title">
            <Cpu :size="12" />
            {{ t('machine.host.hardware') }}
          </h3>
        </header>
        <HostHardware :host="host" />
      </section>

      <section class="mv-card mv-host-card is-wide">
        <header class="mv-card-head">
          <h3 class="mv-eyebrow mv-host-card-title">
            <HardDrive :size="12" />
            {{ t('machine.host.storage') }}
          </h3>
        </header>
        <HostStorage :host="host" :snapshot="snapshot" :samples="samples" />
      </section>

      <section class="mv-card mv-host-card is-wide">
        <header class="mv-card-head">
          <h3 class="mv-eyebrow mv-host-card-title">
            <Container :size="12" />
            {{ t('machine.host.podman') }}
          </h3>
        </header>
        <HostPodman :host="host" :podman="podman" />
      </section>
    </div>
  </section>
</template>
