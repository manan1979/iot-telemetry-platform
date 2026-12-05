import { useEffect, useState } from 'react'

import { config } from '@/config'

/** Ticks on an interval so relative timestamps and online badges keep aging. */
export function useClock(intervalMs: number = config.clockTickMs): number {
  const [now, setNow] = useState(() => Date.now())

  useEffect(() => {
    const timer = setInterval(() => setNow(Date.now()), intervalMs)
    return () => clearInterval(timer)
  }, [intervalMs])

  return now
}
