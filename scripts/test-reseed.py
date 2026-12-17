#!/usr/bin/env python3
# test-reseed.py — wipe ONLY the Test account's data and re-seed it via smoke-seed.py.
# Uses only the Python 3.9+ standard library. No pip installs.
# Targets the app's own REST API on loopback; no direct database access.
"""
Usage:
    NS_RESEED_ADMIN_EMAIL=... NS_RESEED_ADMIN_PASSWORD=... \\
    NS_SEED_USER_EMAIL=test-user-1@nidhi.invalid NS_SEED_USER_PASSWORD=... \\
        python3 scripts/test-reseed.py --base http://127.0.0.1:8190 --plan

    NS_RESEED_ADMIN_EMAIL=... NS_RESEED_ADMIN_PASSWORD=... \\
    NS_SEED_USER_EMAIL=test-user-1@nidhi.invalid NS_SEED_USER_PASSWORD=... \\
        python3 scripts/test-reseed.py --base http://127.0.0.1:8190 --yes-wipe

Options:
    --base      Base URL of the running server (must be 127.0.0.1 or localhost).
    --plan      Read-only: print the Test account id and collection counts, then exit 0.
    --yes-wipe  Wipe ONLY the Test account's records (never users or accounts),
                verify all other accounts are untouched, and run smoke-seed.py.

Credentials come ONLY from environment variables (no password flags):
    NS_RESEED_ADMIN_EMAIL, NS_RESEED_ADMIN_PASSWORD  (PocketBase superuser)
    NS_SEED_USER_EMAIL, NS_SEED_USER_PASSWORD        (the Test account user)
"""

from __future__ import annotations

import argparse
import json
import os
import subprocess
import sys
import urllib.error
import urllib.parse
import urllib.request

# Every collection in migrations/ with an `account` relation field.
SNAPSHOT_COLLECTIONS = (
    "ledger_entries",
    "recurring_bills",
    "saved_filters",
    "projects",
    "tags",
    "categories",
    "users",
)

# Deletable collections in foreign-key-safe order (never users or accounts).
WIPE_DELETE_ORDER = (
    "ledger_entries",
    "recurring_bills",
    "saved_filters",
    "projects",
    "tags",
)

# Must match internal/seed/seed.go DefaultCategories.
DEFAULT_CATEGORIES = frozenset({
    "Food & Dining",
    "Groceries",
    "Transport",
    "Bills & Utilities",
    "Rent",
    "Shopping",
    "Health",
    "Entertainment",
    "Education",
    "Other",
})


def _request(method: str, url: str, body: dict | None = None, token: str = "") -> dict:
    data = json.dumps(body).encode() if body is not None else None
    headers = {"Content-Type": "application/json"}
    if token:
        headers["Authorization"] = f"Bearer {token}"
    req = urllib.request.Request(url, data=data, headers=headers, method=method)
    try:
        with urllib.request.urlopen(req) as resp:
            raw = resp.read()
            return json.loads(raw) if raw else {}
    except urllib.error.HTTPError as exc:
        raw = exc.read().decode(errors="replace")
        truncated = raw[:400] + ("…" if len(raw) > 400 else "")
        print(
            f"ERROR: HTTP {exc.code} {exc.reason} from {method} {url}\n{truncated}",
            file=sys.stderr,
        )
        sys.exit(1)
    except urllib.error.URLError as exc:
        print(f"ERROR: cannot reach {url}: {exc.reason}", file=sys.stderr)
        sys.exit(1)


def get(url: str, token: str) -> dict:
    return _request("GET", url, token=token)


def post(url: str, body: dict, token: str = "") -> dict:
    return _request("POST", url, body=body, token=token)


def patch(url: str, body: dict, token: str) -> dict:
    return _request("PATCH", url, body=body, token=token)


def delete(url: str, token: str) -> None:
    _request("DELETE", url, token=token)


def require_env(name: str) -> str:
    val = os.environ.get(name, "").strip()
    if not val:
        print(f"ERROR: environment variable {name} must be set.", file=sys.stderr)
        sys.exit(1)
    return val


