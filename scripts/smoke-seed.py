#!/usr/bin/env python3
# smoke-seed.py — seed invented expenses, bills, paid history and an archived
# category for local branch testing.
# Uses only the Python 3.9+ standard library. No pip installs.
# Targets the app's own REST API; no direct database access.
# All credentials and amounts are FAKE and invented.
"""
Usage:
    python3 scripts/smoke-seed.py --base http://127.0.0.1:8091
    python3 scripts/smoke-seed.py --base http://127.0.0.1:8091 --if-empty
    python3 scripts/smoke-seed.py --base http://127.0.0.1:8091 --force
    python3 scripts/smoke-seed.py --base http://127.0.0.1:8091 --bills-only
    python3 scripts/smoke-seed.py --base http://127.0.0.1:8091 --projects-only
    python3 scripts/smoke-seed.py --base http://127.0.0.1:8091 --budgets-only

Creates 61 recent expenses (3 soft-deleted) over the current month and the two
before it (m0, m1, m2), plus financial-year history entries ("History: ...", 4
per month across 4 categories with no tags, project, or receipt) for every
calendar month from 1 April of the previous financial year up to the month
before m2, 5 tags attached to ~40% of the recent entries (some with two tags,
two trashed entries tagged, and "office" on 27 active current-month entries so
Load more with a tag filter can be tested), 3 saved filters ("Office this month",
"Last 90 days", "Trip <year>"), 12 bills (+ one settled bill), paid history
linked to bills (including 14 for Phone and a trashed payment for Rent, with
paid_due set on the newest active payment of Phone and Rent so Undo payment can
be tested), an archived category with two entries, 3 projects (an open
"Kitchen refresh" with a budget and 8 expenses in 5 categories, some tagged; a
closed "Goa weekend" with 3 expenses; an open "Mom's birthday" with no budget and
1 expense) plus the default project and default tags (office, reimbursable) of
the Internet bill, and a monthly budget on three categories computed from this
month's spending in each: one under (about 50%), one near (about 85%) and one
over (about 115%), all in whole rupees.

Credentials (in priority order; never falls back to USER_EMAIL / USER_PASSWORD):
    1. --user-email and --user-password
    2. NS_SEED_USER_EMAIL and NS_SEED_USER_PASSWORD environment variables
    3. TEST_USER_EMAIL and TEST_USER_PASSWORD in .env.smoke, then in .env

Options:
    --base          Base URL of the running server (must be 127.0.0.1 or localhost).
    --if-empty      Exit 0 without writing if the account already has any ledger
                    entry. Cannot be combined with --force or any *-only flag.
    --force         Seed even if ledger entries or bills already exist for this user.
    --bills-only    Skip the expenses; seed only the bill data. Refuses if the account
                    already has any recurring bills (deleted ones included) unless --force.
    --projects-only
                    Skip the expenses and bills; seed only the project data (3 projects,
                    their expenses, and the Internet bill's default project) into a database
                    seeded earlier. Refuses if the account already has any project unless --force.
    --budgets-only
                    Skip everything except the three category budgets (about 50%, 85% and 115% of
                    this month's spending in that category), for a database seeded earlier. Refuses
                    if any category of the account already has a budget unless --force.
"""

from __future__ import annotations

import argparse
import json
import os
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
# Tags (V1.4.0)
# ---------------------------------------------------------------------------

SEED_TAG_NAMES = ["trip", "office", "reimbursable", "kids", "festival"]


def ensure_tags(base: str, token: str, account_id: str) -> dict[str, str]:
    """Ensure the five invented tags exist for account_id; return folded-name -> id."""
    resp = get(
        f"{base}/api/collections/tags/records"
        f"?perPage=200&filter=account%3D%27{account_id}%27",
        token,
    )
    tag_map: dict[str, str] = {
        r["name"].casefold(): r["id"] for r in resp.get("items", [])
    }
    for name in SEED_TAG_NAMES:
        key = name.casefold()
        if key not in tag_map:
            created = post(
                f"{base}/api/collections/tags/records",
                {"account": account_id, "name": name},
                token,
            )
            tag_map[key] = created["id"]
    return tag_map


# ---------------------------------------------------------------------------
# Expenses (invented entries over three months, 3 soft-deleted)
# ---------------------------------------------------------------------------

def month_end(d: date) -> date:
    """Last day of d's calendar month."""
    if d.month == 12:
        return date(d.year, 12, 31)
    return date(d.year, d.month + 1, 1) - timedelta(days=1)


