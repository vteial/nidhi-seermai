[↑ Back to Docs Index](../README.md)

# Run Nidhi Seermai at macOS Login (`launchd`)

> For the managed setup (`just deploy private`, which writes the plist and runs `launchctl` for you), see [deploy.md](deploy.md). This page is the manual alternative.

Optional V1 convenience setup (spec §8) to start Nidhi Seermai automatically when you sign in to macOS, keep it running in the background, and bind only to `127.0.0.1`.

## 1. Prerequisites

1. Build the binary once (or place your release binary at a fixed path):

   ```sh
   go build -o bin/nidhi-seermai ./cmd/server
   ```

2. Recommended: complete first-run seeding interactively once in a terminal (see `README.md` Quickstart) so `pb_data/` already holds your superuser, app user, and default categories. That way, **no passwords or credential variables ever live in the plist file**.
3. Create the log directory before loading the agent (`launchd` does not create missing parent folders for log files):

   ```sh
   mkdir -p ~/Library/Logs/nidhi-seermai
   ```

## 2. Create the LaunchAgent plist

Save the file below as `~/Library/LaunchAgents/local.nidhi-seermai.plist`.

`launchd` does **not** expand `~` or `$HOME`, so replace every `/path/to/...` placeholder with the real absolute path on your Mac (for example `/path/to/nidhi-seermai` and `/path/to/home`). Do not commit a filled-in plist to the repo.

```xml
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN"
  "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key>
  <string>local.nidhi-seermai</string>

  <key>ProgramArguments</key>
  <array>
    <string>/path/to/nidhi-seermai/bin/nidhi-seermai</string>
  </array>

  <key>WorkingDirectory</key>
  <string>/path/to/nidhi-seermai</string>

  <key>RunAtLoad</key>
  <true/>

  <key>KeepAlive</key>
  <true/>

  <key>EnvironmentVariables</key>
  <dict>
    <key>BIND</key>
    <string>127.0.0.1</string>
    <key>PORT</key>
    <string>8090</string>
    <key>PB_DATA_DIR</key>
    <string>/path/to/nidhi-seermai/pb_data</string>
    <key>AUTH_MODE</key>
    <string>single</string>
    <key>APP_TZ</key>
    <string>Asia/Kolkata</string>
    <key>AI_MODE</key>
    <string>rules</string>
  </dict>

  <key>StandardOutPath</key>
  <string>/path/to/home/Library/Logs/nidhi-seermai/stdout.log</string>

  <key>StandardErrorPath</key>
  <string>/path/to/home/Library/Logs/nidhi-seermai/stderr.log</string>
</dict>
</plist>
```

### First-run credentials note

If you prefer seeding on the very first `launchd` start instead of running once in a terminal, you may temporarily add `ADMIN_EMAIL` (`admin@example.invalid`), `ADMIN_PASSWORD` (`REPLACE_WITH_ADMIN_PASSWORD`), `USER_EMAIL` (`user@example.invalid`), and `USER_PASSWORD` (`REPLACE_WITH_USER_PASSWORD`) inside `EnvironmentVariables`, restrict permissions (`chmod 600 ~/Library/LaunchAgents/local.nidhi-seermai.plist`), start the agent once, and then remove those four keys from the plist (credentials are ignored once the superuser and app user exist).

Check XML syntax before loading:

```sh
plutil -lint ~/Library/LaunchAgents/local.nidhi-seermai.plist
```

## 3. Load, check, and unload

Load and start the agent immediately (and automatically on future logins):

```sh
launchctl bootstrap "gui/$(id -u)" ~/Library/LaunchAgents/local.nidhi-seermai.plist
```

Check that `launchd` is running it and the HTTP server answers `/healthz`:

```sh
launchctl print "gui/$(id -u)/local.nidhi-seermai"
curl -fsS http://127.0.0.1:8090/healthz
```

Expected `/healthz` output: `{"status":"ok"}`.

Stop and unload the agent (needed before backing up `pb_data` or replacing the binary):

```sh
launchctl bootout "gui/$(id -u)/local.nidhi-seermai"
```

After editing the plist, boot out first, run `plutil -lint`, and bootstrap again.

## 4. Where logs go

- **Application logs (JSON to stdout):** `/path/to/home/Library/Logs/nidhi-seermai/stdout.log`
- **Process stderr / panics:** `/path/to/home/Library/Logs/nidhi-seermai/stderr.log`

Follow logs live:

```sh
tail -f ~/Library/Logs/nidhi-seermai/stdout.log ~/Library/Logs/nidhi-seermai/stderr.log
```

## 5. Update the binary

Because `KeepAlive` is enabled, stop the LaunchAgent before swapping the binary or backing up `pb_data`:

1. Build the new binary to a staging path so the running process is not overwritten mid-build:

   ```sh
   go build -o bin/nidhi-seermai.new ./cmd/server
   ```

2. Stop the running agent:

   ```sh
   launchctl bootout "gui/$(id -u)/local.nidhi-seermai"
   ```

3. Back up `pb_data` before upgrading (see [`backup-restore.md`](backup-restore.md)).
4. Replace the binary and make sure it is executable:

   ```sh
   mv bin/nidhi-seermai.new bin/nidhi-seermai
   chmod +x bin/nidhi-seermai
   ```

5. Start the agent again and verify `/healthz`:

   ```sh
   launchctl bootstrap "gui/$(id -u)" ~/Library/LaunchAgents/local.nidhi-seermai.plist
   curl -fsS http://127.0.0.1:8090/healthz
   ```
