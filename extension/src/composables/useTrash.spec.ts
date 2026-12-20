import { describe, expect, it, vi, beforeEach } from 'vitest'

const api = vi.hoisted(() => ({
  listTrash: vi.fn(),
  restoreNote: vi.fn(),
  purgeNote: vi.fn(),
  emptyTrash: vi.fn(),
}))

vi.mock('./api', () => ({
  useNotesApi: () => api,
}))

import { useTrash } from './useTrash'
import { state } from '../stores/notes'
import type { Note } from '../stores/notes'

function note(id: number, deletedAt = 1000): Note {
  return { id, etag: 'e', title: 't', content: 'c', category: '', favorite: false, modified: 1, deletedAt }
}

describe('useTrash', () => {
  beforeEach(() => {
    api.listTrash.mockReset()
    api.restoreNote.mockReset()
    api.purgeNote.mockReset()
    api.emptyTrash.mockReset()
    api.listTrash.mockResolvedValue([])
    api.restoreNote.mockResolvedValue({})
    api.purgeNote.mockResolvedValue({})
    api.emptyTrash.mockResolvedValue({})
    state.trash = []
    state.view = 'notes'
  })

  it('does not empty the trash without a prior confirmation', async () => {
    state.trash = [note(1)]
    const trash = useTrash()
    await trash.emptyTrash()
    expect(api.emptyTrash).not.toHaveBeenCalled()
    expect(state.trash).toHaveLength(1)
  })

  it('empties the trash after confirmation', async () => {
    state.trash = [note(1)]
    const trash = useTrash()
    trash.requestEmpty()
    await trash.emptyTrash()
    expect(api.emptyTrash).toHaveBeenCalledTimes(1)
    expect(state.trash).toHaveLength(0)
  })

  it('does not purge without selecting a note to purge', async () => {
    const trash = useTrash()
    await trash.purge()
    expect(api.purgeNote).not.toHaveBeenCalled()
  })

  it('purges the confirmed note', async () => {
    state.trash = [note(1), note(2)]
    const trash = useTrash()
    trash.requestPurge(note(2))
    await trash.purge()
    expect(api.purgeNote).toHaveBeenCalledWith(2)
    expect(state.trash.map((n) => n.id)).toEqual([1])
  })

  it('removes the restored note from the trash without a manual reload', async () => {
    state.trash = [note(1), note(2)]
    const trash = useTrash()
    await trash.restore(note(1))
    expect(api.restoreNote).toHaveBeenCalledWith(1)
    expect(state.trash.map((n) => n.id)).toEqual([2])
  })

  it('loads the trash list into the store', async () => {
    api.listTrash.mockResolvedValue([note(7, 2000)])
    const trash = useTrash()
    await trash.load()
    expect(state.trash.map((n) => n.id)).toEqual([7])
  })
})
