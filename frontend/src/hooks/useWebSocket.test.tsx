import { act, renderHook } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { useWebSocket } from '@/hooks/useWebSocket'

class MockWebSocket {
  static instances: MockWebSocket[] = []
  static readonly OPEN = 1
  static readonly CLOSED = 3

  onopen: (() => void) | null = null
  onclose: (() => void) | null = null
  onerror: (() => void) | null = null
  onmessage: ((event: MessageEvent<string>) => void) | null = null
  closed = false

  constructor(readonly url: string) {
    MockWebSocket.instances.push(this)
  }

  close() {
    this.closed = true
    this.onclose?.()
  }

  open() {
    this.onopen?.()
  }

  emit(data: string) {
    this.onmessage?.({ data } as MessageEvent<string>)
  }

  static latest(): MockWebSocket {
    const socket = MockWebSocket.instances.at(-1)
    if (!socket) throw new Error('no socket was created')
    return socket
  }

  static reset() {
    MockWebSocket.instances = []
  }
}

beforeEach(() => {
  MockWebSocket.reset()
  vi.stubGlobal('WebSocket', MockWebSocket)
  vi.useFakeTimers()
  // Deterministic jitter keeps the backoff assertions exact.
  vi.spyOn(Math, 'random').mockReturnValue(0)
})

afterEach(() => {
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

describe('useWebSocket', () => {
  it('opens exactly one connection and reports status', () => {
    const { result } = renderHook(() => useWebSocket({ url: 'ws://localhost/api/v1/ws', onMessage: vi.fn() }))

    expect(MockWebSocket.instances).toHaveLength(1)
    expect(result.current.status).toBe('connecting')

    act(() => MockWebSocket.latest().open())

    expect(result.current.status).toBe('open')
    expect(MockWebSocket.instances).toHaveLength(1)
  })

  it('delivers parsed messages and ignores malformed frames', () => {
    const onMessage = vi.fn()
    renderHook(() => useWebSocket({ url: 'ws://localhost/api/v1/ws', onMessage }))

    act(() => {
      MockWebSocket.latest().open()
      MockWebSocket.latest().emit('{"type":"telemetry.update"}')
      MockWebSocket.latest().emit('not json')
    })

    expect(onMessage).toHaveBeenCalledTimes(1)
    expect(onMessage).toHaveBeenCalledWith({ type: 'telemetry.update' })
  })

  it('reconnects with growing backoff after a drop', () => {
    const { result } = renderHook(() => useWebSocket({ url: 'ws://localhost/api/v1/ws', onMessage: vi.fn() }))

    act(() => MockWebSocket.latest().open())
    expect(result.current.status).toBe('open')

    act(() => MockWebSocket.latest().close())
    expect(result.current.status).toBe('reconnecting')
    expect(MockWebSocket.instances).toHaveLength(1)

    // First retry: ceiling 500ms, with zero jitter that is 250ms.
    act(() => vi.advanceTimersByTime(249))
    expect(MockWebSocket.instances).toHaveLength(1)
    act(() => vi.advanceTimersByTime(1))
    expect(MockWebSocket.instances).toHaveLength(2)

    // Second retry doubles the ceiling.
    act(() => MockWebSocket.latest().close())
    act(() => vi.advanceTimersByTime(499))
    expect(MockWebSocket.instances).toHaveLength(2)
    act(() => vi.advanceTimersByTime(1))
    expect(MockWebSocket.instances).toHaveLength(3)

    expect(result.current.reconnectAttempts).toBe(2)
  })

  it('resets the backoff once a connection succeeds', () => {
    const { result } = renderHook(() => useWebSocket({ url: 'ws://localhost/api/v1/ws', onMessage: vi.fn() }))

    act(() => MockWebSocket.latest().close())
    act(() => vi.advanceTimersByTime(250))
    act(() => MockWebSocket.latest().open())

    expect(result.current.reconnectAttempts).toBe(0)
    expect(result.current.status).toBe('open')
  })

  it('caps the backoff at the configured maximum', () => {
    renderHook(() => useWebSocket({ url: 'ws://localhost/api/v1/ws', onMessage: vi.fn(), maxBackoffMs: 1_000 }))

    for (let attempt = 0; attempt < 6; attempt += 1) {
      act(() => MockWebSocket.latest().close())
      act(() => vi.advanceTimersByTime(500))
    }

    expect(MockWebSocket.instances).toHaveLength(7)
  })

  it('closes the socket and cancels pending retries on unmount', () => {
    const { result, unmount } = renderHook(() =>
      useWebSocket({ url: 'ws://localhost/api/v1/ws', onMessage: vi.fn() }),
    )

    act(() => MockWebSocket.latest().open())
    expect(result.current.status).toBe('open')

    const socket = MockWebSocket.latest()
    unmount()

    expect(socket.closed).toBe(true)

    act(() => vi.advanceTimersByTime(60_000))
    expect(MockWebSocket.instances).toHaveLength(1)
  })

  it('stays closed when disabled', () => {
    const { result } = renderHook(() =>
      useWebSocket({ url: 'ws://localhost/api/v1/ws', onMessage: vi.fn(), enabled: false }),
    )

    expect(MockWebSocket.instances).toHaveLength(0)
    expect(result.current.status).toBe('closed')
  })
})
