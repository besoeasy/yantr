<script setup>
defineProps({
  title: { type: String, default: '' },
  icon: { type: [Object, Function], default: null },
})
</script>

<template>
  <section class="mv-card metric-card">
    <header class="mv-card-head">
      <h3 class="mv-eyebrow">
        <component :is="icon" v-if="icon" :size="12" aria-hidden="true" />
        {{ title }}
      </h3>
    </header>
    <slot />
  </section>
</template>
