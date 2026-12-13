<script setup>
import { computed, onMounted, onUnmounted, ref, watch } from "vue";
import { useRoute, useRouter } from "vue-router";
import { useI18n } from "vue-i18n";
import { useApiUrl } from "../composables/useApiUrl";
import { useDeveloperProfile } from "../composables/useDeveloperProfile";
import { usePaymentRails } from "../composables/usePaymentRails";
import AppLogo from "../components/AppLogo.vue";
import NostrQrCode from "../components/NostrQrCode.vue";
import AppLayout from "../components/AppLayout.vue";
import {
  ArrowLeft,
  ArrowRight,
  Check,
  ExternalLink,
  Link2,
  Package,
  AlertCircle,
  AtSign,
  Copy,
  Zap,
} from "@lucide/vue";
import {
  developerInitials,
  developerProfileUrl,
  developerShortKey,
  nostrDmUri,
} from "../utils/developer";
import { appDetail, apps as appsRoute } from "../utils/routes.js";
import { copyText } from "../utils/clipboard.js";

const route = useRoute();
const router = useRouter();
const { t } = useI18n();
const { apiUrl } = useApiUrl();

const { developer, apps, profile, loading, notFound, failed, profileUnavailable, load } =
  useDeveloperProfile();

// Installed state, so the facts strip can say how many of this developer's
// apps already live on this host.
const containers = ref([]);

const developerRef = computed(() => String(route.params.npub ?? ""));

const key = computed(() => developer.value?.key ?? developerRef.value);

const profileUrl = computed(() => developerProfileUrl(key.value));

const npubShort = computed(() => developerShortKey(key.value));
const displayName = computed(() => profile.value?.name?.trim() || npubShort.value);
const initials = computed(() => developerInitials(profile.value?.name?.trim() || key.value));
const avatarUrl = computed(() => profile.value?.avatarUrl ?? "");
const avatarError = ref(false);

// The NIP-21 URI a Nostr client opens to message this developer. Derived from
// the catalog's own key rather than from the profile request, so the code is
// on screen immediately and survives the relay being unreachable — which is the
// common case for a rootless host on a network that blocks it. It renders in
// the profile panel's rail, beside the identity it belongs to.
const nostrDm = computed(() => nostrDmUri(key.value));

// Only the key itself goes in the code's accessible name; the surrounding copy
// explains it.
const nostrQrLabel = computed(() =>
  t("developer.nostrQrLabel", { name: displayName.value })
);

const copied = ref(false);
let copiedTimer = null;

// The payment rails under the identity card: same composable the Developer
// of the day card renders, so an address that shows up here is one that
// validated — Lightning address, checksum, and all.
const { rails: paymentRails, copiedRail, copyAddress } = usePaymentRails(
  profile,
  "developer.payments"
);

async function copyNostrKey() {
  // copyText also handles the plain-HTTP page, where navigator.clipboard is
  // absent; the key is printed next to the button either way, so a failure
  // needs no toast.
  if (!(await copyText(key.value))) return;
  copied.value = true
  // Reset rather than leaving the label stuck on "Copied"; a second copy of
  // the same value would otherwise look like nothing happened.
  if (copiedTimer) clearTimeout(copiedTimer);
  copiedTimer = setTimeout(() => {
    copied.value = false;
  }, 2000);
}

// Blog is free text on GitHub and people write it with and without a scheme.
const blogUrl = computed(() => {
  const raw = String(profile.value?.blog ?? "").trim();
  if (!raw) return "";
  return /^https?:\/\//i.test(raw) ? raw : `https://${raw}`;
});

// Installed means present in ANY state (see Apps.vue): a created/exited
// instance is installed, it just is not running yet.
const installedAppIds = computed(() => {
  const ids = new Set(containers.value.map((c) => c?.app?.id).filter(Boolean));
  return ids;
});

// Running-only on purpose: the facts strip's running count and the row
// status both key on this > 0, and counting every state would paint an
// exited container active.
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

const developerApps = computed(() =>
  apps.value.map((app) => ({ ...app, isInstalled: installedAppIds.value.has(app.id) }))
);