def seed_expenses(base: str, token: str, user_id: str, account_id: str, cat, tag, today: date):
    """Create the invented expense entries; return (created_ids, per_month, trash_ids, tag_counts)."""
    # Build 61 invented expenses spread over three months (Asia/Kolkata).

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
    m0_end = month_end(today)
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
            tags=tag("office", "reimbursable"),
        ),
        dict(
            occurred_on=fmt_date(clamp(m2_start + timedelta(days=5))),
            amount_minor=120000,      # ₹1,200.00
            category=cat("Transport"),
            payment_method="cash",
            note="Auto fare",
            tags=tag("trip"),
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
            tags=tag("office", "reimbursable"),
        ),
        dict(
            occurred_on=fmt_date(clamp(m1_start + timedelta(days=6))),
            amount_minor=15000,       # ₹150.00
            category=cat("Transport"),
            payment_method="cash",
            note="Bus pass top-up",
            tags=tag("trip"),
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
            tags=tag("office"),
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
            tags=tag("office", "trip"),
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
            tags=tag("office", "reimbursable"),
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
            tags=tag("kids"),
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
            tags=tag("festival", "kids"),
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
            tags=tag("office"),
        ),
        # ----- extra current-month "office" entries so >25 entries share one tag -----
        *[
            dict(
                occurred_on=fmt_date(clamp(m0_start + timedelta(days=i % 20))),
                amount_minor=15000 + (i * 2500),
                category=cat("Food & Dining" if i % 2 == 0 else "Transport"),
                payment_method="upi" if i % 2 == 0 else "cash",
                note=f"Client visit item {i + 1}",
                tags=tag("office", "reimbursable") if i in (0, 5) else tag("office"),
            )
            for i in range(22)
        ],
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
        # One entry dated later this month (month-end) so the default Ledger
        # range (1st to last day of the month) displays it.
        dict(
            occurred_on=fmt_date(m0_end),
            amount_minor=95000,       # ₹950.00
            category=cat("Shopping"),
            payment_method="card",
            note="Month-end pre-booked order",
        ),
    ]

    # Financial-year history (TA-8): every calendar month from 1 April of the
    # previous financial year up to the month before m2. Appended after the
    # existing entries so created_ids[:3] (the 3 trashed entries) stays unchanged.
    fy_start_year = today.year if today.month >= 4 else today.year - 1
    history_from = date(fy_start_year - 1, 4, 1)
    history_specs = [
        ("Food & Dining", "upi", "History: dining out", 480),
        ("Groceries", "upi", "History: monthly groceries", 1850),
        ("Transport", "cash", "History: local travel", 340),
        ("Bills & Utilities", "other", "History: utility bill", 1120),
        ("Shopping", "card", "History: household supplies", 1450),
        ("Health", "other", "History: pharmacy and check-up", 680),
        ("Entertainment", "card", "History: weekend outing", 550),
        ("Other", "", "History: miscellaneous spend", 290),
    ]
    history_days = (4, 11, 18, 25)
    hy, hm = history_from.year, history_from.month
    month_idx = 0
    while date(hy, hm, 1) < m2_start:
        for slot, day in enumerate(history_days):
            cat_name, pay_method, note, base_rupees = history_specs[
                (month_idx + slot) % len(history_specs)
            ]
            rupees = base_rupees + ((month_idx * 73 + slot * 41) % 300)
            entries.append(
                dict(
                    occurred_on=fmt_date(clamp(date(hy, hm, day))),
                    amount_minor=rupees * 100,
                    category=cat(cat_name),
                    payment_method=pay_method,
                    note=note,
                )
            )
        month_idx += 1
        hm += 1
        if hm > 12:
            hm = 1
            hy += 1

    # Create entries.
    created_ids: list[str] = []
    per_month: dict[str, int] = {}
    tagged_entries = 0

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
        if e.get("tags"):
            payload["tags"] = e["tags"]
            tagged_entries += 1
        resp = post(f"{base}/api/collections/ledger_entries/records", payload, token)
        record_id: str = resp["id"]
        created_ids.append(record_id)
        # Derive YYYY-MM from the occurred_on date portion.
        ym = e["occurred_on"][:7]
        per_month[ym] = per_month.get(ym, 0) + 1

    print(f"Created {len(created_ids)} entries ({tagged_entries} tagged).")

    # Soft-delete 3 entries (PATCH deleted_at to now ISO string).
    now_iso = datetime.now(tz=timezone.utc).strftime("%Y-%m-%d %H:%M:%S.000Z")

    trash_ids = created_ids[:3]
    for tid in trash_ids:
        patch(
            f"{base}/api/collections/ledger_entries/records/{tid}",
            {"deleted_at": now_iso},
            token,
        )

    return created_ids, per_month, trash_ids, tagged_entries


# ---------------------------------------------------------------------------
# Bills (V1.x): recurring bills, paid history, a settled bill, archived category
# ---------------------------------------------------------------------------

UTC_FMT = "%Y-%m-%d %H:%M:%S.000Z"


def today_ist() -> date:
    """Today's calendar date in Asia/Kolkata (not the machine's local date)."""
    return datetime.now(TZ).date()


def bill_due_stamp(d: date) -> str:
    """Store a bill due date exactly as the app does (internal/bills toPBDateTime).

    Midnight Asia/Kolkata converted to UTC, e.g. 2026-12-10 -> "2026-12-09 18:30:00.000Z".
    """
    midnight = datetime(d.year, d.month, d.day, tzinfo=TZ)
    return midnight.astimezone(timezone.utc).strftime(UTC_FMT)


