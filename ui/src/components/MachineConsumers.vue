<script setup>
import { useI18n } from 'vue-i18n'
import { computed, ref } from 'vue'
import { RouterLink } from 'vue-router'
import { MemoryStick } from '@lucide/vue'
import { formatBytes, formatPercent, topConsumers } from '../lib/machineMetrics.js'
import { containerPath } from '../lib/stacks.js'
const { t } = useI18n()

const props = defineProps({
  snapshot: { type: Object, default: null },
  machineId: { type: String, default: '' },
})

const metric = ref('cpu')

const rows = computed(() => topConsumers(props.snapshot, metric.value, 5))
const maxLabel = computed(() => (metric.value === 'cpu' ? 'CPU' : 'RAM'))

</script>

<template>
  <section class="mv-card mv-consumers mv-reveal" style="--i: 5" :aria-label="t('machine.auto.fa6cfe39')">
    <header class="mv-card-head">
      <div>
        <h3 class="mv-eyebrow">{{ t('machine.auto.0199dbf2') }}</h3>
        <p class="mv-card-sub">{{ t('machine.auto.1e4a1dd9') }}</p>
      </div>
      <div class="mv-seg mv-seg-mini" role="tablist" :aria-label="t('machine.auto.0cdaffcb')">
        <button
          type="button"
          role="tab"
          :aria-selected="metric === 'cpu'"
          :class="{ active: metric === 'cpu' }"
          @click="metric = 'cpu'"
        >
          CPU
        </button>
        <button
          type="button"
          role="tab"
          :aria-selected="metric === 'mem'"
          :class="{ active: metric === 'mem' }"
          @click="metric = 'mem'"
        >
          RAM
        </button>
      </div>
    </header>

    <div v-if="rows.length" class="mv-consumer-list">
      <div v-for="(row, index) in rows" :key="row.id" class="mv-consumer-row">
        <div class="mv-consumer-line">
          <span class="mv-consumer-rank mv-num">{{ index + 1 }}</span>
          <RouterLink
            v-if="machineId && row.id"
            :to="containerPath(machineId, row.id)"
            class="mv-consumer-name mv-consumer-link"
            :title="row.name"
          >
            {{ row.name }}
          </RouterLink>
          <span v-else class="mv-consumer-name" :title="row.name">{{ row.name }}</span>
          <span class="mv-consumer-value mv-num">
            {{ metric === 'cpu' ? formatPercent(row.cpu, 1) : formatBytes(row.memBytes) }}
          </span>
        </div>
        <div class="mv-consumer-bar" :title="`${maxLabel}: ${metric === 'cpu' ? formatPercent(row.cpu, 1) : formatBytes(row.memBytes)}`">
          <span class="mv-bar-fill" :style="{ '--w': `${Math.max(2, row.barPercent)}%` }" />
        </div>
        <div v-if="row.stack || row.service" class="mv-consumer-meta">
          {{ row.service || row.name }}<template v-if="row.stack"> · {{ row.stack }}</template>
        </div>
      </div>
    </div>
    <div v-else class="mv-empty-mini">
      <MemoryStick :size="16" />
      <p>{{ t('machine.auto.b29b12c8') }}</p>
    </div>

    <footer class="mv-consumers-foot">
      <span class="muted tiny">{{ t('machine.auto.44467167') }}</span>
    </footer>
  </section>
</template>
