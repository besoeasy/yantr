<script setup>
import { computed } from 'vue'
import { RouterLink, useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { Layers, Plus } from '@lucide/vue'
import NodeStacksGroup from '../components/NodeStacksGroup.vue'
import { state } from '../composables/useDashboard.js'

const route = useRoute()
const { t } = useI18n()

const machine = computed(() => state.machines.find((m) => m.id === route.params.id) || null)
const snapshot = computed(() =>
  machine.value ? state.snapshots[machine.value.publicKey] || null : null,
)
const stacks = computed(() => snapshot.value?.stacks || [])
</script>

<template>
  <div v-if="machine && snapshot && stacks.length" class="node-tab">
    <div class="mv-sec-head mv-stacks-head">
      <RouterLink :to="`/nodes/${machine.id}/deploy`" class="ghost small">
        <Plus :size="12" />
        {{ t('overview.newStack') }}
      </RouterLink>
    </div>
    <NodeStacksGroup :machine="machine" :snapshot="snapshot" :now="state.now" />
  </div>

  <div v-else-if="machine && snapshot" class="card empty-card">
    <div class="tile big"><Layers :size="22" /></div>
    <h2>{{ t('overview.noStacks') }}</h2>
    <p class="muted">{{ t('overview.noStacksHint') }}</p>
    <RouterLink :to="`/nodes/${machine.id}/deploy`" class="primary small">
      <Plus :size="13" />
      {{ t('overview.deployStack') }}
    </RouterLink>
  </div>

  <p v-else class="empty-inline">
    {{ t('containers.noLiveState') }}
  </p>
</template>
