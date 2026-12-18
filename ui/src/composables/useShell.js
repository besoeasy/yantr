import { reactive } from 'vue'

export const shell = reactive({
  showBackup: false,
})

export function openBackupModal() {
  shell.showBackup = true
}

export function closeBackupModal() {
  shell.showBackup = false
}
