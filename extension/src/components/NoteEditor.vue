<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import {
  AlignLeft,
  Eye,
  Minimize2,
  Paperclip,
  Star,
  Trash2,
  Type,
} from 'lucide-vue-next'
import {
  useTextEditor,
  TextEditorProvider,
  TextEditorContent,
  TextEditorToolbar,
} from '@opencloud-eu/web-pkg/editor'
import type { Note } from '../stores/notes'
import { state, toggleZenMode } from '../stores/notes'
import { useNotesApi } from '../composables/api'
import { createAutosave } from '../composables/autosave'
import { attachmentUrl, setAttachmentUrl } from '../utils/attachments'
import { createDirtyBaseline, hasUnsavedChanges } from '../utils/dirty'
import { responseData, responseStatus } from '../utils/save'
import { useGettext } from 'vue3-gettext'
import ModalDialog from './ModalDialog.vue'

const { $gettext } = useGettext()

const AUTOSAVE_DELAY = 1000

const emit = defineEmits<{
  deleted: [id: number]
}>()

const props = defineProps<{
  note: Note
}>()

const api = useNotesApi()
const title = ref(props.note.title)
const content = ref(props.note.content)
const error = ref<string | null>(null)
const showConfirmDelete = ref(false)

const uploading = ref(false)
const fileInput = ref<HTMLInputElement | null>(null)
const attachmentUrls = new Map<string, string>()

const isPreview = computed(() => state.displayMode === 'preview')

const FONT_STACKS: Record<string, string> = {
  default: 'inherit',
  sans: "system-ui, -apple-system, 'Segoe UI', sans-serif",
  serif: "Georgia, 'Times New Roman', serif",
  mono: "'JetBrains Mono', ui-monospace, SFMono-Regular, Menlo, monospace",
}

const editorStyle = computed(() => ({
  fontFamily: FONT_STACKS[state.editorFont] ?? 'inherit',
  fontSize: `${state.editorFontSize}px`,
}))

/* ----- WYSIWYG editor (host tiptap, markdown round-trip) ----- */
const editor = useTextEditor({
  contentType: 'markdown',
  modelValue: content,
  onUpdate: (c) => {
    content.value = c
  },
  placeholder: $gettext('Content'),
  ariaLabel: $gettext('Content'),
  // Images stay in Preview (proxy + attachments); source mode is driven by
  // the header "plain" toggle, not by the toolbar's own button.
  excludeActions: ['source-mode', 'image', 'image-url', 'image-upload', 'image-cloud'],
})

// The host editor round-trips markdown through its own serializer: escaping
// (for example `~` -> `\~`) and trailing newlines can differ from the stored
// note without any user edit. The clean state is therefore the editor's own
// output after loading a note, not the raw markdown from the API.
const dirtyBaseline = ref(createDirtyBaseline(title.value, props.note.content))

// Keep the header "rich/plain" toggle in sync with the editor's source mode.
watch(
  () => state.displayMode,
  (mode) => {
    editor.state.sourceMode.value = mode === 'plain'
  },
)

function currentContent(): string {
  return editor.getContent()
}

// Live dirty check for the note-switch / new-note guards in NotesApp: reads the
// editor content directly instead of the debounced `content` ref, so a switch
// right after typing cannot drop the last keystrokes.
function isDirtyNow(): boolean {
  return hasUnsavedChanges(dirtyBaseline.value, title.value, currentContent())
}

interface SaveSnapshot {
  title: string
  content: string
}

function readSnapshot(): SaveSnapshot {
  return { title: title.value, content: currentContent() }
}

// Bumped whenever the editor moves to another note, discards or deletes, so an
// in-flight request from the previous session cannot touch the current note.
let session = 0

function conflictMessage(): string {
  return $gettext('This note changed on the server. Reload the page to get the latest version before editing again.')
}

function saveErrorMessage(e: unknown): string {
  if (responseStatus(e) === 412) return conflictMessage()
  return e instanceof Error ? e.message : String(e)
}

