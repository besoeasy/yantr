<script setup>
defineProps({
  kind: { type: String, required: true },
  active: { type: Boolean, default: false },
  tone: { type: String, default: '' },
})
</script>

<template>
  <svg
    v-if="kind === 'cpu'"
    class="nr-art nr-art-cpu"
    :class="[{ 'is-active': active }, tone]"
    viewBox="0 0 88 56"
    fill="none"
    aria-hidden="true"
  >
    <g class="nr-line">
      <line x1="32" y1="7" x2="32" y2="14" />
      <line x1="44" y1="7" x2="44" y2="14" />
      <line x1="56" y1="7" x2="56" y2="14" />
      <line x1="32" y1="42" x2="32" y2="49" />
      <line x1="44" y1="42" x2="44" y2="49" />
      <line x1="56" y1="42" x2="56" y2="49" />
      <line x1="19" y1="21" x2="26" y2="21" />
      <line x1="19" y1="35" x2="26" y2="35" />
      <line x1="62" y1="21" x2="69" y2="21" />
      <line x1="62" y1="35" x2="69" y2="35" />
    </g>
    <rect x="26" y="14" width="36" height="28" rx="6" class="nr-stroke" />
    <rect x="35" y="21" width="18" height="14" rx="3" class="nr-stroke-accent nr-breathe" />
    <circle cx="44" cy="28" r="2.6" class="nr-dot-live" />
  </svg>

  <svg
    v-else-if="kind === 'memory'"
    class="nr-art nr-art-memory"
    :class="[{ 'is-active': active }, tone]"
    viewBox="0 0 88 56"
    fill="none"
    aria-hidden="true"
  >
    <rect x="12" y="14" width="64" height="26" rx="5" class="nr-stroke" />
    <rect x="19" y="20" width="9" height="14" rx="2" class="nr-stroke-accent nr-bar-1" />
    <rect x="32" y="20" width="9" height="14" rx="2" class="nr-stroke-accent nr-bar-2" />
    <rect x="45" y="20" width="9" height="14" rx="2" class="nr-stroke nr-bar-3" />
    <rect x="58" y="20" width="9" height="14" rx="2" class="nr-stroke nr-bar-4" />
    <line x1="20" y1="44" x2="68" y2="44" class="nr-flow" />
  </svg>

  <svg
    v-else-if="kind === 'disk'"
    class="nr-art nr-art-disk"
    :class="[{ 'is-active': active }, tone]"
    viewBox="0 0 88 56"
    fill="none"
    aria-hidden="true"
  >
    <rect x="18" y="8" width="52" height="40" rx="7" class="nr-stroke" />
    <circle cx="44" cy="26" r="12" class="nr-stroke-accent" />
    <circle cx="44" cy="26" r="3.5" class="nr-dot-live" />
    <line x1="44" y1="26" x2="55" y2="40" class="nr-arm" />
    <circle cx="25" cy="41" r="1.8" class="nr-dot" />
  </svg>

  <svg
    v-else-if="kind === 'network'"
    class="nr-art nr-art-network"
    :class="[{ 'is-active': active }, tone]"
    viewBox="0 0 88 56"
    fill="none"
    aria-hidden="true"
  >
    <path d="M12 34C22 14 34 42 44 26C54 10 66 40 76 22" class="nr-wave" />
    <path d="M12 22H76" class="nr-line" stroke-dasharray="2 5" />
    <path d="M12 38H76" class="nr-line" stroke-dasharray="2 5" />
    <circle cx="44" cy="26" r="3" class="nr-dot-live" />
  </svg>

  <svg
    v-else-if="kind === 'thermal'"
    class="nr-art nr-art-thermal"
    :class="[{ 'is-active': active }, tone]"
    viewBox="0 0 88 56"
    fill="none"
    aria-hidden="true"
  >
    <rect x="38" y="8" width="12" height="28" rx="6" class="nr-stroke" />
    <circle cx="44" cy="39" r="9" class="nr-stroke-accent" />
    <line x1="44" y1="20" x2="44" y2="39" class="nr-mercury" />
    <circle cx="44" cy="39" r="4" class="nr-dot-live" />
    <path d="M58 18C61 21 61 25 58 28" class="nr-heat" />
    <path d="M64 14C68 19 68 27 64 32" class="nr-heat nr-delay" />
  </svg>

  <svg
    v-else-if="kind === 'pressure'"
    class="nr-art nr-art-pressure"
    :class="[{ 'is-active': active }, tone]"
    viewBox="0 0 88 56"
    fill="none"
    aria-hidden="true"
  >
    <path d="M22 40A22 22 0 1 1 66 40" class="nr-stroke" stroke-linecap="round" />
    <path d="M22 40A22 22 0 0 1 54 20" class="nr-line-accent" stroke-linecap="round" />
    <line x1="44" y1="38" x2="56" y2="23" class="nr-needle" />
    <circle cx="44" cy="38" r="3.5" class="nr-dot-live" />
  </svg>

  <svg
    v-else-if="kind === 'gpu'"
    class="nr-art nr-art-gpu"
    :class="[{ 'is-active': active }, tone]"
    viewBox="0 0 88 56"
    fill="none"
    aria-hidden="true"
  >
    <rect x="10" y="13" width="68" height="30" rx="6" class="nr-stroke" />
    <g class="nr-fan nr-fan-l">
      <circle cx="31" cy="28" r="9" class="nr-stroke-accent" />
      <line x1="31" y1="20" x2="31" y2="36" class="nr-line-accent" />
      <line x1="23" y1="28" x2="39" y2="28" class="nr-line-accent" />
    </g>
    <g class="nr-fan nr-fan-r">
      <circle cx="57" cy="28" r="9" class="nr-stroke" />
      <line x1="57" y1="20" x2="57" y2="36" class="nr-line" />
      <line x1="49" y1="28" x2="65" y2="28" class="nr-line" />
    </g>
  </svg>

  <svg
    v-else-if="kind === 'swap'"
    class="nr-art nr-art-swap"
    :class="[{ 'is-active': active }, tone]"
    viewBox="0 0 88 56"
    fill="none"
    aria-hidden="true"
  >
    <rect x="10" y="12" width="18" height="32" rx="4" class="nr-stroke" />
    <rect x="60" y="12" width="18" height="32" rx="4" class="nr-stroke-accent" />
    <path d="M32 22H56M52 18L56 22L52 26" class="nr-flow" />
    <path d="M56 34H32M36 30L32 34L36 38" class="nr-flow nr-delay" />
  </svg>

  <svg
    v-else-if="kind === 'podman'"
    class="nr-art nr-art-podman"
    :class="[{ 'is-active': active }, tone]"
    viewBox="0 0 88 56"
    fill="none"
    aria-hidden="true"
  >
    <rect x="14" y="26" width="22" height="19" rx="4" class="nr-stroke" />
    <rect x="52" y="26" width="22" height="19" rx="4" class="nr-stroke" />
    <g class="nr-cube-a">
      <rect x="31" y="10" width="26" height="20" rx="4" class="nr-stroke-accent" />
      <circle cx="44" cy="20" r="2.5" class="nr-dot-live" />
    </g>
    <line x1="25" y1="35" x2="25" y2="39" class="nr-line" />
    <line x1="63" y1="35" x2="63" y2="39" class="nr-line" />
  </svg>

  <svg
    v-else
    class="nr-art nr-art-host"
    :class="[{ 'is-active': active }, tone]"
    viewBox="0 0 88 56"
    fill="none"
    aria-hidden="true"
  >
    <rect x="14" y="10" width="60" height="14" rx="4" class="nr-stroke-accent" />
    <circle cx="23" cy="17" r="2.2" class="nr-dot-live" />
    <line x1="32" y1="17" x2="64" y2="17" class="nr-line-accent" />
    <rect x="14" y="30" width="60" height="14" rx="4" class="nr-stroke" />
    <circle cx="23" cy="37" r="2.2" class="nr-dot nr-pulse-slow" />
    <line x1="32" y1="37" x2="56" y2="37" class="nr-line" />
  </svg>
</template>
