interface Env {
  ASSETS: {
    fetch(request: Request): Promise<Response>
  }
  API_ORIGIN: string
}

export default {
  async fetch(request: Request, env: Env): Promise<Response> {
    const requestURL = new URL(request.url)

    if (!requestURL.pathname.startsWith('/api/')) {
      return env.ASSETS.fetch(request)
    }

    const upstreamURL = new URL(env.API_ORIGIN)
    upstreamURL.pathname = requestURL.pathname
    upstreamURL.search = requestURL.search

    const upstreamRequest = new Request(upstreamURL, request)
    const headers = new Headers(upstreamRequest.headers)
    const clientIP = request.headers.get('CF-Connecting-IP')

    if (clientIP) {
      headers.set('X-Forwarded-For', clientIP)
    } else {
      headers.delete('X-Forwarded-For')
    }

    return fetch(new Request(upstreamRequest, { headers }))
  },
}