const autosave = createAutosave({
  delay: AUTOSAVE_DELAY,
  isDirty: isDirtyNow,
  save: () => saveSnapshot(readSnapshot()),
  onError: (e) => {
    error.value = saveErrorMessage(e)
  },
})
const saveStatus = autosave.status

const saveStatusText = computed(() => {
  if (saveStatus.value === 'saving') return $gettext('Saving...')
  if (saveStatus.value === 'saved') return $gettext('Saved')
  if (saveStatus.value === 'error') return $gettext('Not saved')
  return ''
})

const categories = computed(() => {
  const set = new Set<string>()
  for (const n of state.notes) {
    if (n.category) set.add(n.category.split('/')[0])
  }
  for (const c of state.pendingCategories) set.add(c)
  return [...set].sort((a, b) => a.localeCompare(b))
})

function resetTo(n: Note) {
  session++
  autosave.reset()
  revokeAttachments()
  title.value = n.title
  editor.setContent(n.content)
  dirtyBaseline.value = createDirtyBaseline(n.title, editor.getContent())
  content.value = dirtyBaseline.value.content
  error.value = null
  showConfirmDelete.value = false
}

watch(() => props.note, resetTo)

// Clear the pending edits, used when the user chooses to discard them.
function discard() {
  resetTo(props.note)
}

