import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { useState } from 'react'

import { ApiError } from '@/api/client'
import { DashboardPage } from '@/features/dashboard/DashboardPage'
import { LiveTelemetryProvider } from '@/features/telemetry/LiveTelemetryProvider'

const createQueryClient = () =>
  new QueryClient({
    defaultOptions: {
      queries: {
        retry: (failureCount, error) => {
          // A 4xx will not fix itself; only transient failures are retried.
          if (error instanceof ApiError && error.status < 500) return false
          return failureCount < 2
        },
        refetchOnWindowFocus: false,
      },
    },
  })

export function App() {
  const [queryClient] = useState(createQueryClient)

  return (
    <QueryClientProvider client={queryClient}>
      <LiveTelemetryProvider>
        <DashboardPage />
      </LiveTelemetryProvider>
    </QueryClientProvider>
  )
}