def month_end_31(today: date) -> date:
    """The 31st of the nearest FUTURE month that has 31 days."""
    y, m = today.year, today.month
    for _ in range(14):
        if m in (1, 3, 5, 7, 8, 10, 12):
            cand = date(y, m, 31)
            if cand > today:
                return cand
        m += 1
        if m > 12:
            m, y = 1, y + 1
    raise RuntimeError("no future 31-day month found")  # unreachable


def months_back_date(d: date, months: int) -> date:
    """Same day-of-month `months` earlier, day capped at 28 so it always exists."""
    y, m = d.year, d.month - months
    while m <= 0:
        m += 12
        y -= 1
    return date(y, m, min(d.day, 28))


def count_bills(base: str, token: str, account_id: str) -> int:
    """All recurring bills of the account, soft-deleted ones included."""
    resp = get(
        f"{base}/api/collections/recurring_bills/records"
        f"?filter=account%3D%27{account_id}%27&perPage=1",
        token,
    )
    return resp.get("totalItems", 0)


def seed_bills(base: str, token: str, user_id: str, account_id: str, cat, cat_map: dict, today: date) -> dict:
    """Create the 12 bills, paid history, the settled bill and the archived category."""
    d = timedelta

    def create_bill(name, amount_minor, category, cycle, due, note="", payment_method="",
                    active=True, deleted_at=""):
        payload = {
            "account": account_id,
            "name": name,
            "amount_minor": amount_minor,
            "category": cat(category),
            "cycle": cycle,
            "due_date": bill_due_stamp(due),
            "anchor_day": due.day,
            "note": note,
            "active": active,
        }
        if payment_method:
            payload["payment_method"] = payment_method
        if deleted_at:
            payload["deleted_at"] = deleted_at
        resp = post(f"{base}/api/collections/recurring_bills/records", payload, token)
        return resp["id"]

    def create_entry(amount_minor, category, occurred, note, bill_id, payment_method=""):
        payload = {
            "direction": "out",
            "currency": "INR",
            "source": "manual",
            "created_by": user_id,
            "account": account_id,
            "occurred_on": occurred.strftime("%Y-%m-%d 00:00:00.000Z"),
            "amount_minor": amount_minor,
            "category": cat(category),
            "note": note,
            "bill": bill_id,
        }
        if payment_method:
            payload["payment_method"] = payment_method
        return post(f"{base}/api/collections/ledger_entries/records", payload, token)["id"]

    now_utc = datetime.now(tz=timezone.utc).strftime(UTC_FMT)
    rent_due = today - d(days=5)
    loan_due = month_end_31(today)
    phone_due = today + d(days=15)

    # Amounts are integer paise literals. Names are 40 characters or fewer.
    rent_id = create_bill("Rent", 1800000, "Bills & Utilities", "monthly", rent_due,
                          note="Flat rent, pay to landlord", payment_method="upi")
    create_bill("Old broadband", 79900, "Bills & Utilities", "monthly", today - d(days=95),
                note="Still overdue after one payment", payment_method="card")
    internet_id = create_bill("Internet", 104900, "Bills & Utilities", "monthly", today,
                              note="Fibre plan", payment_method="upi")
    # BT-2: the Internet bill carries two default tags (Mark paid pre-fills them).
    tag_map = ensure_tags(base, token, account_id)
    patch(f"{base}/api/collections/recurring_bills/records/{internet_id}",
          {"tags": [tag_map["office"], tag_map["reimbursable"]]}, token)
    create_bill("Home insurance", 12500050, "Health", "quarterly", today + d(days=6),
                note="Quarterly premium", payment_method="card")
    create_bill("Gym", 150000, "Health", "monthly", today + d(days=7),
                note="Boundary: 7 days out is Upcoming", payment_method="upi")
    create_bill("Domain renewal", 119900, "Shopping", "yearly", today + d(days=120),
                note="Invented domain", payment_method="card")
    create_bill("Month-end loan", 1234567, "Transport", "monthly", loan_due,
                note="Vehicle loan EMI, anchored to the 31st", payment_method="other")
    create_bill("Water tax", 240000, "Bills & Utilities", "once", today + d(days=20),
                note="One-time municipal charge", payment_method="cash")
    create_bill("Magazine", 25000, "Entertainment", "monthly", today + d(days=15),
                note="Paused subscription", active=False)
    create_bill("Mom's phone & DTH", 65000, "Entertainment", "monthly", today + d(days=12),
                note="Recharge for mom's phone & the DTH box", payment_method="upi")
    phone_id = create_bill("Phone", 49900, "Bills & Utilities", "monthly", phone_due,
                           note="Monthly mobile plan", payment_method="upi")
    create_bill("Old gym (cancelled)", 120000, "Health", "monthly", today + d(days=3),
                note="Cancelled, soft-deleted", payment_method="upi", deleted_at=now_utc)

    # Paid history: two active Rent payments plus a third (3 months back) soft-deleted into Trash.
    rent_newest_id = ""
    for back in (1, 2):
        eid = create_entry(1800000, "Bills & Utilities", months_back_date(rent_due, back),
                           "Rent paid", rent_id, "upi")
        if back == 1:
            rent_newest_id = eid
    trashed_rent_id = create_entry(1800000, "Bills & Utilities", months_back_date(rent_due, 3),
                                   "Rent paid", rent_id, "upi")
    patch(f"{base}/api/collections/ledger_entries/records/{trashed_rent_id}",
          {"deleted_at": now_utc}, token)

    # Paid history for Phone: 14 monthly payments so History shows 12 rows + Load more (2 on page 2).
    phone_newest_id = ""
    for back in range(1, 15):
        occurred = min(months_back_date(phone_due, back), today)
        eid = create_entry(49900, "Bills & Utilities", occurred, "Phone paid", phone_id, "upi")
        if back == 1:
            phone_newest_id = eid

    # Make Undo payment testable on the newest active payment of Rent and Phone:
    # Advance(paid_due) lands on each bill's current due_date; older payments stay without paid_due.
    rent_paid_due = months_back_date(rent_due, 1).strftime("%Y-%m-%d")
    phone_paid_due = months_back_date(phone_due, 1).strftime("%Y-%m-%d")
    patch(f"{base}/api/collections/ledger_entries/records/{rent_newest_id}",
          {"paid_due": rent_paid_due}, token)
    patch(f"{base}/api/collections/ledger_entries/records/{phone_newest_id}",
          {"paid_due": phone_paid_due}, token)

    # Settled one-time bill: inactive, due 10 days ago, with one linked entry.
    passport_day = today - d(days=10)
    passport_id = create_bill("Passport fee", 150000, "Bills & Utilities", "once", passport_day,
                              note="Paid at the passport office", payment_method="cash", active=False)
    create_entry(150000, "Bills & Utilities", passport_day, "Passport fee paid", passport_id, "cash")

    # Archived category with two entries (this month and last month).
    hobby_id = cat_map.get("Old hobby", "")
    if not hobby_id:
        hobby_id = post(f"{base}/api/collections/categories/records",
                        {"account": account_id, "name": "Old hobby"}, token)["id"]
    for back, amount, note in ((0, 85000, "Model kit"), (1, 42000, "Paints and brushes")):
        occurred = months_back_date(today, back)
        if occurred > today:
            occurred = today
        post(f"{base}/api/collections/ledger_entries/records", {
            "direction": "out", "currency": "INR", "source": "manual",
            "created_by": user_id, "account": account_id,
            "occurred_on": occurred.strftime("%Y-%m-%d 00:00:00.000Z"),
            "amount_minor": amount, "category": hobby_id, "note": note,
        }, token)
    patch(f"{base}/api/collections/categories/records/{hobby_id}", {"archived": True}, token)

    return {
        "rent_due": rent_due,
        "loan_due": loan_due,
        "rent_paid_due": rent_paid_due,
        "phone_paid_due": phone_paid_due,
    }


