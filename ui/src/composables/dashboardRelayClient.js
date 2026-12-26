import { createRelayClient } from '../lib/relayClient.js'
import { appendLatencySample, averageLatency } from '../lib/latency.js'
import { logEvent } from '../lib/diag.js'
import { state } from './dashboardStore.js'

let relayClientInstance = null
let latencySamples = []
const latencySamplesByRelay = new Map()

export function resetRelayClient() {
  relayClientInstance?.reset()
}

export function getRelayClient() {
  if (!relayClientInstance) {
    relayClientInstance = createRelayClient({
      getRelays: () => state.relay,
      getDiscoveryRelays: () => state.discoveryRelays,
      getKey: () => state.identity?.publicHex || '',
      onLatency: (ms, relay) => recordRelayLatency(ms, relay),
      onActiveChange: (relay) => logEvent('relay.active', { relay }),
    })
  }
  return relayClientInstance
}

export function recordRelayLatency(ms, relay) {
  latencySamples = appendLatencySample(latencySamples, ms)
  state.relayLatencyMs = averageLatency(latencySamples)
  if (!relay) return
  const next = appendLatencySample(latencySamplesByRelay.get(relay) || [], ms)
  latencySamplesByRelay.set(relay, next)
  state.relayLatencies[relay] = averageLatency(next)
}

export function resetRelayLatency() {
  latencySamples = []
  latencySamplesByRelay.clear()
  state.relayLatencyMs = null
  state.relayLatencies = {}
}

