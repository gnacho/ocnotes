import { reactive } from 'vue'

export interface Note {
  id: number
  etag: string
  title: string
  content: string
  category: string
  favorite: boolean
  modified: number
  readonly?: boolean
  // Unix seconds. Present only on trashed notes (the trash list answer).
  deletedAt?: number
}

export type DisplayMode = 'rich' | 'plain' | 'preview'

export type AppView = 'notes' | 'trash'

interface AppState {
  notes: Note[]
  trash: Note[]
  activeNote: Note | null
  categories: string[]
  pendingCategories: string[]
  currentCategory: string
  searchQuery: string
  displayMode: DisplayMode
  view: AppView
  zenMode: boolean
  loading: boolean
  error: string | null
  notice: string | null
  sidebarOpen: boolean
  editorFont: string
  editorFontSize: number
  draggedNoteId: number | null
  dragOverCategory: string | null
  dropError: string | null
}

export const state = reactive<AppState>({
  notes: [],
  trash: [],
  activeNote: null,
  categories: [],
  pendingCategories: [],
  currentCategory: '',
  searchQuery: '',
  displayMode: 'rich',
  view: 'notes',
  zenMode: false,
  loading: false,
  error: null,
  notice: null,
  sidebarOpen: true,
  editorFont: 'default',
  editorFontSize: 15,
  draggedNoteId: null,
  dragOverCategory: null,
  dropError: null,
})

export function setActiveNote(note: Note | null) {
  state.activeNote = note
}

export function clearActiveNote() {
  state.activeNote = null
}

export function setDisplayMode(mode: DisplayMode) {
  state.displayMode = mode
}

export function toggleZenMode() {
  state.zenMode = !state.zenMode
}

export function isZenMode() {
  return state.zenMode
}

export function setCurrentCategory(cat: string) {
  state.currentCategory = cat
  // Picking any category (or "All notes") leaves the trash view.
  state.view = 'notes'
}

export function setView(view: AppView) {
  state.view = view
}

export function removeFromTrash(id: number) {
  state.trash = state.trash.filter((n) => n.id !== id)
}

export function clearTrash() {
  state.trash = []
}

export function setSearchQuery(q: string) {
  state.searchQuery = q
}

export function updateSettings(newSettings: Record<string, string>) {
  // handled via API call
  void newSettings
}