# ---------------------------------------------------------------------------
# Projects (V1.8.0, PJ-19)
# ---------------------------------------------------------------------------
def count_projects(base: str, token: str, account_id: str) -> int:
    """All projects of the account, closed ones included."""
    resp = get(
        f"{base}/api/collections/projects/records"
        f"?filter=account%3D%27{account_id}%27&perPage=1",
        token,
    )
    return resp.get("totalItems", 0)


def seed_projects(base: str, token: str, user_id: str, account_id: str, cat, tag, today: date) -> dict:
    """Create three invented projects with their expenses and the Internet bill's default project."""

    def day_stamp(d: date) -> str:
        return d.strftime("%Y-%m-%d 00:00:00.000Z")

    def create_project(name, start, end, budget_minor, status):
        payload = {"account": account_id, "name": name, "status": status}
        if start:
            payload["start"] = day_stamp(start)
        if end:
            payload["end"] = day_stamp(end)
        if budget_minor:
            payload["budget_minor"] = budget_minor
        return post(f"{base}/api/collections/projects/records", payload, token)["id"]

    def create_entry(project_id, back_days, amount_minor, category, note, tags=(), payment_method=""):
        payload = {
            "direction": "out",
            "currency": "INR",
            "source": "manual",
            "created_by": user_id,
            "account": account_id,
            "occurred_on": day_stamp(today - timedelta(days=back_days)),
            "amount_minor": amount_minor,
            "category": cat(category),
            "note": note,
            "project": project_id,
        }
        if tags:
            payload["tags"] = list(tags)
        if payment_method:
            payload["payment_method"] = payment_method
        post(f"{base}/api/collections/ledger_entries/records", payload, token)

    # 1. Open, budget 60,000.00 rupees: 8 expenses in 5 categories (48,550.00 spent).
    kitchen = create_project("Kitchen refresh", today - timedelta(days=60), today + timedelta(days=45),
                             6000000, "open")
    kitchen_entries = [
        (55, 1850000, "Shopping", "Modular cabinets, advance", ("reimbursable",), "card"),
        (48, 640000, "Shopping", "Countertop slab", (), "upi"),
        (41, 320000, "Bills & Utilities", "Plumber and fittings", (), "cash"),
        (33, 450000, "Transport", "Tempo hire for fixtures", ("festival",), "upi"),
        (26, 780000, "Shopping", "Chimney and hob", ("reimbursable",), "card"),
        (19, 215000, "Groceries", "Snacks and tea for the workers", ("kids",), "cash"),
        (12, 480000, "Health", "Dust masks and first-aid kit", (), "upi"),
        (0, 120000, "Entertainment", "Tile showroom coffee and parking", ("office",), "card"),
    ]
    for back, amount, category, note, tags, pay in kitchen_entries:
        create_entry(kitchen, back, amount, category, note, tag(*tags) if tags else (), pay)

    # 2. Closed, no budget: 3 expenses.
    goa_start = today - timedelta(days=120)
    goa = create_project("Goa weekend", goa_start, goa_start + timedelta(days=3), 0, "closed")
    for back, amount, category, note, tags, pay in [
        (118, 640000, "Transport", "Flights", ("trip",), "card"),
        (117, 480000, "Food & Dining", "Beach shack dinners", ("trip",), "upi"),
        (116, 210000, "Entertainment", "Water sports", (), "cash"),
    ]:
        create_entry(goa, back, amount, category, note, tag(*tags) if tags else (), pay)

    # 3. Open, no budget, no dates: 1 expense.
    birthday = create_project("Mom's birthday", None, None, 0, "open")
    create_entry(birthday, 0, 350000, "Shopping", "Saree and flowers", tag("festival"), "upi")

    # BP-1: the Internet bill's default project is the open, budgeted one.
    internet = get(
        f"{base}/api/collections/recurring_bills/records?perPage=1&filter="
        + urllib.parse.quote(f"account='{account_id}' && name='Internet' && deleted_at=''"),
        token,
    ).get("items", [])
    if internet:
        patch(f"{base}/api/collections/recurring_bills/records/{internet[0]['id']}",
              {"project": kitchen}, token)
        bill_note = "Internet bill default project: Kitchen refresh"
    else:
        bill_note = "no bill named Internet found, so no bill default project was set"
    return {"entries": len(kitchen_entries) + 3 + 1, "bill_note": bill_note}


