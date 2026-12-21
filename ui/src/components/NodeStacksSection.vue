<script setup>
import { computed, ref } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { Layers, Plus, Search, X } from '@lucide/vue'
import { nodeDeployPath } from '../lib/routes.js'
import MachineStackCard from './MachineStackCard.vue'
import { state } from '../composables/useDashboard.js'
import { useMachineOps } from '../composables/useMachineOps.js'

const { t } = useI18n()

const props = defineProps({
  machine: { type: Object, required: true },
  snapshot: { type: Object, default: null },
})

const stacks = computed(() => props.snapshot?.stacks || [])

const { busy, error, notice, stackAction } = useMachineOps(() => props.machine, {
  autoRefresh: false,
})

const query = ref('')

const runningStacks = computed(
  () => stacks.value.filter((s) => String(s.status || '').toLowerCase() === 'running').length,
)

const filteredStacks = computed(() => {
  const q = query.value.trim().toLowerCase()
  if (!q) return stacks.value
  return stacks.value.filter(
    (stack) =>
      stack.metadata?.name?.toLowerCase().includes(q) ||
      stack.id?.toLowerCase().includes(q) ||
      stack.metadata?.description?.toLowerCase().includes(q),
  )
})
</script>

<template>
  <section v-if="snapshot" id="stacks" class="no-section overview-stacks">
    <header class="no-section-head">
      <div class="no-section-title">
        <h3>{{ t('overview.stacks') }}</h3>
        <span v-if="stacks.length" class="no-section-count">
          {{ runningStacks }} / {{ stacks.length }}
        </span>
      </div>

      <div class="no-section-actions">
        <label v-if="stacks.length > 2" class="no-stacks-search">
          <Search :size="12" />
          <input
            v-model="query"
            type="search"
            :placeholder="t('overview.filterStacks')"
            :aria-label="t('overview.stacks')"
          />
          <button
            v-if="query"
            type="button"
            class="mv-search-clear"
            :aria-label="t('app.close')"
            @click="query = ''"
          >
            <X :size="10" />
          </button>
        </label>

        <RouterLink :to="nodeDeployPath(machine.id)" class="ghost small link-button">
          <Plus :size="12" />
          {{ t('overview.deployStack') }}
        </RouterLink>
      </div>
    </header>

    <p v-if="error" class="banner error-banner">{{ error }}</p>
    <p v-if="notice" class="banner notice-banner">{{ notice }}</p>

    <div v-if="filteredStacks.length" class="no-stacks-grid">
      <MachineStackCard
        v-for="(stack, index) in filteredStacks"
        :key="stack.id"
        :machine-id="machine.id"
        :stack="stack"
        :busy="busy"
        :index="index"
        :now="state.now"
        @stack-action="stackAction"
      />
    </div>

    <div v-else-if="query.trim()" class="no-stacks-empty">
      <Search :size="18" class="muted" />
      <p class="muted">{{ t('machine.auto.54f6de51') }}</p>
      <button type="button" class="ghost small" @click="query = ''">
        {{ t('machine.auto.41222671') }}
      </button>
    </div>

    <div v-else class="no-stacks-empty">
      <Layers :size="20" class="muted" />
      <p class="muted">{{ t('overview.noStacksCopy') }}</p>
      <RouterLink :to="nodeDeployPath(machine.id)" class="primary small link-button">
        <Plus :size="13" />
        {{ t('overview.deployStack') }}
      </RouterLink>
    </div>
  </section>
</template>
