<script setup>
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import { RouterLink, useRoute } from 'vue-router'
import {
  Check,
  Copy,
  ExternalLink,
  Globe,
  Network,
  Server,
  Terminal,
  TriangleAlert,
} from '@lucide/vue'
import { copyText } from '../lib/clipboard.js'
import { stackPath } from '../lib/routes.js'
import { nodeNetworkHosts, resolveStackPorts } from '../lib/stackPorts.js'
import {
  MAX_TTL_HOURS,
  TTL_OPTIONS,
  clampTTL,
  effectiveTunnelStatus,
  isValidEmail,
  loadAccessEmail,
  portKey,
  remainingMs,
  retryLabel,
  saveAccessEmail,
  shareablePorts,
} from '../lib/access.js'
import { state } from '../composables/useDashboard.js'
import { useMachineOps } from '../composables/useMachineOps.js'
import { useI18n } from 'vue-i18n'

const { t } = useI18n()
const route = useRoute()

const machine = computed(() => state.machines.find((m) => m.id === route.params.id) || null)
const snapshot = computed(() =>
  machine.value ? state.snapshots[machine.value.publicKey] || null : null,
)
const highlightedStack = computed(() => String(route.query.stack || ''))

watch(
  highlightedStack,
  async (stackId) => {
    if (!stackId) return
    await nextTick()
    document
      .querySelector(`[data-stack-row="${CSS.escape(stackId)}"]`)
      ?.scrollIntoView({ behavior: 'smooth', block: 'center' })
  },
  { immediate: true },
)

const cloudflaredOK = computed(() => !!snapshot.value?.cloudflared_ok)
const nodeLinks = computed(() => {
  const hosts = nodeNetworkHosts(snapshot.value)
  const links = []
  if (hosts.lan) {
    links.push({ key: 'lan', label: t('access.lanLink'), url: `http://${hosts.lan}:2468/` })
  }
  if (hosts.internet) {
    links.push({
      key: 'internet',
      label: t('access.internetLink'),
      url: `http://${hosts.internet}:2468/`,
    })
  }
  return links
})

const email = ref('')
const ttlHours = ref(3)
// Sharing mode: a quick tunnel hands out a random trycloudflare.com link that
// changes every time, a named tunnel keeps the hostname configured in
// Cloudflare for as long as the same token is used.
const shareMode = ref('quick')
const hostname = ref('')
const token = ref('')
const selectedPort = ref({})
const copiedUrl = ref('')
const openLogs = ref({})
let copyTimer = null

let suppressEmailSave = false

watch(
  () => machine.value?.id,
  async (id) => {
    if (!id) {
      email.value = ''
      return
    }
    state.selectedId = id
    const saved = await loadAccessEmail(id)
    if (machine.value?.id !== id) return
    suppressEmailSave = true
    email.value = saved
    await nextTick()
    suppressEmailSave = false
  },
  { immediate: true },
)

watch(email, (value) => {
  if (!suppressEmailSave && machine.value) void saveAccessEmail(machine.value.id, value)
})

const { busy, error, notice, resetTransient, act } = useMachineOps(() => machine.value, {
  autoRefresh: false,
})

watch(
  () => route.params.id,
  () => {
    resetTransient()
    copiedUrl.value = ''
    openLogs.value = {}
  },
)

onBeforeUnmount(() => clearTimeout(copyTimer))

const emailOK = computed(() => email.value.trim() === '' || isValidEmail(email.value))
const named = computed(() => shareMode.value === 'named')

