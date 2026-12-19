#!/usr/bin/env python3
"""Generate a fictional demo ledger for wallt.

Every account, amount, note and bill in the output is made up. The file has the
same shape the API embeds and imports on first boot when SEED_ON_EMPTY=true.

Usage:
    python3 tools/make_demo_seed.py                          # last 3 months up to yesterday
    python3 tools/make_demo_seed.py --start 2026-09 --end 2026-12-18

Writes seed/ledger.json and server/internal/seed/ledger.json (identical copies).
Re-run it and rebuild the api image to move the demo data to the current month.
"""

from __future__ import annotations

import argparse
import calendar
import datetime as dt
import json
import random
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
OUTPUTS = [ROOT / "seed" / "ledger.json", ROOT / "server" / "internal" / "seed" / "ledger.json"]

CATEGORIES = [
    ("Food", "Living", "expense", "Makan, jajan, kopi dan pesan antar"),
    ("Transport", "Living", "expense", "Ojol, bensin, parkir, transportasi umum"),
    ("Home Essential", "Living", "expense", "Kebutuhan rumah tangga dan perbaikan kecil"),
    ("Skincare", "Living", "expense", "Perawatan diri"),
    ("Groceries", "Living", "expense", "Belanja dapur mingguan"),
    ("Entertain", "Lifestyle", "expense", "Hiburan, nonton, nongkrong"),
    ("Shopping", "Lifestyle", "expense", "Pakaian, gadget, barang non-rutin"),
    ("Family", "Family", "expense", "Kebutuhan dan hadiah untuk keluarga"),
    ("Etc", "Other", "expense", "Pengeluaran lain-lain"),
    ("Gaji", "Income", "income", "Gaji bulanan"),
    ("Lembur", "Income", "income", "Uang lembur"),
    ("Bonus", "Income", "income", "Bonus dan THR"),
    ("Income Etc", "Income", "income", "Pemasukan lain"),
    ("Savings", "Savings", "saving", "Setoran ke rekening tabungan"),
    ("Bills", "Bills", "expense", "Tagihan bulanan"),
]

ACCOUNTS = [
    {"name": "Utama", "type": "bank", "institution": "Bank Demo", "color": "#7dd3fc",
     "initial_balance": 2_500_000, "goal_amount": 0, "sort_order": 1},
    {"name": "Dompet Digital", "type": "ewallet", "institution": "Demo Pay", "color": "#c4b5fd",
     "initial_balance": 350_000, "goal_amount": 0, "sort_order": 2},
    {"name": "Tabungan", "type": "savings", "institution": "Bank Demo", "color": "#86efac",
     "initial_balance": 5_000_000, "goal_amount": 25_000_000, "sort_order": 3},
    {"name": "Tunai", "type": "cash", "institution": "", "color": "#fcd34d",
     "initial_balance": 200_000, "goal_amount": 0, "sort_order": 4},
]

BILLS = [
    {"name": "Gym", "amount": (250_000, 250_000), "due_day": 1},
    {"name": "Listrik", "amount": (320_000, 460_000), "due_day": 5},
    {"name": "Internet", "amount": (330_000, 330_000), "due_day": 10},
    {"name": "Cloud Storage", "amount": (49_000, 49_000), "due_day": 12},
    {"name": "Air PDAM", "amount": (110_000, 170_000), "due_day": 15},
    {"name": "Streaming", "amount": (65_000, 65_000), "due_day": 20},
]

EXPENSES = {
    # category: (weight, min, max, step, sample notes)
    "Food": (5.0, 15_000, 85_000, 500, ["Makan siang", "Kopi pagi", "Nasi padang", "Bakso", "Martabak", "Sarapan bubur"]),
    "Transport": (3.0, 10_000, 60_000, 1_000, ["Ojol ke kantor", "Bensin", "Parkir", "KRL", "Tol"]),
    "Groceries": (1.2, 50_000, 350_000, 1_000, ["Belanja mingguan", "Sayur dan buah", "Pasar pagi", "Minimarket"]),
    "Home Essential": (0.6, 20_000, 200_000, 1_000, ["Sabun dan deterjen", "Lampu", "Galon", "Gas LPG"]),
    "Skincare": (0.3, 40_000, 250_000, 1_000, ["Sunscreen", "Facial wash", "Pelembap"]),
    "Entertain": (0.6, 30_000, 200_000, 1_000, ["Nonton bioskop", "Nongkrong", "Main futsal", "Konser kecil"]),
    "Shopping": (0.5, 75_000, 600_000, 5_000, ["Kaos", "Sepatu", "Aksesoris HP", "Buku"]),
    "Family": (0.3, 100_000, 500_000, 5_000, ["Kado ulang tahun", "Kirim ke orang tua", "Makan keluarga"]),
    "Etc": (0.4, 10_000, 100_000, 1_000, ["Fotokopi", "Donasi", "Potong rambut", "Laundry"]),
}

DAY_NOTES = [
    "Gajian, langsung sisihkan tabungan",
    "Belanja bulanan di akhir pekan",
    "Hari tanpa jajan",
    "Kerja dari rumah, hemat transport",
    "Makan malam bareng keluarga",
    "Servis motor, cek lagi bulan depan",
    "Target minggu ini: masak sendiri",
    "Ada promo ongkir, beli kebutuhan rumah",
    "Cuaca hujan, pesan antar",
    "Review pengeluaran mingguan",
]


