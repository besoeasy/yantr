<script>
// GitHub Sponsors card — a single, clear way to support Yantr development.
export const meta = { cols: 2 };
</script>
<script setup>
import { useI18n } from "vue-i18n";
import { ArrowUpRight, Heart } from "@lucide/vue";

const { t } = useI18n();
</script>

<template>
  <div class="yantra-card yantra-card-min group relative flex h-full w-full flex-col overflow-hidden p-7 transition-[border-color,box-shadow,transform] duration-200 hover:-translate-y-[3px] hover:shadow-[0_8px_30px_rgb(0,0,0,0.04)] dark:hover:shadow-[0_8px_30px_rgb(255,255,255,0.02)]">
    <div
      aria-hidden="true"
      class="pointer-events-none absolute inset-x-0 top-0 h-px bg-gradient-to-r from-transparent via-amber-500 to-transparent"
    ></div>

    <div class="flex items-start justify-between gap-4">
      <div class="min-w-0">
        <h3 class="text-lg font-bold leading-none tracking-tight yantra-text-primary">{{ t("sponsorCard.title") }}</h3>
        <p class="mt-1.5 text-[11px] font-medium yantra-text-secondary">{{ t("sponsorCard.subtitle") }}</p>
      </div>
      <div class="flex h-11 w-11 shrink-0 items-center justify-center rounded-xl border border-amber-200 bg-amber-50 text-amber-600 dark:border-amber-900/50 dark:bg-amber-900/20 dark:text-amber-400">
        <Heart class="h-5 w-5 fill-current" />
      </div>
    </div>

    <section class="mt-6 flex min-w-0 flex-1 flex-col rounded-2xl border border-zinc-200 bg-zinc-50 p-4 dark:border-zinc-800 dark:bg-zinc-900">
      <div class="flex items-center gap-2">
        <div class="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg border border-zinc-200 bg-zinc-50 dark:border-zinc-800 dark:bg-zinc-900">
          <Heart class="h-4 w-4 yantra-text-secondary" />
        </div>
        <div class="min-w-0">
          <p class="text-[11px] font-bold uppercase tracking-widest yantra-text-secondary">{{ t("sponsorCard.githubLabel") }}</p>
          <p class="mt-0.5 text-[11px] yantra-text-secondary">{{ t("sponsorCard.githubHint") }}</p>
        </div>
      </div>

      <p class="mt-4 flex-1 text-sm leading-relaxed yantra-text-secondary">
        {{ t("sponsorCard.githubBody") }}
      </p>

      <a
        href="https://github.com/sponsors/besoeasy"
        target="_blank"
        rel="noopener noreferrer"
        class="group/cta mt-4 flex h-10 w-full items-center justify-between gap-3 rounded-xl border border-zinc-200 bg-white px-4 text-[10px] font-bold uppercase tracking-widest yantra-text-primary transition-colors hover:border-zinc-300 active:scale-[0.98] dark:border-zinc-800 dark:bg-zinc-900 dark:hover:border-zinc-700"
      >
        <div class="flex min-w-0 items-center gap-2.5">
          <Heart class="h-4 w-4 shrink-0 fill-current text-amber-500" />
          <span class="truncate">{{ t("sponsorCard.cta") }}</span>
        </div>
        <ArrowUpRight class="h-4 w-4 shrink-0 opacity-70 transition-transform duration-200 group-hover/cta:opacity-100" />
      </a>
    </section>
  </div>
</template>
