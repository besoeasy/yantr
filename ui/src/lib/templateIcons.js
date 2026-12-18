import {
  ChartLine,
  FileText,
  Folder,
  Gauge,
  Globe,
  HeartPulse,
  KeyRound,
  Logs,
  Magnet,
  NotebookPen,
  RefreshCw,
  Rss,
  Shield,
  Terminal,
  Wrench,
} from '@lucide/vue'

const ICONS = {
  terminal: Terminal,
  globe: Globe,
  shield: Shield,
  'heart-pulse': HeartPulse,
  wrench: Wrench,
  logs: Logs,
  folder: Folder,
  refresh: RefreshCw,
  chart: ChartLine,
  key: KeyRound,
  rss: Rss,
  magnet: Magnet,
  gauge: Gauge,
  notebook: NotebookPen,
  'file-text': FileText,
}

export function templateIcon(name) {
  return ICONS[name] || Terminal
}
