import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { DashboardPage } from '@/features/dashboard/DashboardPage'
import { LiveTelemetryProvider } from '@/features/telemetry/LiveTelemetryProvider'
import type { Device, Fleet, TelemetryHistory } from '@/types/telemetry'

// Leaflet needs a real layout engine, so the map is replaced by a probe that
// still proves selection flows through it.
vi.mock('@/features/devices/DeviceMap', () => ({
  DeviceMap: ({ devices, onSelect }: { devices: Device[]; onSelect: (id: string) => void }) => (
    <div data-testid="device-map">
      {devices.map((device) => (
        <button key={device.device_id} type="button" onClick={() => onSelect(device.device_id)}>
          {`map:${device.device_id}`}
        </button>
      ))}
    </div>
  ),
}))

class MockWebSocket {
  onopen: (() => void) | null = null
  onclose: (() => void) | null = null
  onerror: (() => void) | null = null
  onmessage: ((event: MessageEvent<string>) => void) | null = null
  constructor(readonly url: string) {}
  close() {}
}

const nowISO = new Date().toISOString()

const device = (overrides: Partial<Device> = {}): Device => ({
  device_id: 'sensor-001',
  location: { latitude: 12.9716, longitude: 77.5946 },
  last_temperature_c: 24.6,
  last_humidity_pct: 58.2,
  last_seen_at: nowISO,
  created_at: nowISO,
  updated_at: nowISO,
  status: 'online',
  ...overrides,
})

const fleetResponse = (devices: Device[]): { data: Fleet } => ({
  data: {
    devices,
    summary: {
      total_devices: devices.length,
      online_devices: devices.length,
      offline_devices: 0,
      average_temperature_c: 24.6,
      average_humidity_pct: 58.2,
    },
  },
})

const historyResponse = (deviceID: string, points: number): { data: TelemetryHistory } => ({
  data: {
    device_id: deviceID,
    from: new Date(Date.now() - 3_600_000).toISOString(),
    to: nowISO,
    count: points,
    has_more: false,
    readings: Array.from({ length: points }, (_, index) => ({
      device_id: deviceID,
      timestamp: new Date(Date.now() - (points - index) * 5_000).toISOString(),
      temperature_c: 24 + index * 0.1,
      humidity_pct: 58 + index * 0.2,
      location: { latitude: 12.9716, longitude: 77.5946 },
    })),
  },
})

interface FetchPlan {
  fleet?: { status: number; body: unknown }
  history?: { status: number; body: unknown }
}

const installFetch = (plan: FetchPlan) => {
  const fetchMock = vi.fn(async (input: RequestInfo | URL) => {
    const url = String(input)
    const route = url.includes('/telemetry') ? plan.history : plan.fleet

    if (!route) throw new Error(`unexpected request: ${url}`)

    return new Response(JSON.stringify(route.body), {
      status: route.status,
      headers: { 'Content-Type': 'application/json' },
    })
  })

  vi.stubGlobal('fetch', fetchMock)
  return fetchMock
}

const renderDashboard = () => {
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={queryClient}>
      <LiveTelemetryProvider>
        <DashboardPage />
      </LiveTelemetryProvider>
    </QueryClientProvider>,
  )
}

