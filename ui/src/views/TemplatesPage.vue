<script setup>
import { computed, onMounted, ref, watch } from 'vue'
import { RouterLink, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { Plus, Server } from '@lucide/vue'
import { isOnline, state } from '../composables/useDashboard.js'
import { kvGet, kvSet } from '../lib/idb.js'
import { nodeDeployPath } from '../lib/routes.js'
import TemplateCatalog from '../components/TemplateCatalog.vue'

const TARGET_NODE_KEY = 'yantr-templates-node'

const { t } = useI18n()
const router = useRouter()

const targetNodeId = ref('')
const preferredNodeId = ref('')
let preferenceLoaded = false

const onlineNodes = computed(() => state.machines.filter(isOnline))
const targetNode = computed(
  () => onlineNodes.value.find((m) => m.id === targetNodeId.value) || null,
)

function pickTargetNode() {
  const online = onlineNodes.value
  if (!online.length) {
    targetNodeId.value = ''
    return
  }
  if (online.some((m) => m.id === targetNodeId.value)) return
  const choice =
    online.find((m) => m.id === preferredNodeId.value) ||
    online.find((m) => m.id === state.selectedId) ||
    online[0]
  targetNodeId.value = choice.id
}

watch(onlineNodes, pickTargetNode, { immediate: true })
watch(
  () => state.selectedId,
  () => {
    if (!preferenceLoaded && !onlineNodes.value.some((m) => m.id === targetNodeId.value)) {
      pickTargetNode()
    }
  },
)

watch(targetNodeId, (id) => {
  if (!id || !preferenceLoaded) return
  preferredNodeId.value = id
  void kvSet(TARGET_NODE_KEY, id)
})

onMounted(async () => {
  const saved = await kvGet(TARGET_NODE_KEY)
  preferenceLoaded = true
  if (typeof saved === 'string' && saved) {
    preferredNodeId.value = saved
    if (saved !== targetNodeId.value && onlineNodes.value.some((m) => m.id === saved)) {
      targetNodeId.value = saved
    }
  }
})

const installedIds = computed(() => {
  const machine = targetNode.value
  if (!machine) return new Set()
  const snap = state.snapshots[machine.publicKey]
  const set = new Set()
  for (const stack of snap?.stacks || []) {
    const id = String(stack?.id || '').toLowerCase()
    const name = String(stack?.metadata?.name || '').toLowerCase()
    if (id) set.add(id)
    if (name) set.add(name)
  }
  return set
})

function chooseTemplate(item) {
  const machine = targetNode.value
  if (!machine || !item?.slug) return
  void router.push(nodeDeployPath(machine.id, item.slug))
}

function chooseCustom() {
  const machine = targetNode.value
  if (!machine) return
  void router.push(nodeDeployPath(machine.id, 'blank'))
}
</script>

<template>
  <div class="page templates-page">
    <header class="templates-hero">
      <div>
        <h2>{{ t('templates.title') }}</h2>
        <p class="templates-sub">{{ t('templates.subtitle') }}</p>
      </div>

      <label v-if="onlineNodes.length" class="templates-target" :title="t('templates.targetNodeHint')">
        <span class="dot-live" aria-hidden="true" />
        <span class="templates-target-label">{{ t('templates.targetNode') }}</span>
        <select v-model="targetNodeId" :aria-label="t('templates.targetNode')">
          <option v-for="machine in onlineNodes" :key="machine.id" :value="machine.id">
            {{ machine.name }}
          </option>
        </select>
      </label>
      <span v-else class="templates-target templates-target-empty">
        <span class="dot-idle" aria-hidden="true" />
        {{ t('templates.noOnlineNodes') }}
      </span>
    </header>

    <div v-if="!targetNode" class="card templates-empty-node">
      <div class="templates-empty-main">
        <span class="tile big"><Server :size="20" /></span>
        <div>
          <h3>{{ t('templates.emptyTitle') }}</h3>
          <p class="muted">{{ t('templates.emptyCopy') }}</p>
        </div>
      </div>
      <div class="head-actions">
        <RouterLink to="/nodes" class="ghost small link-button">
          {{ t('templates.goNodes') }}
        </RouterLink>
        <RouterLink to="/nodes/add" class="primary small link-button">
          <Plus :size="12" />
          {{ t('templates.addNode') }}
        </RouterLink>
      </div>
    </div>

    <TemplateCatalog
      :installed-ids="installedIds"
      :disabled="!targetNode"
      show-custom
      @select="chooseTemplate"
      @custom="chooseCustom"
    />
  </div>
</template>
