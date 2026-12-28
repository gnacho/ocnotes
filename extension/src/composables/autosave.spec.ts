import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createAutosave } from './autosave'

describe('autosave', () => {
  beforeEach(() => {
    vi.useFakeTimers()
  })

  afterEach(() => {
    vi.useRealTimers()
  })

  it('waits for the debounce before saving', async () => {
    let dirty = true
    const save = vi.fn(async () => {
      dirty = false
    })
    const autosave = createAutosave({ delay: 1000, isDirty: () => dirty, save })

    autosave.schedule()
    await vi.advanceTimersByTimeAsync(999)
    expect(save).not.toHaveBeenCalled()
    await vi.advanceTimersByTimeAsync(1)
    expect(save).toHaveBeenCalledTimes(1)
    expect(autosave.status.value).toBe('saved')
  })

  it('restarts the debounce on every edit', async () => {
    let dirty = true
    const save = vi.fn(async () => {})
    const autosave = createAutosave({ delay: 1000, isDirty: () => dirty, save })

    autosave.schedule()
    await vi.advanceTimersByTimeAsync(800)
    autosave.schedule()
    await vi.advanceTimersByTimeAsync(800)
    expect(save).not.toHaveBeenCalled()
    await vi.advanceTimersByTimeAsync(200)
    expect(save).toHaveBeenCalledTimes(1)
  })

  it('flushes immediately without waiting for the debounce', async () => {
    let dirty = true
    const save = vi.fn(async () => {
      dirty = false
    })
    const autosave = createAutosave({ delay: 1000, isDirty: () => dirty, save })

    autosave.schedule()
    await expect(autosave.flush()).resolves.toBe(true)
    expect(save).toHaveBeenCalledTimes(1)
    await vi.advanceTimersByTimeAsync(1000)
    expect(save).toHaveBeenCalledTimes(1)
  })

  it('does not call the api when there is nothing to save', async () => {
    const save = vi.fn()
    const autosave = createAutosave({ delay: 1000, isDirty: () => false, save })

    await expect(autosave.flush()).resolves.toBe(true)
    expect(save).not.toHaveBeenCalled()
    expect(autosave.status.value).toBe('idle')
  })

  it('saves edits made while a request is in flight before flush resolves', async () => {
    let dirty = true
    const releases: Array<() => void> = []
    const save = vi.fn(() => new Promise<void>((resolve) => releases.push(resolve)))
    const autosave = createAutosave({ delay: 1000, isDirty: () => dirty, save })

    const first = autosave.flush()
    expect(autosave.status.value).toBe('saving')
    dirty = true
    autosave.schedule()
    const second = autosave.flush()
    releases[0]()
    await Promise.resolve()
    await Promise.resolve()
    expect(save).toHaveBeenCalledTimes(2)
    dirty = false
    releases[1]()
    await expect(first).resolves.toBe(true)
    await expect(second).resolves.toBe(true)
    expect(autosave.status.value).toBe('saved')
  })

  it('reports errors and stops until the next edit', async () => {
    let dirty = true
    const onError = vi.fn()
    const save = vi.fn<() => Promise<void>>(async () => {
      throw new Error('network down')
    })
    const autosave = createAutosave({ delay: 1000, isDirty: () => dirty, save, onError })

    await expect(autosave.flush()).resolves.toBe(false)
    expect(autosave.status.value).toBe('error')
    expect(onError).toHaveBeenCalledTimes(1)

    save.mockImplementation(async () => {
      dirty = false
    })
    autosave.schedule()
    await vi.advanceTimersByTimeAsync(1000)
    expect(save).toHaveBeenCalledTimes(2)
    expect(autosave.status.value).toBe('saved')
  })

  it('drops pending work and stale status after reset', async () => {
    let dirty = true
    const save = vi.fn(async () => {})
    const autosave = createAutosave({ delay: 1000, isDirty: () => dirty, save })

    autosave.schedule()
    autosave.reset()
    await vi.advanceTimersByTimeAsync(1000)
    expect(save).not.toHaveBeenCalled()
    expect(autosave.status.value).toBe('idle')
  })
})
