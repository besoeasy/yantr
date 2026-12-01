<script>
export const meta = { cols: 1 };
</script>
<script setup>
import { onMounted, ref } from "vue";
import { AlertCircle, ShieldCheck, Wrench } from "@lucide/vue";
import { useApiUrl } from "../composables/useApiUrl";
import WidgetSkeleton from "../components/WidgetSkeleton.vue";

const { apiUrl } = useApiUrl();
const loading = ref(true);
const diag = ref(null);

async function load() {
  loading.value = true;
  try {
    const res = await fetch(`${apiUrl.value}/api/system/diagnostics`);
    diag.value = await res.json();
  } catch (e) {
    diag.value = { degraded: true, error: e?.message || String(e) };
  } finally {
    loading.value = false;
  }
}

onMounted(load);
</script>

<template>
  <WidgetSkeleton v-if="loading" />
  <section v-else class="yantra-card yantra-card-min group relative flex h-full w-full flex-col overflow-hidden p-7 text-left">
    <div class="flex items-center gap-4">
      <div class="flex h-12 w-12 shrink-0 items-center justify-center rounded-xl border border-sky-200 bg-sky-50 dark:border-sky-900/50 dark:bg-sky-900/20">
        <Wrench class="h-5 w-5 text-sky-600 dark:text-sky-400" />
      </div>
      <div>
        <h3 class="text-[10px] font-bold uppercase tracking-widest yantra-text-secondary">Podman diagnostics</h3>
        <div class="mt-1 flex items-center gap-2">
          <ShieldCheck v-if="!diag?.degraded && !diag?.error" class="h-4 w-4 text-emerald-500" />
          <AlertCircle v-else class="h-4 w-4 text-amber-500" />
          <span class="text-sm font-semibold yantra-text-primary">{{ !diag?.degraded && !diag?.error ? 'Reachable' : 'Degraded' }}</span>
        </div>
      </div>
    </div>

    <div class="mt-5 space-y-2 text-xs">
      <div class="flex justify-between gap-3"><span class="yantra-text-secondary">Socket</span><span class="font-mono yantra-text-primary truncate">{{ diag?.socket || 'n/a' }}</span></div>
      <div class="flex justify-between gap-3"><span class="yantra-text-secondary">Version</span><span class="yantra-text-primary">{{ diag?.version?.Version || diag?.version?.version || 'n/a' }}</span></div>
      <div class="flex justify-between gap-3"><span class="yantra-text-secondary">API</span><span class="yantra-text-primary">{{ diag?.version?.APIVersion || diag?.version?.ApiVersion || 'n/a' }}</span></div>
      <div class="flex justify-between gap-3"><span class="yantra-text-secondary">Rootless</span><span class="yantra-text-primary">{{ diag?.info?.host?.security?.rootless === true ? 'yes' : diag?.info?.host?.security?.rootless === false ? 'no' : 'n/a' }}</span></div>
      <div v-if="diag?.error" class="mt-2 rounded-lg border border-amber-200 bg-amber-50 p-2 text-amber-700 dark:border-amber-900/40 dark:bg-amber-900/10 dark:text-amber-300">{{ diag.error }}</div>
    </div>
  </section>
</template>
