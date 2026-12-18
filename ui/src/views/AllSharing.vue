<script setup>
import { computed, ref } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ArrowLeft, RefreshCw, Share2 } from '@lucide/vue'
import NodeSharingGroup from '../components/NodeSharingGroup.vue'
import { isOnline, pollStates, state } from '../composables/useDashboard.js'

const { t } = useI18n()
const refreshing = ref(false)

const groups = computed(() => {
  const rows = []
  for (const machine of state.machines) {
    const snapshot = state.snapshots[machine.publicKey]
    if (!snapshot?.stacks?.some((stack) => stack.proxy)) continue
    rows.push({ machine, snapshot, online: isOnline(machine) })
  }
  return rows.sort(
    (a, b) =>
      Number(b.online) - Number(a.online) ||
      (b.machine.lastSeen || 0) - (a.machine.lastSeen || 0),
  )
})

const totalLinks = computed(() =>
  groups.value.reduce(
    (sum, group) => sum + group.snapshot.stacks.filter((stack) => stack.proxy).length,
    0,
  ),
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
    <div class="page-head">
      <div>
        <h2>{{ t('allSharing.title') }}</h2>
        <p class="page-sub">
          {{ t('allSharing.pageSub') }}
          <span v-if="totalLinks" class="pill">
            {{ t('allSharing.linkCount', { count: totalLinks }, totalLinks) }}
          </span>
        </p>
      </div>
      <div class="head-actions">
        <RouterLink to="/nodes" class="ghost small allnodes-back">
          <ArrowLeft :size="12" />
          {{ t('app.backToNodes') }}
        </RouterLink>
        <button type="button" class="ghost small" :disabled="refreshing" @click="refresh">
          <RefreshCw :size="12" :class="{ spin: refreshing }" />
          {{ refreshing ? t('nodes.refreshing') : t('nodes.refresh') }}
        </button>
      </div>
    </div>

    <div v-if="!groups.length" class="card empty-card">
      <div class="tile big"><Share2 :size="22" /></div>
      <h2>{{ t('allSharing.empty') }}</h2>
      <p class="muted">{{ t('allSharing.emptyHint') }}</p>
      <RouterLink to="/nodes" class="primary small">
        {{ t('allSharing.goNodes') }}
      </RouterLink>
    </div>

    <div v-else class="allnodes-list">
      <NodeSharingGroup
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