def count_for_filter(base: str, collection: str, flt: str, token: str) -> int:
    q = urllib.parse.quote(flt)
    resp = get(f"{base}/api/collections/{collection}/records?filter={q}&perPage=1&fields=id", token)
    return int(resp.get("totalItems", 0))


def list_all(base: str, collection: str, flt: str, token: str) -> list[dict]:
    items: list[dict] = []
    page = 1
    q = urllib.parse.quote(flt) if flt else ""
    while True:
        qs = f"perPage=200&page={page}"
        if q:
            qs = f"filter={q}&{qs}"
        resp = get(f"{base}/api/collections/{collection}/records?{qs}", token)
        batch = resp.get("items", [])
        items.extend(batch)
        if page >= int(resp.get("totalPages", 1)):
            break
        page += 1
    return items


def snapshot_counts(base: str, token: str, account_id: str) -> tuple[dict[str, int], dict[str, int]]:
    test_counts: dict[str, int] = {}
    other_counts: dict[str, int] = {}
    for col in SNAPSHOT_COLLECTIONS:
        test_counts[col] = count_for_filter(base, col, f"account='{account_id}'", token)
        other_counts[col] = count_for_filter(base, col, f"account!='{account_id}'", token)
    return test_counts, other_counts


def print_counts(label: str, counts: dict[str, int]) -> None:
    print(f"{label}:")
    for col in SNAPSHOT_COLLECTIONS:
        print(f"  {col}: {counts[col]}")


def safety_gate(base: str, admin_token: str, account_id: str) -> None:
    """Verify account_id is the sole Test account and at least one other account exists."""
    acc = get(
        f"{base}/api/collections/accounts/records/{urllib.parse.quote(account_id, safe='')}",
        admin_token,
    )
    acc_type = acc.get("type", "")
    acc_name = acc.get("name", "")
    if acc_type != "test" or acc_name != "Test":
        print(
            f"REFUSED: account {account_id} has type={acc_type!r}, name={acc_name!r}; "
            "expected type='test' and name='Test'. Nothing was written.",
            file=sys.stderr,
        )
        sys.exit(3)

    all_accounts = list_all(base, "accounts", "", admin_token)
    test_accounts = [a for a in all_accounts if a.get("type") == "test"]
    other_accounts = [a for a in all_accounts if a.get("type") != "test"]
    if len(test_accounts) != 1:
        print(
            f"REFUSED: expected exactly 1 account of type 'test', found {len(test_accounts)}. "
            "Nothing was written.",
            file=sys.stderr,
        )
        sys.exit(3)
    if len(other_accounts) < 1:
        print(
            "REFUSED: expected at least 1 non-test account alongside the Test account, found 0. "
            "Nothing was written.",
            file=sys.stderr,
        )
        sys.exit(3)


def wipe_test_account(base: str, admin_token: str, account_id: str) -> None:
    """Delete Test account data in dependency order and reset default categories."""
    for col in WIPE_DELETE_ORDER:
        records = list_all(base, col, f"account='{account_id}'", admin_token)
        for rec in records:
            if rec.get("account") != account_id:
                print(
                    f"ERROR: record {col}/{rec.get('id')} has account={rec.get('account')!r}, "
                    f"expected {account_id!r}; aborting.",
                    file=sys.stderr,
                )
                sys.exit(4)
            delete(f"{base}/api/collections/{col}/records/{rec['id']}", admin_token)
        print(f"  deleted {len(records)} from {col}")

    categories = list_all(base, "categories", f"account='{account_id}'", admin_token)
    deleted_cats = 0
    reset_cats = 0
    for cat in categories:
        if cat.get("account") != account_id:
            print(
                f"ERROR: record categories/{cat.get('id')} has account={cat.get('account')!r}, "
                f"expected {account_id!r}; aborting.",
                file=sys.stderr,
            )
            sys.exit(4)
        if cat.get("name") not in DEFAULT_CATEGORIES:
            delete(f"{base}/api/collections/categories/records/{cat['id']}", admin_token)
            deleted_cats += 1
        else:
            patch(
                f"{base}/api/collections/categories/records/{cat['id']}",
                {"archived": False, "monthly_budget_minor": 0},
                admin_token,
            )
            reset_cats += 1
    print(f"  deleted {deleted_cats} non-default categories; reset {reset_cats} default categories")


