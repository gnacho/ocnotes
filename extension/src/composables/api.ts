import { useClientService } from '@opencloud-eu/web-pkg'
import type { Note } from '../stores/notes'

const BASE = '/index.php/apps/notes/api/v1'
const BASE14 = '/index.php/apps/notes/api/v1.4'

export interface Settings {
  notesPath: string
  fileSuffix: string
  editorFont?: string
  editorFontSize?: string
}

// axios does not fail on a body it cannot parse: its default transform runs
// JSON.parse inside a try/catch and hands back the raw text when that throws.
// So a request that is not proxied to the service - the web UI answers 200 with
// its own index.html - used to arrive here as a *string*, every caller that read
// a property off it got undefined, and nothing named the route or the proxy.
function contentTypeOf(headers: unknown): string {
  if (!headers) return ''
  const h = headers as { get?: (name: string) => unknown; [key: string]: unknown }
  if (typeof h.get === 'function') return String(h.get('content-type') ?? '')
  return String(h['content-type'] ?? h['Content-Type'] ?? '')
}

export function assertJson(path: string, data: unknown, headers: unknown): void {
  // An empty body carries nothing to misread, so it is left alone: a restore
  // answers without one.
  const empty = data === null || data === undefined || (typeof data === 'string' && data.trim() === '')
  if (empty) return
  if (contentTypeOf(headers).includes('json')) return
  throw new Error(
    `${path} answered ${contentTypeOf(headers) || 'an untyped response'} instead of JSON: ` +
      'the API route is not proxied to the service. The proxy block is missing (see deploy/README.md).',
  )
}

export function useNotesApi() {
  const client = useClientService()

  async function get<T>(path: string, params: Record<string, string> = {}): Promise<T> {
    const usp = new URLSearchParams(params)
    const qs = usp.toString()
    const url = `${BASE}${path}${qs ? `?${qs}` : ''}`
    const { data, headers } = await client.httpAuthenticated.get(url)
    assertJson(url, data, headers)
    return data as T
  }

  async function post<T>(path: string, body?: unknown): Promise<T> {
    const { data, headers } = await client.httpAuthenticated.post(`${BASE}${path}`, body ?? {})
    assertJson(`${BASE}${path}`, data, headers)
    return data as T
  }

  async function put<T>(path: string, body?: unknown): Promise<T> {
    const { data, headers } = await client.httpAuthenticated.put(`${BASE}${path}`, body ?? {})
    assertJson(`${BASE}${path}`, data, headers)
    return data as T
  }

  return {
    listNotes: (category?: string, exclude?: string[], pruneBefore?: number) => {
      const params: Record<string, string> = {}
      if (category) params.category = category
      if (exclude?.length) params.exclude = exclude.join(',')
      if (pruneBefore) params.pruneBefore = String(pruneBefore)
      return get<Note[]>('/notes', params)
    },
    getNote: (id: number) => get<Note>(`/notes/${id}`),
    createNote: (title: string, content: string, category: string) =>
      post<Note>('/notes', { title, content, category }),
    updateNote: (id: number, payload: Partial<Note>, etag: string) =>
      client.httpAuthenticated.put(`${BASE}/notes/${id}`, payload, {
        headers: { 'If-Match': `"${etag}"` },
      }),
    deleteNote: (id: number) => client.httpAuthenticated.delete(`${BASE}/notes/${id}`),
    listTrash: () => get<Note[]>('/notes/trash'),
    restoreNote: (id: number) => post<void>(`/notes/${id}/restore`),
    purgeNote: (id: number) => client.httpAuthenticated.delete(`${BASE}/notes/trash/${id}`),
    emptyTrash: () => client.httpAuthenticated.delete(`${BASE}/notes/trash`),
    getSettings: () => get<Settings>('/settings'),
    updateSettings: (updates: Partial<Settings>) => put<Settings>('/settings', updates),
    signImages: async (urls: string[]): Promise<Record<string, string>> => {
      if (!urls.length) return {}
      const { data } = await client.httpAuthenticated.post(`${BASE}/img/sign`, { urls })
      return (data as { signed?: Record<string, string> }).signed ?? {}
    },
    uploadAttachment: async (noteId: number, file: File): Promise<string> => {
      const form = new FormData()
      form.append('file', file)
      const { data } = await client.httpAuthenticated.post<{ filename: string }>(
        `${BASE14}/attachment/${noteId}`,
        form,
      )
      return data.filename
    },
    getAttachmentBlob: async (noteId: number, path: string): Promise<Blob> => {
      const { data } = await client.httpAuthenticated.get<Blob>(`${BASE14}/attachment/${noteId}`, {
        params: { path },
        responseType: 'blob',
      })
      return data
    },
  }
}
