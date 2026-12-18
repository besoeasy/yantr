<script setup>
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ArrowUpRight, Server } from '@lucide/vue'
import MachineStackCard from './MachineStackCard.vue'
import { useMachineOps } from '../composables/useMachineOps.js'
import { isOnline } from '../composables/useDashboard.js'
import { resolveStackPorts } from '../lib/stackPorts.js'

const props = defineProps({
  machine: { type: Object, required: true },
  snapshot: { type: Object, required: true },
  now: { type: Number, default: () => Date.now() },
})

const { t } = useI18n()
const { busy, error, notice, stackAction } = useMachineOps(() => props.machine, {
  autoRefresh: false,
})

const stacks = computed(() => props.snapshot.stacks || [])
const online = computed(() => isOnline(props.machine))

const portsById = computed(() => {
  const out = {}
  for (const stack of stacks.value) {
    out[stack.id] = resolveStackPorts(props.snapshot, stack)
  }
  return out
})

const counts = computed(() => {
  let running = 0
  let total = 0
  for (const stack of stacks.value) {
    running += Number(stack.running) || 0
    total += Number(stack.containers) || 0
  }
  return { running, total }
})
</script>

<template>
  <section class="allnodes-node">
    <header class="mv-sec-head allnodes-node-head">
      <div class="allnodes-node-id">
        <span class="tile allnodes-node-tile" aria-hidden="true"><Server :size="15" /></span>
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
          <span class="allnodes-node-meta">
            {{ t('allStacks.stackCount', { count: stacks.length }, stacks.length) }}
            · {{ t('machine.stack.containers', counts) }}
          </span>
        </div>
      </div>
      <RouterLink :to="`/nodes/${machine.id}`" class="ghost small allnodes-open-node">
        {{ t('allStacks.openNode') }}
        <ArrowUpRight :size="12" />
      </RouterLink>
    </header>

    <p v-if="error" class="banner error-banner">{{ error }}</p>
    <p v-if="notice" class="banner notice-banner">{{ notice }}</p>

    <div class="mv-stack-grid">
      <MachineStackCard
        v-for="(stack, index) in stacks"
        :key="stack.id"
        :stack="stack"
        :ports="portsById[stack.id] || []"
        :busy="busy"
        :index="index"
        :now="now"
        @stack-action="stackAction"
      />
    </div>
  </section>
</template>