/* ----- attachments ----- */
const ATTACHMENT_ESCAPE_RE = /[ ()%#?]/g

function encodeAttachmentPath(path: string): string {
  return path.replace(ATTACHMENT_ESCAPE_RE, (ch) => {
    const hex = ch.charCodeAt(0).toString(16).toUpperCase().padStart(2, '0')
    return `%${hex}`
  })
}

function decodeAttachmentPath(raw: string): string {
  const path = raw.startsWith('./') ? raw.slice(2) : raw
  try {
    return decodeURIComponent(path)
  } catch {
    return path
  }
}

function attachmentError(e: unknown): string {
  const status = (e as { response?: { status?: number } } | null)?.response?.status
  if (status === 413) {
    return $gettext('The file is too large. The maximum size is 32 MiB.')
  }
  return $gettext('Failed to attach the file.')
}

function openAttachmentPicker() {
  fileInput.value?.click()
}

function insertAttachmentRef(text: string) {
  const ed = editor.editor.value
  if (!ed) return
  // The host editor's Markdown extension accepts markdown strings via
  // insertContent({ contentType: 'markdown' }); that option type lives in the
  // @tiptap/markdown module augmentation, which is a transitive dep of web-pkg
  // and not part of this program's type graph.
  ed.chain()
    .focus()
    .insertContent(text, { contentType: 'markdown' } as any)
    .run()
}

async function onAttachmentSelected(e: Event) {
  const input = e.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = ''
  if (!file) return
  uploading.value = true
  error.value = null
  try {
    const filename = await api.uploadAttachment(props.note.id, file)
    const target = encodeAttachmentPath(filename)
    const reference = file.type.startsWith('image/')
      ? `![${file.name}](${target})`
      : `[${file.name}](${target})`
    insertAttachmentRef(reference)
  } catch (err) {
    error.value = attachmentError(err)
  } finally {
    uploading.value = false
  }
}

/* ----- keyboard ----- */
function onWindowKeydown(e: KeyboardEvent) {
  const mod = e.ctrlKey || e.metaKey
  if (mod && e.key.toLowerCase() === 's') {
    e.preventDefault()
    void autosave.flush()
  }
}

/* ----- api actions ----- */
async function requestSave(id: number, payload: Partial<Note>, etag: string): Promise<Note | undefined> {
  const resp = await api.updateNote(id, payload, etag)
  return (resp as { data?: Note }).data
}

function applySaved(
  id: number,
  sessionAtStart: number,
  snapshot: SaveSnapshot,
  updated?: Note,
) {
  if (props.note.id !== id || session !== sessionAtStart) return
  const savedTitle = updated?.title ?? snapshot.title
  const savedContent = snapshot.content
  props.note.title = savedTitle
  props.note.content = savedContent
  if (updated?.etag) props.note.etag = updated.etag
  props.note.modified = updated?.modified ?? Date.now() / 1000
  if (title.value === snapshot.title) title.value = savedTitle
  if (currentContent() === snapshot.content) content.value = savedContent
  dirtyBaseline.value = createDirtyBaseline(savedTitle, savedContent)
  error.value = null
}

async function saveSnapshot(snapshot: SaveSnapshot): Promise<void> {
  const id = props.note.id
  const sessionAtStart = session
  error.value = null
  const payload: Partial<Note> = {}
  if (snapshot.title !== dirtyBaseline.value.title) payload.title = snapshot.title
  if (snapshot.content !== dirtyBaseline.value.content) payload.content = snapshot.content
  if (!Object.keys(payload).length) return

  try {
    const updated = await requestSave(id, payload, props.note.etag)
    applySaved(id, sessionAtStart, snapshot, updated)
    return
  } catch (e) {
    if (responseStatus(e) !== 412) throw e
    if (props.note.id !== id || session !== sessionAtStart) return
    const current = responseData<Note>(e)
    if (!current?.etag) throw new Error(conflictMessage())
    // The server rejected the stale etag and returned the current note. Adopt
    // its etag and retry once with the full local snapshot; a second 412 is
    // reported as a conflict instead of looping with stale etags.
    props.note.etag = current.etag
    if (typeof current.modified === 'number') props.note.modified = current.modified
  }

  try {
    const updated = await requestSave(
      id,
      { title: snapshot.title, content: snapshot.content },
      props.note.etag,
    )
    applySaved(id, sessionAtStart, snapshot, updated)
  } catch (e) {
    if (responseStatus(e) === 412) {
      const newer = responseData<Note>(e)
      if (props.note.id === id && session === sessionAtStart && newer?.etag) {
        props.note.etag = newer.etag
        if (typeof newer.modified === 'number') props.note.modified = newer.modified
      }
      throw new Error(conflictMessage())
    }
    throw e
  }
}

async function remove() {
  session++
  autosave.reset()
  error.value = null
  try {
    await api.deleteNote(props.note.id)
    state.notes = state.notes.filter((n) => n.id !== props.note.id)
    emit('deleted', props.note.id)
  } catch (e) {
    error.value = e instanceof Error ? e.message : String(e)
  }
}

function confirmDelete() {
  showConfirmDelete.value = false
  void remove()
}

async function toggleFavorite() {
  if (!(await autosave.flush())) return
  const fav = !props.note.favorite
  error.value = null
  try {
    const resp = await api.updateNote(props.note.id, { favorite: fav }, props.note.etag)
    const updated = (resp as { data?: Note }).data
    props.note.favorite = fav
    if (updated?.etag) props.note.etag = updated.etag
  } catch (e) {
    error.value = e instanceof Error ? e.message : String(e)
  }
}

async function changeCategory(cat: string) {
  if (!(await autosave.flush())) return
  error.value = null
  try {
    const resp = await api.updateNote(
      props.note.id,
      { category: cat },
      props.note.etag,
    )
    const updated = (resp as { data?: Note }).data
    props.note.category = cat
    if (updated?.etag) props.note.etag = updated.etag
  } catch (e) {
    error.value = e instanceof Error ? e.message : String(e)
  }
}

watch([title, content], () => {
  if (isDirtyNow()) autosave.schedule()
})

function onBeforeUnload(e: BeforeUnloadEvent) {
  if (!isDirtyNow() && saveStatus.value !== 'saving') return
  e.preventDefault()
  e.returnValue = ''
}

onMounted(() => {
  window.addEventListener('keydown', onWindowKeydown)
  window.addEventListener('beforeunload', onBeforeUnload)
  dirtyBaseline.value = createDirtyBaseline(title.value, editor.getContent())
  content.value = dirtyBaseline.value.content
})
onBeforeUnmount(() => {
  window.removeEventListener('keydown', onWindowKeydown)
  window.removeEventListener('beforeunload', onBeforeUnload)
  void autosave.flush()
  autosave.dispose()
})
onBeforeUnmount(revokeAttachments)

import MarkdownIt from 'markdown-it'
import DOMPurify from 'dompurify'

const md = new MarkdownIt({
  html: true,
  linkify: true,
  typographer: true,
  breaks: true,
})

DOMPurify.addHook('afterSanitizeAttributes', (node) => {
  if (node.tagName === 'A') {
    node.setAttribute('target', '_blank')
    node.setAttribute('rel', 'noopener noreferrer')
  }
})

const IMG_URL_RE = [
  /!\[[^\]]*\]\((https?:\/\/[^)\s]+)[^)]*\)/g,
  /src=["'](https?:\/\/[^"']+)["']/g,
]

