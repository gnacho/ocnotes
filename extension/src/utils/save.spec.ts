import { describe, expect, it } from 'vitest'
import { responseData, responseStatus } from './save'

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
