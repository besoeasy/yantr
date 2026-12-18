<script setup>
import { useI18n } from 'vue-i18n'
import { computed, ref } from 'vue'
import { Activity, Container, Cpu, HardDrive, Network, Server } from '@lucide/vue'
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

const tab = ref('activity')
const host = computed(() => props.snapshot?.host || {})
const podman = computed(() => host.value.podman_info || null)

const tabs = computed(() => [
  { key: 'activity', label: t('machine.host.activity'), icon: Activity },
  { key: 'hardware', label: t('machine.host.hardware'), icon: Cpu },
  { key: 'storage', label: t('machine.host.storage'), icon: HardDrive },
  { key: 'network', label: t('machine.host.network'), icon: Network },
  { key: 'podman', label: t('machine.host.podman'), icon: Container },
])

const hostLine = computed(() => {
  const h = host.value
  const parts = []
  if (h.os_name || h.os) parts.push(h.os_name || h.os)
  if (h.kernel) parts.push(h.kernel)
  if (h.arch) parts.push(h.arch)
  return parts.join(' · ') || t('machine.host.infoFallback')
})

function selectTab(key) {
  tab.value = key
}
</script>

<template>
  <section class="mv-card mv-host mv-reveal" style="--i: 8" :aria-label="t('machine.auto.dca507fe')">
    <div class="mv-host-head">
      <span class="tile"><Server :size="16" /></span>
      <span class="mv-host-summary">
        <span class="mv-title-row">
          <span class="mv-eyebrow">{{ t('machine.auto.dca507fe') }}</span>
          <span v-if="host.podman_ok" class="mv-state is-up">
            <span class="dot-live" /> {{ t('machine.auto.d5892c43') }} </span>
          <span v-else class="mv-state is-down">
            <span class="dot-idle" /> {{ t('machine.auto.6b28643a') }} </span>
        </span>
        <span class="mv-card-sub">{{ hostLine }}</span>
      </span>
    </div>

    <div class="mv-host-inner">
      <div class="mv-tabs" role="tablist" :aria-label="t('machine.auto.43dea5ad')">
        <button
          v-for="item in tabs"
          :key="item.key"
          type="button"
          role="tab"
          class="mv-tab-btn"
          :aria-selected="tab === item.key"
          :class="{ active: tab === item.key }"
          @click="selectTab(item.key)"
        >
          <component :is="item.icon" :size="12" />
          {{ item.label }}
        </button>
      </div>

      <Transition name="mv-tab" mode="out-in">
        <div :key="tab" class="mv-host-panel" role="tabpanel">
          <HostActivity v-if="tab === 'activity'" :samples="samples" :now="now" />
          <HostHardware v-else-if="tab === 'hardware'" :host="host" />
          <HostStorage v-else-if="tab === 'storage'" :host="host" :snapshot="snapshot" :samples="samples" />
          <HostNetwork v-else-if="tab === 'network'" :host="host" :samples="samples" />
          <HostPodman v-else-if="tab === 'podman'" :host="host" :podman="podman" />
        </div>
      </Transition>
    </div>
  </section>
</template>
