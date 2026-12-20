import { describe, expect, it, beforeEach } from 'vitest'
import { state, setView, setCurrentCategory, removeFromTrash, clearTrash } from './notes'
import type { Note } from './notes'

function note(id: number): Note {
  return { id, etag: 'e', title: 't', content: 'c', category: '', favorite: false, modified: 1 }
}

describe('notes store - trash and view', () => {
  beforeEach(() => {
    state.trash = []
    state.view = 'notes'
    state.currentCategory = ''
  })

  it('setView switches to the trash view', () => {
    setView('trash')
    expect(state.view).toBe('trash')
  })

  it('selecting a category leaves the trash view', () => {
    setView('trash')
    setCurrentCategory('work')
    expect(state.view).toBe('notes')
    expect(state.currentCategory).toBe('work')
  })

  it('removeFromTrash drops the note by id', () => {
    state.trash = [note(1), note(2)]
    removeFromTrash(1)
    expect(state.trash.map((n) => n.id)).toEqual([2])
  })

  it('clearTrash empties the trash', () => {
    state.trash = [note(1)]
    clearTrash()
    expect(state.trash).toEqual([])
  })
})
