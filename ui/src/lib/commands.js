// Command palette entries and filtering. Pure so node --test can cover them.
import { METRIC_DOMAINS } from './metricDomains.js'

export function buildCommands({ machines = [], theme = 'light', t } = {}) {
  const tr = (key, fallback, args) => (typeof t === 'function' ? t(key, args) : fallback)
  const goTo = tr('palette.groups.goTo', 'Go to')
  const actions = tr('palette.groups.actions', 'Actions')
  const nodesGroup = tr('palette.groups.nodes', 'Nodes')

  const commands = [
    {
      id: 'go-nodes',
      label: tr('app.nodes', 'Nodes'),
      hint: tr('palette.hints.everyNode', 'Every yantr node'),
      group: goTo,
      icon: 'nodes',
      to: '/nodes',
    },
    {
      id: 'go-add-node',
      label: tr('app.installNode', 'Install a node'),
      hint: tr('app.installNodeSub', 'Run this on a machine with Podman.'),
      group: goTo,
      icon: 'plus',
      to: '/nodes/add',
    },
    {
      id: 'go-settings',
      label: tr('app.settings', 'Settings'),
      hint: tr('palette.hints.settings', 'Relay, appearance and keys'),
      group: goTo,
      icon: 'settings',
      to: '/settings',
    },
    {
      id: 'theme',
      label:
        theme === 'dark'
          ? tr('app.switchToLight', 'Switch to light theme')
          : tr('app.switchToDark', 'Switch to dark theme'),
      hint: tr('settings.appearance', 'Appearance'),
      group: actions,
      icon: 'theme',
      action: 'theme',
    },
  ]

  for (const machine of machines) {
    const base = `/nodes/${machine.id}`
    const name = machine.name || 'Node'
    const stacksLabel = tr('overview.stacks', 'Stacks')
    const containersLabel = tr('nodePage.tabContainers', 'Containers')
    const storageLabel = tr('nodePage.tabStorage', 'Storage')
    const sharingLabel = tr('nodePage.tabSharing', 'Sharing')
    const deployLabel = tr('nodePage.deployStack', 'Deploy stack')
    commands.push(
      {
        id: `node-${machine.id}`,
        label: name,
        hint: tr('nodePage.tabOverview', 'Overview'),
        group: nodesGroup,
        icon: 'nodes',
        to: base,
      },
      {
        id: `node-${machine.id}-stacks`,
        label: `${name} · ${stacksLabel}`,
        hint: tr('overview.stacksHint', 'Compose stacks and ports'),
        group: nodesGroup,
        icon: 'stacks',
        to: `${base}/stacks`,
      },
      {
        id: `node-${machine.id}-containers`,
        label: `${name} · ${containersLabel}`,
        hint: tr('nodePage.tabContainers', 'Containers'),
        group: nodesGroup,
        icon: 'containers',
        to: `${base}/containers`,
      },
      {
        id: `node-${machine.id}-storage`,
        label: `${name} · ${storageLabel}`,
        hint: tr('palette.hints.storage', 'Images, volumes and backups'),
        group: nodesGroup,
        icon: 'storage',
        to: `${base}/storage`,
      },
      {
        id: `node-${machine.id}-sharing`,
        label: `${name} · ${sharingLabel}`,
        hint: tr('palette.hints.sharing', 'Internet access and tunnels'),
        group: nodesGroup,
        icon: 'sharing',
        to: `${base}/sharing`,
      },
      {
        id: `node-${machine.id}-deploy`,
        label: `${name} · ${deployLabel}`,
        hint: tr('palette.hints.deploy', 'Compose, template or paste'),
        group: nodesGroup,
        icon: 'deploy',
        to: `${base}/deploy`,
      },
    )

    for (const domain of METRIC_DOMAINS) {
      commands.push({
        id: `node-${machine.id}-metric-${domain.id}`,
        label: `${name} · ${tr(`metrics.${domain.id}.title`, domain.title)}`,
        hint: tr(`metrics.${domain.id}.hint`, domain.title),
        group: nodesGroup,
        icon: 'nodes',
        to: `${base}/metrics/${domain.id}`,
      })
    }
  }

  return commands
}

// Case-insensitive match on label, hint or group; label prefix matches rank
// first so a machine name prefers its node page over a hint that mentions it.
export function filterCommands(commands, query) {
  const needle = String(query ?? '').trim().toLowerCase()
  if (!needle) return commands
  const scored = []
  for (const command of commands) {
    const label = command.label.toLowerCase()
    const hint = (command.hint || '').toLowerCase()
    const group = (command.group || '').toLowerCase()
    let score = -1
    if (label.startsWith(needle)) score = 0
    else if (label.includes(needle)) score = 1
    else if (hint.includes(needle)) score = 2
    else if (group.includes(needle)) score = 3
    if (score >= 0) scored.push({ command, score })
  }
  scored.sort((a, b) => a.score - b.score)
  return scored.map((entry) => entry.command)
}
