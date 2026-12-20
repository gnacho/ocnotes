import { ref } from 'vue'
import type { Note } from '../stores/notes'
import { state, removeFromTrash, clearTrash } from '../stores/notes'
import { useNotesApi } from './api'

// Trash view state and actions. The destructive actions (purge one, empty all)
// are gated on an explicit confirmation step so the component can render a
// confirm dialog before anything hits the API.
export function useTrash() {
  const api = useNotesApi()

  const loading = ref(false)
  const error = ref<string | null>(null)
  const purgeCandidate = ref<Note | null>(null)
  const confirmEmpty = ref(false)

  async function load() {
    loading.value = true
    error.value = null
    try {
      state.trash = await api.listTrash()
    } catch (e) {
      error.value = e instanceof Error ? e.message : String(e)
    } finally {
      loading.value = false
    }
  }

  async function restore(note: Note) {
    error.value = null
    try {
      await api.restoreNote(note.id)
      removeFromTrash(note.id)
    } catch (e) {
      error.value = e instanceof Error ? e.message : String(e)
    }
  }

  function requestPurge(note: Note) {
    purgeCandidate.value = note
  }

  async function purge() {
    const note = purgeCandidate.value
    if (!note) return
    error.value = null
    try {
      await api.purgeNote(note.id)
      removeFromTrash(note.id)
    } catch (e) {
      error.value = e instanceof Error ? e.message : String(e)
    } finally {
      purgeCandidate.value = null
    }
  }

  function requestEmpty() {
    confirmEmpty.value = true
  }

  async function emptyTrash() {
    if (!confirmEmpty.value) return
    error.value = null
    try {
      await api.emptyTrash()
      clearTrash()
    } catch (e) {
      error.value = e instanceof Error ? e.message : String(e)
    } finally {
      confirmEmpty.value = false
    }
  }

  function cancel() {
    purgeCandidate.value = null
    confirmEmpty.value = false
  }

  return {
    loading,
    error,
    purgeCandidate,
    confirmEmpty,
    load,
    restore,
    requestPurge,
    purge,
    requestEmpty,
    emptyTrash,
    cancel,
  }
}
