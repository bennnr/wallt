#!/usr/bin/env python3
"""Extract one month from a monthly budget workbook into a portable history JSON.

The workbook has 7-day expense blocks, monthly income/bill tables and notes
below each block. The extraction is deliberately strict: totals are checked
against the Resume sheet before a file is written.
"""

from __future__ import annotations

import argparse
import calendar
import datetime as dt
import json
import re
import sys
from pathlib import Path

import openpyxl

MONTHS = ["January", "February", "March", "April", "May", "June", "July",
          "August", "September", "October", "November", "December"]
EXPENSE_ROWS = ["FOOD", "TRANSPORT", "HOME ESSENTIAL", "SKINCARE", "GROCERIES",
                "ENTERTAIN", "SHOPPING", "FAMILY", "ETC"]
EXPENSE_DISPLAY = {
    "FOOD": "Food",
    "TRANSPORT": "Transport",
    "HOME ESSENTIAL": "Home Essential",
    "SKINCARE": "Skincare",
    "GROCERIES": "Groceries",
    "ENTERTAIN": "Entertain",
    "SHOPPING": "Shopping",
    "FAMILY": "Family",
    "ETC": "Etc",
}
GROUP = {
    "Food": "Living", "Transport": "Living", "Home Essential": "Living",
    "Skincare": "Living", "Groceries": "Living", "Entertain": "Lifestyle",
    "Shopping": "Lifestyle", "Family": "Family", "Etc": "Other",
}


BILL_CANONICAL = {
    "ORTU": "ORTU",
    "PLN": "PLN",
    "MEMBER GYM": "Member GYM",
    "WIFI": "Wifi",
    "IPL": "IPL",
    "NETFLIX": "netflix",
    "ICLOUD": "icloud",
}
KNOWN_BILLS = set(BILL_CANONICAL)
# Historical bill labels that do not exist as November bill definitions are
# recorded as daily expenses on day 1, using an existing category only.
CONVERTED_BILL_CATEGORY = {
    "RUMAH": "RUMAH",
    "PDAM": "PDAM",
    "KONDANGAN": "Family",
    "MEMBER PARKIR": "Transport",
    "GREASE TRAP": "Home Essential",
    "SERVICE AC": "Home Essential",
}

def number(value) -> int:
    if value is None or isinstance(value, bool):
        return 0
    if isinstance(value, (int, float)):
        return int(round(value))
    text = str(value).replace("Rp", "").replace(" ", "").replace(".", "").replace(",", ".")
    try:
        return int(round(float(text)))
    except ValueError:
        return 0


def clean(value) -> str:
    return str(value).strip() if value is not None else ""


def resume_column(ws, month: str) -> int:
    for col in range(2, ws.max_column + 1):
        if clean(ws.cell(1, col).value).lower() == month.lower():
            return col
    raise ValueError(f"month {month} not found in Resume")


def expense_blocks(ws):
    blocks = []
    for row in range(1, ws.max_row + 1):
        day = ws.cell(row, 7).value
        if isinstance(day, (int, float)) and 1 <= day <= 31:
            if clean(ws.cell(row + 1, 7).value).upper() == "CATEGORY":
                blocks.append(row)
    return blocks


def parse_expenses(ws, month_number: int, year: int):
    categories = []
    day_notes = []
    daily_totals = {}
    blocks = expense_blocks(ws)
    if not blocks:
        raise ValueError("no expense blocks found")
    for start in blocks:
        days = [ws.cell(start, col).value for col in range(7, 21, 2)]
        for slot, col in enumerate(range(7, 21, 2)):
            day = days[slot]
            if not isinstance(day, (int, float)):
                continue
            day = int(day)
            date = f"{year:04d}-{month_number:02d}-{day:02d}"
            total = 0
            for offset, expected in enumerate(EXPENSE_ROWS, start=2):
                label = clean(ws.cell(start + offset, col).value).upper()
                amount = number(ws.cell(start + offset, col + 1).value)
                if amount <= 0:
                    continue
                if not label:
                    label = expected
                display = EXPENSE_DISPLAY.get(label)
                if not display:
                    display = next((v for k, v in EXPENSE_DISPLAY.items() if k in label), "Etc")
                categories.append({
                    "date": date,
                    "type": "expense",
                    "category": display,
                    "amount": amount,
                })
                total += amount
            daily_totals[date] = total
            note = clean(ws.cell(start + 12, col + 1).value) or clean(ws.cell(start + 12, col).value)
            if note:
                day_notes.append({"date": date, "note": note})
    return categories, day_notes, daily_totals