beforeEach(() => {
  vi.stubGlobal('WebSocket', MockWebSocket)
})

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('DashboardPage', () => {
  it('shows loading skeletons before the fleet resolves', () => {
    installFetch({ fleet: { status: 200, body: fleetResponse([device()]) } })

    renderDashboard()

    expect(screen.getByTestId('skeleton-rows')).toBeInTheDocument()
  })

  it('renders summary cards and the device list', async () => {
    installFetch({
      fleet: {
        status: 200,
        body: fleetResponse([device(), device({ device_id: 'sensor-002', last_temperature_c: 30, last_humidity_pct: 70 })]),
      },
    })

    renderDashboard()

    const list = await screen.findByRole('list', { name: 'Devices' })
    expect(within(list).getAllByRole('button')).toHaveLength(2)
    expect(within(list).getByText('sensor-001')).toBeInTheDocument()

    expect(screen.getByText('Total devices').closest('div')?.parentElement).toHaveTextContent('2')
    expect(screen.getByText('Avg temperature').closest('div')?.parentElement).toHaveTextContent('27.3 °C')
  })

  it('guides the operator to start the simulator when no device has reported', async () => {
    installFetch({ fleet: { status: 200, body: fleetResponse([]) } })

    renderDashboard()

    expect(await screen.findByText('Waiting for the first telemetry message')).toBeInTheDocument()
    expect(screen.getByText('docker compose up simulator')).toBeInTheDocument()
  })

  it('surfaces an API failure with a retry affordance', async () => {
    installFetch({
      fleet: { status: 500, body: { error: { code: 'internal_error', message: 'database unavailable' } } },
    })

    renderDashboard()

    expect(await screen.findByText('Could not load devices')).toBeInTheDocument()
    expect(screen.getByText('database unavailable')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Retry' })).toBeInTheDocument()
  })

  it('marks a device offline once its last reading ages past the threshold', async () => {
    installFetch({
      fleet: {
        status: 200,
        body: fleetResponse([device({ last_seen_at: new Date(Date.now() - 10 * 60_000).toISOString() })]),
      },
    })

    renderDashboard()

    const list = await screen.findByRole('list', { name: 'Devices' })
    expect(within(list).getByText('Offline')).toBeInTheDocument()
    expect(screen.getByText('Online').closest('div')?.parentElement).toHaveTextContent('0')
  })

  it('opens the detail panel with both history charts when a device is selected', async () => {
    installFetch({
      fleet: { status: 200, body: fleetResponse([device()]) },
      history: { status: 200, body: historyResponse('sensor-001', 12) },
    })

    renderDashboard()

    const list = await screen.findByRole('list', { name: 'Devices' })
    await userEvent.click(within(list).getAllByRole('button')[0] as HTMLElement)

    const panel = await screen.findByRole('dialog', { name: 'Details for sensor-001' })

    expect(within(panel).getByText('12.9716, 77.5946')).toBeInTheDocument()
    await waitFor(() => expect(within(panel).getByText('12 readings')).toBeInTheDocument())
    expect(within(panel).getByTestId('chart-temperature')).toBeInTheDocument()
    expect(within(panel).getByTestId('chart-humidity')).toBeInTheDocument()
  })

  it('reports an empty history window instead of an empty chart', async () => {
    installFetch({
      fleet: { status: 200, body: fleetResponse([device()]) },
      history: { status: 200, body: historyResponse('sensor-001', 0) },
    })

    renderDashboard()

    const list = await screen.findByRole('list', { name: 'Devices' })
    await userEvent.click(within(list).getAllByRole('button')[0] as HTMLElement)

    expect(await screen.findByText('No readings in the last hour')).toBeInTheDocument()
  })

  it('closes the detail panel again', async () => {
    installFetch({
      fleet: { status: 200, body: fleetResponse([device()]) },
      history: { status: 200, body: historyResponse('sensor-001', 3) },
    })

    renderDashboard()

    const list = await screen.findByRole('list', { name: 'Devices' })
    await userEvent.click(within(list).getAllByRole('button')[0] as HTMLElement)

    await userEvent.click(await screen.findByRole('button', { name: 'Close device details' }))

    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
  })

  it('selects a device from the map as well as the list', async () => {
    installFetch({
      fleet: { status: 200, body: fleetResponse([device()]) },
      history: { status: 200, body: historyResponse('sensor-001', 3) },
    })

    renderDashboard()

    await userEvent.click(await screen.findByRole('button', { name: 'map:sensor-001' }))

    expect(await screen.findByRole('dialog', { name: 'Details for sensor-001' })).toBeInTheDocument()
  })

  it('switches between the overview and devices views', async () => {
    installFetch({ fleet: { status: 200, body: fleetResponse([device()]) } })

    renderDashboard()

    expect(await screen.findByTestId('device-map')).toBeInTheDocument()

    await userEvent.click(screen.getByRole('button', { name: /Devices/ }))

    expect(screen.queryByTestId('device-map')).not.toBeInTheDocument()
    expect(screen.getByRole('list', { name: 'Devices' })).toBeInTheDocument()
  })
})