const activeAppsCount = computed(() => {
  return developerApps.value.filter((app) => app.isInstalled && (appInstanceCounts.value[app.id] || 0) > 0).length;
});

const installedAppsCount = computed(() => developerApps.value.filter((app) => app.isInstalled).length);

// One status per row, in the catalog's own words: running here, installed
// here, or only in the catalog so far.
function appStatus(app) {
  if ((appInstanceCounts.value[app.id] || 0) > 0) {
    return { label: t("appCard.active", { count: appInstanceCounts.value[app.id] }), live: true };
  }
  if (app.isInstalled) return { label: t("appCard.ready"), live: false };
  return { label: t("developer.statusInCatalog"), live: false };
}

async function fetchContainers() {
  try {
    const res = await fetch(`${apiUrl.value}/api/containers`);
    const data = await res.json();
    // Unfiltered: installedAppIds reads every state, appInstanceCounts
    // applies its own running-only filter. Filtering here collapsed both.
    containers.value = Array.isArray(data.containers) ? data.containers : [];
  } catch {
    // Installed badges are a nicety on this page. The catalogue half already
    // decided whether the page renders at all.
    containers.value = [];
  }
}

function viewAppDetail(appId) {
  router.push(appDetail(appId));
}

function scrollToSection(id) {
  const el = document.getElementById(id);
  if (el) {
    el.scrollIntoView({ behavior: "smooth", block: "start" });
  }
}

onMounted(() => {
  avatarError.value = false;
  load(developerRef.value);
  fetchContainers();
});

// The copy feedback outlives a fast navigation otherwise, and firing a timer
// into an unmounted component is the kind of thing that shows up as a console
// warning in someone else's session.
onUnmounted(() => {
  if (copiedTimer) clearTimeout(copiedTimer);
});

// Navigating between two developer pages reuses this component, so the fetch
// cannot live only in onMounted.
watch(developerRef, (next) => {
  if (next) {
    avatarError.value = false;
    load(next);
  }
});
</script>

