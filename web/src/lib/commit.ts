/** The release list shows the first 7 characters. Copy and export keep the whole value. */
export function shortCommit(value: string) {
  return value.length <= 7 ? value : value.slice(0, 7)
}
