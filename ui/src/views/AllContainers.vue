<script setup>
import { computed, ref } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ArrowLeft, Boxes, RefreshCw } from '@lucide/vue'
import NodeContainersGroup from '../components/NodeContainersGroup.vue'
import { isOnline, pollStates, state } from '../composables/useDashboard.js'

const { t } = useI18n()
const refreshing = ref(false)

const groups = computed(() => {
  const rows = []
  for (const machine of state.machines) {
    const snapshot = state.snapshots[machine.publicKey]
    if (!snapshot?.containers?.length) continue
    rows.push({ machine, snapshot, online: isOnline(machine) })
  }
  return rows.sort(
    (a, b) =>
      Number(b.online) - Number(a.online) ||
      (b.machine.lastSeen || 0) - (a.machine.lastSeen || 0),
  )
})

const totalContainers = computed(() =>
  groups.value.reduce((sum, group) => sum + group.snapshot.containers.length, 0),
)

const currentNode = computed(
  () =>
    state.machines.find((machine) => machine.id === state.selectedId) ||
    state.machines[0] ||
    null,
)

const backTarget = computed(() =>
  currentNode.value ? `/nodes/${currentNode.value.id}` : '/nodes',
)

const backLabel = computed(() =>
  currentNode.value
    ? t('stackPage.backToNode')
    : t('app.backToNodes'),
)

async function refresh() {
  refreshing.value = true
  try {
    await pollStates()
  } finally {
    refreshing.value = false
  }
}
</script>

<template>
  <div class="page mv allnodes-page">
    <div class="allnodes-sticky-back">
      <RouterLink :to="backTarget" class="ghost small allnodes-back">
        <ArrowLeft :size="12" />
        {{ backLabel }}
      </RouterLink>
    </div>

    <div class="page-head">
      <div>
        <h2>{{ t('allContainers.title') }}</h2>
        <p class="page-sub">
          {{ t('allContainers.pageSub') }}
          <span v-if="totalContainers" class="pill">
            {{ t('allContainers.containerCount', { count: totalContainers }, totalContainers) }}
          </span>
        </p>
      </div>
      <div class="head-actions">
        <button type="button" class="ghost small" :disabled="refreshing" @click="refresh">
          <RefreshCw :size="12" :class="{ spin: refreshing }" />
          {{ refreshing ? t('nodes.refreshing') : t('nodes.refresh') }}
        </button>
      </div>
    </div>

    <div v-if="!groups.length" class="card empty-card">
      <div class="tile big"><Boxes :size="22" /></div>
      <h2>{{ t('allContainers.empty') }}</h2>
      <p class="muted">{{ t('allContainers.emptyHint') }}</p>
      <RouterLink to="/nodes" class="primary small">
        {{ t('allContainers.goNodes') }}
      </RouterLink>
    </div>

    <div v-else class="allnodes-list">
      <NodeContainersGroup
        v-for="group in groups"
        :key="group.machine.id"
        class="mv-reveal"
        :machine="group.machine"
        :snapshot="group.snapshot"
        :now="state.now"
      />
    </div>
  </div>
</template>
