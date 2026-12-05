import { Suspense, lazy, useMemo, useState } from 'react'

import { useFleet } from '@/api/devices'
import { Card } from '@/components/Card'
import { SkeletonRows } from '@/components/Skeleton'
import { EmptyState, ErrorState } from '@/components/States'
import { SummaryCards } from '@/features/dashboard/SummaryCards'
import { DeviceList } from '@/features/devices/DeviceList'
import { DeviceMap } from '@/features/devices/DeviceMap'
import { useClock } from '@/hooks/useClock'
import { AppShell, type View } from '@/layouts/AppShell'
import { summarizeFleet, withLiveStatus } from '@/utils/telemetry'

// Recharts is only needed once a device is selected, so the charting bundle is
// fetched on demand instead of on first paint.
const DeviceDetailPanel = lazy(() =>
  import('@/features/devices/DeviceDetailPanel').then((module) => ({ default: module.DeviceDetailPanel })),
)

const emptySummary = { total_devices: 0, online_devices: 0, offline_devices: 0, average_temperature_c: null, average_humidity_pct: null }

export function DashboardPage() {
  const [view, setView] = useState<View>('overview')
  const [selectedDeviceID, setSelectedDeviceID] = useState<string | null>(null)

  const now = useClock()
  const fleet = useFleet()

  // Status and averages are recomputed from last_seen_at on every clock tick so
  // a device that goes quiet ages out without waiting for the next refetch.
  const devices = useMemo(() => withLiveStatus(fleet.data?.devices ?? [], now), [fleet.data?.devices, now])
  const summary = useMemo(() => (devices.length > 0 ? summarizeFleet(devices) : emptySummary), [devices])

  const selectedDevice = useMemo(
    () => devices.find((device) => device.device_id === selectedDeviceID) ?? null,
    [devices, selectedDeviceID],
  )

  const listCard = (
    <Card
      title="Devices"
      subtitle={devices.length > 0 ? `${devices.length} registered` : undefined}
      bodyClassName="px-0 py-0"
    >
      {fleet.isPending && <SkeletonRows rows={3} className="px-5 py-4" />}

      {fleet.isError && (
        <div className="px-5 py-4">
          <ErrorState
            title="Could not load devices"
            description={fleet.error instanceof Error ? fleet.error.message : 'Unknown error'}
            action={
              <button
                type="button"
                onClick={() => void fleet.refetch()}
                className="mt-2 rounded-md border border-line bg-surface-raised px-3 py-1.5 text-xs font-semibold text-ink-strong"
              >
                Retry
              </button>
            }
          />
        </div>
      )}

      {fleet.isSuccess && devices.length === 0 && (
        <EmptyState
          title="Waiting for the first telemetry message"
          description={
            <>
              No devices have reported yet. Start the simulator and this list populates within a few seconds:
              <code className="mt-2 block rounded bg-surface-sunken px-2 py-1 font-mono text-[11px] text-ink-strong">
                docker compose up simulator
              </code>
            </>
          }
        />
      )}

      {devices.length > 0 && (
        <DeviceList
          devices={devices}
          selectedDeviceID={selectedDeviceID}
          onSelect={setSelectedDeviceID}
          now={now}
        />
      )}
    </Card>
  )

  return (
    <AppShell view={view} onViewChange={setView} now={now}>
      <div className="space-y-4">
        <SummaryCards summary={summary} loading={fleet.isPending} />

        <div className="flex gap-4">
          <div className="min-w-0 flex-1 space-y-4">
            {view === 'overview' ? (
              <>
                <Card
                  title="Live device map"
                  subtitle="Temperature and humidity update in place as telemetry arrives"
                  bodyClassName="px-4 py-4"
                >
                  <DeviceMap
                    devices={devices}
                    selectedDeviceID={selectedDeviceID}
                    onSelect={setSelectedDeviceID}
                    now={now}
                  />
                </Card>
                {listCard}
              </>
            ) : (
              listCard
            )}
          </div>

          {selectedDevice && (
            // One panel instance for every breakpoint: a docked column on wide
            // screens, an overlay drawer below xl.
            <div className="fixed inset-y-0 right-0 z-30 w-full max-w-md xl:static xl:z-auto xl:w-[420px] xl:max-w-none xl:shrink-0">
              <div className="h-full xl:sticky xl:top-[76px] xl:h-[calc(100vh-108px)] xl:overflow-hidden xl:rounded-xl xl:border xl:border-line">
                <Suspense fallback={<SkeletonRows rows={4} className="h-full bg-surface-raised p-5" />}>
                  <DeviceDetailPanel device={selectedDevice} onClose={() => setSelectedDeviceID(null)} now={now} />
                </Suspense>
              </div>
            </div>
          )}
        </div>
      </div>
    </AppShell>
  )
}