function extractImageUrls(src: string): string[] {
  const urls = new Set<string>()
  for (const re of IMG_URL_RE) {
    for (const m of src.matchAll(re)) {
      if (m[1].includes('/api/v1/img?')) continue
      urls.add(m[1])
    }
  }
  return [...urls].slice(0, 32)
}

function revokeAttachments() {
  for (const url of attachmentUrls.values()) URL.revokeObjectURL(url)
  attachmentUrls.clear()
}

async function resolveAttachments(html: string): Promise<string> {
  const doc = new DOMParser().parseFromString(html, 'text/html')
  const nodes = [
    ...doc.querySelectorAll<HTMLImageElement>('img[src^=".attachments."]'),
    ...doc.querySelectorAll<HTMLAnchorElement>('a[href^=".attachments."]'),
  ]
  await Promise.all(
    nodes.map(async (node) => {
      const raw =
        node.tagName === 'IMG' ? node.getAttribute('src') : node.getAttribute('href')
      if (!raw) return
      const path = decodeAttachmentPath(raw)
      try {
        const key = `${node.tagName} ${path}`
        let url = attachmentUrls.get(key)
        if (!url) {
          const blob = await api.getAttachmentBlob(props.note.id, path)
          url = attachmentUrl(node, blob)
          attachmentUrls.set(key, url)
        }
        setAttachmentUrl(node, url, path)
      } catch {
        // keep the relative reference as-is on failure
      }
    }),
  )
  return doc.body.innerHTML
}

async function buildPreview(src: string): Promise<string> {
  let text = src
  const urls = extractImageUrls(src)
  if (urls.length) {
    try {
      const map = await api.signImages(urls)
      for (const [u, proxied] of Object.entries(map)) {
        text = text.split(u).join(proxied)
      }
    } catch {
      // sin firma las imágenes no cargarán, pero el resto del markdown sí
    }
  }
  const html = DOMPurify.sanitize(md.render(text), { ADD_ATTR: ['target'] })
  return resolveAttachments(html)
}

const defaultLink =
  md.renderer.rules.link_open ||
  ((tokens, idx, options, _env, self) => self.renderToken(tokens, idx, options))
md.renderer.rules.link_open = (tokens, idx, options, env, self) => {
  const token = tokens[idx]
  token.attrSet('target', '_blank')
  token.attrSet('rel', 'noopener noreferrer')
  return defaultLink(tokens, idx, options, env, self)
}

const previewHtml = ref('')

let previewTimer: number | undefined
watch(
  [content, isPreview],
  ([, p]) => {
    if (!p) return
    window.clearTimeout(previewTimer)
    previewTimer = window.setTimeout(() => {
      void buildPreview(currentContent()).then((h) => {
        previewHtml.value = h
      })
    }, 250)
  },
  { immediate: true },
)

defineExpose({ isDirty: isDirtyNow, flush: () => autosave.flush(), save: () => autosave.flush(), discard })
</script>

