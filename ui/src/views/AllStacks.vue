<script setup>
import { computed, ref } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ArrowLeft, Layers, RefreshCw } from '@lucide/vue'
import NodeStacksGroup from '../components/NodeStacksGroup.vue'
import { isOnline, pollStates, state } from '../composables/useDashboard.js'

const { t } = useI18n()
const refreshing = ref(false)

const groups = computed(() => {
  const rows = []
  for (const machine of state.machines) {
    const snapshot = state.snapshots[machine.publicKey]
    if (!snapshot?.stacks?.length) continue
    rows.push({ machine, snapshot, online: isOnline(machine) })
  }
  return rows.sort(
    (a, b) =>
      Number(b.online) - Number(a.online) ||
      (b.machine.lastSeen || 0) - (a.machine.lastSeen || 0),
  )
})

const totalStacks = computed(() =>
  groups.value.reduce((sum, group) => sum + group.snapshot.stacks.length, 0),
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
  <div class="page mv allstacks-page">
    <div class="page-head">
      <div>
        <h2>{{ t('allStacks.title') }}</h2>
        <p class="page-sub">
          {{ t('allStacks.pageSub') }}
          <span v-if="totalStacks" class="pill">
            {{ t('allStacks.stackCount', { count: totalStacks }, totalStacks) }}
          </span>
        </p>
      </div>
      <div class="head-actions">
        <RouterLink to="/nodes" class="ghost small allstacks-back">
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
      <div class="tile big"><Layers :size="22" /></div>
      <h2>{{ t('allStacks.empty') }}</h2>
      <p class="muted">{{ t('allStacks.emptyHint') }}</p>
      <RouterLink to="/nodes" class="primary small">
        {{ t('allStacks.goNodes') }}
      </RouterLink>
    </div>

    <div v-else class="allstacks-list">
      <NodeStacksGroup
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