// Accepts what people copy from the Cloudflare dashboard: a URL or a bare host.
function bareHost(value) {
  return String(value || '')
    .trim()
    .toLowerCase()
    .replace(/^https?:\/\//, '')
    .replace(/[/?#].*$/, '')
    .replace(/\.$/, '')
}
const hostRe = /^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+$/
const hostnameOK = computed(() => hostRe.test(bareHost(hostname.value)))

// The hostname to share: what is typed, or the one an existing named tunnel
// already uses, so "Share again" works without retyping anything.
function shareHost(row) {
  const typed = bareHost(hostname.value)
  if (typed) return typed
  return row?.proxy?.mode === 'named' ? bareHost(row.proxy.hostname) : ''
}

// A named tunnel that is already shared keeps its token on the node, so
// re-sharing does not ask for it again.
function tokenOK(row) {
  return token.value.trim().length > 0 || row?.proxy?.mode === 'named'
}

function canShare(row) {
  if (busy.value || !cloudflaredOK.value) return false
  if (!row?.ports.length) return false
  return named.value ? hostRe.test(shareHost(row)) && tokenOK(row) : emailOK.value
}

function remainingText(proxy, nowMs) {
  if (effectiveTunnelStatus(proxy, nowMs) === 'expired') return t('access.expired')
  const ms = remainingMs(proxy, nowMs)
  if (ms <= 0) return ''
  const totalMins = Math.round(ms / 60000)
  if (totalMins < 60) return t('access.minutesLeft', { count: totalMins }, totalMins)
  const hours = Math.floor(totalMins / 60)
  const mins = totalMins % 60
  return mins ? t('access.hoursMinutesLeft', { hours, mins }) : t('access.hoursLeft', { hours })
}

function shareTitle(row) {
  if (named.value) {
    if (!hostRe.test(shareHost(row))) return t('access.enterHostnameFirst')
    if (!tokenOK(row)) return t('access.pasteTokenFirst')
    return ''
  }
  return emailOK.value ? '' : t('access.emailInvalid')
}
const sharedCount = computed(
  () => (snapshot.value?.stacks || []).filter((s) => s.proxy).length,
)

const rows = computed(() =>
  (snapshot.value?.stacks || []).map((stack) => {
    const ports = shareablePorts(resolveStackPorts(snapshot.value, stack))
    const proxy = stack.proxy || null
    return {
      stack,
      ports,
      proxy,
      status: effectiveTunnelStatus(proxy, state.now),
      remaining: remainingText(proxy, state.now),
      retry: retryLabel(proxy, state.now),
      lines: proxy?.lines || [],
    }
  }),
)

function statusPill(row) {
  switch (row.status) {
    case 'active':
      return { label: t('access.statusShared'), ok: true }
    case 'starting':
      return { label: t('access.statusStarting'), ok: false }
    case 'expired':
      return { label: t('access.statusExpired'), ok: false }
    case 'error':
      return {
        label: row.retry ? t('access.statusRetrying') : t('access.statusError'),
        ok: false,
      }
    default:
      return { label: row.stack.status, ok: row.stack.status === 'running' }
  }
}

function chosenPort(row) {
  const key = selectedPort.value[row.stack.id]
  return row.ports.find((p) => portKey(p) === key) || row.ports[0] || null
}

async function share(row) {
  if (!machine.value || !canShare(row)) return
  const port = chosenPort(row)
  if (!port) return
  const args = {
    id: row.stack.id,
    service: port.service,
    port: port.containerPort,
    ttl_hours: clampTTL(ttlHours.value),
    mode: named.value ? 'named' : 'quick',
  }
  if (named.value) {
    args.hostname = shareHost(row)
    if (token.value.trim()) args.token = token.value.trim()
  } else if (email.value.trim()) {
    args.email = email.value.trim().toLowerCase()
  }
  const res = await act('proxy.set', args, { timeoutMs: 5 * 60 * 1000 })
  if (res) {
    notice.value = named.value
      ? t('access.shareNamedNotice', { name: row.stack.metadata.name, host: args.hostname })
      : t('access.shareQuickNotice', { name: row.stack.metadata.name })
  }
}

async function unshare(row) {
  const res = await act('proxy.remove', { id: row.stack.id })
  if (res) notice.value = t('access.unshareNotice', { name: row.stack.metadata.name })
}

function toggleLogs(row) {
  openLogs.value = { ...openLogs.value, [row.stack.id]: !openLogs.value[row.stack.id] }
}

function showLines(row) {
  if (!row.proxy || !row.lines.length) return false
  return row.status === 'starting' || row.status === 'error' || openLogs.value[row.stack.id]
}

async function copyUrl(url) {
  if (!(await copyText(url))) return
  copiedUrl.value = url
  clearTimeout(copyTimer)
  copyTimer = setTimeout(() => {
    if (copiedUrl.value === url) copiedUrl.value = ''
  }, 1500)
}
</script>

<template>
  <div v-if="machine" class="access-page">
    <div class="machine-view stack-view">
      <p class="muted tiny access-intro">
        {{ t('access.intro', { max: MAX_TTL_HOURS }) }}
      </p>

      <section v-if="nodeLinks.length" class="card access-node-links" :aria-label="t('access.nodeLinks')">
        <div class="access-node-links-head">
          <Network :size="14" />
          <div>
            <strong>{{ t('access.nodeLinks') }}</strong>
            <p class="muted tiny">{{ t('access.nodeLinksSub') }}</p>
          </div>
        </div>
        <div class="access-node-links-grid">
          <div v-for="link in nodeLinks" :key="link.key" class="access-node-link">
            <span class="access-ttl-label">{{ link.label }}</span>
            <a :href="link.url" target="_blank" rel="noopener noreferrer" class="mono">{{ link.url }}</a>
            <button
              type="button"
              class="icon-btn"
              :title="t('access.copyNodeLink')"
              :aria-label="t('access.copyNodeLink')"
              @click="copyUrl(link.url)"
            >
              <Check v-if="copiedUrl === link.url" :size="12" />
              <Copy v-else :size="12" />
            </button>
          </div>
        </div>
      </section>

      <p v-if="snapshot && !cloudflaredOK" class="banner error-banner">
        <TriangleAlert :size="13" />
        {{ t('access.cloudflaredUnavailable') }}
      </p>
      <p v-if="error" class="banner error-banner">{{ error }}</p>
      <p v-if="notice" class="banner notice-banner">{{ notice }}</p>

      <section class="card access-form" :aria-label="t('access.sharingSettings')">
        <div class="access-ttl-row">
          <span class="access-ttl-label">{{ t('access.tunnelLabel') }}</span>
          <div class="access-ttl" role="radiogroup" :aria-label="t('access.tunnelTypeAria')">
            <button
              type="button"
              role="radio"
              :aria-checked="shareMode === 'quick'"
              :class="shareMode === 'quick' ? 'primary small' : 'ghost small'"
              @click="shareMode = 'quick'"
            >
              {{ t('access.quickLink') }}
            </button>
            <button
              type="button"
              role="radio"
              :aria-checked="shareMode === 'named'"
              :class="shareMode === 'named' ? 'primary small' : 'ghost small'"
              @click="shareMode = 'named'"
            >
              {{ t('access.namedTunnel') }}
            </button>
          </div>
          <span class="muted tiny">
            {{ named ? t('access.namedHint') : t('access.quickHint') }}
          </span>
        </div>

        <template v-if="named">
          <label class="field">
            <span>{{ t('access.publicHostname') }}</span>
            <input
              v-model="hostname"
              type="text"
              autocomplete="off"
              spellcheck="false"
              placeholder="app.example.com"
              :aria-invalid="hostname !== '' && !hostnameOK"
            />
          </label>
          <label class="field">
            <span>{{ t('access.tunnelToken') }}</span>
            <input
              v-model="token"
              type="password"
              autocomplete="off"
              spellcheck="false"
              placeholder="eyJhIjoi…"
            />
          </label>
          <p class="muted tiny">
            {{ t('access.namedInstructions') }}
          </p>
          <p class="muted tiny" v-if="hostname !== '' && !hostnameOK">
            {{ t('access.hostnameInvalid') }}
          </p>
        </template>
        <label v-else class="field">
          <span>{{ t('access.emailForPin') }}</span>
          <input
            v-model="email"
            type="email"
            autocomplete="email"
            placeholder="you@example.com"
            :aria-invalid="email !== '' && !emailOK"
          />
        </label>
        <div class="access-ttl-row">
          <span class="access-ttl-label">{{ t('access.stopSharingAfter') }}</span>
          <div class="access-ttl" role="radiogroup" :aria-label="t('access.durationAria')">
            <button
              v-for="h in TTL_OPTIONS"
              :key="h"
              type="button"
              role="radio"
              :aria-checked="ttlHours === h"
              :class="ttlHours === h ? 'primary small' : 'ghost small'"
              @click="ttlHours = h"
            >
              {{ t('access.hoursShort', { h }) }}
            </button>
          </div>
          <span class="muted tiny">{{ t('access.maxDurationHint', { max: MAX_TTL_HOURS }) }}</span>
        </div>
        <p class="muted tiny" v-if="!named && email !== '' && !emailOK">
          {{ t('access.emailInvalid') }}
        </p>
        <p class="muted tiny" v-else-if="!named && email.trim() === ''">
          {{ t('access.emailOptionalHint') }}
        </p>
      </section>

      <div class="sec-head">
        <div class="sec-title">
          {{ t('access.appsOnNode') }} <span class="count">{{ rows.length }}</span>
        </div>
        <span class="muted tiny">{{ t('access.appsOnNodeHint') }}</span>
      </div>

      <p v-if="!snapshot" class="empty-inline">
        {{ t('access.waitingForNodeState') }}
      </p>
      <p v-else-if="!rows.length" class="empty-inline">
        {{ t('access.noStacks') }}
      </p>

      <div v-else class="port-list">
        <article
          v-for="row in rows"
          :key="row.stack.id"
          :data-stack-row="row.stack.id"
          class="port-row"
          :class="{ openable: row.status === 'active', 'is-focused': highlightedStack === row.stack.id }"
        >
          <div class="tile"><Globe :size="15" /></div>
          <div class="port-info">
            <div class="stack-title">
              <RouterLink
                class="stack-name-link"
                :to="stackPath(machine.id, row.stack.id)"
                :title="t('access.openStack', { name: row.stack.metadata.name })"
              >
                <strong>{{ row.stack.metadata.name }}</strong>
              </RouterLink>
              <span class="pill">{{ row.stack.status }}</span>
              <span :class="['pill', { ok: statusPill(row).ok }]">{{ statusPill(row).label }}</span>
              <span v-if="row.proxy" class="chip">
                {{ row.proxy.service }} :{{ row.proxy.container_port }}
              </span>
              <span v-if="row.proxy" class="chip">
                {{ row.proxy.mode === 'named' ? t('access.modeNamed') : t('access.modeQuick') }}
              </span>
            </div>

            <template v-if="row.proxy && row.status === 'active'">
              <a
                class="port-url"
                :href="row.proxy.public_url"
                target="_blank"
                rel="noopener noreferrer"
              >
                {{ row.proxy.public_url }}
              </a>
              <p class="muted tiny">
                <template v-if="row.proxy.mode === 'named'">
                  {{ t('access.activeNamed') }}
                </template>
                <template v-else>{{ t('access.activeQuick') }}</template>
                <template v-if="row.remaining"> · {{ t('access.stopsIn', { remaining: row.remaining }) }}</template>
              </p>
              <button
                v-if="row.lines.length"
                type="button"
                class="ghost small tunnel-logs-btn"
                @click="toggleLogs(row)"
              >
                <Terminal :size="12" />
                {{ openLogs[row.stack.id] ? t('access.hideTunnelLogs') : t('access.tunnelLogs') }}
              </button>
            </template>
            <template v-else-if="row.proxy && row.status === 'starting'">
              <p class="muted tiny">
                {{ row.proxy.mode === 'named' ? t('access.connectingNamed') : t('access.startingTunnel') }}
              </p>
            </template>
            <template v-else-if="row.proxy && row.status === 'expired'">
              <p class="muted tiny">
                {{ t('access.expiredMessage') }}
              </p>
            </template>
            <template v-else-if="row.proxy && row.status === 'error'">
              <p class="muted tiny">{{ row.proxy.error || t('access.tunnelFailed') }}</p>
              <p v-if="row.retry" class="muted tiny">
                {{ t('access.retryMessage', { retry: row.retry }) }}
              </p>
            </template>
            <p v-else class="muted tiny">
              <template v-if="row.ports.length">
                {{ t('access.notSharedDirect') }}
              </template>
              <template v-else>
                {{ t('access.noShareablePort') }}
              </template>
            </p>
            <pre v-if="showLines(row)" class="logs tunnel-log">{{ row.lines.join('\n') }}</pre>
          </div>

          <div class="port-actions access-row-actions">
            <template v-if="row.proxy">
              <a
                v-if="row.status === 'active'"
                class="primary small port-open"
                :href="row.proxy.public_url"
                target="_blank"
                rel="noopener noreferrer"
              >
                <ExternalLink :size="12" />
                {{ t('access.open') }}
              </a>
              <button
                v-if="row.status === 'active'"
                type="button"
                class="icon-btn"
                :title="t('access.copyPublicLink')"
                :aria-label="t('access.copyPublicLink')"
                @click="copyUrl(row.proxy.public_url)"
              >
                <Check v-if="copiedUrl === row.proxy.public_url" :size="12" />
                <Copy v-else :size="12" />
              </button>
              <button
                v-if="row.status === 'expired' || row.status === 'error'"
                type="button"
                class="primary small"
                :disabled="!canShare(row)"
                :title="shareTitle(row)"
                @click="share(row)"
              >
                {{ busy === 'proxy.set' ? t('access.sharingBusy') : t('access.shareAgain') }}
              </button>
              <button
                type="button"
                class="ghost small danger"
                :disabled="!!busy"
                @click="unshare(row)"
              >
                {{ busy === 'proxy.remove' ? t('access.stopping') : t('access.stopSharing') }}
              </button>
            </template>
            <template v-else>
              <select
                v-if="row.ports.length > 1"
                class="access-select"
                :value="portKey(chosenPort(row))"
                :aria-label="t('access.webPortToShare')"
                @change="selectedPort[row.stack.id] = $event.target.value"
              >
                <option v-for="p in row.ports" :key="portKey(p)" :value="portKey(p)">
                  {{ p.label }} · :{{ p.containerPort }}
                </option>
              </select>
              <button
                v-if="row.ports.length"
                type="button"
                class="primary small"
                :disabled="!canShare(row)"
                :title="shareTitle(row)"
                @click="share(row)"
              >
                {{ busy === 'proxy.set' ? t('access.sharingBusy') : t('access.shareViaTunnel') }}
              </button>
            </template>
          </div>
        </article>
      </div>

      <p class="muted tiny access-footnote">
        {{ t('access.footnote') }}
      </p>
    </div>
  </div>

  <p v-else class="empty-inline">{{ t('access.waitingForNode') }}</p>
</template>
