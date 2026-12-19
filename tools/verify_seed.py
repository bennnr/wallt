#!/usr/bin/env python3
"""Validate seed/ledger.json for internal consistency before it is embedded.

Checks that per-month transaction sums match the ledger's own "months" totals,
that every referenced category and bill exists, that amounts are positive and
that the embedded copy under server/internal/seed is identical.
"""

from __future__ import annotations

import collections
import json
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
SEED = ROOT / "seed" / "ledger.json"
EMBEDDED = ROOT / "server" / "internal" / "seed" / "ledger.json"


def main() -> int:
    ledger = json.loads(SEED.read_text(encoding="utf-8"))
    errors = []

    actual: dict[str, collections.Counter] = collections.defaultdict(collections.Counter)
    for i, t in enumerate(ledger["transactions"]):
        if t["amount"] <= 0:
            errors.append(f"transaction {i} has non-positive amount")
        key = "bills" if t.get("group") == "Bills" else t["type"]
        actual[t["date"][:7]][key] += t["amount"]

    for month, expected in ledger.get("months", {}).items():
        for key, value in expected.items():
            if actual[month][key] != value:
                errors.append(f"{month} {key}: months says {value}, transactions sum to {actual[month][key]}")

    categories = {c["name"].lower() for c in ledger["categories"]}
    for i, t in enumerate(ledger["transactions"]):
        if t["category"].lower() not in categories:
            errors.append(f"transaction {i} uses unknown category {t['category']!r}")
    for b in ledger["bills"]:
        if b["category"].lower() not in categories:
            errors.append(f"bill {b['name']!r} uses unknown category {b['category']!r}")

    dates = [n["date"] for n in ledger["day_notes"]]
    if len(dates) != len(set(dates)):
        errors.append("day notes contain duplicate dates")
    if not ledger["bills"]:
        errors.append("no recurring bills in seed")
    if not ledger["day_notes"]:
        errors.append("no day notes in seed")
    if EMBEDDED.read_bytes() != SEED.read_bytes():
        errors.append("server/internal/seed/ledger.json differs from seed/ledger.json")

    print(f"transactions={len(ledger['transactions'])} day_notes={len(ledger['day_notes'])} "
          f"bills={len(ledger['bills'])} months={','.join(ledger.get('months', {}))}")
    if errors:
        for error in errors:
            print("FAIL:", error)
        return 1
    print("seed validation passed")
    return 0


if __name__ == "__main__":
    sys.exit(main())
