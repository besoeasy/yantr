<script setup>
import { computed, ref } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { HardDrive, RefreshCw } from '@lucide/vue'
import NodeStorageGroup from '../components/NodeStorageGroup.vue'
import PageBack from '../components/PageBack.vue'
import { isOnline, pollStates, state } from '../composables/useDashboard.js'

const { t } = useI18n()
const refreshing = ref(false)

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
  currentNode.value ? t('app.backToNode') : t('app.backToNodes'),
)

const groups = computed(() => {
  const rows = []
  for (const machine of state.machines) {
    const snapshot = state.snapshots[machine.publicKey]
    if (!snapshot) continue
    rows.push({ machine, snapshot, online: isOnline(machine) })
  }
  return rows.sort(
    (a, b) =>
      Number(b.online) - Number(a.online) ||
      (b.machine.lastSeen || 0) - (a.machine.lastSeen || 0),
  )
})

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
    <PageBack :to="backTarget" :label="backLabel" />

    <div class="page-head">
      <div>
        <h2>{{ t('allStorage.title') }}</h2>
        <p class="page-sub">
          {{ t('allStorage.pageSub') }}
          <span v-if="groups.length" class="pill">
            {{ t('allStorage.nodeCount', { count: groups.length }, groups.length) }}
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
      <div class="tile big"><HardDrive :size="22" /></div>
      <h2>{{ t('allStorage.empty') }}</h2>
      <p class="muted">{{ t('allStorage.emptyHint') }}</p>
      <RouterLink to="/nodes" class="primary small">
        {{ t('allStorage.goNodes') }}
      </RouterLink>
    </div>

    <div v-else class="allnodes-list">
      <NodeStorageGroup
        v-for="group in groups"
        :key="group.machine.id"
        class="mv-reveal"
        :machine="group.machine"
        :snapshot="group.snapshot"
      />
    </div>
  </div>
</template>