<template>
  <AppLayout width="reading" gap="loose">
    <!-- Back -->
    <button type="button" class="dp-back" @click="router.push(appsRoute())">
      <ArrowLeft :size="13" />
      {{ t('developer.backToApps') }}
    </button>

    <!-- Loading -->
    <div v-if="loading" class="dp-state">
      <div class="dp-spinner" aria-hidden="true"></div>
      <div class="dp-state-label">{{ t('developer.loading') }}</div>
    </div>

    <!-- Unknown developer -->
    <div v-else-if="notFound" class="dp-panel dp-state">
      <div class="dp-state-icon"><AlertCircle :size="24" /></div>
      <h2 class="dp-state-key">{{ key }}</h2>
      <p class="dp-state-sub">{{ t('developer.notFound') }}</p>
      <button type="button" class="dp-btn dp-btn-outline" @click="router.push(appsRoute())">
        {{ t('developer.backToApps') }}
      </button>
    </div>

    <!-- Request failed -->
    <div v-else-if="failed" class="dp-panel dp-state">
      <div class="dp-state-icon"><AlertCircle :size="24" /></div>
      <p class="dp-state-sub">{{ t('developer.loadFailed') }}</p>
    </div>

    <template v-else>
      <!-- Identity, with the message rail inside the same panel: who someone
           is and how to reach them are one question, answered in one place. -->
      <section class="dp-panel">
        <div class="dp-id-grid">
          <div class="dp-id-main">
            <div class="dp-eyebrowrow">
              <span class="dp-eyebrow"><span class="dp-sq" aria-hidden="true"></span>{{ t('appDetail.developer') }}</span>
              <span class="dp-aside-key">// {{ npubShort }}</span>
            </div>

            <div class="dp-idtop">
              <div class="dp-avatar">
                <img
                  v-if="avatarUrl && !avatarError"
                  :src="avatarUrl"
                  :alt="displayName"
                  referrerpolicy="no-referrer"
                  @error="avatarError = true"
                />
                <span v-else>{{ initials }}</span>
              </div>
              <div class="dp-idtitles">
                <h1 class="dp-name">{{ displayName }}</h1>
                <div class="dp-meta">
                  <button
                    type="button"
                    class="dp-copychip"
                    :title="key"
                    @click="copyNostrKey"
                  >
                    <Check v-if="copied" :size="11" />
                    <Copy v-else :size="11" />
                    <span>{{ copied ? t('developer.nostrCopied') : npubShort }}</span>
                  </button>
                  <span v-if="profile?.nip05" class="dp-meta-item">
                    <AtSign :size="12" />{{ profile.nip05 }}
                  </span>
                  <a
                    v-if="blogUrl"
                    class="dp-meta-item dp-meta-link"
                    :href="blogUrl"
                    target="_blank"
                    rel="noopener noreferrer"
                  >
                    <Link2 :size="12" />{{ profile.blog }}
                  </a>
                  <button
                    v-if="paymentRails.length"
                    type="button"
                    class="dp-meta-item dp-meta-link"
                    @click="scrollToSection('support')"
                  >
                    <Zap :size="12" />{{ t('developer.payments.lightning') }}
                  </button>
                </div>
              </div>
            </div>

            <p v-if="profile?.bio" class="dp-lede">{{ profile.bio }}</p>
            <p v-else class="dp-lede">{{ t('developer.appsBy', { name: displayName }) }}</p>

            <div class="dp-actions">
              <a
                v-if="profileUrl"
                class="dp-btn dp-btn-outline"
                :href="profileUrl"
                target="_blank"
                rel="noopener noreferrer"
              >
                <ExternalLink :size="13" />{{ t('developer.viewOn') }}
              </a>
              <button type="button" class="dp-btn dp-btn-ghost" @click="router.push(appsRoute())">
                <Package :size="13" />{{ t('developer.browseCatalog') }}
              </button>
            </div>
          </div>

          <!-- Message rail: the DM code lives with the profile it opens. -->
          <aside v-if="nostrDm" class="dp-rail">
            <span class="dp-flabel"><span class="dp-sq dp-sq-sm" aria-hidden="true"></span>{{ t('developer.nostrDm') }}</span>
            <p class="dp-hint">{{ t('developer.nostrDmHint') }}</p>
            <div class="dp-qrbox">
              <NostrQrCode :value="nostrDm" :label="nostrQrLabel" :size="140" />
            </div>
            <div class="dp-keywell">{{ key }}</div>
            <a
              v-if="profileUrl"
              class="dp-btn dp-btn-solid dp-btn-wide"
              :href="profileUrl"
              target="_blank"
              rel="noopener noreferrer"
            >
              <ExternalLink :size="13" />{{ t('developer.nostrOpen') }}
            </a>
            <button type="button" class="dp-btn dp-btn-outline dp-btn-wide" @click="copyNostrKey">
              <Check v-if="copied" :size="13" />
              <Copy v-else :size="13" />
              {{ copied ? t('developer.nostrCopied') : t('developer.nostrCopy') }}
            </button>
          </aside>
        </div>

        <!-- The three numbers this page is asked for first. -->
        <div class="dp-facts">
          <div class="dp-fact">
            <div class="dp-fact-k">{{ t('developer.yantrApps') }}</div>
            <div class="dp-fact-n">{{ developerApps.length }}</div>
            <div class="dp-fact-d">{{ t('developer.factAppsHint') }}</div>
          </div>
          <div class="dp-fact">
            <div class="dp-fact-k">{{ t('developer.factRunning') }}</div>
            <div class="dp-fact-n">{{ activeAppsCount }}</div>
            <div class="dp-fact-d">{{ t('developer.factRunningHint', { total: developerApps.length }) }}</div>
          </div>
          <div class="dp-fact">
            <div class="dp-fact-k">{{ t('developer.factInstalled') }}</div>
            <div class="dp-fact-n">{{ installedAppsCount }}</div>
            <div class="dp-fact-d">{{ t('developer.factInstalledHint') }}</div>
          </div>
        </div>
      </section>

      <p v-if="profileUnavailable" class="dp-note">
        <AlertCircle :size="13" />
        <span><b>//</b> {{ t('developer.profileUnavailable') }}</span>
      </p>

      <!-- Apps as ledger rows in one panel. Rows, not catalog cards: an
           installed app linked nowhere on the old page, because AppCard's
           installed state swallows the click. A row always navigates. -->
      <section id="apps">
        <div class="dp-sechead">
          <div>
            <h2 class="dp-sec-title"><span class="dp-sq" aria-hidden="true"></span>{{ t('developer.appsInYantr') }}</h2>
            <p class="dp-sec-sub">{{ t('developer.appsInYantrHint') }}</p>
          </div>
          <span class="dp-count">{{ developerApps.length }}</span>
        </div>

        <div v-if="developerApps.length === 0" class="yantra-empty">
          <Package :size="20" />
          <span>{{ t('developer.noApps') }}</span>
          <button type="button" class="dp-btn dp-btn-outline" @click="router.push(appsRoute())">
            <Package :size="13" />{{ t('developer.browseCatalog') }}
          </button>
        </div>

        <div v-else class="dp-panel dp-rows">
          <button
            v-for="(app, i) in developerApps"
            :key="app.id"
            type="button"
            class="dp-row"
            @click="viewAppDetail(app.id)"
          >
            <span class="dp-row-no">{{ '#' + String(i + 1).padStart(2, '0') }}</span>
            <span class="dp-row-main">
              <span class="dp-row-logo">
                <AppLogo
                  :logo="app.logo"
                  :name="app.name"
                  :seed="app.id"
                  img-class="dp-row-logo-img"
                  icon-class="dp-row-logo-icon"
                />
              </span>
              <span class="dp-row-text">
                <span class="dp-row-name">{{ app.name || t('appCard.unknownApp') }}</span>
                <span class="dp-row-desc">{{ app.description || app.short_description || t('appCard.noDescription') }}</span>
                <span v-if="app.tags && app.tags.length" class="dp-row-tags">
                  <b>{{ app.tags[0] }}</b>
                  <template v-for="tag in app.tags.slice(1, 4)" :key="tag">
                    <span class="dp-row-sep" aria-hidden="true">·</span><span>{{ tag }}</span>
                  </template>
                </span>
              </span>
            </span>
            <span class="dp-row-side">
              <span class="dp-row-status" :class="{ 'dp-row-status-live': appStatus(app).live }">
                <span v-if="appStatus(app).live" class="dp-row-dot" aria-hidden="true"></span>{{ appStatus(app).label }}
              </span>
              <span class="dp-row-arrow" aria-hidden="true"><ArrowRight :size="15" /></span>
            </span>
          </button>
        </div>
      </section>

      <!-- Support: one calm dark panel in both themes, like the key well —
           the rails are payment machinery, not page chrome. -->
      <section v-if="paymentRails.length" id="support" class="dp-support">
        <span class="dp-flabel dp-flabel-light"><span class="dp-sq dp-sq-sm" aria-hidden="true"></span>{{ t('developer.payments.title') }}</span>
        <h2 class="dp-sup-title">{{ t('developer.payments.title') }}.</h2>
        <p class="dp-sup-sub">{{ t('developer.payments.hint') }}</p>

        <div class="dp-rails">
          <div v-for="(rail, i) in paymentRails" :key="rail.kind" class="dp-railcard">
            <div class="dp-railcard-top">
              <span class="dp-railcard-num">{{ String(i + 1).padStart(2, '0') }}</span>
              <span class="dp-railcard-label">{{ rail.label }}</span>
            </div>
            <div class="dp-qrbox dp-qrbox-sup">
              <NostrQrCode :value="rail.payload" :label="rail.qrLabel" :size="140" />
            </div>
            <p class="dp-addr" :title="rail.address">{{ rail.address }}</p>
            <button type="button" class="dp-btn dp-btn-light" @click="copyAddress(rail)">
              <Check v-if="copiedRail === rail.kind" :size="13" />
              <Copy v-else :size="13" />
              {{ copiedRail === rail.kind ? t('developer.payments.copied') : t('developer.payments.copy') }}
            </button>
          </div>
        </div>
      </section>
    </template>
  </AppLayout>
