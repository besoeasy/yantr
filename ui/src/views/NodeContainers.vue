<script setup>
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import MachineContainers from '../components/MachineContainers.vue'
import { state } from '../composables/useDashboard.js'
import { useMachineOps } from '../composables/useMachineOps.js'

const route = useRoute()
const { t } = useI18n()

const machine = computed(() => state.machines.find((m) => m.id === route.params.id) || null)
const snapshot = computed(() =>
  machine.value ? state.snapshots[machine.value.publicKey] || null : null,
)

const { busy, error, notice, containerAction } = useMachineOps(() => machine.value, {
  autoRefresh: false,
})
</script>

<template>
  <div v-if="machine && snapshot" class="node-tab">
    <p v-if="error" class="banner error-banner">{{ error }}</p>
    <p v-if="notice" class="banner notice-banner">{{ notice }}</p>

    <MachineContainers
      :snapshot="snapshot"
      :machine-id="machine.id"
      :busy="busy"
      @container-action="containerAction"
    />
  </div>

  <p v-else class="empty-inline">{{ t('containers.noLiveState') }}</p>
</template>
