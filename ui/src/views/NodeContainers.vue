<script setup>
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import NodeContainersGroup from '../components/NodeContainersGroup.vue'
import { state } from '../composables/useDashboard.js'

const route = useRoute()
const { t } = useI18n()

const machine = computed(() => state.machines.find((m) => m.id === route.params.id) || null)
const snapshot = computed(() =>
  machine.value ? state.snapshots[machine.value.publicKey] || null : null,
)
</script>

<template>
  <div v-if="machine && snapshot" class="node-tab">
    <NodeContainersGroup :machine="machine" :snapshot="snapshot" :now="state.now" />
  </div>
  <p v-else class="empty-inline">
    {{ t('containers.noLiveState') }}
  </p>
</template>
