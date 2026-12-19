# Notifications

Aviary tells you when something happens while you're looking elsewhere: an agent replies in another chat, a Code Loop job fails or waits on you, or a scheduled task or workflow finishes or fails. Notifications are controlled from **Settings → Notifications** (gear menu → **Settings** → **Notifications**), and the settings are saved on the server, so every browser and device uses the same ones. Open pages stay in sync: every save, whether from the settings page or an agent's `notification_settings_set` tool, updates every open page right away, and a page also reloads the settings when you return to it, which picks up a change made with `aviary configure notifications`. A page saves only the fields you change there, and the server merges them into the stored settings, so a page left open never undoes a change made elsewhere. If a save fails, because the server refuses it or it never reaches the server, the change is undone on the page and in the browser's copy, and an error toast says so: "Couldn't save notification settings; the change was undone." A failed **Reset to defaults** is reported the same way. You can also edit them from a terminal with `aviary configure notifications`, or the **Notifications** entry in `aviary configure`.

![Settings → Notifications](/screenshots/system-notifications-light.png){.light-only}
![Settings → Notifications](/screenshots/system-notifications-dark.png){.dark-only}

## Where notifications appear

Every notification goes to the **bell** next to the connection icon (in the sidebar footer, the collapsed rail, or the phone header). It shows the unread count; click it for the recent notifications, newest first, with **Mark all read** and **Clear**. Clicking a notification anywhere opens its page: the chat, the Code Loop job card, the task run, or the task.

Each event type also has a delivery style:

| Style | What it does |
| --- | --- |
| **Banner** | A banner across the top of the page, for important events. |
| **Toast** | A small notice in the bottom corner. |
| **System** | A notification from the browser or the installed app, also while Aviary is in the background. Without permission it falls back to a toast. |

A notification for the page you are viewing is never shown; it is marked read instead. While the tab is hidden, notifications that can reach you through the system do.

### System notifications

Turn on **System notifications** and click **Allow notifications…** to grant the browser permission. Browsers only offer this on a secure (HTTPS) connection, which Aviary serves by default. The settings page says when permission is denied, when the browser can't show notifications, or when the page isn't secure; in-app banners and toasts still work in every case. The installed app shows them as well, and clicking one opens its page.

### macOS without a browser

