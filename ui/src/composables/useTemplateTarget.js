import { computed, onMounted, ref, watch } from 'vue'
import { isOnline, state } from './useDashboard.js'
import { kvGet, kvSet } from '../lib/idb.js'

const TARGET_NODE_KEY = 'yantr-templates-node'

// Shared "deploy target" for template browsing: the catalog page and the
// template detail page both deploy to the same remembered online node.
export function useTemplateTarget() {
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

  return { onlineNodes, targetNode, targetNodeId, installedIds }
}
