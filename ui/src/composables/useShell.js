import { reactive } from 'vue'

export const shell = reactive({
  showAdd: false,
  showBackup: false,
})

export function openAddModal() {
  shell.showAdd = true
}

export function closeAddModal() {
  shell.showAdd = false
}

export function openBackupModal() {
  shell.showBackup = true
}

export function closeBackupModal() {
  shell.showBackup = false
}
