// Command palette entries and filtering. Pure so node --test can cover them.

export function buildCommands({ machines = [], theme = 'light' } = {}) {
  const commands = [
    {
      id: 'go-nodes',
      label: 'Nodes',
      hint: 'Every yantr node',
      group: 'Go to',
      icon: 'nodes',
      to: '/nodes',
    },
    {
      id: 'go-settings',
      label: 'Settings',
      hint: 'Relay, appearance and keys',
      group: 'Go to',
      icon: 'settings',
      to: '/settings',
    },
    {
      id: 'theme',
      label: theme === 'dark' ? 'Switch to light theme' : 'Switch to dark theme',
      hint: 'Appearance',
      group: 'Actions',
      icon: 'theme',
      action: 'theme',
    },
  ]

  for (const machine of machines) {
    const base = `/nodes/${machine.id}`
    const name = machine.name || 'Node'
    commands.push(
      { id: `node-${machine.id}`, label: name, hint: 'Node overview', group: 'Nodes', icon: 'nodes', to: base },
      {
        id: `node-${machine.id}-containers`,
        label: `${name} · Containers`,
        hint: 'Containers, logs and stats',
        group: 'Nodes',
        icon: 'containers',
        to: `${base}/containers`,
      },
      {
        id: `node-${machine.id}-storage`,
        label: `${name} · Storage`,
        hint: 'Images, volumes and backups',
        group: 'Nodes',
        icon: 'storage',
        to: `${base}/storage`,
      },
      {
        id: `node-${machine.id}-sharing`,
        label: `${name} · Sharing`,
        hint: 'Internet access and tunnels',
        group: 'Nodes',
        icon: 'sharing',
        to: `${base}/sharing`,
      },
      {
        id: `node-${machine.id}-deploy`,
        label: `${name} · Deploy stack`,
        hint: 'Compose, template or paste',
        group: 'Nodes',
        icon: 'deploy',
        to: `${base}/deploy`,
      },
    )
  }

  return commands
}

// Case-insensitive match on label, hint or group; label prefix matches rank
// first so "con" prefers "Containers" over a hint that merely mentions it.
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