def main() -> None:
    parser = argparse.ArgumentParser(
        description=__doc__,
        formatter_class=argparse.RawDescriptionHelpFormatter,
    )
    parser.add_argument("--base", required=True, help="Base URL, e.g. http://127.0.0.1:8190")
    mode = parser.add_mutually_exclusive_group(required=True)
    mode.add_argument("--plan", action="store_true", help="Read-only: print account and counts, then exit")
    mode.add_argument("--yes-wipe", action="store_true", help="Wipe Test account data and re-seed")
    args = parser.parse_args()

    base = args.base.rstrip("/")
    parsed = urllib.parse.urlparse(base)
    if parsed.hostname not in ("127.0.0.1", "localhost"):
        print(
            f"ERROR: --base hostname must be 127.0.0.1 or localhost, got '{parsed.hostname}'.\n"
            "test-reseed.py must only run against a local server.",
            file=sys.stderr,
        )
        sys.exit(1)

    admin_email = require_env("NS_RESEED_ADMIN_EMAIL")
    admin_password = require_env("NS_RESEED_ADMIN_PASSWORD")
    user_email = require_env("NS_SEED_USER_EMAIL")
    user_password = require_env("NS_SEED_USER_PASSWORD")

    # 1. Authenticate as the Test user and as the superuser.
    user_auth = post(
        f"{base}/api/collections/users/auth-with-password",
        {"identity": user_email, "password": user_password},
    )
    account_id: str = user_auth["record"].get("account", "")
    if not account_id or any(ch in account_id for ch in "'\"\\"):
        print("ERROR: authenticated user has missing or invalid account id.", file=sys.stderr)
        sys.exit(1)

    admin_auth = post(
        f"{base}/api/collections/_superusers/auth-with-password",
        {"identity": admin_email, "password": admin_password},
    )
    admin_token: str = admin_auth["token"]

    # 2. Safety gate before any write.
    safety_gate(base, admin_token, account_id)

    # 3. Snapshot record counts.
    test_before, other_before = snapshot_counts(base, admin_token, account_id)

    # 4. --plan: print and exit 0 without writing.
    print(f"Test account: {user_email} (account_id={account_id})")
    print_counts("Test account counts", test_before)
    print_counts("Other accounts counts (untouched)", other_before)
    if args.plan:
        return

    # 5. --yes-wipe: delete Test account data and reset default categories.
    print("Wiping Test account data...")
    wipe_test_account(base, admin_token, account_id)

    # 6. Re-snapshot other accounts and verify nothing changed outside the Test account.
    _, other_after = snapshot_counts(base, admin_token, account_id)
    diffs = [
        f"{col}: {other_before[col]} -> {other_after[col]}"
        for col in SNAPSHOT_COLLECTIONS
        if other_before[col] != other_after[col]
    ]
    if diffs:
        print(
            "ERROR: OTHER ACCOUNTS COUNTS CHANGED DURING WIPE; ABORTING SEED: " + ", ".join(diffs),
            file=sys.stderr,
        )
        sys.exit(4)

    # 7. Seed using scripts/smoke-seed.py in the same directory with the same Python interpreter.
    smoke_seed = os.path.join(os.path.dirname(os.path.abspath(__file__)), "smoke-seed.py")
    if not os.path.isfile(smoke_seed):
        print(f"ERROR: smoke-seed.py not found at {smoke_seed}", file=sys.stderr)
        sys.exit(1)

    print("Re-seeding Test account...")
    res = subprocess.run([sys.executable, smoke_seed, "--base", base], check=False)
    if res.returncode != 0:
        print(f"ERROR: smoke-seed.py failed with exit code {res.returncode}", file=sys.stderr)
        sys.exit(res.returncode)

    test_after, _ = snapshot_counts(base, admin_token, account_id)
    print_counts("New Test account counts", test_after)


if __name__ == "__main__":
    main()