On a Mac, **macOS Notification Center when no browser is open** has the server show notifications itself while no Aviary page is connected. It uses [terminal-notifier](https://github.com/julienXX/terminal-notifier) when it is installed, so clicking a notification opens its page, and `osascript` otherwise. Whether they appear as banners or alerts is set in macOS **System Settings → Notifications**, under terminal-notifier or Script Editor.

## Events

| Section | Event | On by default | Style |
| --- | --- | --- | --- |
| Chats | An agent replied in one of your chats | Yes | Toast |
| Code Loop | A job failed | Yes | Banner |
| Code Loop | A job is blocked or waiting on you | Yes | Banner |
| Code Loop | An issue or Discussion job is done or its pull request merged | No | Toast |
| Code Loop | A scheduled project task run finished | No | Toast |
| Scheduled tasks & workflows | A run with **Send via: Notify** finished | Yes | Toast |
| Scheduled tasks & workflows | A workflow failed | Yes | Toast |
| Scheduled tasks & workflows | A precompiled task's or workflow's compiled script started failing (once per streak) | Yes | Toast |
| Agents & API | Sent by an agent's `notify` tool or the API | Yes | Toast |

Each can be turned off, given another style, or given its own sound. The **Notifications** switch at the top turns everything off at once.

The server raises a **Server settings not applied** error notification, under the **Agents & API** event, when a [config reload](./configuration#live-reload) changes the port, address or TLS and the new settings can't be applied, so it keeps serving on its current address. It links to Settings.

Scheduled project task runs have their own event, so a schedule that runs every few minutes doesn't bury issue jobs and merges. With it on, a run whose summary says nothing changed, such as "main sha unchanged, no release", still stays quiet; a run that opened a pull request or says it published, merged, opened or filed something notifies. A failed scheduled run notifies as **A job failed**. A project task's **Notify when a run finishes** setting (`notify_on_finish`) overrides the event for that task: **Always** notifies every finished run even with the event off, and **Never** stays quiet even with it on.

A burst of events, such as many jobs failing together, doesn't arrive one by one: the same event repeated within a minute counts up on one notification, and after three notifications of one type within 30 seconds the rest arrive together as a single notification that lists them.

## Repeated failures

A scheduled task, workflow or Code Loop job that keeps failing doesn't notify on every run. The first failure notifies as usual; after that, the same failure again only raises the count on its entry in the bell and moves it to the top, such as "×7 · 2m", with no new banner, toast, system notification or sound. Failures count as the same when their error text matches once run IDs, hashes, numbers, times and durations are ignored.

A failure notifies again when:

- the task, workflow or job succeeded in between,
- the error text changed, or
- the suppress window has passed since the last repeat (6 hours by default).

After 5 failures in a row of the same source, one more notification says so, such as "Task bot/release has failed 5 times in a row". For a scheduled task or workflow, its **Pause** button, in the banner and in the bell, pauses it. This notification is sent once per run of failures.

Change both under **Repeated failures** in Settings → Notifications: turn suppression off to be notified of every failure, pick the suppress window, and turn off the in-a-row notification or change how many failures it takes.

## Sound

Sound is **off** by default. Turn it on to pick a sound (chime, bell, ping, pop, marimba or alert, synthesized in the browser, so nothing is downloaded) and a volume; **Play** previews it. Each event type can use the default sound, its own, or none.

## Quiet hours

With **Quiet hours** on, notifications between the **From** and **To** times (in the server's time zone) go to the bell only, with no banner, toast, system notification or sound. When **To** is earlier than **From**, such as `22:00`–`07:00`, quiet hours run past midnight. Equal times, such as `00:00`–`00:00`, mean quiet hours never apply, not that they last all day; to silence notifications all day, turn the **Notifications** switch off instead.

**Test notification** sends a sample through every enabled method. It ignores quiet hours, so it still shows and plays during them.

## Notify from tasks and workflows

Set a scheduled task's or workflow's **Send via** to **Notify** to get its result as a notification, with the run's summary, linking to the run. **Notify on failure only** skips successful runs. In configuration, the targets are `notify` and `notify?failures`:

```yaml
tasks:
  - name: nightly-backup-check
    schedule: "0 6 * * *"
    prompt: "Check last night's backups and report any problems."
    target: notify?failures
```

## Notify from agents and the API

Agents send notifications with the [`notify` tool](/reference/mcp/notifications#notify). Anything else can `POST /api/notifications` with the bearer token and a JSON body with `title` (required), `body`, `severity` (`info`, `success`, `warning` or `error`) and `link` (a path in the web UI):

```sh
curl -k -X POST https://localhost:16677/api/notifications \
  -H "Authorization: Bearer $(cat ~/.config/aviary/token)" \
  -d '{"title":"Deploy finished","body":"v2.3 is live","severity":"success"}'
```

`GET /api/notifications` lists the history, `POST /api/notifications/read` marks notifications read (`{"ids": [...]}`, or all with no IDs), and `DELETE /api/notifications` clears it. The settings are read and written at `/api/preferences/notifications` (`GET`, `PUT`, and `DELETE` to reset), or with the `notification_settings_get` and `notification_settings_set` tools. `PUT` takes a JSON object and merges it into the current settings: fields and event types it leaves out keep their values, so `{"sound":{"enabled":true}}` turns sound on and changes nothing else. A body that is not an object, or has a value the settings page does not offer (an unknown sound, delivery style or event type, a volume outside 0–100, or a quiet-hours time that is not `HH:MM`), gets `400` and saves nothing.
