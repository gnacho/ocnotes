import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createApp, h, nextTick, ref, type App } from 'vue'

const api = vi.hoisted(() => ({ updateNote: vi.fn(), createNote: vi.fn() }))
const text = vi.hoisted(() => ({ type: (_: string) => {}, get: (): string => '' }))

vi.mock('../composables/api', () => ({ useNotesApi: () => api }))
vi.mock('vue3-gettext', () => ({
  useGettext: () => ({
    $gettext: (s: string, p: Record<string, string> = {}) => s.replace(/%\{(\w+)\}/g, (_, k) => p[k]),
  }),
}))
vi.mock('@opencloud-eu/web-pkg/editor', () => ({
  useTextEditor: (o: { modelValue: { value: string }; onUpdate: (c: string) => void }) => {
    let value = o.modelValue.value
    text.get = () => value
    text.type = (c) => {
      value = c
      o.onUpdate(c)
    }
    return {
      state: { sourceMode: ref(false) },
      editor: ref(null),
      getContent: () => value,
      setContent: (c: string) => (value = c),
    }
  },
  TextEditorProvider: { render: (): null => null },
  TextEditorContent: { render: (): null => null },
  TextEditorToolbar: { render: (): null => null },
}))

import NoteEditor from './NoteEditor.vue'
import { state, type Note } from '../stores/notes'

const note: Note = {
  id: 7, etag: 'e1', title: 'Shopping', content: 'milk', category: '', favorite: false, modified: 1,
}

describe('NoteEditor on a conflict', () => {
  let app: App
  let editor: { flush: () => Promise<boolean> }
  const titleInput = () => document.querySelector<HTMLInputElement>('.title-input')!

  beforeEach(() => {
    app?.unmount()
    document.body.innerHTML = '<div id="app"></div>'
    api.updateNote.mockReset()
    api.createNote.mockReset()
    state.notes = [{ ...note }, { ...note, id: 9, title: 'Other', content: 'other' }]
    state.activeNote = state.notes[0]
    state.notice = null
    app = createApp({
      render: () => h(NoteEditor, { note: state.activeNote!, ref: (r: unknown) => (editor = r as typeof editor) }),
    })
    app.config.globalProperties.$gettext = (s: string) => s
    app.mount('#app')

    api.updateNote.mockRejectedValueOnce({
      response: { status: 412, data: { ...note, etag: 'e2', content: 'milk, eggs' } },
    })
    api.createNote.mockImplementation(async (title: string, content: string) => {
      text.type('milk, bread, jam') // the user goes on typing
      return { ...note, id: 8, etag: 'c1', title, content }
    })
  })

  it('goes on with the copy and leaves the original as it is on the server', async () => {
    api.updateNote.mockImplementation(async (id: number, payload: Partial<Note>) => ({
      data: { ...note, id, title: 'Shopping (conflicted copy)', etag: 'c2', ...payload },
    }))
    text.type('milk, bread')
    expect(await editor.flush()).toBe(true)
    await nextTick()
    await editor.flush()

    expect(state.activeNote?.id).toBe(8)
    expect(titleInput().value).toBe('Shopping (conflicted copy)')
    expect(text.get()).toBe('milk, bread, jam')
    expect(state.notes.find((n) => n.id === 7)?.content).toBe('milk, eggs')
    expect(state.notice).toContain('"Shopping (conflicted copy)"')
    expect(api.createNote).toHaveBeenCalledOnce()
    expect(api.updateNote.mock.calls).toEqual([
      [7, { content: 'milk, bread' }, 'e1'],
      [8, { content: 'milk, bread, jam' }, 'c1'],
    ])
  })

  it('still loads the next note the user opens', async () => {
    api.updateNote.mockResolvedValue({ data: { ...note, id: 8, etag: 'c2' } })
    text.type('milk, bread')
    await editor.flush()
    state.activeNote = state.notes.find((n) => n.id === 9)!
    await nextTick()
    expect(titleInput().value).toBe('Other')
    expect(text.get()).toBe('other')
  })
})
