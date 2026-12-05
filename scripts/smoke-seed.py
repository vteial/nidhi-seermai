#!/usr/bin/env python3
# smoke-seed.py — seed ~30 invented expense entries for local branch testing.
# Uses only the Python 3.9+ standard library. No pip installs.
# Targets the app's own REST API; no direct database access.
# All credentials and amounts are FAKE and invented.
"""
Usage:
    python3 scripts/smoke-seed.py --base http://127.0.0.1:8091
    python3 scripts/smoke-seed.py --base http://127.0.0.1:8091 --force

Options:
    --base    Base URL of the running server (must be 127.0.0.1 or localhost).
    --force   Re-seed even if ledger entries already exist for this user.
"""

import argparse
import json
import sys
import urllib.error
import urllib.parse
import urllib.request
from datetime import date, datetime, timedelta, timezone
from zoneinfo import ZoneInfo

TZ = ZoneInfo("Asia/Kolkata")


# ---------------------------------------------------------------------------
# HTTP helpers
# ---------------------------------------------------------------------------

def _request(method: str, url: str, body=None, token: str = "") -> dict:
    data = json.dumps(body).encode() if body is not None else None
    headers = {"Content-Type": "application/json"}
    if token:
        headers["Authorization"] = f"Bearer {token}"
    req = urllib.request.Request(url, data=data, headers=headers, method=method)
    try:
        with urllib.request.urlopen(req) as resp:
            return json.loads(resp.read())
    except urllib.error.HTTPError as exc:
        raw = exc.read().decode(errors="replace")
        # Never print the token or passwords; truncate payload for readability.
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


def post(url: str, body: dict, token: str) -> dict:
    return _request("POST", url, body=body, token=token)


def patch(url: str, body: dict, token: str) -> dict:
    return _request("PATCH", url, body=body, token=token)


# ---------------------------------------------------------------------------
# Entry point
# ---------------------------------------------------------------------------

