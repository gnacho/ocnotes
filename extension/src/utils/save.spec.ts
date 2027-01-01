import { describe, expect, it, vi } from 'vitest'
import { responseData, responseStatus, saveNote } from './save'
import type { Note } from '../stores/notes'

describe('save error helpers', () => {
  it('reads the status of an axios error', () => {
    expect(responseStatus({ response: { status: 412 } })).toBe(412)
    expect(responseStatus(new Error('boom'))).toBeUndefined()
    expect(responseStatus(null)).toBeUndefined()
  })

  it('reads the note returned with a 412 response', () => {
    const note = { id: 7, etag: 'abc', title: 'Current title', content: 'Current body' }
    expect(responseData({ response: { data: note } })).toEqual(note)
    expect(responseData({ response: { data: JSON.stringify(note) } })).toEqual(note)
  })

  it('does not mistake a broken body for a note', () => {
    expect(responseData({ response: { data: '<html></html>' } })).toBeNull()
    expect(responseData({ response: { data: 'null' } })).toBeNull()
    expect(responseData({})).toBeNull()
  })
})

describe('saveNote', () => {
  const base: Note = {
    id: 7, etag: 'e1', title: 'Shopping', content: 'milk', category: 'home', favorite: false, modified: 1,
  }
  const local = { title: 'Shopping', content: 'milk, bread' }

  // A server with one note that checks If-Match, as the real one does.
  function server(stored: Note) {
    const created: Note[] = []
    return {
      stored,
      created,
      updateNote: vi.fn(async (_id: number, payload: Partial<Note>, etag: string) => {
        if (etag !== stored.etag) throw { response: { status: 412, data: { ...stored } } }
        Object.assign(stored, payload, { etag: `${stored.etag}+` })
        return { data: { ...stored } }
      }),
      createNote: vi.fn(async (title: string, content: string, category: string) => {
        const n = { ...base, id: 8, etag: 'c1', title, content, category }
        created.push(n)
        return n
      }),
    }
  }
  const save = (api: ReturnType<typeof server>) =>
    saveNote(api, base, { content: local.content }, local, 'Shopping (conflicted copy)')

  it('keeps both versions when the note was edited elsewhere', async () => {
    const api = server({ ...base, etag: 'e2', content: 'milk, eggs' })
    const result = await save(api)
    expect(api.stored.content).toBe('milk, eggs')
    expect(api.created).toMatchObject([
      { title: 'Shopping (conflicted copy)', content: 'milk, bread', category: 'home' },
    ])
    expect(result.current?.content).toBe('milk, eggs')
    expect(result.copy?.id).toBe(8)
  })

  it('saves when only the favourite changed elsewhere', async () => {
    const api = server({ ...base, etag: 'e2', favorite: true })
    const result = await save(api)
    expect(api.stored).toMatchObject({ content: 'milk, bread', favorite: true })
    expect(result.saved?.etag).toBe('e2+')
    expect(api.created).toEqual([])
  })

  it('makes no copy when the server already has the same text', async () => {
    const api = server({ ...base, etag: 'e2', content: local.content })
    expect((await save(api)).saved?.etag).toBe('e2')
    expect(api.created).toEqual([])
  })

  it('fails without writing when the copy cannot be created', async () => {
    const api = server({ ...base, etag: 'e2', content: 'milk, eggs' })
    api.createNote.mockRejectedValueOnce(new Error('offline'))
    await expect(save(api)).rejects.toThrow('offline')
    expect(api.stored.content).toBe('milk, eggs')
  })
})
