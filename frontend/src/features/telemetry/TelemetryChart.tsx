import { useMemo } from 'react'
import {
  CartesianGrid,
  Line,
  LineChart,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
  type TooltipProps,
} from 'recharts'

import type { TelemetryReading } from '@/types/telemetry'
import { formatClockTime } from '@/utils/format'

type Metric = 'temperature' | 'humidity'

interface TelemetryChartProps {
  readings: TelemetryReading[]
  metric: Metric
}

interface ChartPoint {
  t: number
  value: number
}

const metricConfig: Record<Metric, { color: string; unit: string; label: string; domainPadding: number }> = {
  temperature: { color: '#d9731a', unit: '°C', label: 'Temperature', domainPadding: 1 },
  humidity: { color: '#1d7fa8', unit: '%', label: 'Humidity', domainPadding: 2 },
}

function ChartTooltip({ active, payload, unit, label }: TooltipProps<number, string> & { unit: string; label: string }) {
  if (!active || !payload?.length) return null

  const point = payload[0]?.payload as ChartPoint | undefined
  if (!point) return null

  return (
    <div className="rounded-md border border-line bg-surface-raised px-3 py-2 shadow-card">
      <p className="text-[11px] text-ink-muted">{formatClockTime(new Date(point.t).toISOString())}</p>
      <p className="text-sm font-semibold tabular-nums text-ink-strong">
        {point.value.toFixed(1)} {unit}
      </p>
      <p className="text-[11px] text-ink-faint">{label}</p>
    </div>
  )
}

export function TelemetryChart({ readings, metric }: TelemetryChartProps) {
  const { color, unit, label, domainPadding } = metricConfig[metric]

  const points = useMemo<ChartPoint[]>(
    () =>
      readings.map((reading) => ({
        t: new Date(reading.timestamp).getTime(),
        value: metric === 'temperature' ? reading.temperature_c : reading.humidity_pct,
      })),
    [metric, readings],
  )

  const domain = useMemo<[number, number]>(() => {
    if (points.length === 0) return [0, 1]

    const values = points.map((point) => point.value)
    return [
      Math.floor(Math.min(...values) - domainPadding),
      Math.ceil(Math.max(...values) + domainPadding),
    ]
  }, [domainPadding, points])

  return (
    <div className="h-48 w-full" data-testid={`chart-${metric}`}>
      <ResponsiveContainer width="100%" height="100%">
        <LineChart data={points} margin={{ top: 8, right: 12, bottom: 4, left: -16 }}>
          <CartesianGrid stroke="#e3e6ec" strokeDasharray="3 3" vertical={false} />
          <XAxis
            dataKey="t"
            type="number"
            scale="time"
            domain={['dataMin', 'dataMax']}
            tickFormatter={(value: number) => formatClockTime(new Date(value).toISOString())}
            tick={{ fontSize: 11, fill: '#8d95a5' }}
            stroke="#cfd4de"
            minTickGap={40}
          />
          <YAxis
            domain={domain}
            tick={{ fontSize: 11, fill: '#8d95a5' }}
            stroke="#cfd4de"
            width={48}
            tickFormatter={(value: number) => `${value}${unit}`}
          />
          <Tooltip content={<ChartTooltip unit={unit} label={label} />} />
          <Line
            type="monotone"
            dataKey="value"
            stroke={color}
            strokeWidth={2}
            dot={false}
            activeDot={{ r: 3 }}
            isAnimationActive={false}
            name={label}
          />
        </LineChart>
      </ResponsiveContainer>
    </div>
  )
}
