<script>
// Dashboard engine: one column — support card with Disk I/O-style anatomy.
// Same scan rhythm as HostDiskIOCard: icon box, title, status, subject row,
// stacked metric rows, and a clear action. No fake telemetry. See Home.vue.
export const meta = { cols: 1 };
</script>
<script setup>
import { useI18n } from "vue-i18n";
import { ArrowUpRight, Heart, ShieldCheck, Sparkles, Wrench } from "@lucide/vue";

const { t } = useI18n();

const rows = [
  {
    icon: Wrench,
    labelKey: "sponsorCard.maintenanceLabel",
    valueKey: "sponsorCard.maintenanceValue",
  },
  {
    icon: Sparkles,
    labelKey: "sponsorCard.featuresLabel",
    valueKey: "sponsorCard.featuresValue",
  },
  {
    icon: ShieldCheck,
    labelKey: "sponsorCard.independenceLabel",
    valueKey: "sponsorCard.independenceValue",
  },
];
</script>

<template>
  <div class="yantra-card group relative flex h-full w-full yantra-card-min flex-col overflow-hidden p-7 text-left transition-[border-color,box-shadow,transform] duration-200 hover:-translate-y-[3px] hover:shadow-[0_8px_30px_rgb(0,0,0,0.04)] dark:hover:shadow-[0_8px_30px_rgb(255,255,255,0.02)]">
    <!-- Header — Disk I/O anatomy: icon box, title, status line -->
    <div class="flex items-start justify-between">
      <div class="flex items-center gap-4">
        <div class="flex h-12 w-12 shrink-0 items-center justify-center rounded-xl border-amber-200 bg-amber-50 transition-transform duration-200 group-hover:scale-105 dark:border-amber-900/50 dark:bg-amber-900/20">
          <Heart class="h-5 w-5 fill-current text-amber-600 dark:text-amber-400" />
        </div>
        <div>
          <h3 class="text-lg font-bold leading-none tracking-tight yantra-text-primary transition-colors group-hover:text-black dark:group-hover:text-white">
            {{ t("sponsorCard.title") }}
          </h3>
          <div class="mt-2 flex items-center gap-2">
            <span class="inline-flex h-2 w-2 rounded-full bg-amber-500"></span>
            <span class="text-[10px] font-semibold uppercase tracking-widest text-amber-600 dark:text-amber-500">{{ t("sponsorCard.subtitle") }}</span>
          </div>
        </div>
      </div>
    </div>

    <div class="relative z-10 mt-auto flex flex-col pt-6">
      <!-- Subject row — replaces Disk I/O device/IOPS line -->
      <div class="mb-3 flex items-center gap-1.5 text-[9px] font-semibold uppercase tracking-widest yantra-text-secondary">
        <Heart class="h-3 w-3 shrink-0" />
        <span class="truncate">{{ t("sponsorCard.githubLabel") }}</span>
        <span class="ml-auto shrink-0">{{ t("sponsorCard.githubHint") }}</span>
      </div>

      <!-- Impact rows — same rhythm as Disk I/O read/write/util -->
      <div class="flex flex-col gap-2">
        <div
          v-for="row in rows"
          :key="row.labelKey"
          class="flex items-center justify-between gap-3 rounded-xl bg-zinc-50 p-3 dark:border-zinc-800 dark:bg-zinc-900/50"
        >
          <span class="flex items-center gap-1.5 text-[9px] font-bold uppercase tracking-widest yantra-text-secondary">
            <component :is="row.icon" class="h-3 w-3 shrink-0 text-amber-500" />
            {{ t(row.labelKey) }}
          </span>
          <span class="truncate text-[11px] font-semibold yantra-text-primary">
            {{ t(row.valueKey) }}
          </span>
        </div>

        <!-- CTA — final action row -->
        <a
          href="https://github.com/sponsors/besoeasy"
          target="_blank"
          rel="noopener noreferrer"
          class="group/cta flex items-center justify-between gap-3 rounded-xl border border-amber-200 bg-amber-50 px-3 py-3 text-[10px] font-bold uppercase tracking-widest text-amber-700 transition-colors hover:border-amber-500/80 hover:bg-amber-100 active:scale-[0.98] dark:border-amber-900/50 dark:bg-amber-900/20 dark:text-amber-400 dark:hover:border-amber-400/60"
        >
          <span class="flex min-w-0 items-center gap-1.5">
            <Heart class="h-3 w-3 shrink-0 fill-current" />
            <span class="truncate">{{ t("sponsorCard.cta") }}</span>
          </span>
          <ArrowUpRight class="h-4 w-4 shrink-0 opacity-70 transition-transform duration-200 group-hover/cta:opacity-100" />
        </a>
      </div>
    </div>
  </div>
</template>
