import assert from 'node:assert/strict'
import test from 'node:test'
import { quietPeriodsToLocal, quietPeriodsToUTC, shiftQuietTime } from './quietHoursZone.ts'

test('shiftQuietTime moves times across midnight in both directions', () => {
  assert.equal(shiftQuietTime('23:00', 480), '07:00')
  assert.equal(shiftQuietTime('07:00', -480), '23:00')
  assert.equal(shiftQuietTime('10:30', 0), '10:30')
  assert.equal(shiftQuietTime('09:15', -330), '03:45')
  assert.equal(shiftQuietTime('24:00', 480), '08:00')
})

test('quiet periods convert from UTC to the browser zone and back', () => {
  const utc = [{ start: '23:00', end: '07:00' }, { start: '12:00', end: '13:30' }]
  const local = quietPeriodsToLocal(utc, 480)
  assert.deepEqual(local, [{ start: '07:00', end: '15:00' }, { start: '20:00', end: '21:30' }])
  assert.deepEqual(quietPeriodsToUTC(local, 480), utc)
})

test('an all-day period stays all-day in every zone', () => {
  const allDay = [{ start: '00:00', end: '24:00' }]
  assert.deepEqual(quietPeriodsToLocal(allDay, 540), allDay)
  assert.deepEqual(quietPeriodsToUTC(allDay, -420), allDay)
})

test('a period ending at local midnight keeps distinct start and end in UTC', () => {
  assert.deepEqual(quietPeriodsToUTC([{ start: '22:00', end: '24:00' }], 120), [{ start: '20:00', end: '22:00' }])
})
