import { afterEach, describe, expect, it, vi } from 'vitest'
import { attachmentUrl, setAttachmentUrl } from './attachments'

describe('attachments in the preview', () => {
  const blobs: Blob[] = []
  vi.spyOn(URL, 'createObjectURL').mockImplementation((b) => {
    blobs.push(b as Blob)
    return `blob:${blobs.length}`
  })
  afterEach(() => {
    blobs.length = 0
  })

  it('offers a linked file as a download, whatever its type', async () => {
    const a = document.createElement('a')
    const url = attachmentUrl(a, new Blob(['<p>page</p>'], { type: 'text/html' }))
    setAttachmentUrl(a, url, '.attachments.7/page.html')
    expect(blobs[0].type).toBe('application/octet-stream')
    expect(await blobs[0].text()).toBe('<p>page</p>')
    expect(a.getAttribute('href')).toBe('blob:1')
    expect(a.getAttribute('download')).toBe('page.html')
  })

  it('shows an image with its own type', () => {
    const img = document.createElement('img')
    setAttachmentUrl(img, attachmentUrl(img, new Blob(['x'], { type: 'image/png' })), 'a.png')
    expect(blobs[0].type).toBe('image/png')
    expect(img.getAttribute('src')).toBe('blob:1')
    expect(img.hasAttribute('download')).toBe(false)
  })
})
