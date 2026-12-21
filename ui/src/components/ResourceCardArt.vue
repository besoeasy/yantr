<script setup>
defineProps({
  kind: { type: String, required: true },
  active: { type: Boolean, default: false },
})
</script>

<template>
  <svg
    v-if="kind === 'containers'"
    class="nr-art nr-art-containers"
    :class="{ 'is-active': active }"
    viewBox="0 0 88 56"
    fill="none"
    aria-hidden="true"
  >
    <g class="nr-cube nr-cube-b">
      <rect x="8" y="28" width="26" height="18" rx="4" class="nr-stroke" />
      <line x1="14" y1="34" x2="28" y2="34" class="nr-line" />
      <line x1="14" y1="39" x2="23" y2="39" class="nr-line" />
    </g>
    <g class="nr-cube nr-cube-c">
      <rect x="38" y="28" width="26" height="18" rx="4" class="nr-stroke" />
      <line x1="44" y1="34" x2="58" y2="34" class="nr-line" />
      <circle cx="57" cy="40" r="2.2" class="nr-dot" />
    </g>
    <g class="nr-cube nr-cube-a">
      <rect x="23" y="8" width="28" height="17" rx="4" class="nr-stroke-accent" />
      <line x1="29" y1="14" x2="43" y2="14" class="nr-line-accent" />
      <circle cx="45" cy="19" r="2.2" class="nr-dot-live" />
    </g>
    <path d="M51 16H74M70 12L74 16L70 20" class="nr-flow" />
  </svg>

  <svg
    v-else-if="kind === 'storage'"
    class="nr-art nr-art-storage"
    :class="{ 'is-active': active }"
    viewBox="0 0 88 56"
    fill="none"
    aria-hidden="true"
  >
    <g class="nr-platter nr-p3">
      <ellipse cx="44" cy="42" rx="28" ry="8" class="nr-stroke" />
    </g>
    <g class="nr-platter nr-p2">
      <ellipse cx="44" cy="29" rx="28" ry="8" class="nr-stroke" />
      <path d="M26 29C32 33 56 33 62 29" class="nr-line-accent" />
    </g>
    <g class="nr-platter nr-p1">
      <ellipse cx="44" cy="16" rx="28" ry="8" class="nr-stroke-accent" />
      <ellipse cx="44" cy="16" rx="8" ry="2.4" class="nr-line" />
    </g>
    <line x1="16" y1="16" x2="16" y2="42" class="nr-stroke" />
    <line x1="72" y1="16" x2="72" y2="42" class="nr-stroke" />
    <line x1="20" y1="10" x2="68" y2="10" class="nr-scan" />
  </svg>

  <svg
    v-else-if="kind === 'browsers'"
    class="nr-art nr-art-browsers"
    :class="{ 'is-active': active }"
    viewBox="0 0 88 56"
    fill="none"
    aria-hidden="true"
  >
    <rect x="10" y="9" width="68" height="39" rx="6" class="nr-stroke" />
    <line x1="10" y1="20" x2="78" y2="20" class="nr-line" />
    <circle cx="18" cy="14.5" r="1.8" class="nr-dot" />
    <circle cx="24" cy="14.5" r="1.8" class="nr-dot" />
    <circle cx="30" cy="14.5" r="1.8" class="nr-dot-live" />
    <rect x="18" y="26" width="16" height="5" rx="2" class="nr-stroke-accent" />
    <line x1="39" y1="28.5" x2="68" y2="28.5" class="nr-line nr-row-1" />
    <rect x="18" y="36" width="16" height="5" rx="2" class="nr-stroke" />
    <line x1="39" y1="38.5" x2="60" y2="38.5" class="nr-line nr-row-2" />
    <line x1="63" y1="35" x2="63" y2="42" class="nr-caret" />
  </svg>

  <svg
    v-else
    class="nr-art nr-art-sharing"
    :class="{ 'is-active': active }"
    viewBox="0 0 88 56"
    fill="none"
    aria-hidden="true"
  >
    <circle cx="44" cy="28" r="11" class="nr-ring nr-r1" />
    <circle cx="44" cy="28" r="21" class="nr-ring nr-r2" />
    <path d="M44 28L18 15" class="nr-flow" />
    <path d="M44 28L70 15" class="nr-flow nr-delay" />
    <path d="M44 28L70 42" class="nr-flow" />
    <path d="M44 28L18 42" class="nr-flow nr-delay" />
    <circle cx="44" cy="28" r="5" class="nr-dot-live" />
    <circle cx="18" cy="15" r="3" class="nr-stroke-accent" />
    <circle cx="70" cy="15" r="3" class="nr-stroke" />
    <circle cx="70" cy="42" r="3" class="nr-stroke-accent" />
    <circle cx="18" cy="42" r="3" class="nr-stroke" />
  </svg>
</template>
