<script setup lang="ts">
import { onMounted } from 'vue'
import { RotateCcw, Trash2 } from 'lucide-vue-next'
import { useGettext } from 'vue3-gettext'
import { state } from '../stores/notes'
import { useTrash } from '../composables/useTrash'
import ModalDialog from './ModalDialog.vue'

const { $gettext } = useGettext()
const { loading, error, purgeCandidate, confirmEmpty, load, restore, requestPurge, purge, requestEmpty, emptyTrash, cancel } = useTrash()

onMounted(load)

function formatDeleted(ts?: number): string {
  if (!ts) return ''
  return new Date(ts * 1000).toLocaleString(undefined, {
    day: 'numeric',
    month: 'short',
    year: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
  })
}
</script>

<template>
  <main class="trash-view">
    <header class="trash-header">
      <div>
        <h2 class="trash-title">{{ $gettext('Trash') }}</h2>
        <p class="trash-hint">
          {{ $gettext('Notes you delete stay here for 30 days before they are removed for good.') }}
        </p>
      </div>
      <button
        type="button"
        class="oc-button oc-button-outline"
        :disabled="loading || !state.trash.length"
        @click="requestEmpty"
      >
        <Trash2 :size="16" />
        {{ $gettext('Empty trash') }}
      </button>
    </header>

    <div class="trash-scroll">
      <p v-if="loading" class="empty-msg">…</p>
      <p v-else-if="error" class="error-msg">{{ error }}</p>
      <p v-else-if="!state.trash.length" class="empty-msg">{{ $gettext('No deleted notes') }}</p>
      <ul v-else class="trash-items">
        <li v-for="note in state.trash" :key="note.id" class="trash-item">
          <div class="trash-item-main">
            <span class="trash-item-title">{{ note.title || $gettext('Untitled') }}</span>
            <span class="trash-item-meta">
              {{ $gettext('Deleted') }} {{ formatDeleted(note.deletedAt) }}
              <span v-if="note.category" class="trash-item-category">{{ note.category.split('/').pop() }}</span>
            </span>
          </div>
          <div class="trash-item-actions">
            <button type="button" class="oc-button oc-button-outline" @click="restore(note)">
              <RotateCcw :size="16" />
              {{ $gettext('Restore') }}
            </button>
            <button
              type="button"
              class="oc-button oc-button-raw icon-btn danger"
              :aria-label="$gettext('Delete permanently')"
              :title="$gettext('Delete permanently')"
              @click="requestPurge(note)"
            >
              <Trash2 :size="18" />
            </button>
          </div>
        </li>
      </ul>
    </div>

    <ModalDialog
      v-if="purgeCandidate"
      :title="$gettext('Delete permanently')"
      @close="cancel"
    >
      <p>{{ $gettext('Are you sure you want to delete this note permanently? This action cannot be undone.') }}</p>
      <footer class="modal-actions">
        <button type="button" class="oc-button oc-button-outline" @click="cancel">
          {{ $gettext('Cancel') }}
        </button>
        <button type="button" class="oc-button oc-button-filled btn-danger" @click="purge">
          {{ $gettext('Delete permanently') }}
        </button>
      </footer>
    </ModalDialog>

    <ModalDialog
      v-if="confirmEmpty"
      :title="$gettext('Empty trash')"
      @close="cancel"
    >
      <p>{{ $gettext('Are you sure you want to empty the trash? This action cannot be undone.') }}</p>
      <footer class="modal-actions">
        <button type="button" class="oc-button oc-button-outline" @click="cancel">
          {{ $gettext('Cancel') }}
        </button>
        <button type="button" class="oc-button oc-button-filled btn-danger" @click="emptyTrash">
          {{ $gettext('Empty trash') }}
        </button>
      </footer>
    </ModalDialog>
  </main>
</template>