def main() -> None:
    parser = argparse.ArgumentParser(
        description=__doc__,
        formatter_class=argparse.RawDescriptionHelpFormatter,
    )
    parser.add_argument("--base", required=True, help="Base URL, e.g. http://127.0.0.1:8091")
    parser.add_argument("--user-email", default=None, help="App user email (overrides env)")
    parser.add_argument("--user-password", default=None, help="App user password (overrides env)")
    parser.add_argument("--force", action="store_true", help="Seed even if entries already exist")
    args = parser.parse_args()

    base = args.base.rstrip("/")

    # Safety: only allow localhost targets.
    parsed = urllib.parse.urlparse(base)
    if parsed.hostname not in ("127.0.0.1", "localhost"):
        print(
            f"ERROR: --base hostname must be 127.0.0.1 or localhost, got '{parsed.hostname}'.\n"
            "This script seeds invented data and must only run against a local test server.",
            file=sys.stderr,
        )
        sys.exit(1)

    # Credentials: prefer CLI args, then .env.smoke, then .env.
    user_email = args.user_email
    user_password = args.user_password
    if not user_email or not user_password:
        for env_file in (".env.smoke", ".env"):
            try:
                with open(env_file) as fh:
                    for line in fh:
                        line = line.strip()
                        if line.startswith("#") or "=" not in line:
                            continue
                        k, _, v = line.partition("=")
                        k = k.strip()
                        v = v.strip()
                        if k == "USER_EMAIL" and not user_email:
                            user_email = v
                        if k == "USER_PASSWORD" and not user_password:
                            user_password = v
                if user_email and user_password:
                    break
            except FileNotFoundError:
                continue

    if not user_email or not user_password:
        print(
            "ERROR: USER_EMAIL and USER_PASSWORD must be set in .env.smoke, .env, "
            "or via --user-email / --user-password.",
            file=sys.stderr,
        )
        sys.exit(1)

    # Authenticate as the app user (never the superuser).
    print("Authenticating as app user…")
    auth_resp = post(
        f"{base}/api/collections/users/auth-with-password",
        {"identity": user_email, "password": user_password},
        token="",
    )
    token: str = auth_resp["token"]
    user_id: str = auth_resp["record"]["id"]
    account_id: str = auth_resp["record"].get("account", "")
    if not account_id:
        print(
            "ERROR: authenticated user has no 'account' field. "
            "Is this a fresh database with a seeded user?",
            file=sys.stderr,
        )
        sys.exit(1)
    # Do NOT print the token.
    print(f"Authenticated. user_id={user_id}  account_id={account_id}")

    # Check whether the account already has entries.
    existing_resp = get(
        f"{base}/api/collections/ledger_entries/records"
        f"?filter=account%3D%27{account_id}%27&perPage=1",
        token,
    )
    existing_count: int = existing_resp.get("totalItems", 0)
    if existing_count > 0 and not args.force:
        print(
            f"ERROR: account already has {existing_count} ledger entry/entries. "
            "Pass --force to seed anyway.",
            file=sys.stderr,
        )
        sys.exit(1)
    if existing_count > 0 and args.force:
        print(f"Note: account already has {existing_count} entries; --force given, continuing.")

    # Fetch categories for this account.
    cats_resp = get(
        f"{base}/api/collections/categories/records"
        f"?perPage=200&filter=account%3D%27{account_id}%27",
        token,
    )
    cat_map: dict[str, str] = {r["name"]: r["id"] for r in cats_resp.get("items", [])}
    print(f"Found categories: {list(cat_map.keys())}")

    if not cat_map:
        print(
            "ERROR: no categories found for this account. "
            "category is required; ensure the server seeded default categories.",
            file=sys.stderr,
        )
        sys.exit(1)

    def cat(name: str) -> str:
        """Return the category id for name, falling back to 'Other', then the first available."""
        return cat_map.get(name, cat_map.get("Other", next(iter(cat_map.values()))))

    # Build ~32 invented expenses spread over three months (Asia/Kolkata).
    # today is evaluated in the local system time zone, then we format as a date string.
    today = date.today()

    def month_start(months_back: int) -> date:
        y, m = today.year, today.month - months_back
        while m <= 0:
            m += 12
            y -= 1
        return date(y, m, 1)

    def clamp(d: date) -> date:
        """Do not create entries in the future."""
        return min(d, today)

    def fmt_date(d: date) -> str:
        """PocketBase date field format."""
        return d.strftime("%Y-%m-%d 00:00:00.000Z")

    m0_start = month_start(0)
    m1_start = month_start(1)
    m2_start = month_start(2)

    # Schema:
    #   occurred_on  DateField, required
    #   note         TextField (not "notes")
    #   payment_method SelectField: cash | card | upi | other  (blank = not set)
    #   amount_minor  NumberField, int, paise.  No floats in money math.
    #   category     RelationField, required
    #   direction    SelectField: out | in
    #   currency     TextField
    #   source       SelectField: manual
    #   created_by   RelationField (users)
    #   account      RelationField (accounts)
    #
    # 125000.50 rupees = 12500050 paise  (exercises lakh/crore grouping)
    entries = [
        # ----- month-2 (3+ entries so a summary has several categories) -----
        dict(
            occurred_on=fmt_date(clamp(m2_start + timedelta(days=1))),
            amount_minor=45000,       # ₹450.00
            category=cat("Food & Dining"),
            payment_method="upi",
            note="Lunch with colleagues",
        ),
        dict(
            occurred_on=fmt_date(clamp(m2_start + timedelta(days=5))),
            amount_minor=120000,      # ₹1,200.00
            category=cat("Transport"),
            payment_method="cash",
            note="Auto fare",
        ),
        dict(
            occurred_on=fmt_date(clamp(m2_start + timedelta(days=10))),
            amount_minor=299900,      # ₹2,999.00
            category=cat("Shopping"),
            payment_method="card",
            note="Shirt and trousers",
        ),
        dict(
            occurred_on=fmt_date(clamp(m2_start + timedelta(days=15))),
            amount_minor=55050,       # ₹550.50 — amount with paise
            category=cat("Food & Dining"),
            payment_method="other",   # exercises "other" payment method
            note="Groceries 50% sale",  # literal % in note
        ),
        dict(
            occurred_on=fmt_date(clamp(m2_start + timedelta(days=20))),
            amount_minor=800000,      # ₹8,000.00
            category=cat("Bills & Utilities"),
            payment_method="",        # blank payment method
            note="Electricity bill",
        ),
        # ----- month-1 (3+ entries) -----
        dict(
            occurred_on=fmt_date(clamp(m1_start + timedelta(days=2))),
            amount_minor=35000,       # ₹350.00
            category=cat("Food & Dining"),
            payment_method="upi",
            note="Coffee shop",
        ),
        dict(
            occurred_on=fmt_date(clamp(m1_start + timedelta(days=4))),
            amount_minor=12500050,    # ₹1,25,000.50 — exercises lakh grouping
            category=cat("Shopping"),
            payment_method="card",
            note="Laptop purchase",
        ),
        dict(
            occurred_on=fmt_date(clamp(m1_start + timedelta(days=6))),
            amount_minor=15000,       # ₹150.00
            category=cat("Transport"),
            payment_method="cash",
            note="Bus pass top-up",
        ),
        dict(
            occurred_on=fmt_date(clamp(m1_start + timedelta(days=8))),
            amount_minor=500000,      # ₹5,000.00
            category=cat("Health"),
            payment_method="other",
            note="Doctor consultation",
        ),
        dict(
            occurred_on=fmt_date(clamp(m1_start + timedelta(days=12))),
            amount_minor=78900,       # ₹789.00 — note with literal % and _
            category=cat("Food & Dining"),
            payment_method="upi",
            note="Restaurant 10% off — special_menu",
        ),
        dict(
            occurred_on=fmt_date(clamp(m1_start + timedelta(days=14))),
            amount_minor=200000,      # ₹2,000.00
            category=cat("Other"),
            payment_method="",
            note="Miscellaneous household items",
        ),
        # ----- current month: 26+ entries so "Load more" appears -----
        dict(
            occurred_on=fmt_date(clamp(m0_start + timedelta(days=0))),
            amount_minor=25000,
            category=cat("Food & Dining"),
            payment_method="upi",
            note="Morning tea and snacks",
        ),
        dict(
            occurred_on=fmt_date(clamp(m0_start + timedelta(days=0))),
            amount_minor=18000,
            category=cat("Transport"),
            payment_method="cash",
            note="Rickshaw to market",
        ),
        dict(
            occurred_on=fmt_date(clamp(m0_start + timedelta(days=1))),
            amount_minor=145000,
            category=cat("Groceries"),
            payment_method="upi",
            note="Weekly groceries",
        ),
        dict(
            occurred_on=fmt_date(clamp(m0_start + timedelta(days=2))),
            amount_minor=60000,
            category=cat("Bills & Utilities"),
            payment_method="other",
            note="Internet bill",
        ),
        dict(
            occurred_on=fmt_date(clamp(m0_start + timedelta(days=3))),
            amount_minor=12000,
            category=cat("Transport"),
            payment_method="upi",
            note="Metro card recharge",
        ),
        dict(
            occurred_on=fmt_date(clamp(m0_start + timedelta(days=4))),
            amount_minor=55000,
            category=cat("Food & Dining"),
            payment_method="card",
            note="Dinner out",
        ),
        dict(
            occurred_on=fmt_date(clamp(m0_start + timedelta(days=5))),
            amount_minor=990000,
            category=cat("Health"),
            payment_method="other",
            note="Pharmacy medicines",
        ),
        dict(
            occurred_on=fmt_date(clamp(m0_start + timedelta(days=6))),
            amount_minor=750000,
            category=cat("Shopping"),
            payment_method="card",
            note="Household essentials",
        ),
        dict(
            occurred_on=fmt_date(clamp(m0_start + timedelta(days=7))),
            amount_minor=10000,
            category=cat("Transport"),
            payment_method="cash",
            note="Parking fee",
        ),
        dict(
            occurred_on=fmt_date(clamp(m0_start + timedelta(days=8))),
            amount_minor=38000,
            category=cat("Food & Dining"),
            payment_method="upi",
            note="Canteen lunch",
        ),
        dict(
            occurred_on=fmt_date(clamp(m0_start + timedelta(days=9))),
            amount_minor=500,         # ₹5.00 — very small amount
            category=cat("Other"),
            payment_method="",
            note="",
        ),
        dict(
            occurred_on=fmt_date(clamp(m0_start + timedelta(days=10))),
            amount_minor=125000,
            category=cat("Groceries"),
            payment_method="upi",
            # Long note ~400 chars.
            note=(
                "Monthly grocery run at the local supermarket. Bought vegetables, "
                "fruits, lentils, spices, cleaning supplies and some snacks for the week. "
                "The store had a sale on select items — saved roughly 12% overall. "
                "Total basket was larger than usual because of the festival season."
            ),
        ),
        dict(
            occurred_on=fmt_date(clamp(m0_start + timedelta(days=11))),
            amount_minor=299000,
            category=cat("Shopping"),
            payment_method="card",
            # Unicode note in Tamil.
            note="கடை வாங்கிய பொருட்கள் — தமிழ் குறிப்பு",
        ),
        dict(
            occurred_on=fmt_date(clamp(m0_start + timedelta(days=12))),
            amount_minor=45000,
            category=cat("Transport"),
            payment_method="cash",
            note="Cab to airport",
        ),
        dict(
            occurred_on=fmt_date(clamp(m0_start + timedelta(days=13))),
            amount_minor=18500,
            category=cat("Food & Dining"),
            payment_method="upi",
            note="Quick bite — evening snack",
        ),
        dict(
            occurred_on=fmt_date(clamp(m0_start + timedelta(days=14))),
            amount_minor=620000,
            category=cat("Bills & Utilities"),
            payment_method="other",
            note="Water and sewage charges",
        ),
        dict(
            occurred_on=fmt_date(clamp(m0_start + timedelta(days=15))),
            amount_minor=85000,
            category=cat("Health"),
            payment_method="card",
            note="Eye check-up and glasses",
        ),
        dict(
            occurred_on=fmt_date(clamp(m0_start + timedelta(days=16))),
            amount_minor=21000,
            category=cat("Transport"),
            payment_method="upi",
            note="Fuel for bike",
        ),
        dict(
            occurred_on=fmt_date(clamp(m0_start + timedelta(days=17))),
            amount_minor=47500,
            category=cat("Food & Dining"),
            payment_method="cash",
            note="Family dinner takeaway",
        ),
        dict(
            occurred_on=fmt_date(clamp(m0_start + timedelta(days=18))),
            amount_minor=1200000,     # ₹12,000.00
            category=cat("Shopping"),
            payment_method="card",
            note="Festive clothes",
        ),
        dict(
            occurred_on=fmt_date(clamp(m0_start + timedelta(days=19))),
            amount_minor=9800,
            category=cat("Other"),
            payment_method="",
            note="Stationery — pen_set and notebooks",  # literal _ in note
        ),
        dict(
            occurred_on=fmt_date(clamp(m0_start + timedelta(days=20))),
            amount_minor=33000,
            category=cat("Food & Dining"),
            payment_method="upi",
            note="Weekend brunch",
        ),
        dict(
            occurred_on=fmt_date(clamp(m0_start + timedelta(days=21))),
            amount_minor=56000,
            category=cat("Entertainment"),
            payment_method="card",
            note="Cinema tickets",
        ),
        dict(
            occurred_on=fmt_date(clamp(m0_start + timedelta(days=22))),
            amount_minor=14000,
            category=cat("Transport"),
            payment_method="cash",
            note="Share cab",
        ),
        dict(
            occurred_on=fmt_date(clamp(m0_start + timedelta(days=23))),
            amount_minor=72000,
            category=cat("Health"),
            payment_method="other",
            note="Dental check-up",
        ),
        dict(
            occurred_on=fmt_date(clamp(m0_start + timedelta(days=24))),
            amount_minor=18000,
            category=cat("Food & Dining"),
            payment_method="upi",
            note="Takeaway coffee",
        ),
        dict(
            occurred_on=fmt_date(clamp(m0_start + timedelta(days=25))),
            amount_minor=42000,
            category=cat("Groceries"),
            payment_method="upi",
            note="Fruits and vegetables",
        ),
    ]

    # Create entries.
    created_ids: list[str] = []
    per_month: dict[str, int] = {}

    for e in entries:
        payload = {
            "direction": "out",
            "currency": "INR",
            "source": "manual",
            "created_by": user_id,
            "account": account_id,
            "occurred_on": e["occurred_on"],
            "amount_minor": e["amount_minor"],
            "category": e["category"],
            "note": e.get("note", ""),
        }
        # Only include payment_method when it's non-blank (blank = field not set).
        if e.get("payment_method"):
            payload["payment_method"] = e["payment_method"]
        resp = post(f"{base}/api/collections/ledger_entries/records", payload, token)
        record_id: str = resp["id"]
        created_ids.append(record_id)
        # Derive YYYY-MM from the occurred_on date portion.
        ym = e["occurred_on"][:7]
        per_month[ym] = per_month.get(ym, 0) + 1

    print(f"Created {len(created_ids)} entries.")

    # Soft-delete 3 entries (PATCH deleted_at to now ISO string).
    now_iso = datetime.now(tz=timezone.utc).strftime("%Y-%m-%d %H:%M:%S.000Z")

    trash_ids = created_ids[:3]
    for tid in trash_ids:
        patch(
            f"{base}/api/collections/ledger_entries/records/{tid}",
            {"deleted_at": now_iso},
            token,
        )

    # Summary.
    print()
    print("=== Seed summary ===")
    print("All data is INVENTED for local testing only.")
    for ym in sorted(per_month.keys()):
        print(f"  {ym}: {per_month[ym]} entries created")
    print(f"  Soft-deleted (trash): {len(trash_ids)}")
    print()


if __name__ == "__main__":
    main()
