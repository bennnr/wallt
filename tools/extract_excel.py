#!/usr/bin/env python3
"""Extract the monthly workbook into seed/ledger.json for wallt.

Usage:
    python tools/extract_excel.py --input workbook.xlsx [--output seed/ledger.json]

The workbook uses 7-day blocks (rows 3, 16, 29, 42, 55) with a category
grid, a TOTAL row and a free-text note row per day. Amounts are integer
rupiah. Only aggregate per-category/per-day values are present, so one
imported transaction is produced per non-zero category per day.
"""

from __future__ import annotations

import argparse
import calendar
import datetime as dt
import json
import re
from pathlib import Path

import openpyxl

SHEET_ORDER = ["July", "August", "September", "October"]
CATEGORY_ROWS = 9
DAY_COLS = [7, 9, 11, 13, 15, 17, 19]  # G, I, K, M, O, Q, S
START_ROWS = [3, 16, 29, 42, 55]
MONTH_NAME_TO_NUMBER = {
    "january": 1, "february": 2, "march": 3, "april": 4, "may": 5, "june": 6,
    "july": 7, "august": 8, "september": 9, "october": 10, "november": 11,
    "december": 12,
}

CATEGORY_DEFS = [
    ("Food", "FOOD", "Living", "Makanan, jajan, buah-buahan, bahan masak, apa pun terkait makanan di luar ngedate dan jalan-jalan"),
    ("Transport", "TRANSPORT", "Living", "Parkir, bensin, e-money, gojek"),
    ("Home Essential", "HOME ESSENTIAL", "Living", "Perabot, peralatan rumah tangga, elektronik, alat kebersihan, spray, laundry"),
    ("Skincare", "SKINCARE", "Living", "Sabun, shampo, bodycare, lotion, bedak"),
    ("Groceries", "GROCERIES", "Living", "Galon, sunlight, sabun cuci, pewangi, detergen, pengharum ruangan"),
    ("Entertain", "ENTERTAIN", "Lifestyle", "Jalan-jalan, ngedate, liburan"),
    ("Shopping", "SHOPPING", "Lifestyle", "Baju, tas, pakaian dalam"),
    ("Family", "FAMILY", "Family", "Keluarga"),
    ("Etc", "ETC", "Other", "Yang tidak tertulis di atas"),
]

CATEGORY_BY_UPPER = {upper: display for display, upper, _, _ in CATEGORY_DEFS}


def clean(value):
    if value is None:
        return None
    if isinstance(value, str):
        value = value.strip()
        return value or None
    return value


def as_int(value):
    if value is None or value == "":
        return 0
    if isinstance(value, bool):
        return 0
    if isinstance(value, (int, float)):
        return int(round(value))
    text = str(value).replace("Rp", "").replace(" ", "").replace(".", "").replace(",", ".")
    try:
        return int(round(float(text)))
    except ValueError:
        return 0


def month_info(sheet_name, ws):
    name = sheet_name.strip().lower()
    month = MONTH_NAME_TO_NUMBER.get(name)
    if month is None:
        for key, number in MONTH_NAME_TO_NUMBER.items():
            if name.startswith(key[:3]):
                month = number
                break
    if month is None:
        raise ValueError(f"Unknown month for sheet {sheet_name!r}")

    # The workbook is the 2026 ledger; some helper "Rekap ALL" columns still
    # contain stale 2025 copy/paste dates, so the filename year is authoritative.
    year = 2026
    return month, year


def extract_sheet(ws, source):
    month, year = month_info(ws.title, ws)
    month_key = f"{year:04d}-{month:02d}"
    last_day = calendar.monthrange(year, month)[1]
    transactions = []
    day_notes = []
    seen_dates = set()

    for start in START_ROWS:
        if start > ws.max_row:
            continue
        day_numbers = [clean(ws.cell(start, col).value) for col in DAY_COLS]
        if not any(isinstance(day, (int, float)) for day in day_numbers):
            continue
        for slot, col in enumerate(DAY_COLS):
            day_number = day_numbers[slot]
            if not isinstance(day_number, (int, float)):
                continue
            day = int(day_number)
            if day < 1 or day > last_day:
                continue
            date = dt.date(year, month, day)
            if date in seen_dates:
                continue
            seen_dates.add(date)
            iso = date.isoformat()

            note_row = start + 12
            note = clean(ws.cell(note_row, col + 1).value) or clean(ws.cell(note_row, col).value)
            if note:
                day_notes.append({"date": iso, "note": str(note)})

            for offset in range(2, 2 + CATEGORY_ROWS):
                row = start + offset
                label = clean(ws.cell(row, col).value)
                amount = as_int(ws.cell(row, col + 1).value)
                if amount == 0:
                    continue
                upper = str(label).upper().strip() if label else ""
                display = CATEGORY_BY_UPPER.get(upper)
                if display is None:
                    matches = [d for u, d in CATEGORY_BY_UPPER.items() if u and u in upper]
                    display = matches[0] if matches else (clean(label) or "Etc")
                transactions.append({
                    "date": iso,
                    "type": "expense",
                    "category": display,
                    "amount": amount,
                    "note": None,
                    "source": source,
                })

    return month_key, transactions, day_notes


