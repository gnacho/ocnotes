import { existsSync } from 'node:fs'
import { resolve } from 'node:path'

import { describe, expect, it, vi, beforeEach } from 'vitest'

const client = vi.hoisted(() => ({
  get: vi.fn(),
  post: vi.fn(),
  put: vi.fn(),
  delete: vi.fn(),
}))

vi.mock('@opencloud-eu/web-pkg', () => ({
  useClientService: () => ({ httpAuthenticated: client }),
}))

import { assertJson, useNotesApi } from './api'

const BASE = '/index.php/apps/notes/api/v1'

// The stub used to carry no headers at all, which is exactly why a response
// that was not JSON could sail through unnoticed.
const JSON_HEADERS = { 'content-type': 'application/json; charset=utf-8' }

describe('notes api - trash endpoints', () => {
  beforeEach(() => {
    client.get.mockResolvedValue({ data: [], headers: JSON_HEADERS })
    client.post.mockResolvedValue({ data: {}, headers: JSON_HEADERS })
    client.put.mockResolvedValue({ data: {}, headers: JSON_HEADERS })
    client.delete.mockResolvedValue({})
  })

  it('restoreNote posts to the restore endpoint with the note id', async () => {
    const api = useNotesApi()
    await api.restoreNote(42)
    expect(client.post).toHaveBeenCalledWith(`${BASE}/notes/42/restore`, {})
  })

  it('purgeNote deletes the single-trash endpoint with the note id', async () => {
    const api = useNotesApi()
    await api.purgeNote(42)
    expect(client.delete).toHaveBeenCalledWith(`${BASE}/notes/trash/42`)
  })

  it('emptyTrash deletes the trash collection endpoint', async () => {
    const api = useNotesApi()
    await api.emptyTrash()
    expect(client.delete).toHaveBeenCalledWith(`${BASE}/notes/trash`)
  })

  it('listTrash gets the trash collection endpoint', async () => {
    const api = useNotesApi()
    await api.listTrash()
    expect(client.get).toHaveBeenCalledWith(`${BASE}/notes/trash`)
  })
})

describe('a request that is not proxied is reported, not swallowed', () => {
  // The web UI answers 200 with its own index.html when the API route has no
  // location block. axios hands that back as a string rather than failing.
  const HTML = '<!DOCTYPE html><html><body>OpenCloud</body></html>'
  const HTML_HEADERS = { 'content-type': 'text/html; charset=utf-8' }

  beforeEach(() => {
    client.get.mockResolvedValue({ data: [], headers: JSON_HEADERS })
    client.post.mockResolvedValue({ data: {}, headers: JSON_HEADERS })
    client.put.mockResolvedValue({ data: {}, headers: JSON_HEADERS })
  })

  it('names the route and the proxy when a read is misrouted', async () => {
    client.get.mockResolvedValue({ data: HTML, headers: HTML_HEADERS })
    const api = useNotesApi()

    await expect(api.listNotes()).rejects.toThrow(/not proxied/)
    await expect(api.listNotes()).rejects.toThrow(`${BASE}/notes`)
    await expect(api.listNotes()).rejects.toThrow(/text\/html/)
  })

  it('does not let a misrouted write look like a success', async () => {
    client.post.mockResolvedValue({ data: HTML, headers: HTML_HEADERS })
    client.put.mockResolvedValue({ data: HTML, headers: HTML_HEADERS })
    const api = useNotesApi()

    await expect(api.createNote('t', 'c', '')).rejects.toThrow(/not proxied/)
    await expect(api.updateSettings({ notesPath: 'Notes' })).rejects.toThrow(/not proxied/)
  })

  it('accepts an empty body', () => {
    // A restore answers without one, and there is nothing to misread.
    expect(() => assertJson('/x', '', undefined)).not.toThrow()
    expect(() => assertJson('/x', null, undefined)).not.toThrow()
    expect(() => assertJson('/x', undefined, undefined)).not.toThrow()
    expect(() => assertJson('/x', '   ', {})).not.toThrow()
  })

  it('accepts JSON however the headers are shaped', () => {
    // A plain object in the tests, an AxiosHeaders instance at runtime.
    expect(() => assertJson('/x', { ok: true }, JSON_HEADERS)).not.toThrow()
    expect(() => assertJson('/x', { ok: true }, { 'Content-Type': 'application/json' })).not.toThrow()
    expect(() =>
      assertJson('/x', { ok: true }, { get: (n: string) => (n === 'content-type' ? 'application/json' : null) }),
    ).not.toThrow()
  })

  it('leaves the attachment download alone', async () => {
    // It bypasses the JSON helpers on purpose, with responseType blob.
    const blob = new Blob(['x'])
    client.get.mockResolvedValue({ data: blob, headers: { 'content-type': 'image/png' } })
    const api = useNotesApi()

    await expect(api.getAttachmentBlob(1, 'a.png')).resolves.toBe(blob)
  })
})

describe('the misrouting message points somewhere real', () => {
  // The first version of this message named deploy/README.md, copied over from
  // a sibling repo where that file exists. It does not exist here, so the one
  // message whose job is to say where to look said it wrong (gnacho/ocnotes#83).
  it('names a file that is actually in the repository', () => {
    let message = ''
    try {
      assertJson('/x', '<html></html>', { 'content-type': 'text/html' })
    } catch (e) {
      message = (e as Error).message
    }

    const named = message.match(/see ([^)]+)\)/)?.[1]
    expect(named).toBeTruthy()
    expect(existsSync(resolve(__dirname, '../../..', named as string))).toBe(true)
  })
})
