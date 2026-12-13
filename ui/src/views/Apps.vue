<script setup>
import { ref, computed, onMounted, onUnmounted } from "vue";
import { usePolling } from "../composables/usePolling";
import { useRouter } from "vue-router";
import { useI18n } from "vue-i18n";
import { useApiUrl } from "../composables/useApiUrl";
import { expectApiSuccess } from "../composables/useApiResponse";
import { useNotification } from "../composables/useNotification";
import AppCard from "../components/AppCard.vue";
import AppLayout from "../components/AppLayout.vue";
import { appDetail } from "../utils/routes.js";
import { Tag, Search, LayoutGrid, X, Command } from "@lucide/vue";

const { t } = useI18n();
const toast = useNotification();

const searchInput = ref(null);

function focusSearch(e) {
  if ((e.metaKey || e.ctrlKey) && e.key === 'k') {
    e.preventDefault();
    searchInput.value?.focus();
  }
}

const router = useRouter();
const { apiUrl } = useApiUrl();

// State
const apps = ref([]);
const containers = ref([]);
const loading = ref(false);
const appSearch = ref("");
const selectedTag = ref(null);

const hourSeed = ref(getDateHourSeed());
let seedInterval = null;
const loadErrorState = {
  apps: false,
  containers: false,
};

function notifyLoadErrorOnce(key, message) {
  if (loadErrorState[key]) return;
  loadErrorState[key] = true;
  toast.error(message);
}

function clearLoadError(key) {
  loadErrorState[key] = false;
}

// Computed
// Installed means present in ANY state: a created/exited instance is
// installed (AppCard shows its grey "Ready" badge from isInstalled alone),
// it just is not active yet. Filtering to running here made a stuck
// `created` instance read as "available" again.
const installedAppIds = computed(() => {
  const ids = new Set(containers.value.map((c) => c?.app?.id).filter(Boolean));
  return ids;
});

// Deliberately running-only, unlike installedAppIds above: this count feeds
// AppCard's instanceCount, whose > 0 is the green pulsing "Active" badge.
// Counting every state would paint an exited container active; the
// all-state fact already lives in installedAppIds / isInstalled.
const appInstanceCounts = computed(() => {
  const projectsByApp = {};
  containers.value.forEach((c) => {
    if (c?.state !== "running") return;
    const appId = c?.app?.id;
    const projectId = c?.app?.projectId;
    if (appId && projectId) {
      if (!projectsByApp[appId]) projectsByApp[appId] = new Set();
      projectsByApp[appId].add(projectId);
    }
  });
  const counts = {};
  for (const [appId, projects] of Object.entries(projectsByApp)) {
    counts[appId] = projects.size;
  }
  return counts;
});

const shuffledApps = computed(() => {
  // Deterministic shuffle, updated at most once per hour
  void hourSeed.value;
  return shuffleWithSeed(apps.value);
});

const allAppsCount = computed(() => apps.value.length);

const tags = computed(() => {
  const tagSet = new Set();
  apps.value.forEach((app) => {
    if (Array.isArray(app.tags)) {
      app.tags.forEach((tag) => tagSet.add(tag));
    }
  });

  const tagsArray = Array.from(tagSet).sort();

  return tagsArray
    .map((tag) => {
      const count = apps.value.filter((app) =>
        Array.isArray(app.tags) && app.tags.includes(tag)
      ).length;
      return { name: tag, count };
    })
    .filter((tag) => tag.count >= 2);
});

const combinedApps = computed(() => {
  let combined = shuffledApps.value.map((app) => ({
    ...app,
    isInstalled: installedAppIds.value.has(app.id),
  }));

  if (selectedTag.value) {
    combined = combined.filter((app) =>
      Array.isArray(app.tags) && app.tags.includes(selectedTag.value)
    );
  }

  if (appSearch.value) {
    const search = appSearch.value.toLowerCase();
    combined = combined.filter((app) => {
      return (
        app.name.toLowerCase().includes(search) ||
        (Array.isArray(app.tags) && app.tags.join(' ').toLowerCase().includes(search)) ||
        (app.description && app.description.toLowerCase().includes(search))
      );
    });
  }

  return combined;
});

