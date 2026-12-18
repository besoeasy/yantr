<script setup>
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ArrowUpRight, HardDrive } from '@lucide/vue'
import NodeVolumes from '../views/NodeVolumes.vue'
import { isOnline } from '../composables/useDashboard.js'
import { diskPercent, formatBytes, formatPercent } from '../lib/machineMetrics.js'

const props = defineProps({
  machine: { type: Object, required: true },
  snapshot: { type: Object, required: true },
})

const { t } = useI18n()

const host = computed(() => props.snapshot.host || {})
const online = computed(() => isOnline(props.machine))

const meta = computed(() => {
  const h = host.value
  const total = Number(h.disk_total_bytes) || 0
  const used = Number(h.disk_used_bytes) || 0
  if (!total) return ''
  return t('allStorage.nodeMeta', {
    percent: formatPercent(diskPercent(props.snapshot), 0),
    used: formatBytes(used),
    total: formatBytes(total),
  })
})
</script>

<template>
  <section class="allnodes-node allstorage-node">
    <header class="mv-sec-head allnodes-node-head">
      <div class="allnodes-node-id">
        <span class="tile allnodes-node-tile" aria-hidden="true"><HardDrive :size="15" /></span>
        <div class="allnodes-node-copy">
          <div class="allnodes-node-title">
            <RouterLink :to="`/nodes/${machine.id}`" class="allnodes-node-name">
              {{ machine.name }}
            </RouterLink>
            <span :class="['status', { off: !online }]">
              <span :class="online ? 'dot-live' : 'dot-idle'" />
              {{ online ? t('nodePage.online') : t('nodePage.offline') }}
            </span>
          </div>
          <span v-if="meta" class="allnodes-node-meta">{{ meta }}</span>
        </div>
      </div>
      <RouterLink :to="`/nodes/${machine.id}/storage`" class="ghost small allnodes-open-node">
        {{ t('allStorage.openStorage') }}
        <ArrowUpRight :size="12" />
      </RouterLink>
    </header>

    <NodeVolumes :machine-id="machine.id" />
  </section>
</template>