def money(rng: random.Random, low: int, high: int, step: int = 1_000) -> int:
    if low == high:
        return low
    return rng.randrange(low // step, high // step + 1) * step


def month_range(start: dt.date, end: dt.date):
    cur = start.replace(day=1)
    while cur <= end:
        yield cur
        cur = (cur.replace(day=28) + dt.timedelta(days=4)).replace(day=1)


def build(start: dt.date, end: dt.date, seed: int) -> dict:
    rng = random.Random(seed)
    txs: list[dict] = []
    notes: list[dict] = []

    def add(date: dt.date, typ: str, category: str, amount: int, note: str | None, group: str | None = None):
        row = {"date": date.isoformat(), "type": typ, "category": category, "amount": amount,
               "note": note, "source": f"demo:{date:%Y-%m}"}
        if group:
            row["group"] = group
        txs.append(row)

    exp_names = list(EXPENSES)
    exp_weights = [EXPENSES[c][0] for c in exp_names]

    for month in month_range(start, end):
        last_day = min(calendar.monthrange(month.year, month.month)[1],
                       end.day if (month.year, month.month) == (end.year, end.month) else 31)
        add(month, "income", "Gaji", 10_000_000, "Gaji bulanan")
        if rng.random() < 0.6:
            add(month, "income", "Lembur", money(rng, 350_000, 900_000, 50_000), "Lembur proyek")
        if month.month == 12:
            add(month, "income", "Bonus", 1_500_000, "Bonus akhir tahun")
        if rng.random() < 0.3:
            add(month, "income", "Income Etc", money(rng, 150_000, 400_000, 50_000), "Jual barang bekas")
        if last_day >= 2:
            add(month.replace(day=2), "saving", "Savings", money(rng, 1_000_000, 1_500_000, 250_000),
                "Setoran tabungan rutin")
        for bill in BILLS:
            if bill["due_day"] <= last_day:
                add(month.replace(day=bill["due_day"]), "expense", bill["name"],
                    money(rng, *bill["amount"]), f"Tagihan {bill['name']}", group="Bills")

        for day in range(1, last_day + 1):
            date = month.replace(day=day)
            for _ in range(rng.choice([1, 1, 2, 2, 3])):
                cat = rng.choices(exp_names, weights=exp_weights)[0]
                _, low, high, step, samples = EXPENSES[cat]
                note = rng.choice(samples) if rng.random() < 0.35 else None
                add(date, "expense", cat, money(rng, low, high, step), note)
            if day == 1 or rng.random() < 0.18:
                notes.append({"date": date.isoformat(), "note": DAY_NOTES[0] if day == 1 else rng.choice(DAY_NOTES[1:])})

    txs.sort(key=lambda t: (t["date"], t["type"] != "income"))

    months: dict[str, dict] = {}
    for t in txs:
        m = months.setdefault(t["date"][:7], {"expense": 0, "income": 0, "saving": 0, "bills": 0})
        if t.get("group") == "Bills":
            m["bills"] += t["amount"]
        else:
            m[t["type"]] += t["amount"]

    categories = [{"name": n, "upper": n.upper(), "group": g, "description": d, "kind": k}
                  for n, g, k, d in CATEGORIES]
    categories += [{"name": b["name"], "upper": b["name"].upper(), "group": "Bills",
                    "description": f"Tagihan {b['name']}", "kind": "expense"} for b in BILLS]
    bills = [{"name": b["name"], "amount": b["amount"][1], "category": b["name"], "group": "Bills",
              "due_day": b["due_day"], "recurrence": "monthly", "active": True} for b in BILLS]

    return {
        "version": 1,
        "source": "demo (tools/make_demo_seed.py, fictional data)",
        "generated_at": f"{end.isoformat()}T00:00:00Z",
        "months": months,
        "categories": categories,
        "accounts": ACCOUNTS,
        "transactions": txs,
        "day_notes": notes,
        "bills": bills,
        "budgets": [],
    }


def main() -> int:
    yesterday = dt.date.today() - dt.timedelta(days=1)
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("--start", help="first month, YYYY-MM (default: 3 months before --end)")
    parser.add_argument("--end", default=yesterday.isoformat(), help="last day, YYYY-MM-DD (default: yesterday)")
    parser.add_argument("--seed", type=int, default=2026, help="random seed (default: 2026)")
    args = parser.parse_args()

    end = dt.date.fromisoformat(args.end)
    if args.start:
        start = dt.date.fromisoformat(args.start + "-01")
    else:
        start = end.replace(day=1)
        for _ in range(3):
            start = (start - dt.timedelta(days=1)).replace(day=1)
    if start > end:
        parser.error("--start must not be after --end")

    ledger = build(start, end, args.seed)
    text = json.dumps(ledger, ensure_ascii=False, indent=2) + "\n"
    for path in OUTPUTS:
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(text, encoding="utf-8")
        print(f"wrote {path.relative_to(ROOT)}")
    print(f"{len(ledger['transactions'])} transactions, {len(ledger['day_notes'])} day notes, "
          f"{len(ledger['bills'])} bills, months {', '.join(ledger['months'])}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