# ---------------------------------------------------------------------------
# Saved filters (V1.5.0)
# ---------------------------------------------------------------------------

# ---------------------------------------------------------------------------
# Category budgets (V1.9.0, CB-9)
# ---------------------------------------------------------------------------
# (label, percent of the budget that this month's spending will be)
BUDGET_TARGETS = (("under", 50), ("near", 85), ("over", 115))
MIN_BUDGET_SPEND_MINOR = 100_00  # a category needs at least 100 rupees of spending
def count_budgets(base: str, token: str, account_id: str) -> int:
    """Categories of the account that have a monthly budget."""
    flt = urllib.parse.quote(f"account='{account_id}' && monthly_budget_minor>0")
    resp = get(f"{base}/api/collections/categories/records?filter={flt}&perPage=1", token)
    return resp.get("totalItems", 0)
def month_spending(base: str, token: str, account_id: str, today: date) -> dict:
    """Sum of amount_minor per category id for the current month (IST): the
    account's active (not trashed) direction=out entries, as the app counts them."""
    start = today.replace(day=1)
    end = (start + timedelta(days=32)).replace(day=1)
    flt = urllib.parse.quote(
        f"account='{account_id}' && direction='out' && deleted_at='' "
        f"&& occurred_on>='{start:%Y-%m-%d} 00:00:00.000Z' && occurred_on<'{end:%Y-%m-%d} 00:00:00.000Z'"
    )
    totals: dict[str, int] = {}
    page = 1
    while True:
        resp = get(
            f"{base}/api/collections/ledger_entries/records"
            f"?filter={flt}&perPage=200&page={page}",
            token,
        )
        for r in resp.get("items", []):
            totals[r["category"]] = totals.get(r["category"], 0) + int(r["amount_minor"])
        if page >= resp.get("totalPages", 1):
            break
        page += 1
    return totals