def parse_monthly(ws, month: str, month_number: int, year: int, resume):
    # The first CATEGORY header in row 3 is income, the second is bills.
    header_cols = [c for c in range(18, 31)
                   if clean(ws.cell(3, c).value).upper() == "CATEGORY"]
    if not header_cols:
        raise ValueError("income/bill header not found")
    income_col = header_cols[0]
    bill_col = header_cols[1] if len(header_cols) > 1 else None
    incomes = []
    bills = []
    savings = 0
    savings_label = ""
    for row in range(4, ws.max_row + 1):
        label = clean(ws.cell(row, income_col).value)
        if label.upper() == "TOTAL":
            break
        amount = number(ws.cell(row, income_col + 1).value)
        checked = ws.cell(row, income_col + 2).value
        if amount > 0 and checked is True:
            incomes.append({"category": label, "amount": amount})
    # Saving rows are not always above the income TOTAL (e.g. Sep/Oct use
    # a named savings goal below it), so scan the whole income/savings block.
    for row in range(4, 30):
        label = clean(ws.cell(row, income_col).value)
        if label.upper() in {"SAVING", "SAVINGS", "TABUNGAN"}:
            amount = number(ws.cell(row, income_col + 1).value)
            savings += amount
            savings_label = label
    if bill_col:
        for row in range(4, ws.max_row + 1):
            label = clean(ws.cell(row, bill_col).value)
            if label.upper() == "TOTAL":
                break
            amount = number(ws.cell(row, bill_col + 1).value)
            checked = ws.cell(row, bill_col + 2).value
            if amount > 0 and checked is True:
                bills.append({"category": label, "amount": amount})
    return incomes, bills, savings, savings_label


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--xlsx", required=True)
    parser.add_argument("--month", required=True, choices=MONTHS)
    parser.add_argument("--year", type=int, default=2026)
    parser.add_argument("--output", required=True)
    args = parser.parse_args()

    month_number = MONTHS.index(args.month) + 1
    wb = openpyxl.load_workbook(args.xlsx, data_only=True)
    if args.month not in wb.sheetnames or "Resume" not in wb.sheetnames:
        raise SystemExit("month sheet or Resume missing")
    ws = wb[args.month]
    resume = wb["Resume"]
    col = resume_column(resume, args.month)

    daily, notes, daily_totals = parse_expenses(ws, month_number, args.year)
    incomes, bills, savings, savings_label = parse_monthly(ws, args.month, month_number, args.year, resume)

    expense_by_category = {}
    for item in daily:
        expense_by_category[item["category"]] = expense_by_category.get(item["category"], 0) + item["amount"]
    daily_expense_total = sum(item["amount"] for item in daily)
    income_total = sum(item["amount"] for item in incomes)
    resume_bill_total = sum(item["amount"] for item in bills)
    known_bills = []
    converted_bills = []
    for item in bills:
        canonical = BILL_CANONICAL.get(item["category"].strip().upper())
        if canonical:
            known_bills.append({"category": canonical, "amount": item["amount"]})
        else:
            converted_bills.append(item)
    bill_total = sum(item["amount"] for item in known_bills)
    converted_total = sum(item["amount"] for item in converted_bills)
    expense_total = daily_expense_total + converted_total

    expected = {
        "income": number(resume.cell(2, col).value),
        "bills": bill_total,
        "expense": expense_total,
        "saving": number(resume.cell(5, col).value),
        "net": number(resume.cell(6, col).value),
    }
    expected_categories = {
        EXPENSE_DISPLAY[row_name]: number(resume.cell(10 + index, col).value)
        for index, row_name in enumerate(EXPENSE_ROWS)
    }
    actual_categories = {name: expense_by_category.get(name, 0) for name in EXPENSE_DISPLAY.values()}

    errors = []
    if income_total != expected["income"]:
        errors.append(f"income {income_total} != resume {expected['income']}")
    if known_bills and sum(item["amount"] for item in known_bills) + converted_total != resume_bill_total:
        errors.append("known + converted bills do not match resume bills")
    if expense_total != daily_expense_total + converted_total:
        errors.append("expense total mismatch")
    if income_total - bill_total - expense_total - savings != expected["net"]:
        errors.append("net does not match income - bills - converted-bill expenses - expense - saving")
    if savings != expected["saving"]:
        errors.append(f"saving {savings} != resume {expected['saving']}")
    for name, value in expected_categories.items():
        if actual_categories.get(name, 0) != value:
            errors.append(f"category {name} {actual_categories.get(name, 0)} != resume {value}")
    if sum(daily_totals.values()) != daily_expense_total:
        errors.append("daily totals do not sum to daily expense total")
    if day_note_duplicates := [d for d, count in __import__("collections").Counter(n["date"] for n in notes).items() if count > 1]:
        # Multiple notes on a day are joined rather than rejected.
        merged = {}
        for note in notes:
            merged.setdefault(note["date"], []).append(note["note"])
        notes = [{"date": d, "note": " | ".join(dict.fromkeys(v))} for d, v in sorted(merged.items())]

    if errors:
        for error in errors:
            print("VALIDATION:", error, file=sys.stderr)
        return 1

    transactions = []
    for item in daily:
        transactions.append({
            **item,
            "note": "",
            "source": "history",
            "external_id": f"history:{args.year:04d}-{month_number:02d}:expense:{item['date']}:{item['category'].lower().replace(' ', '-')}",
        })
    for item in incomes:
        transactions.append({
            "date": f"{args.year:04d}-{month_number:02d}-01",
            "type": "income",
            "category": item["category"],
            "amount": item["amount"],
            "note": f"Pemasukan {args.month} {args.year}",
            "source": "history",
            "external_id": f"history:{args.year:04d}-{month_number:02d}:income:{item['category'].lower().replace(' ', '-')}",
        })
    for item in known_bills:
        transactions.append({
            "date": f"{args.year:04d}-{month_number:02d}-01",
            "type": "bill",
            "category": item["category"],
            "amount": item["amount"],
            "note": f"Tagihan {item['category']} {args.month} {args.year}",
            "source": "history",
            "external_id": f"history:{args.year:04d}-{month_number:02d}:bill:{item['category'].lower().replace(' ', '-')}",
        })
    for item in converted_bills:
        label = item["category"].strip()
        category = CONVERTED_BILL_CATEGORY.get(label.upper(), "Etc")
        transactions.append({
            "date": f"{args.year:04d}-{month_number:02d}-01",
            "type": "expense",
            "category": category,
            "amount": item["amount"],
            "note": f"Tagihan {label} {args.month} {args.year}",
            "source": "history",
            "external_id": f"history:{args.year:04d}-{month_number:02d}:converted-bill:{label.lower().replace(' ', '-')}",
        })
    if savings > 0:
        transactions.append({
            "date": f"{args.year:04d}-{month_number:02d}-01",
            "type": "saving",
            "category": "Savings",
            "amount": savings,
            "note": f"Tabungan {savings_label or args.month} {args.month} {args.year}",
            "source": "history",
            "external_id": f"history:{args.year:04d}-{month_number:02d}:saving",
        })

    output = {
        "version": 1,
        "month": f"{args.year:04d}-{month_number:02d}",
        "source_file": Path(args.xlsx).name,
        "account": {
            "name": "Utama",
            "type": "bank",
            "institution": "",
            "color": "",
            "archived": False,
        },
        "categories": sorted(
            {item["category"] for item in daily}
            | {item["category"] for item in incomes}
            | {item["category"] for item in known_bills}
            | {CONVERTED_BILL_CATEGORY.get(item["category"].strip().upper(), "Etc") for item in converted_bills}
        ),
        "transactions": transactions,
        "day_notes": notes,
        "expected": expected,
        "expected_categories": expected_categories,
        "actual_categories": actual_categories,
    }
    Path(args.output).write_text(json.dumps(output, ensure_ascii=False, indent=2), encoding="utf-8")
    print(f"wrote {args.output}: {len(transactions)} transactions, {len(notes)} notes")
    print(f"income={income_total} bills={bill_total} expense={expense_total} saving={savings} net={income_total-bill_total-expense_total-savings}")
    if converted_bills:
        print("converted bills:", [(item["category"], item["amount"]) for item in converted_bills])
    return 0


if __name__ == "__main__":
    sys.exit(main())