<template>
  <div class="note-editor">
    <header class="editor-header">
      <select
        class="category-select"
        :value="props.note.category?.split('/')[0] || ''"
        :aria-label="$gettext('Category')"
        @change="changeCategory(($event.target as HTMLSelectElement).value)"
      >
        <option value="">{{ $gettext('Uncategorized') }}</option>
        <option v-for="cat in categories" :key="cat" :value="cat">{{ cat }}</option>
      </select>
      <span class="editor-spacer" />
      <button
        class="oc-button oc-button-raw icon-btn"
        :class="{ starred: props.note.favorite }"
        :aria-label="props.note.favorite ? $gettext('Unstar') : $gettext('Star')"
        @click="toggleFavorite"
      >
        <Star :size="18" />
      </button>
      <button
        v-if="!isPreview"
        class="oc-button oc-button-raw icon-btn"
        :disabled="uploading"
        :aria-label="$gettext('Attach file')"
        :title="$gettext('Attach file')"
        @click="openAttachmentPicker"
      >
        <Paperclip :size="18" />
      </button>
      <input ref="fileInput" type="file" hidden @change="onAttachmentSelected" />
      <button
        :class="['oc-button oc-button-raw icon-btn', { active: state.displayMode === 'rich' }]"
        :aria-label="$gettext('Rich text')"
        :title="$gettext('Rich text')"
        @click="state.displayMode = 'rich'"
      >
        <Type :size="18" />
      </button>
      <button
        :class="['oc-button oc-button-raw icon-btn', { active: state.displayMode === 'plain' }]"
        :aria-label="$gettext('Plain text')"
        :title="$gettext('Plain text')"
        @click="state.displayMode = 'plain'"
      >
        <AlignLeft :size="18" />
      </button>
      <button
        :class="['oc-button oc-button-raw icon-btn', { active: isPreview }]"
        :aria-label="$gettext('Preview')"
        :title="$gettext('Preview')"
        @click="state.displayMode = 'preview'"
      >
        <Eye :size="18" />
      </button>
      <button
        v-if="state.zenMode"
        class="oc-button oc-button-raw icon-btn"
        :aria-label="$gettext('Exit zen mode')"
        :title="$gettext('Exit zen mode')"
        @click="toggleZenMode()"
      >
        <Minimize2 :size="18" />
      </button>
      <span
        v-if="saveStatus !== 'idle'"
        class="save-status"
        :class="`save-status-${saveStatus}`"
        role="status"
        aria-live="polite"
      >{{ saveStatusText }}</span>
      <button
        class="oc-button oc-button-raw icon-btn danger"
        :aria-label="$gettext('Delete')"
        @click="showConfirmDelete = true"
      >
        <Trash2 :size="18" />
      </button>
    </header>

    <main class="editor-body">
      <input v-model="title" :placeholder="$gettext('Title')" class="title-input" />
      <div v-show="!isPreview" class="editor-wrap">
        <TextEditorProvider :editor="editor">
          <TextEditorToolbar />
          <div class="editor-content-wrap" :style="editorStyle">
            <TextEditorContent />
          </div>
        </TextEditorProvider>
      </div>
      <div v-show="isPreview" :style="editorStyle" class="preview-pane" v-html="previewHtml" />
      <p v-if="error" class="error-msg">{{ error }}</p>
    </main>

    <ModalDialog
      v-if="showConfirmDelete"
      :title="$gettext('Delete note')"
      @close="showConfirmDelete = false"
    >
      <p>{{ $gettext('Are you sure you want to delete this note? This action cannot be undone.') }}</p>
      <footer class="modal-actions">
        <button type="button" class="oc-button oc-button-outline" @click="showConfirmDelete = false">
          {{ $gettext('Cancel') }}
        </button>
        <button type="button" class="oc-button oc-button-filled btn-danger" @click="confirmDelete">
          {{ $gettext('Delete') }}
        </button>
      </footer>
    </ModalDialog>
  </div>
</template>
