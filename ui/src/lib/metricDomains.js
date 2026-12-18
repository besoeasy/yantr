// Host metric domains. Each one is a widget on the node dashboard and a
// dedicated page under /nodes/:id/metrics/<id>. Metadata only, so the router
// can build routes without importing the page or its cards.
export const METRIC_DOMAINS = [
  { id: 'cpu', title: 'CPU', icon: 'cpu' },
  { id: 'memory', title: 'Memory', icon: 'memory' },
  { id: 'network', title: 'Network', icon: 'network' },
  { id: 'disk', title: 'Disk', icon: 'disk' },
  { id: 'thermal', title: 'Thermal', icon: 'thermal' },
  { id: 'pressure', title: 'Pressure', icon: 'pressure' },
  { id: 'gpu', title: 'GPU', icon: 'gpu' },
  { id: 'swap', title: 'Swap', icon: 'swap' },
  { id: 'podman', title: 'Podman', icon: 'podman' },
  { id: 'host', title: 'Host', icon: 'host' },
]

export const METRIC_DOMAIN_IDS = METRIC_DOMAINS.map((domain) => domain.id)

export function metricDomain(id) {
  return METRIC_DOMAINS.find((domain) => domain.id === id) || null
}
