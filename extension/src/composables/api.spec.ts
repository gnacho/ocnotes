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

import { useNotesApi } from './api'

const BASE = '/index.php/apps/notes/api/v1'

describe('notes api - trash endpoints', () => {
  beforeEach(() => {
    client.get.mockResolvedValue({ data: [] })
    client.post.mockResolvedValue({ data: {} })
    client.put.mockResolvedValue({ data: {} })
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
