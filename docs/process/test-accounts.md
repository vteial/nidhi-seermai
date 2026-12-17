[↑ Back to Docs Index](../README.md)

# Test accounts

> Path: `docs/process/test-accounts.md` · Last verified: 2026-12-17
>
> Status: **planned for v1.10.0** (spec decisions 54 and 55, `docs/product/V1X-REFINE.md` section 3.1, items NS-077, NS-078 and NS-087). The Test account at startup (NS-077) is built; the `just try` side (NS-078) and the deploy side with `just test-reseed` (NS-087) are not. Until it is, `just try` and `just try-seed` work as `docs/process/smoke-test.md` describes, with `user@example.invalid`.

Every place the owner tries the app has two accounts: a **main** account that starts empty, and a **test** account that is filled with invented data. That makes it easy to check a new feature on empty data and on a busy ledger without touching the real ledger.

## What exists where

| Where | Main account (empty) | Test account (seeded) |
|---|---|---|
| `just try <PR\|branch\|main>` | `test-user-0@nidhi.invalid` / `passpass` | `test-user-1@nidhi.invalid` / `passpass` |
| Staging (MacBook, `just deploy staging`) | `vteial@gmail.com`, from `env/.env` | `test-user-1@nidhi.invalid` / `passpass` |
| Private (iMac, `just deploy private`) | `vteial@gmail.com`, from `env/.env` | `test-user-1@nidhi.invalid`, password from `env/.env` (optional) |

The main account is never seeded by any command. The test account is seeded automatically on `just try` and after each deploy's health check, and only if it has no entries yet.

All test emails end in `.invalid` so no real mailbox can ever receive anything, and `just validate` keeps checking it.

## How the test account is kept apart

The test user has its **own account** (named "Test", its own default categories), not a second login on the owner's ledger. Every ledger, category, bill, project and tag query is scoped by `account`, so the test data never appears in the main account, and the reverse. A Go test proves it (TA-3).

## Environment keys

| Key | Where it is set | Meaning |
|---|---|---|
| `TEST_USER_EMAIL` | `.env.smoke` (try), `env/.env` (staging, private) | Email of the test user. Optional. |
| `TEST_USER_PASSWORD` | the same files | At least 8 characters. Optional. When either key is unset, no test account is created. |

On private, `env/.env` is mode 600 and never committed. Leave both keys out of it to run without a test account. The server reads these keys at startup and creates the account only if it does not exist; changing them later does not rename or re-password an existing test user.

## Seeding

- `just try` runs `scripts/smoke-seed.py` for `test-user-1` after `/healthz` answers 200. The script authenticates as the app user (never the superuser) over the REST API.
- `just try-seed [port] [flags]` still seeds by hand, for `test-user-1` by default.
- The deploy runs the same script after its health check on staging and, when the keys are set, on private.
- If the account already has entries the script skips and the deploy carries on. A redeploy never changes the test data and never fails because of it.
- The seed covers at least one financial year (April to March) with dates relative to the day it runs.

## Refreshing the test data

Seeded dates do not move after the first run, so "due soon" and "this month" drift. To start again:

```
just test-reseed staging
just test-reseed private
```

The command runs only on the matching machine (the same machine guard as `deploy`), prints the account it will touch, and asks you to type the target name before it deletes anything. It removes the Test account's entries, bills, projects, tags, saved filters and category budgets, and seeds again. It never touches the main account and never runs as part of a deploy.

## What agents may and may not do

- Agents never run `just deploy private`, `just test-reseed private`, `launchctl` or `tailscale`, and never touch `~/prod-home`.
- Agents check the deploy and reseed changes only with `NIDHI_SEERMAI_PROD_HOME` set to a temp folder and `--dry-run` or `scripts/deploy-selftest.sh`.

## Risks to know

- On private the test account shares the database with the real ledger, so its invented entries appear in every whole-database copy: the verified copy each deploy takes, PocketBase's scheduled backups and the offsite iCloud copy. The Settings backup zip is scoped to the signed-in account, so the owner's own zip never contains test data, and a zip taken as the test user contains only test data.
- `passpass` is acceptable only for `just try` and staging. On private the password comes from `env/.env`.