</template>

<style scoped>
/* Developer page — a softened ledger: hairline rules and mono metadata over
   quiet panels, instead of the stack of coloured cards this page used to
   be. Colours come from the theme tokens, so both themes read the same;
   only the support panel stays dark in both, like .yantra-keywell. */
.dp-back {
  display: inline-flex;
  align-items: center;
  gap: 0.45rem;
  margin-bottom: 1.25rem;
  padding: 0;
  border: 0;
  background: none;
  cursor: pointer;
  font-family: var(--font-mono);
  font-size: 0.68rem;
  font-weight: 700;
  letter-spacing: 0.1em;
  text-transform: uppercase;
  color: var(--text-secondary);
}
.dp-back:hover { color: var(--text-primary); }

.dp-panel {
  background-color: var(--card-bg);
  border: 1px solid var(--card-border);
  border-radius: 1rem;
  box-shadow: 0 1px 2px rgb(0 0 0 / 0.04);
  overflow: hidden;
}

.dp-eyebrowrow {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 1rem;
  margin-bottom: 1.35rem;
}
.dp-eyebrow {
  display: inline-flex;
  align-items: center;
  gap: 0.55rem;
  font-family: var(--font-mono);
  font-size: 0.68rem;
  font-weight: 700;
  letter-spacing: 0.14em;
  text-transform: uppercase;
  color: var(--text-secondary);
}
.dp-sq {
  display: inline-block;
  width: 7px;
  height: 7px;
  border-radius: 2px;
  background-color: var(--text-primary);
  flex: none;
}
.dp-sq-sm { width: 6px; height: 6px; }
.dp-aside-key {
  font-family: var(--font-mono);
  font-size: 0.68rem;
  color: var(--text-secondary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.dp-id-grid {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 264px;
  gap: 2rem;
  padding: 1.6rem 1.6rem 1.4rem;
}
.dp-id-main { min-width: 0; }
.dp-idtop { display: flex; gap: 1.15rem; align-items: flex-start; }
.dp-avatar {
  width: 72px;
  height: 72px;
  flex: none;
  display: flex;
  align-items: center;
  justify-content: center;
  overflow: hidden;
  border: 1px solid var(--card-border);
  border-radius: 1rem;
  background-color: var(--card-inset);
  color: var(--text-primary);
  font-size: 1.5rem;
  font-weight: 900;
  letter-spacing: -0.02em;
}
.dp-avatar img { width: 100%; height: 100%; object-fit: cover; }
.dp-idtitles { min-width: 0; padding-top: 0.2rem; }
.dp-name {
  font-size: clamp(2rem, 5vw, 3rem);
  font-weight: 800;
  letter-spacing: -0.045em;
  line-height: 1.02;
  color: var(--text-primary);
  overflow-wrap: anywhere;
}
.dp-meta {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.5rem 0.9rem;
  margin-top: 0.7rem;
  font-family: var(--font-mono);
  font-size: 0.72rem;
  color: var(--text-secondary);
}
.dp-meta-item { display: inline-flex; align-items: center; gap: 0.35rem; min-width: 0; }
.dp-meta-link {
  padding: 0;
  border: 0;
  background: none;
  cursor: pointer;
  font: inherit;
  color: inherit;
  text-decoration: none;
}
.dp-meta-link:hover { color: var(--text-primary); text-decoration: underline; text-underline-offset: 3px; }
.dp-copychip {
  display: inline-flex;
  align-items: center;
  gap: 0.4rem;
  padding: 0.28rem 0.6rem;
  border: 1px solid var(--card-border);
  border-radius: 999px;
  background-color: var(--card-inset);
  cursor: pointer;
  font: inherit;
  color: var(--text-primary);
}
.dp-copychip:hover { border-color: var(--card-border-strong); }

.dp-lede {
  margin-top: 1.4rem;
  max-width: 58ch;
  font-size: 1.05rem;
  line-height: 1.7;
  color: var(--text-secondary);
}
.dp-actions { display: flex; flex-wrap: wrap; gap: 0.6rem; margin-top: 1.5rem; }

.dp-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 0.5rem;
  padding: 0.68rem 1.05rem;
  border: 1px solid var(--card-border);
  border-radius: 0.5rem;
  background-color: var(--card-bg);
  color: var(--text-primary);
  font-family: var(--font-mono);
  font-size: 0.7rem;
  font-weight: 700;
  letter-spacing: 0.07em;
  text-transform: uppercase;
  text-decoration: none;
  cursor: pointer;
  transition: background-color var(--yantra-dur-fast) var(--yantra-ease), border-color var(--yantra-dur-fast) var(--yantra-ease);
}
.dp-btn:hover { background-color: var(--card-inset); border-color: var(--card-border-strong); }
.dp-btn-solid { background-color: var(--text-primary); border-color: var(--text-primary); color: var(--bg-body); }
.dp-btn-solid:hover { background-color: var(--text-primary); border-color: var(--text-primary); opacity: 0.86; }
.dp-btn-outline { border-color: var(--card-border-strong); }
.dp-btn-ghost { border-color: transparent; background: none; color: var(--text-secondary); }
.dp-btn-ghost:hover { background: var(--card-inset); color: var(--text-primary); }
.dp-btn-wide { width: 100%; }
.dp-btn-light { background-color: #fff; border-color: #fff; color: #000; }
.dp-btn-light:hover { background-color: #e5e7eb; border-color: #e5e7eb; }
.dp-btn:focus-visible, .dp-row:focus-visible, .dp-back:focus-visible, .dp-copychip:focus-visible {
  outline: 2px solid var(--accent);
  outline-offset: 2px;
}

.dp-rail {
  display: flex;
  flex-direction: column;
  gap: 0.7rem;
  border-left: 1px solid var(--card-border);
  padding-left: 1.6rem;
}
.dp-flabel {
  display: inline-flex;
  align-items: center;
  gap: 0.5rem;
  font-family: var(--font-mono);
  font-size: 0.66rem;
  font-weight: 700;
  letter-spacing: 0.14em;
  text-transform: uppercase;
  color: var(--text-secondary);
}
.dp-hint { font-size: 0.82rem; line-height: 1.55; color: var(--text-secondary); }
.dp-qrbox {
  align-self: center;
  padding: 0.65rem;
  background-color: #fff;
  border: 1px solid var(--card-border);
  border-radius: 0.75rem;
  line-height: 0;
}
.dp-qrbox-sup { align-self: flex-start; }
/* The printed key is for reading and manual copying, so it takes the
   inset-well treatment (primary on inset, both themes) — the dark
   sky-on-navy keywell it replaced was unreadable at rail width. */
.dp-keywell {
  padding: 0.8rem 1rem;
  border: 1px solid var(--card-border);
  border-radius: 0.625rem;
  background-color: var(--card-inset);
  color: var(--text-primary);
  font-family: var(--font-mono);
  font-size: 0.8rem;
  line-height: 1.8;
  word-break: break-all;
  cursor: text;
  user-select: all;
}

.dp-facts {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  border-top: 1px solid var(--card-border);
}
.dp-fact { padding: 1.1rem 1.6rem 1.25rem; }
.dp-fact + .dp-fact { border-left: 1px solid var(--card-border); }
.dp-fact-k {
  font-family: var(--font-mono);
  font-size: 0.66rem;
  font-weight: 700;
  letter-spacing: 0.12em;
  text-transform: uppercase;
  color: var(--text-secondary);
}
.dp-fact-n {
  margin-top: 0.3rem;
  font-size: 1.7rem;
  font-weight: 800;
  letter-spacing: -0.04em;
  line-height: 1.1;
  color: var(--text-primary);
  font-variant-numeric: tabular-nums;
}
.dp-fact-d { margin-top: 0.15rem; font-size: 0.82rem; color: var(--text-secondary); }

.dp-note {
  display: flex;
  align-items: flex-start;
  gap: 0.5rem;
  font-family: var(--font-mono);
  font-size: 0.72rem;
  line-height: 1.55;
  color: var(--text-secondary);
}
.dp-note svg { flex: none; margin-top: 0.1rem; }
.dp-note b { color: var(--text-primary); font-weight: 700; }

.dp-sechead {
  display: flex;
  align-items: flex-end;
  justify-content: space-between;
  gap: 1rem;
  margin-bottom: 1rem;
}
.dp-sec-title {
  display: inline-flex;
  align-items: center;
  gap: 0.55rem;
  font-size: 1.35rem;
  font-weight: 800;
  letter-spacing: -0.03em;
  color: var(--text-primary);
}
.dp-sec-sub { margin-top: 0.3rem; font-size: 0.85rem; color: var(--text-secondary); }
.dp-count {
  flex: none;
  padding: 0.25rem 0.6rem;
  border: 1px solid var(--card-border);
  border-radius: 999px;
  background-color: var(--card-inset);
  font-family: var(--font-mono);
  font-size: 0.72rem;
  color: var(--text-secondary);
  font-variant-numeric: tabular-nums;
}

.dp-rows { padding: 0.4rem 0.6rem; }
.dp-row {
  display: grid;
  grid-template-columns: 3rem minmax(0, 1fr) auto;
  gap: 1rem;
  align-items: start;
  width: 100%;
  padding: 1.15rem 0.8rem;
  border: 0;
  border-radius: 0.75rem;
  background: none;
  cursor: pointer;
  text-align: left;
  font: inherit;
  color: inherit;
}
.dp-row + .dp-row { border-top: 1px solid var(--card-border); border-radius: 0 0 0.75rem 0.75rem; }
.dp-row:hover { background-color: var(--card-inset); }
.dp-row-no {
  padding-top: 0.85rem;
  font-family: var(--font-mono);
  font-size: 0.78rem;
  color: var(--text-secondary);
}
.dp-row-main { display: flex; gap: 1rem; min-width: 0; }
.dp-row-logo {
  width: 46px;
  height: 46px;
  flex: none;
  display: flex;
  align-items: center;
  justify-content: center;
  overflow: hidden;
  border: 1px solid var(--card-border);
  border-radius: 0.65rem;
  background-color: var(--card-bg);
  padding: 6px;
}
.dp-row-logo-img { width: 100%; height: 100%; object-fit: contain; }
.dp-row-logo-icon { width: 100%; height: 100%; color: var(--text-secondary); }
.dp-row-text { display: flex; flex-direction: column; min-width: 0; }
.dp-row-name {
  font-size: 1.15rem;
  font-weight: 800;
  letter-spacing: -0.015em;
  line-height: 1.3;
  color: var(--text-primary);
}
.dp-row:hover .dp-row-name { text-decoration: underline; text-decoration-thickness: 2px; text-underline-offset: 3px; }
.dp-row-desc {
  margin-top: 0.2rem;
  font-size: 0.92rem;
  line-height: 1.6;
  color: var(--text-secondary);
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
}
.dp-row-tags {
  display: flex;
  flex-wrap: wrap;
  align-items: baseline;
  gap: 0.35rem;
  margin-top: 0.55rem;
  font-family: var(--font-mono);
  font-size: 0.66rem;
  letter-spacing: 0.08em;
  text-transform: uppercase;
  color: var(--text-secondary);
}
.dp-row-tags b { color: var(--text-primary); font-weight: 700; }
.dp-row-sep { opacity: 0.6; }
.dp-row-side {
  display: flex;
  flex-direction: column;
  align-items: flex-end;
  gap: 0.35rem;
  padding-top: 0.45rem;
  text-align: right;
}
.dp-row-status {
  display: inline-flex;
  align-items: center;
  gap: 0.45rem;
  font-family: var(--font-mono);
  font-size: 0.68rem;
  font-weight: 700;
  letter-spacing: 0.08em;
  text-transform: uppercase;
  color: var(--text-secondary);
  white-space: nowrap;
}
.dp-row-status-live { color: var(--text-primary); }
.dp-row-dot { width: 7px; height: 7px; border-radius: 2px; background-color: var(--ok); flex: none; }
.dp-row-arrow {
  color: var(--text-primary);
  opacity: 0;
  transform: translateX(-0.3rem);
  transition: opacity var(--yantra-dur-fast) var(--yantra-ease), transform var(--yantra-dur-fast) var(--yantra-ease);
}
.dp-row:hover .dp-row-arrow, .dp-row:focus-visible .dp-row-arrow { opacity: 1; transform: translateX(0); }

.dp-support {
  padding: 1.6rem;
  border: 1px solid #262626;
  border-radius: 1rem;
  background-color: #0c0c0d;
  color: #f4f4f5;
  scroll-margin-top: 1rem;
}
:global(:root.dark) .dp-support { background-color: #171717; }
.dp-flabel-light { color: #a1a1aa; }
.dp-flabel-light .dp-sq { background-color: #f4f4f5; }
.dp-sup-title {
  margin-top: 0.9rem;
  font-size: 1.5rem;
  font-weight: 800;
  letter-spacing: -0.025em;
  color: #fff;
}
.dp-sup-sub { margin-top: 0.4rem; max-width: 54ch; font-size: 0.92rem; line-height: 1.65; color: #a1a1aa; }
.dp-rails { display: grid; grid-template-columns: 1fr 1fr; gap: 1.8rem; margin-top: 1.6rem; }
.dp-railcard {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 0.8rem;
  border-top: 1px solid rgb(255 255 255 / 0.16);
  padding-top: 1rem;
}
.dp-railcard-top { display: flex; align-items: baseline; gap: 0.7rem; }
.dp-railcard-num {
  font-family: var(--font-mono);
  font-size: 0.7rem;
  letter-spacing: 0.14em;
  color: #a1a1aa;
}
.dp-railcard-label { font-size: 1.05rem; font-weight: 800; letter-spacing: -0.015em; color: #fff; }
.dp-addr {
  font-family: var(--font-mono);
  font-size: 0.68rem;
  line-height: 1.6;
  color: #a1a1aa;
  word-break: break-all;
}

.dp-state { padding: 3.5rem 1.6rem; text-align: center; }
.dp-panel.dp-state { display: flex; flex-direction: column; align-items: center; gap: 0.8rem; }
.dp-spinner {
  width: 26px;
  height: 26px;
  margin: 0 auto 1rem;
  border-radius: 50%;
  border: 3px solid var(--card-border);
  border-top-color: var(--text-primary);
  animation: spin 0.8s linear infinite;
}
.dp-state-label {
  font-family: var(--font-mono);
  font-size: 0.68rem;
  font-weight: 700;
  letter-spacing: 0.12em;
  text-transform: uppercase;
  color: var(--text-secondary);
}
.dp-state-icon {
  display: flex;
  padding: 0.8rem;
  border: 1px solid var(--card-border);
  border-radius: 0.75rem;
  background-color: var(--card-inset);
  color: var(--text-secondary);
}
.dp-state-key {
  font-family: var(--font-mono);
  font-size: 0.95rem;
  font-weight: 700;
  color: var(--text-primary);
  word-break: break-all;
}
.dp-state-sub { max-width: 38ch; font-size: 0.92rem; line-height: 1.6; color: var(--text-secondary); }

@media (max-width: 860px) {
  .dp-id-grid { grid-template-columns: 1fr; }
  .dp-rail { border-left: 0; border-top: 1px solid var(--card-border); padding: 1.3rem 0 0; }
}
@media (max-width: 640px) {
  .dp-facts { grid-template-columns: 1fr; }
  .dp-fact + .dp-fact { border-left: 0; border-top: 1px solid var(--card-border); }
  .dp-row { grid-template-columns: 1fr; padding: 1.1rem 0.6rem; }
  .dp-row-no { display: none; }
  .dp-row-side { order: -1; flex-direction: row; align-items: center; padding-top: 0; }
  .dp-row-arrow { display: none; }
  .dp-rails { grid-template-columns: 1fr; }
  .dp-avatar { width: 56px; height: 56px; border-radius: 0.85rem; font-size: 1.15rem; }
}
@media (prefers-reduced-motion: reduce) {
  .dp-row-arrow, .dp-btn { transition: none; }
  .dp-spinner { animation-duration: 1.6s; }
}
</style>
