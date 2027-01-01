import type { Note } from '../stores/notes'
import type { DirtyBaseline } from './dirty'

export function responseStatus(error: unknown): number | undefined {
  const response = (error as { response?: { status?: number } } | null)?.response
  return typeof response?.status === 'number' ? response.status : undefined
}

export function responseData<T>(error: unknown): T | null {
  const response = (error as { response?: { data?: unknown } } | null)?.response
  let data = response?.data
  if (typeof data === 'string') {
    try {
      data = JSON.parse(data)
    } catch {
      return null
    }
  }
  return data && typeof data === 'object' ? (data as T) : null
}

export interface NoteWriter {
  updateNote: (id: number, payload: Partial<Note>, etag: string) => Promise<unknown>
  createNote: (title: string, content: string, category: string) => Promise<Note>
}

export interface SaveResult {
  saved?: Note
  // Set on a conflict: the note as it is on the server, and the new note that
  // holds the local text.
  current?: Note
  copy?: Note
}

// Saves the local text without ever replacing a version that was not loaded
// here. `note` is the note as it was last read from the server.
export async function saveNote(
  api: NoteWriter,
  note: Note,
  payload: Partial<Note>,
  local: DirtyBaseline,
  copyTitle: string,
): Promise<SaveResult> {
  const { id, title, content, category } = note
  let etag = note.etag
  for (let attempt = 0; ; attempt++) {
    try {
      const resp = await api.updateNote(id, payload, etag)
      return { saved: (resp as { data?: Note }).data }
    } catch (e) {
      const current = responseStatus(e) === 412 ? responseData<Note>(e) : null
      if (!current?.etag || typeof current.content !== 'string' || attempt === 2) throw e
      if (current.title === local.title && current.content === local.content) {
        return { saved: current }
      }
      if (current.title !== title || current.content !== content) {
        return { current, copy: await api.createNote(copyTitle, local.content, category) }
      }
      // Only the category or the favourite changed: nothing to lose.
      etag = current.etag
    }
  }
}
