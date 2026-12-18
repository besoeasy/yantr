<script setup>
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ArrowUpRight, HardDrive, LoaderCircle } from '@lucide/vue'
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

const root = ref(null)
const storageMounted = ref(false)
let observer = null

function mountStorage() {
  storageMounted.value = true
  if (observer) {
    observer.disconnect()
    observer = null
  }
}

onMounted(() => {
  // Mount each node's storage panel only as it approaches the viewport. The
  // global page used to mount every node at once, firing two relay commands
  // per node before the user scrolled to it.
  if (typeof IntersectionObserver === 'undefined') {
    mountStorage()
    return
  }
  observer = new IntersectionObserver(
    (entries) => {
      if (entries.some((entry) => entry.isIntersecting)) mountStorage()
    },
    { rootMargin: '400px 0px' },
  )
  if (root.value) observer.observe(root.value)
})

onBeforeUnmount(() => {
  if (observer) {
    observer.disconnect()
    observer = null
  }
})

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
  <section ref="root" class="allnodes-node allstorage-node">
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

    <NodeVolumes v-if="storageMounted" :machine-id="machine.id" />
    <div v-else class="allstorage-pending" aria-busy="true">
      <LoaderCircle :size="16" class="spin" />
      <span>{{ t('allStorage.loading') }}</span>
    </div>
  </section>
</template>
