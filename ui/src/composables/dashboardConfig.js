import { normalizeHex } from '../lib/rabta.js'
import { jitterDelay, normalizeRelayList } from '../lib/relaySync.js'
import {
  COLLECTION_CONFIG,
  PROTOCOL_VERSION,
  RELAY_CONFIG_BASE_MS,
  RELAY_CONFIG_TTL_SECONDS,
  state,
} from './dashboardStore.js'
import { signAdminEvent } from './dashboardProtocol.js'
import { getRelayClient } from './dashboardRelayClient.js'

let beaconTimer = null
let beaconKey = ''
let publishing = false

export function relayConfigEvent() {
  if (!state.identity) return null
  const relays = normalizeRelayList(state.relay)
  if (!relays.length) return null
  const admin = normalizeHex(state.identity.publicHex)
  const rev = Math.trunc(Number(state.relayRev))
  if (!Number.isSafeInteger(rev) || rev < 0) return null
  return signAdminEvent(
    COLLECTION_CONFIG,
    [PROTOCOL_VERSION, `admin:${admin}`],
    RELAY_CONFIG_TTL_SECONDS,
    { kind: 'relay_config', relay_rev: rev, relays },
  )
}

export async function publishRelayConfigNow() {
  if (publishing) return
  const ev = relayConfigEvent()
  if (!ev) return
  publishing = true
  try {
    await getRelayClient().publishEvent(ev)
  } catch {
    // The relay outbox keeps the beacon queued for retry.
  } finally {
    publishing = false
  }
}

export function stopRelayConfigBeacon() {
  if (beaconTimer) clearTimeout(beaconTimer)
  beaconTimer = null
  beaconKey = ''
}

export function startRelayConfigBeacon(options = {}) {
  stopRelayConfigBeacon()
  if (!state.identity) return
  const isLeader = options.isLeader || (() => true)
  if (!isLeader()) return
  const key = `${state.identity.publicHex}|${state.relay}|${state.relayRev}`
  beaconKey = key
  void publishRelayConfigNow()
  const schedule = () => {
    const delay = jitterDelay(RELAY_CONFIG_BASE_MS, 0.5)
    beaconTimer = setTimeout(async () => {
      if (beaconKey !== key) return
      if (!isLeader()) return
      await publishRelayConfigNow()
      if (beaconKey === key) schedule()
    }, delay)
  }
  schedule()
}
