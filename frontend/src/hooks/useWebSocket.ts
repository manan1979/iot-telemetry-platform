import { useCallback, useEffect, useRef, useState } from 'react'

import type { ConnectionStatus } from '@/types/telemetry'

interface UseWebSocketOptions {
  url: string
  onMessage: (payload: unknown) => void
  enabled?: boolean
  maxBackoffMs?: number
}

interface UseWebSocketResult {
  status: ConnectionStatus
  reconnectAttempts: number
}

const BASE_BACKOFF_MS = 500

/** Full jitter: random between 0 and the exponential ceiling, so a backend restart does not produce a thundering herd. */
const backoffDelay = (attempt: number, maxBackoffMs: number): number => {
  const ceiling = Math.min(maxBackoffMs, BASE_BACKOFF_MS * 2 ** attempt)
  return Math.round(ceiling / 2 + Math.random() * (ceiling / 2))
}

/**
 * Keeps exactly one socket open for the lifetime of the mounted component and
 * reconnects with exponential backoff and jitter. The message callback is read
 * through a ref so a new closure never tears the connection down.
 */
export function useWebSocket({
  url,
  onMessage,
  enabled = true,
  maxBackoffMs = 30_000,
}: UseWebSocketOptions): UseWebSocketResult {
  const [status, setStatus] = useState<ConnectionStatus>(enabled ? 'connecting' : 'closed')
  const [reconnectAttempts, setReconnectAttempts] = useState(0)

  const handlerRef = useRef(onMessage)
  handlerRef.current = onMessage

  const socketRef = useRef<WebSocket | null>(null)
  const timerRef = useRef<ReturnType<typeof setTimeout> | null>(null)
  const attemptRef = useRef(0)
  const disposedRef = useRef(false)

  const connect = useCallback(() => {
    if (disposedRef.current) return

    setStatus(attemptRef.current === 0 ? 'connecting' : 'reconnecting')

    let socket: WebSocket
    try {
      socket = new WebSocket(url)
    } catch {
      scheduleReconnect()
      return
    }
    socketRef.current = socket

    socket.onopen = () => {
      if (disposedRef.current) return
      attemptRef.current = 0
      setReconnectAttempts(0)
      setStatus('open')
    }

    socket.onmessage = (event: MessageEvent<string>) => {
      try {
        handlerRef.current(JSON.parse(event.data))
      } catch {
        // A frame we cannot parse is ignored; the stream stays open.
      }
    }

    socket.onerror = () => {
      socket.close()
    }

    socket.onclose = () => {
      socketRef.current = null
      if (disposedRef.current) return
      scheduleReconnect()
    }

    function scheduleReconnect() {
      const delay = backoffDelay(attemptRef.current, maxBackoffMs)
      attemptRef.current += 1
      setReconnectAttempts(attemptRef.current)
      setStatus('reconnecting')

      timerRef.current = setTimeout(connect, delay)
    }
  }, [maxBackoffMs, url])

  useEffect(() => {
    if (!enabled) {
      setStatus('closed')
      return
    }

    disposedRef.current = false
    attemptRef.current = 0
    connect()

    return () => {
      disposedRef.current = true
      if (timerRef.current !== null) {
        clearTimeout(timerRef.current)
        timerRef.current = null
      }

      const socket = socketRef.current
      socketRef.current = null
      if (socket) {
        socket.onclose = null
        socket.onerror = null
        socket.onmessage = null
        socket.close()
      }
      setStatus('closed')
    }
  }, [connect, enabled])

  return { status, reconnectAttempts }
}
