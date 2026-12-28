import { ref, type Ref } from 'vue'

export type SaveStatus = 'idle' | 'saving' | 'saved' | 'error'

export interface AutosaveOptions {
  delay: number
  isDirty: () => boolean
  save: () => Promise<void>
  onError?: (error: unknown) => void
}

export interface AutosaveController {
  status: Ref<SaveStatus>
  schedule: () => void
  flush: () => Promise<boolean>
  reset: () => void
  dispose: () => void
}

export function createAutosave(options: AutosaveOptions): AutosaveController {
  const status = ref<SaveStatus>('idle')
  let timer: ReturnType<typeof setTimeout> | undefined
  let current: Promise<boolean> | null = null
  let pendingFlush = false
  let generation = 0
  let disposed = false

  function clearTimer() {
    if (timer !== undefined) {
      clearTimeout(timer)
      timer = undefined
    }
  }

  function schedule() {
    if (disposed) return
    clearTimer()
    timer = setTimeout(() => {
      timer = undefined
      void flush()
    }, options.delay)
  }

  function flush(): Promise<boolean> {
    clearTimer()
    if (disposed) return Promise.resolve(!options.isDirty())
    pendingFlush = true
    if (current) return current

    const gen = generation
    const run = (async (): Promise<boolean> => {
      let ok = true
      while (gen === generation) {
        const shouldRepeat = pendingFlush
        pendingFlush = false
        if (!options.isDirty()) {
          if (shouldRepeat && status.value === 'saving') status.value = 'saved'
          break
        }
        status.value = 'saving'
        try {
          await options.save()
        } catch (error) {
          if (gen !== generation) return false
          status.value = 'error'
          options.onError?.(error)
          pendingFlush = false
          return false
        }
        if (gen !== generation) return false
        ok = true
        if (!options.isDirty()) {
          status.value = 'saved'
          break
        }
        if (!pendingFlush) {
          // New edits arrived while the request was in flight. Their own
          // debounce timer is already scheduled, so wait for it.
          status.value = 'saving'
          break
        }
      }
      return ok
    })()

    current = run
    const clear = () => {
      if (current === run) current = null
    }
    run.then(clear, clear)
    return run
  }

  function reset() {
    generation++
    clearTimer()
    current = null
    pendingFlush = false
    status.value = 'idle'
  }

  function dispose() {
    reset()
    disposed = true
  }

  return { status, schedule, flush, reset, dispose }
}