// Helper Functions
function getDateHourSeed() {
  const now = new Date();
  const year = now.getFullYear();
  const month = String(now.getMonth() + 1).padStart(2, "0");
  const day = String(now.getDate()).padStart(2, "0");
  const hour = String(now.getHours()).padStart(2, "0");
  return `${year}-${month}-${day}-${hour}`;
}

function seededRandom(seed) {
  const x = Math.sin(seed) * 10000;
  return x - Math.floor(x);
}

function shuffleWithSeed(array) {
  const dateHourSeed = getDateHourSeed();
  let numericSeed = 0;
  for (let i = 0; i < dateHourSeed.length; i++) {
    numericSeed += dateHourSeed.charCodeAt(i) * (i + 1);
  }

  const shuffled = [...array];

  for (let i = shuffled.length - 1; i > 0; i--) {
    const j = Math.floor(seededRandom(numericSeed + i) * (i + 1));
    [shuffled[i], shuffled[j]] = [shuffled[j], shuffled[i]];
  }

  return shuffled;
}

// API Functions
async function fetchApps(signal) {
  try {
    const response = await fetch(`${apiUrl.value}/api/apps`, { signal });
    const data = await expectApiSuccess(response, "Failed to load apps");
    apps.value = Array.isArray(data.apps) ? data.apps : [];
    clearLoadError("apps");
  } catch (error) {
    notifyLoadErrorOnce("apps", error.message || "Failed to load apps");
  }
}

async function fetchContainers(signal) {
  try {
    const response = await fetch(`${apiUrl.value}/api/containers`, { signal });
    const data = await expectApiSuccess(response, "Failed to load containers");
    // Unfiltered on purpose: installedAppIds reads every state, and
    // appInstanceCounts applies its own running-only filter for the
    // "Active" badge. Filtering here collapsed both derivations to running.
    containers.value = Array.isArray(data.containers) ? data.containers : [];
    clearLoadError("containers");
  } catch (error) {
    notifyLoadErrorOnce("containers", error.message || "Failed to load containers");
  }
}

function viewAppDetail(appId) {
  router.push(appDetail(appId));
}

// Lifecycle
// The container list is polled through usePolling. The hourly seed rotation
// below stays a plain interval: it is a local string comparison with no request
// and no race, so the composable would only add ceremony.
const { start: startContainersPolling } = usePolling(fetchContainers, 10000);

onMounted(async () => {
  window.addEventListener('keydown', focusSearch);
  loading.value = true;
  await Promise.all([fetchApps(), fetchContainers()]);
  loading.value = false;

  startContainersPolling();

  seedInterval = setInterval(() => {
    const nextSeed = getDateHourSeed();
    if (nextSeed !== hourSeed.value) {
      hourSeed.value = nextSeed;
    }
  }, 60_000);
});

onUnmounted(() => {
  if (seedInterval) clearInterval(seedInterval);
  window.removeEventListener('keydown', focusSearch);
});
</script>

