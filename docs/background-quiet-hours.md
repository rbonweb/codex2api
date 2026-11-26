# Background inspection quiet periods

Add one or more daily quiet periods under Settings, Codex, Quota and scheduling, Probe scheduling, then click "Save quiet hours". The admin page shows and accepts the times in your browser's time zone. The server stores and evaluates them in UTC, independent of the browser and server time zones. The page converts with the zone's current offset, so a period shifts by an hour when daylight saving time changes.

- A period includes its start and excludes its end: 00:00-07:00 pauses from 00:00 and resumes at 07:00.
- Overnight periods such as 23:00-07:00 are supported, overlapping periods are merged, and at most 32 periods are allowed.
- 00:00-24:00 pauses all day; an equal start and end is rejected; an empty list restores round-the-clock inspection.
- The setting is written to the database and applied immediately; it survives restarts. A failed save does not replace the active periods.
- It covers token refresh in the background refresh loop, the smart refresh queue, batch usage and recovery probes, reset-boundary probes, scheduled connection tests, the Codex official usage sync and automatic list backfill.
- Manual refreshes, manual probes, normal model requests and request-triggered authentication recovery keep working. Tasks that already started may finish; queued automatic tasks re-check the period before they start.
- General background inspection resumes when the period ends; the official usage statistics resume at their own next scheduled check, and connection-test slots that fall inside a quiet period are not run later.
- It does not control version sync, auto-consume features, or local log and cache cleanup.

The admin API `PUT /api/admin/settings` accepts, with times in UTC:

```json
{"background_quiet_hours":[{"start":"00:00","end":"07:00"},{"start":"12:00","end":"13:00"}]}
```

`GET /api/admin/settings` returns the same array. Omitting the field keeps the existing setting; an empty array clears it. Both SQLite and PostgreSQL persist it as JSON text in the `background_quiet_hours` column.
