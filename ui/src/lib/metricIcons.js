import {
  ArrowDownUp,
  Container,
  Cpu,
  Gauge,
  HardDrive,
  MemoryStick,
  Microchip,
  Network,
  Server,
  Thermometer,
} from '@lucide/vue'

// Icon components keyed by the `icon` name declared in metricDomains.js.
export const METRIC_ICONS = {
  cpu: Cpu,
  memory: MemoryStick,
  network: Network,
  disk: HardDrive,
  thermal: Thermometer,
  pressure: Gauge,
  gpu: Microchip,
  swap: ArrowDownUp,
  podman: Container,
  host: Server,
}
