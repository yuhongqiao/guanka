import { ApiError } from '@/api/client'

/** Download the repository zip. The token placeholder stays ${GUANKA_TOKEN}. */
export async function downloadRepoTemplate(project: string) {
  const response = await fetch(`/api/projects/${encodeURIComponent(project)}/repo-template`, {
    credentials: 'same-origin',
  })
  if (!response.ok) {
    const body = (await response.json().catch(() => null)) as {
      error?: { code?: string; message?: string }
    } | null
    throw new ApiError(
      response.status,
      body?.error?.code || 'INTERNAL',
      body?.error?.message || 'download failed',
    )
  }
  const blob = await response.blob()
  const url = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.download = `${project}-template.zip`
  document.body.appendChild(link)
  link.click()
  link.remove()
  URL.revokeObjectURL(url)
}
