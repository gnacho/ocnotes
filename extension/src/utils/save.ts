export function responseStatus(error: unknown): number | undefined {
  const response = (error as { response?: { status?: number } } | null)?.response
  return typeof response?.status === 'number' ? response.status : undefined
}

export function responseData<T>(error: unknown): T | null {
  const response = (error as { response?: { data?: unknown } } | null)?.response
  let data = response?.data
  if (typeof data === 'string') {
    try {
      data = JSON.parse(data)
    } catch {
      return null
    }
  }
  return data && typeof data === 'object' ? (data as T) : null
}
