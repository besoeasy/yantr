<script setup>
import { useI18n } from 'vue-i18n'
import MachineThermalCard from './MachineThermalCard.vue'
import MachinePressureCard from './MachinePressureCard.vue'
import MachineGpuCard from './MachineGpuCard.vue'
import MachineVmCard from './MachineVmCard.vue'
import MachineStorageCard from './MachineStorageCard.vue'
import MachineNetworkCard from './MachineNetworkCard.vue'
const { t } = useI18n()

defineProps({
  snapshot: { type: Object, default: null },
  samples: { type: Array, default: () => [] },
  now: { type: Number, default: () => Date.now() },
})

</script>

<template>
  <section class="mv-telemetry" :aria-label="t('machine.auto.453f667a')">
    <div class="mv-sec-head">
      <div class="mv-title-row">
        <h3 class="mv-eyebrow">{{ t('machine.auto.453f667a') }}</h3>
        <span class="mv-card-sub mv-inline-sub"> {{ t('machine.auto.eee66bd3') }} </span>
      </div>
      <span class="mv-chart-ttl">{{ t('machine.auto.9f122b74') }}</span>
    </div>
    <div class="mv-tel-grid">
      <MachineThermalCard :snapshot="snapshot" :samples="samples" :now="now" />
      <MachinePressureCard :snapshot="snapshot" :samples="samples" :now="now" />
      <MachineGpuCard :snapshot="snapshot" />
      <MachineVmCard :snapshot="snapshot" :samples="samples" :now="now" />
      <MachineStorageCard :snapshot="snapshot" />
      <MachineNetworkCard :snapshot="snapshot" />
    </div>
  </section>
</template>