<template>
  <!-- The catalog is the one page that is not a single column: a filter rail
       beside a list. `bare` keeps AppLayout's container out of the way, and the
       flex layout rides on the shell itself. -->
  <AppLayout width="bare" class="flex flex-col lg:flex-row">
    
    <!-- Sidebar / Filters — hidden on mobile to show apps first, right panel on desktop -->
    <aside class="hidden lg:block w-full lg:w-72 shrink-0 border-b lg:border-b-0 lg:border-l border-gray-200/80 dark:border-zinc-800/80 lg:h-screen lg:sticky lg:top-0 overflow-y-auto order-1 lg:order-2 scrollbar-none">
      <div class="px-4 py-5 lg:px-6 lg:py-8">

        <!-- Header -->
        <div class="flex items-end justify-between gap-4 pb-4 mb-4 border-b border-gray-100 dark:border-zinc-900">
          <div>
            <p class="text-[10px] font-black uppercase tracking-[0.24em] text-gray-400 dark:text-zinc-500">{{ t('apps.categories') }}</p>
            <h2 class="mt-2 text-xl font-semibold tracking-tight text-gray-900 dark:text-white">Browse</h2>
          </div>
          <p class="text-[11px] font-semibold tabular-nums text-gray-400 dark:text-zinc-500 whitespace-nowrap">{{ allAppsCount }} {{ t('apps.totalApps') }}</p>
        </div>

        <!-- Filter navigation -->
        <nav class="grid grid-cols-2 gap-x-3 gap-y-1 sm:grid-cols-3 lg:grid-cols-1" :aria-label="t('apps.categories')">
          <button
            @click="selectedTag = null"
            :class="[
              'group flex items-center justify-between gap-3 border-l-2 py-2 pl-3 pr-1 text-left text-sm transition-colors duration-200 lg:w-full',
              selectedTag === null
                ? 'border-black text-black dark:border-white dark:text-white'
                : 'border-transparent text-gray-500 dark:text-zinc-500 hover:border-gray-300 hover:text-gray-900 dark:hover:border-zinc-700 dark:hover:text-zinc-200'
            ]"
          >
            <span class="flex items-center gap-2 min-w-0 font-medium">
              <LayoutGrid :size="14" class="shrink-0 opacity-70 transition-opacity group-hover:opacity-100" />
              <span class="truncate">{{ t('apps.allAppsLabel') }}</span>
            </span>
            <span :class="[
              'shrink-0 text-[11px] font-semibold tabular-nums transition-colors duration-200',
              selectedTag === null
                ? 'text-black dark:text-white'
                : 'text-gray-400 dark:text-zinc-600 group-hover:text-gray-700 dark:group-hover:text-zinc-300'
            ]">{{ allAppsCount }}</span>
          </button>

          <button
            v-for="cat in tags"
            :key="cat.name"
            @click="selectedTag = cat.name"
            :class="[
              'group flex items-center justify-between gap-3 border-l-2 py-2 pl-3 pr-1 text-left text-sm transition-colors duration-200 lg:w-full',
              selectedTag === cat.name
                ? 'border-black text-black dark:border-white dark:text-white'
                : 'border-transparent text-gray-500 dark:text-zinc-500 hover:border-gray-300 hover:text-gray-900 dark:hover:border-zinc-700 dark:hover:text-zinc-200'
            ]"
          >
            <span class="flex items-center gap-2 min-w-0 font-medium">
              <Tag :size="13" class="shrink-0 opacity-45 transition-opacity group-hover:opacity-80" />
              <span class="truncate">{{ cat.name }}</span>
            </span>
            <span :class="[
              'shrink-0 text-[11px] font-semibold tabular-nums transition-colors duration-200',
              selectedTag === cat.name
                ? 'text-black dark:text-white'
                : 'text-gray-400 dark:text-zinc-600 group-hover:text-gray-700 dark:group-hover:text-zinc-300'
            ]">{{ cat.count }}</span>
          </button>
        </nav>
      </div>
    </aside>

    <!-- Main Content -->
    <main class="flex-1 min-w-0 order-2 lg:order-1">
        <!-- Top Bar -->
        <div class="sticky top-0 z-30 bg-white/80 dark:bg-(--page-bg)/80 backdrop-blur-md border-b border-gray-200 dark:border-zinc-800 px-6 py-4">

          <!-- Search input -->
          <div class="relative group w-full">
            <Search :size="16" class="absolute left-4 top-1/2 -translate-y-1/2 text-gray-400 pointer-events-none transition-colors group-focus-within:text-blue-500 dark:group-focus-within:text-blue-400" />
            <input
              ref="searchInput"
              v-model="appSearch"
              type="text"
              :aria-label="t('apps.searchPlaceholder')"
              :placeholder="t('apps.searchPlaceholder')"
              class="w-full bg-gray-50 dark:bg-zinc-900/50 border border-gray-200 dark:border-zinc-800 rounded-xl pl-11 pr-24 py-3 text-sm text-gray-900 dark:text-white placeholder:text-gray-500 dark:placeholder:text-zinc-500 focus:outline-none focus:border-gray-300 dark:focus:border-zinc-700 focus:bg-white dark:focus:bg-[#0A0A0A] focus:shadow-sm transition-[border-color,box-shadow,transform,opacity] duration-200"
            />
            <!-- Kbd hint -->
            <div class="absolute right-3 top-1/2 -translate-y-1/2 flex items-center gap-1 pointer-events-none" :class="appSearch ? 'hidden' : ''">
              <kbd class="inline-flex items-center gap-0.5 px-2 py-1 rounded-md text-[10px] font-bold uppercase tracking-widest bg-gray-100 dark:bg-zinc-800 text-gray-500 dark:text-zinc-400 border border-gray-200 dark:border-zinc-700">
                <Command :size="10" />
                K
              </kbd>
            </div>
            <!-- Clear button -->
            <button
              v-if="appSearch"
              @click="appSearch = ''"
              :aria-label="t('apps.clearSearch')"
              class="absolute right-3 top-1/2 -translate-y-1/2 p-1.5 rounded-lg text-gray-400 hover:text-gray-900 dark:hover:text-white hover:bg-gray-100 dark:hover:bg-zinc-800 transition-colors"
            >
              <X :size="14" />
            </button>
          </div>

          <!-- Active filters + result count -->
          <div class="mt-3 flex items-center gap-2 flex-wrap min-h-6">
            <span class="text-[10px] font-bold uppercase tracking-wider text-gray-500 dark:text-zinc-500">
              {{ combinedApps.length }} {{ combinedApps.length === 1 ? t('apps.app') : t('apps.apps') }}
            </span>
            <span
              v-if="selectedTag"
              class="inline-flex items-center gap-1 text-[10px] font-bold uppercase tracking-wider bg-black dark:bg-white text-white dark:text-black px-2.5 py-1 rounded-full"
            >
              {{ selectedTag }}
              <button @click="selectedTag = null" class="ml-1 hover:opacity-70 transition-opacity">
                <X :size="10" />
              </button>
            </span>
          </div>
        </div>

        <!-- content area -->
        <div class="p-4 sm:p-6">
            <div v-if="loading" class="flex flex-col items-center justify-center py-32">
               <div class="w-8 h-8 border-[3px] border-gray-200 dark:border-zinc-800 border-t-blue-500 dark:border-t-blue-500 rounded-full animate-spin mb-6"></div>
               <div class="text-[10px] font-bold uppercase tracking-widest text-gray-500 dark:text-zinc-500">{{ t('apps.loadingCatalog') }}</div>
            </div>

            <div v-else-if="combinedApps.length === 0" class="flex flex-col items-center justify-center py-32 text-center">
                <div class="bg-gray-50 dark:bg-zinc-900/50 border border-gray-200 dark:border-zinc-800 rounded-2xl p-5 mb-5">
                   <Search :size="28" class="text-gray-400 dark:text-zinc-500" />
                </div>
                <h3 class="text-base font-semibold text-gray-900 dark:text-white tracking-tight">{{ t('apps.noAppsFound') }}</h3>
                <p class="text-sm text-gray-500 dark:text-zinc-400 mt-2 max-w-sm mx-auto leading-relaxed">{{ t('apps.noAppsFoundDesc') }}</p>
                <button @click="appSearch = ''; selectedTag = null" class="mt-6 text-xs font-bold uppercase tracking-wider text-blue-600 dark:text-blue-400 hover:text-blue-700 dark:hover:text-blue-300 transition-colors">{{ t('apps.clearAllFilters') }}</button>
            </div>

            <div v-else class="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4 2xl:grid-cols-5 gap-4 anim-stagger">
                <AppCard
                  v-for="app in combinedApps"
                  :key="app.id"
                  :app="app"
                  :instance-count="appInstanceCounts[app.id] || 0"
                  @select="viewAppDetail(app.id)"
                />
            </div>
        </div>

    </main>
  </AppLayout>
</template>

<style scoped>
.scrollbar-none {
  scrollbar-width: none;
}
.scrollbar-none::-webkit-scrollbar {
  display: none;
}
</style>
