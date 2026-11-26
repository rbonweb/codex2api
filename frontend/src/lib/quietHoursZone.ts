// The server stores and evaluates inspection quiet periods in UTC. The admin page shows
// and accepts them in the browser's time zone, so the editor converts with the zone's
// current offset (minutes east of UTC) when it loads and when it saves.

export type QuietPeriod = { start: string; end: string }

const MINUTES_PER_DAY = 1440

export function shiftQuietTime(value: string, offsetMinutes: number): string {
  const [hours, minutes] = value.split(':').map(Number)
  const total = (((hours * 60 + minutes + offsetMinutes) % MINUTES_PER_DAY) + MINUTES_PER_DAY) % MINUTES_PER_DAY
  return `${String(Math.floor(total / 60)).padStart(2, '0')}:${String(total % 60).padStart(2, '0')}`
}

function isAllDay(period: QuietPeriod): boolean {
  return period.start === '00:00' && period.end === '24:00'
}

function shiftPeriods(periods: QuietPeriod[], offsetMinutes: number): QuietPeriod[] {
  return periods.map(period => isAllDay(period)
    ? period
    : { start: shiftQuietTime(period.start, offsetMinutes), end: shiftQuietTime(period.end, offsetMinutes) })
}

export function quietPeriodsToLocal(periods: QuietPeriod[], offsetMinutes: number): QuietPeriod[] {
  return shiftPeriods(periods, offsetMinutes)
}

export function quietPeriodsToUTC(periods: QuietPeriod[], offsetMinutes: number): QuietPeriod[] {
  return shiftPeriods(periods, -offsetMinutes)
}
