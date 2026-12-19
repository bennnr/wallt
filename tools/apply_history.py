#!/usr/bin/env python3
"""Apply a history JSON (produced by extract_history.py) to wallt SQLite.

Safety properties:
- inserts only; never updates/deletes existing transactions
- idempotent via external_id
- validates month totals before commit
- uses the existing main account, never creates a per-month archive account
- never creates categories; unknown bill labels are merged into the existing
  "Bills" category at the first day of the month
- never creates recurring bills or budgets
"""

from __future__ import annotations

import argparse
import datetime as dt
import json
import sqlite3
import sys
from pathlib import Path


def ensure_account(con, name: str, data: dict) -> int:
    row = con.execute("SELECT id FROM accounts WHERE lower(name) = lower(?)", (name,)).fetchone()
    if row:
        return row[0]
    now = dt.datetime.now(dt.timezone.utc).isoformat()
    cur = con.execute(
        """INSERT INTO accounts (name, type, institution, color, initial_balance, goal_amount, archived, sort_order, created_at)
           VALUES (?, ?, ?, ?, 0, 0, 0, 90, ?)""",
        (name, data.get("type", "bank"), data.get("institution", ""), data.get("color", ""), now),
    )
    return cur.lastrowid


def month_sum(con, month: str) -> dict:
    row = con.execute(
        """SELECT
             COALESCE(SUM(CASE WHEN type = 'income' THEN amount ELSE 0 END), 0),
             COALESCE(SUM(CASE WHEN type IN ('expense') THEN amount ELSE 0 END), 0),
             COALESCE(SUM(CASE WHEN type = 'bill' THEN amount ELSE 0 END), 0),
             COALESCE(SUM(CASE WHEN type = 'saving' THEN amount ELSE 0 END), 0)
           FROM transactions WHERE substr(date, 1, 7) = ?""",
        (month,),
    ).fetchone()
    return {"income": row[0], "expense": row[1], "bills": row[2], "saving": row[3]}


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--db", required=True)
    parser.add_argument("--input", required=True)
    parser.add_argument("--apply", action="store_true")
    args = parser.parse_args()

    payload = json.loads(Path(args.input).read_text(encoding="utf-8"))
    month = payload["month"]
    expected = payload["expected"]
    transactions = [dict(tx) for tx in payload["transactions"]]

    con = sqlite3.connect(args.db)
    con.execute("PRAGMA foreign_keys=ON")
    con.execute("PRAGMA busy_timeout=5000")
    con.execute("BEGIN IMMEDIATE")
    try:
        account_id = ensure_account(con, payload["account"]["name"], payload["account"])

        category_rows = con.execute("SELECT id, name, kind FROM categories").fetchall()
        category_lookup = {(kind, name.lower()): cid for cid, name, kind in category_rows}
        category_by_name = {}
        for cid, name, kind in category_rows:
            category_by_name[(kind, name.lower())] = cid

        def pick(kind: str, *names: str) -> int | None:
            for name in names:
                cid = category_by_name.get((kind, name.lower()))
                if cid:
                    return cid
            return None

        income_fallback = pick("income", "Income Etc", "Gaji") or next(
            (cid for (kind, _), cid in category_by_name.items() if kind == "income"), None
        )
        expense_fallback = pick("expense", "Etc") or next(
            (cid for (kind, _), cid in category_by_name.items() if kind == "expense"), None
        )
        bill_fallback = pick("expense", "Bills") or expense_fallback
        saving_fallback = pick("saving", "Savings")
        if not income_fallback or not expense_fallback or not saving_fallback:
            raise RuntimeError("required income/expense/saving categories are missing")

        def category_for(tx) -> int:
            kind = "income" if tx["type"] == "income" else "saving" if tx["type"] == "saving" else "expense"
            cid = category_by_name.get((kind, tx["category"].lower()))
            if cid:
                return cid
            if kind == "income":
                return income_fallback
            if kind == "saving":
                return saving_fallback
            if tx["type"] == "bill":
                return bill_fallback
            return expense_fallback

        unknown_bills = []
        prepared = []
        for tx in transactions:
            kind = "income" if tx["type"] == "income" else "saving" if tx["type"] == "saving" else "expense"
            known = (kind, tx["category"].lower()) in category_by_name
            if not known and tx["type"] == "bill":
                unknown_bills.append(tx)
                continue
            prepared.append(tx)
        if unknown_bills:
            total = sum(int(tx["amount"]) for tx in unknown_bills)
            labels = sorted({tx["category"] for tx in unknown_bills})
            prepared.append({
                "date": f"{month}-01",
                "type": "bill",
                "category": "Bills",
                "amount": total,
                "note": "Digabung dari kategori historis: " + ", ".join(labels),
                "source": "history",
                "external_id": f"history:{month}:bill:merged-unknown",
            })

        category_ids = {tx["category"]: category_for(tx) for tx in prepared}

        saving_account_id = None
        if any(tx["type"] == "saving" for tx in prepared):
            row = con.execute(
                "SELECT id FROM accounts WHERE type = 'savings' AND archived = 0 ORDER BY sort_order, id LIMIT 1"
            ).fetchone()
            if not row:
                row = con.execute(
                    "SELECT id FROM accounts WHERE type = 'savings' ORDER BY sort_order, id LIMIT 1"
                ).fetchone()
            if not row:
                raise RuntimeError("no savings account exists")
            saving_account_id = row[0]

        bill_rows = {
            name.lower(): bid
            for bid, name in con.execute("SELECT id, name FROM bills").fetchall()
        }

        inserted = 0
        skipped = 0
        now = dt.datetime.now(dt.timezone.utc).isoformat()
        for tx in prepared:
            external_id = tx.get("external_id")
            if external_id and con.execute("SELECT 1 FROM transactions WHERE external_id = ?", (external_id,)).fetchone():
                skipped += 1
                continue
            cur = con.execute(
                """INSERT INTO transactions
                   (type, date, amount, account_id, to_account_id, category_id, note, merchant,
                    attachment_id, source, external_id, batch_id, created_at, updated_at)
                   VALUES (?, ?, ?, ?, ?, ?, ?, '', NULL, ?, ?, NULL, ?, ?)""",
                (
                    tx["type"], tx["date"], int(tx["amount"]), account_id,
                    saving_account_id if tx["type"] == "saving" else None,
                    category_ids[tx["category"]], tx.get("note", ""),
                    "history", external_id, now, now,
                ),
            )
            tx_id = cur.lastrowid
            if tx["type"] == "bill":
                bill_id = bill_rows.get(tx["category"].strip().lower())
                if bill_id:
                    con.execute(
                        """INSERT OR IGNORE INTO bill_payments
                           (bill_id, month, amount, paid_at, transaction_id, created_at)
                           VALUES (?, ?, ?, ?, ?, ?)""",
                        (bill_id, month, int(tx["amount"]), tx["date"], tx_id, now),
                    )
            inserted += 1

        for note in payload.get("day_notes", []):
            con.execute(
                """INSERT INTO day_notes (date, note, updated_at) VALUES (?, ?, ?)
                   ON CONFLICT(date) DO UPDATE SET note = excluded.note, updated_at = excluded.updated_at""",
                (note["date"], note["note"], now),
            )

        actual = month_sum(con, month)
        errors = []
        for key in ("income", "expense", "bills", "saving"):
            if actual[key] != expected[key]:
                errors.append(f"{key}: got {actual[key]}, expected {expected[key]}")
        if errors:
            raise RuntimeError("; ".join(errors))

        if args.apply:
            con.commit()
            print(f"applied {inserted} transactions, skipped {skipped} duplicates")
            print(f"totals {actual}")
        else:
            con.rollback()
            print(f"dry-run ok: {inserted} new transactions, {skipped} duplicates")
            print(f"totals {actual}")
    except Exception as exc:
        con.rollback()
        print(f"import failed: {exc}", file=sys.stderr)
        return 1
    finally:
        con.close()
    return 0


if __name__ == "__main__":
    sys.exit(main())
