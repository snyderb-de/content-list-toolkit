export function scanFilename(sourceDir: string, foldersOnly: boolean): string {
  const parts = sourceDir.replace(/\\/g, '/').split('/').filter(Boolean)
  const kind = foldersOnly ? 'folder-list' : 'content-list'
  // A Windows drive designator is valid in the source path only.
  const name = (parts.pop() || kind).replace(/^([A-Za-z]):$/, '$1')
  const now = new Date()
  const pad = (n: number) => String(n).padStart(2, '0')
  const stamp = `${now.getFullYear()}-${pad(now.getMonth() + 1)}-${pad(now.getDate())}T${pad(now.getHours())}-${pad(now.getMinutes())}-${pad(now.getSeconds())}`
  return `${name}-${kind}-${stamp}.csv`
}
