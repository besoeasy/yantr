<script setup>
import { computed } from 'vue'
import { highlightCommand } from '../lib/command.js'

const props = defineProps({
  command: { type: String, default: '' },
})

const parts = computed(() => highlightCommand(props.command))
</script>

<template>
  <template v-for="(part, index) in parts" :key="index"
    ><span :class="`tok-${part.kind}`">{{ part.text }}</span></template
  >
</template>
