<script setup>
import { computed, ref } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ChevronDown, Layers, Plus, RefreshCw, Server } from '@lucide/vue'
import NodeStacksGroup from '../components/NodeStacksGroup.vue'
import PageBack from '../components/PageBack.vue'
import { isOnline, pollStates, state } from '../composables/useDashboard.js'

const { t } = useI18n()
const refreshing = ref(false)
const deployOpen = ref(false)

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

const deployNodes = computed(() =>
  [...state.machines]
    .map((machine) => ({ machine, online: isOnline(machine) }))
    .sort(
      (a, b) =>
        Number(b.online) - Number(a.online) ||
        (b.machine.lastSeen || 0) - (a.machine.lastSeen || 0),
    ),
)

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
  <div class="page mv allnodes-page">
    <PageBack :to="backTarget" :label="backLabel" />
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
        <button type="button" class="ghost small" :disabled="refreshing" @click="refresh">
          <RefreshCw :size="12" :class="{ spin: refreshing }" />
          {{ refreshing ? t('nodes.refreshing') : t('nodes.refresh') }}
        </button>
        <div v-if="deployNodes.length" class="allstacks-deploy">
          <button
            type="button"
            class="primary small"
            :aria-expanded="deployOpen"
            @click="deployOpen = !deployOpen"
          >
            <Plus :size="12" />
            {{ t('overview.deployStack') }}
            <ChevronDown :size="11" />
          </button>
          <div v-if="deployOpen" class="allstacks-deploy-menu">
            <RouterLink
              v-for="row in deployNodes"
              :key="row.machine.id"
              :to="`/nodes/${row.machine.id}/deploy`"
              class="allstacks-deploy-node"
              @click="deployOpen = false"
            >
              <span :class="['status', { off: !row.online }]">
                <span :class="row.online ? 'dot-live' : 'dot-idle'" />
              </span>
              <Server :size="13" />
              <span>{{ row.machine.name }}</span>
            </RouterLink>
          </div>
        </div>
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

    <div v-else class="allnodes-list">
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