def seed_budgets(base: str, token: str, account_id: str, today: date) -> list:
    """Give three categories a whole-rupee budget so this month's spending is about
    50%, 85% and 115% of it. Uses the amounts that exist now, so run it after the
    expenses are created. Returns [(label, name, spent_minor, budget_minor)]."""
    cats_resp = get(
        f"{base}/api/collections/categories/records"
        f"?perPage=200&filter=account%3D%27{account_id}%27",
        token,
    )
    names = {r["id"]: r["name"] for r in cats_resp.get("items", []) if not r.get("archived")}
    spent = month_spending(base, token, account_id, today)
    # Most spending first; ties by name so a run is repeatable.
    candidates = sorted(
        ((amt, names[cid], cid) for cid, amt in spent.items()
         if cid in names and amt >= MIN_BUDGET_SPEND_MINOR),
        key=lambda t: (-t[0], t[1]),
    )
    if len(candidates) < len(BUDGET_TARGETS):
        print(
            f"ERROR: need {len(BUDGET_TARGETS)} active categories with at least "
            f"{MIN_BUDGET_SPEND_MINOR // 100} rupees spent this month, found {len(candidates)}. "
            "Seed the expenses first.",
            file=sys.stderr,
        )
        sys.exit(1)
    out = []
    for (label, pct), (amt, name, cid) in zip(BUDGET_TARGETS, candidates):
        rupees = max(1, round(amt * 100 / pct / 100))  # whole rupees
        budget_minor = rupees * 100
        patch(f"{base}/api/collections/categories/records/{cid}",
              {"monthly_budget_minor": budget_minor}, token)
        out.append((label, name, amt, budget_minor))
    return out
def format_rupees(minor: int) -> str:
    return f"{minor // 100:,}.{minor % 100:02d}"
def print_budgets(rows: list) -> None:
    print("Category budgets (3, whole rupees, from this month's spending):")
    for label, name, spent, budget in rows:
        print(f"  {name}: budget {format_rupees(budget)}, spent {format_rupees(spent)} "
              f"({spent * 100 // budget}%, {label})")
def seed_saved_filters(base: str, token: str, account_id: str, tag, today: date) -> list[str]:
    """Create three saved filters for account_id (skipping duplicates by folded name)."""
    resp = get(
        f"{base}/api/collections/saved_filters/records"
        f"?perPage=200&filter=account%3D%27{account_id}%27",
        token,
    )
    existing = {r["name"].casefold() for r in resp.get("items", [])}

    y, m = today.year, today.month - 2
    while m <= 0:
        m += 12
        y -= 1
    m2_start = date(y, m, 1)

    filters = [
        {
            "account": account_id,
            "name": "Office this month",
            "period": "this_month",
            "from_date": "",
            "to_date": "",
            "category": "",
            "tag": tag("office")[0],
            "q": "",
        },
        {
            "account": account_id,
            "name": "Last 90 days",
            "period": "last_90",
            "from_date": "",
            "to_date": "",
            "category": "",
            "tag": "",
            "q": "",
        },
        {
            "account": account_id,
            "name": f"Trip {today.year}",
            "period": "range",
            "from_date": m2_start.strftime("%Y-%m-%d"),
            "to_date": today.strftime("%Y-%m-%d"),
            "category": "",
            "tag": tag("trip")[0],
            "q": "",
        },
    ]

    names: list[str] = []
    for f in filters:
        if f["name"].casefold() not in existing:
            post(f"{base}/api/collections/saved_filters/records", f, token)
            existing.add(f["name"].casefold())
        names.append(f["name"])
    return names


# ---------------------------------------------------------------------------
# Entry point
# ---------------------------------------------------------------------------

def resolve_credentials(cli_email: str | None, cli_password: str | None) -> tuple[str, str]:
    """Resolve test-user credentials: CLI flags, then NS_SEED_*, then TEST_USER_* in .env.smoke / .env."""
    c_email = (cli_email or "").strip()
    c_password = (cli_password or "").strip()
    if c_email or c_password:
        if c_email and c_password:
            return c_email, c_password
        print(
            "ERROR: both --user-email and --user-password must be provided together.",
            file=sys.stderr,
        )
        sys.exit(1)

    env_email = os.environ.get("NS_SEED_USER_EMAIL", "").strip()
    env_password = os.environ.get("NS_SEED_USER_PASSWORD", "").strip()
    if env_email or env_password:
        if env_email and env_password:
            return env_email, env_password
        print(
            "ERROR: both NS_SEED_USER_EMAIL and NS_SEED_USER_PASSWORD must be set together.",
            file=sys.stderr,
        )
        sys.exit(1)

    for env_file in (".env.smoke", ".env"):
        f_email = ""
        f_password = ""
        try:
            with open(env_file) as fh:
                for line in fh:
                    line = line.strip()
                    if line.startswith("#") or "=" not in line:
                        continue
                    k, _, v = line.partition("=")
                    k = k.strip()
                    v = v.strip()
                    if k == "TEST_USER_EMAIL":
                        f_email = v
                    elif k == "TEST_USER_PASSWORD":
                        f_password = v
            if f_email and f_password:
                return f_email, f_password
        except FileNotFoundError:
            continue

    print(
        "ERROR: test user credentials not found. Supply them via one of:\n"
        "  1. --user-email and --user-password\n"
        "  2. NS_SEED_USER_EMAIL and NS_SEED_USER_PASSWORD environment variables\n"
        "  3. TEST_USER_EMAIL and TEST_USER_PASSWORD in .env.smoke or .env",
        file=sys.stderr,
    )
    sys.exit(1)


