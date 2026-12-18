<script setup>
defineProps({
  title: { type: String, default: '' },
  items: { type: Array, default: () => [] },
})
</script>

<template>
  <section class="mv-card metric-card metric-facts-card">
    <header class="mv-card-head">
      <h3 class="mv-eyebrow">{{ title }}</h3>
    </header>
    <dl class="metric-facts">
      <div v-for="item in items" :key="item.key" class="metric-fact">
        <dt>{{ item.label }}</dt>
        <dd>
          <strong class="mv-num">{{ item.value }}</strong>
          <span v-if="item.note" class="mv-num">{{ item.note }}</span>
        </dd>
      </div>
    </dl>
  </section>
</template>
