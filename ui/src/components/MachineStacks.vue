<script setup>
import { RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { Layers, Plus } from '@lucide/vue'
import MachineStackCard from './MachineStackCard.vue'

defineProps({
  snapshot: { type: Object, required: true },
  machineId: { type: String, required: true },
  ports: { type: Object, default: () => ({}) },
  busy: { type: String, default: '' },
  now: { type: Number, default: () => Date.now() },
})
const emit = defineEmits(['stack-action'])
const { t } = useI18n()
</script>

<template>
  <div class="mv-sec-head">
    <div class="mv-title-row">
      <h3 class="mv-eyebrow">{{ t('overview.stacks') }}</h3>
      <span class="count">{{ snapshot.stacks?.length || 0 }}</span>
      <span class="mv-card-sub mv-inline-sub">{{ t('overview.stacksHint') }}</span>
    </div>
    <RouterLink
      v-if="snapshot.stacks?.length"
      :to="`/nodes/${machineId}/deploy`"
      class="ghost small"
    >
      <Plus :size="12" />
      {{ t('overview.newStack') }}
    </RouterLink>
  </div>

  <div v-if="!snapshot.stacks?.length" class="mv-card mv-empty">
    <div class="tile big"><Layers :size="20" /></div>
    <div>
      <strong>{{ t('overview.noStacks') }}</strong>
      <p class="muted tiny">{{ t('overview.noStacksHint') }}</p>
    </div>
    <RouterLink :to="`/nodes/${machineId}/deploy`" class="primary small">
      <Plus :size="13" />
      {{ t('overview.deployStack') }}
    </RouterLink>
  </div>
  <div v-else class="mv-stack-grid">
    <MachineStackCard
      v-for="(stack, index) in snapshot.stacks"
      :key="stack.id"
      :stack="stack"
      :ports="ports[stack.id] || []"
      :busy="busy"
      :index="index"
      :now="now"
      @stack-action="emit('stack-action', $event)"
    />
  </div>
</template>