def main() -> None:
    parser = argparse.ArgumentParser(
        description=__doc__,
        formatter_class=argparse.RawDescriptionHelpFormatter,
    )
    parser.add_argument("--base", required=True, help="Base URL, e.g. http://127.0.0.1:8091")
    parser.add_argument("--user-email", default=None, help="App user email (overrides env)")
    parser.add_argument("--user-password", default=None, help="App user password (overrides env)")
    parser.add_argument(
        "--if-empty",
        action="store_true",
        help="Exit 0 without writing if the account already has any ledger entry",
    )
    parser.add_argument("--force", action="store_true", help="Seed even if entries or bills already exist")
    parser.add_argument("--bills-only", action="store_true",
                        help="Skip the expenses; seed only bills, paid history and the archived category")
    parser.add_argument("--projects-only", action="store_true",
                        help="Skip the expenses and bills; seed only the 3 projects, their expenses and the "
                             "Internet bill's default project")
    parser.add_argument("--budgets-only", action="store_true",
                        help="Skip everything except the three category budgets (about 50%%, 85%% and 115%% "
                             "of this month's spending); refuses if a category already has a budget")
    args = parser.parse_args()
    if sum([args.projects_only, args.bills_only, args.budgets_only]) > 1:
        parser.error("--bills-only, --projects-only and --budgets-only cannot be combined")
    if args.if_empty and (args.force or args.bills_only or args.projects_only or args.budgets_only):
        parser.error("--if-empty cannot be combined with --force, --bills-only, --projects-only, or --budgets-only")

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

    user_email, user_password = resolve_credentials(args.user_email, args.user_password)

    # Authenticate as the app user (never the superuser).
    print(f"Authenticating as {user_email}…")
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

    # Check ledger entries first so --if-empty exits 0 before any write.
    existing_count = 0
    if not args.bills_only and not args.projects_only and not args.budgets_only:
        existing_resp = get(
            f"{base}/api/collections/ledger_entries/records"
            f"?filter=account%3D%27{account_id}%27&perPage=1",
            token,
        )
        existing_count = existing_resp.get("totalItems", 0)
        if args.if_empty and existing_count > 0:
            print("already seeded: nothing written (--if-empty)")
            return

    # Refuse before writing anything if the account already holds seed-like data.
    refused = False
    bill_count = 0 if (args.projects_only or args.budgets_only) else count_bills(base, token, account_id)
    project_count = 0 if (args.bills_only or args.budgets_only) else count_projects(base, token, account_id)
    seeds_budgets = not (args.bills_only or args.projects_only)
    budget_count = count_budgets(base, token, account_id) if seeds_budgets else 0
    if budget_count > 0 and not args.force:
        print(
            f"ERROR: {budget_count} categor{'y' if budget_count == 1 else 'ies'} of this account already "
            "have a budget. Pass --force to set the budgets anyway "
            "(`just try-seed <port> --budgets-only --force`).",
            file=sys.stderr,
        )
        refused = True
    elif budget_count > 0:
        print(f"Note: {budget_count} categories already have a budget; --force given, continuing.")
    if project_count > 0 and not args.force:
        print(
            f"ERROR: account already has {project_count} project(s), closed ones included. "
            "Pass --force to add the project data anyway "
            "(`just try-seed <port> --projects-only --force`).",
            file=sys.stderr,
        )
        refused = True
    elif project_count > 0:
        print(f"Note: account already has {project_count} projects; --force given, continuing.")
    if not args.bills_only and not args.projects_only and not args.budgets_only:
        if existing_count > 0 and not args.force:
            print(
                f"ERROR: account already has {existing_count} ledger entry/entries. "
                "Pass --force to seed anyway"
                + (
                    " (or run `just try-seed <port> --bills-only` to add only bill data)."
                    if bill_count == 0
                    else " (`just try-seed <port> --force`)."
                ),
                file=sys.stderr,
            )
            refused = True
        elif existing_count > 0:
            print(f"Note: account already has {existing_count} entries; --force given, continuing.")
    if bill_count > 0 and not args.force:
        print(
            f"ERROR: account already has {bill_count} recurring bill(s), deleted ones included. "
            "Pass --force to add the bill data anyway (`just try-seed <port> --bills-only --force`).",
            file=sys.stderr,
        )
        refused = True
    elif bill_count > 0:
        print(f"Note: account already has {bill_count} bills; --force given, continuing.")
    if refused:
        sys.exit(1)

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

    today = today_ist()

    trash_count = 0
    tagged_count = 0
    saved_filter_names: list[str] = []
    if args.budgets_only:
        rows = seed_budgets(base, token, account_id, today)
        print()
        print("=== Seed summary (budgets only) ===")
        print("All data is INVENTED for local testing only.")
        print_budgets(rows)
        print("  Open /categories to see the Monthly budget column.")
        print("  Summary shows a budget line under each of the three categories; the Dashboard shows "
              "Near or over budget with the 85 percent and 115 percent ones.")
        return
    if args.projects_only:
        tag_map = ensure_tags(base, token, account_id)

        def tag(*names: str) -> list[str]:
            return [tag_map[n.casefold()] for n in names]

        pinfo = seed_projects(base, token, user_id, account_id, cat, tag, today)
        print()
        print("=== Seed summary (projects only) ===")
        print("All data is INVENTED for local testing only.")
        print("  Projects (3): Kitchen refresh (open, budget 60,000.00, 8 expenses), "
              "Goa weekend (closed, 3 expenses), Mom's birthday (open, no budget, 1 expense)")
        print(f"  Project expenses created: {pinfo['entries']}. {pinfo['bill_note']}.")
        print("  Dashboard: the Open projects card shows Kitchen refresh, then Mom's birthday, and not Goa weekend")
        return
    if not args.bills_only:
        tag_map = ensure_tags(base, token, account_id)

        def tag(*names: str) -> list[str]:
            return [tag_map[n.casefold()] for n in names]

        created_ids, per_month, trash_ids, tagged_count = seed_expenses(
            base, token, user_id, account_id, cat, tag, today
        )
        trash_count = len(trash_ids)
        saved_filter_names = seed_saved_filters(base, token, account_id, tag, today)

    info = seed_bills(base, token, user_id, account_id, cat, cat_map, today)
    pinfo = None
    if not args.bills_only:
        pinfo = seed_projects(base, token, user_id, account_id, cat, tag, today)

    budget_rows = seed_budgets(base, token, account_id, today) if not args.bills_only else None
    # Summary.
    print()
    print("=== Seed summary ===")
    print("All data is INVENTED for local testing only.")
    if not args.bills_only:
        for ym in sorted(per_month.keys()):
            print(f"  {ym}: {per_month[ym]} entries created")
        print(f"  Tags (5): {', '.join(SEED_TAG_NAMES)} ({tagged_count} entries tagged; 27 active 'office' this month; 2 trashed tagged)")
        print(f"  Saved filters ({len(saved_filter_names)}): {', '.join(saved_filter_names)}")
        print(f"  Soft-deleted (trash): {trash_count + 1} ({trash_count} expenses, 1 Rent payment)")
    else:
        print("  Soft-deleted (trash): +1 (Rent payment)")
    print("Bills (12 created, plus Passport fee):")
    print(f"  Overdue 2: Rent (due {info['rent_due']}), Old broadband (95 days)")
    print("  Due today 1: Internet (default tags: office, reimbursable). Due in 6 days 1: Home insurance (₹1,25,000.50)")
    print("  Boundary: Gym (7 days, Upcoming, not on the Dashboard)")
    print(f"  Upcoming: Domain renewal, Month-end loan ({info['loan_due']}), Mom's phone & DTH, Phone")
    print("  One-time: Water tax. Paused: Magazine. Soft-deleted: Old gym (cancelled)")
    print(f"  Settled: Passport fee (1). Rent: 2 active (newest paid_due={info['rent_paid_due']}) + 1 trashed. Phone: 14 linked (newest paid_due={info['phone_paid_due']})")
    print("  Archived category: Old hobby (2 entries)")
    print("Try this:")
    print("  Dashboard: Due soon lists overdue first, no Gym")
    print("  Bills page: Overdue / Due soon / Upcoming / Paused; no deleted bill")
    print("  History: Phone shows 12 rows and Load more; Rent shows 2 (a third is in the Trash)")
    print("  Undo payment: available on the newest active payment of Phone and of Rent (older payments have none)")
    print("  Mark paid on Rent: date moves one cycle; on Month-end loan: lands on the 31st rule")
    print("  Skip on Old broadband: date advances, no entry; still overdue")
    print(f"  Ledger: default range (this month) includes the month-end entry ({month_end(today)}); under More filters, filter by archived category Old hobby or tag 'office' for Load more (27 rows)")
    print(f"  Saved filters: on Ledger, open Saved and apply Office this month, Last 90 days, or Trip {today.year}")
    print("  Backup zip: format_version 6, categories.csv (monthly_budget_minor column, 3 non-empty cells), tags.csv (5 rows), recurring_bills.csv (13 rows), projects.csv (3 rows), saved_filters.csv (3 rows), paid_due on newest Phone/Rent payments, bill_id on 18 entries, project and project_id on 12 entries")
    if pinfo:
        print("Projects (3): Kitchen refresh (open, budget 60,000.00, 8 expenses in 5 categories, some tagged), "
              "Goa weekend (closed, 3 expenses), Mom's birthday (open, no budget, 1 expense)")
        print(f"  {pinfo['bill_note']}. Open /projects to see them.")
        print("  Summary: this month shows By project with Kitchen refresh, Mom's birthday and No project; step back a month or two to see Goa weekend")
        print("  Dashboard: the Open projects card shows Kitchen refresh, then Mom's birthday, and not Goa weekend")
    if budget_rows:
        print_budgets(budget_rows)
        print("  Open /categories to see the Monthly budget column.")
        print("  Summary shows a budget line under each of the three categories; the Dashboard shows "
              "Near or over budget with the 85 percent and 115 percent ones.")
    print()


if __name__ == "__main__":
    main()