def extract_monthly(ws, month_key, source):
    income = []
    for row in range(4, 10):
        name = clean(ws.cell(row, 21).value)
        amount = as_int(ws.cell(row, 22).value)
        if not name or amount <= 0:
            continue
        income.append({
            "date": f"{month_key}-01",
            "type": "income",
            "category": str(name).strip(),
            "amount": amount,
            "note": f"Pemasukan {month_key} (impor)",
            "source": source,
        })

    bills = []
    for row in range(4, 22):
        name = clean(ws.cell(row, 26).value)
        amount = as_int(ws.cell(row, 27).value)
        paid = ws.cell(row, 28).value is True
        if not name or amount <= 0:
            continue
        bills.append({
            "name": str(name).strip(),
            "amount": amount,
            "paid": paid,
            "category": str(name).strip(),
        })

    savings = 0
    for row in range(1, 20):
        if str(clean(ws.cell(row, 1).value) or "").upper() == "SAVING":
            savings = as_int(ws.cell(row, 2).value)
            break
    if savings > 0:
        income.append({
            "date": f"{month_key}-01",
            "type": "saving",
            "category": "Savings",
            "amount": savings,
            "note": f"Alokasi tabungan {month_key} (impor)",
            "source": source,
        })

    return income, bills


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--input", required=True, help="path to the monthly workbook (.xlsx)")
    parser.add_argument("--output", default="seed/ledger.json")
    args = parser.parse_args()

    input_path = Path(args.input)
    output_path = Path(args.output)
    wb = openpyxl.load_workbook(input_path, data_only=True)

    months = [name for name in SHEET_ORDER if name in wb.sheetnames]
    months += [name for name in wb.sheetnames if name not in months]

    all_transactions = []
    all_day_notes = []
    month_summaries = {}
    latest_bills = {}
    for name in months:
        ws = wb[name]
        source = f"excel:{name}"
        month_key, transactions, notes = extract_sheet(ws, source)
        income, bills = extract_monthly(ws, month_key, source)
        all_transactions.extend(transactions)
        all_transactions.extend(income)
        all_day_notes.extend(notes)
        latest_bills = {bill["name"]: bill for bill in bills if bill["amount"] > 0}
        for bill in bills:
            if bill["paid"]:
                all_transactions.append({
                    "date": f"{month_key}-01",
                    "type": "expense",
                    "category": bill["category"],
                    "group": "Bills",
                    "amount": bill["amount"],
                    "note": f"Tagihan {bill['name']} {month_key} (impor)",
                    "source": source,
                })
        month_summaries[month_key] = {
            "expense": sum(t["amount"] for t in transactions),
            "income": sum(t["amount"] for t in income if t["type"] == "income"),
            "saving": sum(t["amount"] for t in income if t["type"] == "saving"),
            "bills": sum(b["amount"] for b in bills if b["paid"]),
        }

    # de-duplicate daily notes per date
    notes_by_date = {}
    for note in all_day_notes:
        notes_by_date.setdefault(note["date"], []).append(note["note"])
    day_notes = [{"date": date, "note": " | ".join(dict.fromkeys(values))}
                 for date, values in sorted(notes_by_date.items())]

    categories = [
        {
            "name": display,
            "upper": upper,
            "group": group,
            "description": desc,
            "kind": "expense",
        }
        for display, upper, group, desc in CATEGORY_DEFS
    ]
    categories += [
        {"name": "Gaji", "upper": "GAJI", "group": "Income", "description": "Gaji bulanan", "kind": "income"},
        {"name": "LinkAja", "upper": "LINKAJA", "group": "Income", "description": "Pemasukan LinkAja", "kind": "income"},
        {"name": "Lembur", "upper": "LEMBUR", "group": "Income", "description": "Uang lembur", "kind": "income"},
        {"name": "SPPD", "upper": "SPPD", "group": "Income", "description": "Perjalanan dinas", "kind": "income"},
        {"name": "Bonus", "upper": "BONUS", "group": "Income", "description": "Bonus", "kind": "income"},
        {"name": "Income Etc", "upper": "INCOME ETC", "group": "Income", "description": "Pemasukan lain-lain", "kind": "income"},
        {"name": "Savings", "upper": "SAVINGS", "group": "Savings", "description": "Alokasi tabungan", "kind": "saving"},
        {"name": "Bills", "upper": "BILLS", "group": "Bills", "description": "Tagihan bulanan", "kind": "expense"},
    ]

    bills = []
    for name, bill in sorted(latest_bills.items(), key=lambda item: item[1]["amount"], reverse=True):
        bills.append({
            "name": name,
            "amount": bill["amount"],
            "category": name,
            "group": "Bills",
            "due_day": 1,
            "recurrence": "monthly",
            "active": bill["paid"],
        })
        categories.append({
            "name": name,
            "upper": name.upper(),
            "group": "Bills",
            "description": f"Tagihan rutin {name}",
            "kind": "expense",
        })

    ledger = {
        "version": 1,
        "source": input_path.name,
        "generated_at": dt.datetime.now(dt.timezone.utc).isoformat(),
        "months": month_summaries,
        "categories": categories,
        "accounts": [
            {"name": "Utama", "type": "bank", "initial_balance": 0, "color": "#7dd3fc", "sort_order": 1},
            {"name": "LinkAja", "type": "ewallet", "initial_balance": 0, "color": "#f472b6", "sort_order": 2},
            {"name": "Tabungan", "type": "savings", "initial_balance": 0, "color": "#86efac", "sort_order": 3},
            {"name": "Tunai", "type": "cash", "initial_balance": 0, "color": "#fbbf24", "sort_order": 4},
        ],
        "transactions": all_transactions,
        "day_notes": day_notes,
        "bills": bills,
        "budgets": [],
    }

    output_path.parent.mkdir(parents=True, exist_ok=True)
    output_path.write_text(json.dumps(ledger, ensure_ascii=False, indent=2), encoding="utf-8")

    print(f"wrote {output_path} ({len(all_transactions)} transactions, {len(day_notes)} day notes)")
    for key, summary in month_summaries.items():
        print(f"  {key}: expense={summary['expense']:,} income={summary['income']:,} "
              f"bills={summary['bills']:,} saving={summary['saving']:,}")


if __name__ == "__main__":
    main()
