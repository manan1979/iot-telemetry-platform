export const queryKeys = {
  fleet: ['fleet'] as const,
  deviceHistory: (deviceID: string) => ['telemetry', 'history', deviceID] as const,
}
