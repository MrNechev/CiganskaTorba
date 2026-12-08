# Schedules, defaults and notifications

## Schedules

A schedule runs a tool on a timetable with saved parameters. For example, it
can fetch your Instagram "Saved" list every night or update the downloaders
once a week.

**Create one** from the tool's run form: fill it in as for a normal run
(output folder, skip setting, parameters), then click **Schedule…** instead of
**Run**. Give it a name and a time, and save.

The **Schedules** page lists them with the next run time, the last run (with a
link to its job) and any problem. From there you can:

- pause or resume a schedule;
- **Run now**;
- change its name and timing (pencil);
- change its parameters (sliders). This opens the run form in "edit schedule"
  mode: saving there updates the schedule and starts nothing.

### Timing

Use a standard five-field cron expression,
`minute hour day-of-month month day-of-week`:

| Expression | Runs |
|---|---|
| `0 3 * * *` | every day at 03:00 |
| `30 */6 * * *` | every 6 hours at :30 |
| `0 3 * * 1` | Mondays at 03:00 |
| `0 3 1 * *` | on the 1st of every month at 03:00 |
| `@daily`, `@hourly`, `@weekly` | shorthands |
| `@every 12h` | every 12 hours from when the app started (at least `1m`) |

Times use the container's time zone. Set it with `TZ` in `.env`
(e.g. `TZ=Europe/Sofia`); without it the container runs in UTC.

### Things to know

- **No overlap.** If the previous run of a schedule is still queued or running
  when the next one is due, the new run is skipped. The schedule shows
  "skipped … still running". Instagram runs can take hours, so that matters.
- **No catch-up.** Runs that fell due while the app was stopped are not made
  up after a restart. The next one happens at its normal time.
- Scheduled jobs go through the same queue and lanes as manual ones. Their
  trigger is `schedule`, and the job page links back to the schedule.
- Parameters are checked when you save, the same way as for **Run**. A secret
  that is missing then is allowed, because you may add it before the first
  run. When a run can't start (a missing secret, a deleted tool), the reason is
  shown on the schedule.
- Deleting a schedule keeps its jobs in the history.

## Tool defaults and pinned tools

**Settings → Tool defaults** (or the link under the output folder in a run
form) stores, per tool:

- the **default output folder**, pre-filled in the run form. Without one, the
  form uses the folder of the tool's last run;
- the default **Skip already downloaded** scope;
- whether the tool is **pinned**.

Pinned tools appear at the top of the dashboard. **Run again** there repeats
the tool's last run with the same parameters in one click. **Form** opens the
run form.

## Webhook

**Settings → Webhook** makes the app send a `POST` to a URL of your choice when
a job finishes. You can send it for every job or only for failures, where
"failures" means `failed` and `stopped-resumable`. Click **Send a test** to try
the settings before saving them.

### JSON body (default)

```json
{
  "event": "job.finished",
  "text": "✅ YouTube video succeeded (job #12, 1 file, 41s)",
  "url": "https://torba.example.org/jobs/12",
  "job": { "id": 12, "tool": "youtube-video", "status": "succeeded", "exit_code": 0, "...": "..." }
}
```

`job` is the same object as `GET /api/v1/jobs/{id}` (see [API](api.md#job-object)).
`url` is present when **Link base URL** is set; the form fills it in with the
address you opened the app with. The test sends `"event": "test"`.

### Plain text body

With **Body: plain text** the request body is just the `text` line, followed by
the link on a second line. That is what ntfy, Gotify's message endpoints and
many chat webhooks expect. For example, with ntfy:

```
URL:  https://ntfy.example.org/downloads
Body: plain text
```

Each request has a 15-second timeout and is not retried. Failures are written
to the app log (`webhook failed`).
