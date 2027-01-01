// The URL of an attachment for the preview. A blob URL has the origin of the
// page, so a file that is linked is only offered as a download and the browser
// never opens it here. Images are shown with their own type.
export function attachmentUrl(node: Element, blob: Blob): string {
  if (node.tagName === 'IMG') return URL.createObjectURL(blob)
  return URL.createObjectURL(new Blob([blob], { type: 'application/octet-stream' }))
}

export function setAttachmentUrl(node: Element, url: string, path: string): void {
  if (node.tagName === 'IMG') {
    node.setAttribute('src', url)
    return
  }
  node.setAttribute('href', url)
  node.setAttribute('download', path.split('/').pop() ?? '')
}
