package ask

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

func typeLabel(t string) string {
	switch t {
	case TypeIncome:
		return "pemasukan"
	case TypeSaving:
		return "tabungan"
	case TypeBill:
		return "pembayaran tagihan"
	case TypeAll:
		return "transaksi"
	case "transfer":
		return "transfer"
	default:
		return "pengeluaran"
	}
}

func capitalize(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func MonthLabel(month string) string {
	t, err := time.Parse("2006-01", month)
	if err != nil {
		return month
	}
	return longMonths[t.Month()-1] + " " + strconv.Itoa(t.Year())
}

func GroupLabel(groupBy, key string) string {
	switch groupBy {
	case GroupDay:
		if t, err := time.Parse(DateLayout, key); err == nil {
			return shortDate(t, true)
		}
	case GroupWeek:
		if t, err := time.Parse(DateLayout, key); err == nil {
			return "minggu " + shortDate(t, true)
		}
	case GroupMonth:
		return MonthLabel(key)
	}
	return key
}

func groupNoun(groupBy string) string {
	switch groupBy {
	case GroupDay:
		return "hari"
	case GroupWeek:
		return "minggu"
	case GroupMonth:
		return "bulan"
	case GroupAccount:
		return "akun"
	default:
		return "kategori"
	}
}

func billStatusLabel(status string, dueDay int) string {
	switch status {
	case "paid":
		return "lunas"
	case "overdue":
		return "lewat jatuh tempo"
	case "due":
		return "jatuh tempo tgl " + strconv.Itoa(dueDay)
	default:
		return "belum dibayar"
	}
}

func (f Facts) periodLabel() string {
	if f.Period == nil {
		return ""
	}
	if f.Period.Label != "" {
		return f.Period.Label
	}
	return f.Period.From + " s/d " + f.Period.To
}

func (f Facts) filterSuffix() string {
	if f.Filters == nil {
		return ""
	}
	var parts []string
	if f.Filters.Category != "" {
		parts = append(parts, "untuk kategori "+f.Filters.Category)
	}
	if f.Filters.Account != "" {
		parts = append(parts, "di akun "+f.Filters.Account)
	}
	if f.Filters.Search != "" {
		parts = append(parts, "dengan kata kunci \""+f.Filters.Search+"\"")
	}
	if f.Filters.MinAmount > 0 {
		parts = append(parts, "di atas "+f.Filters.MinAmount.String())
	}
	if f.Filters.MaxAmount > 0 {
		parts = append(parts, "di bawah "+f.Filters.MaxAmount.String())
	}
	if len(parts) == 0 {
		return ""
	}
	return " " + strings.Join(parts, ", ")
}

func splitLine(s *Split) string {
	switch {
	case s == nil:
		return ""
	case s.BillsCount == 0:
		return "Semuanya pengeluaran harian, tidak ada pembayaran tagihan."
	case s.DailyExpenseCount == 0:
		return "Semuanya pembayaran tagihan, tidak ada pengeluaran harian."
	}
	return fmt.Sprintf("Rinciannya: pengeluaran harian %s (%d transaksi) dan tagihan %s (%d transaksi).",
		s.DailyExpense, s.DailyExpenseCount, s.Bills, s.BillsCount)
}

func txLine(i int, t Tx) string {
	label := t.Category
	if label == "" {
		label = typeLabel(t.Type)
	}
	date := t.Date
	if parsed, err := time.Parse(DateLayout, t.Date); err == nil {
		date = shortDate(parsed, false)
	}
	line := fmt.Sprintf("%d. %s · %s · %s", i+1, date, label, t.Amount)
	note := strings.TrimSpace(t.Note)
	if note == "" {
		note = strings.TrimSpace(t.Merchant)
	}
	if note != "" {
		line += " — " + note
	}
	return line
}

func (f Facts) dayLabel() (string, bool) {
	d, err := time.Parse(DateLayout, f.Period.From)
	if err != nil {
		return f.periodLabel(), false
	}
	name := DayName(d)
	if today, err := time.Parse(DateLayout, f.Today); err == nil {
		switch {
		case d.Equal(today):
			return "hari ini (" + name + ")", true
		case d.Equal(today.AddDate(0, 0, -1)):
			return "kemarin (" + name + ")", true
		}
	}
	return name, false
}

func dayTxLine(i int, t Tx, markType bool) string {
	label := t.Category
	if label == "" {
		label = capitalize(typeLabel(t.Type))
	} else if markType && (t.Type == TypeIncome || t.Type == TypeSaving || t.Type == "transfer") {
		label += " (" + typeLabel(t.Type) + ")"
	}
	line := fmt.Sprintf("%d. %s · %s", i+1, label, t.Amount)
	note := strings.TrimSpace(t.Note)
	if note == "" {
		note = strings.TrimSpace(t.Merchant)
	}
	if note != "" {
		line += " · " + note
	}
	return line
}

func TemplateAnswer(f Facts) string {
	var b strings.Builder
	label := f.periodLabel()
	noun := typeLabel(f.Type)
	suffix := f.filterSuffix()
	line := func(format string, args ...any) {
		if b.Len() > 0 {
			b.WriteByte('\n')
		}
		fmt.Fprintf(&b, format, args...)
	}

	switch f.Metric {
	case MetricSum:
		if f.Totals != nil {
			t := f.Totals
			line("Ringkasan %s%s:", label, suffix)
			line("• Pemasukan: %s", t.Income)
			line("• Pengeluaran: %s (harian %s, tagihan %s)", t.Spending, t.Expense, t.Bills)
			line("• Tabungan: %s", t.Saving)
			line("• Sisa bersih: %s", t.Net)
			line("• Jumlah transaksi: %d", t.Count)
			if len(f.Groups) > 0 {
				names := make([]string, 0, len(f.Groups))
				for _, g := range f.Groups {
					names = append(names, g.Label+" "+g.Amount.String())
				}
				line("Pengeluaran terbesar: %s.", strings.Join(names, ", "))
			}
			break
		}
		if f.Result == nil || f.Result.Count == 0 {
			line("Belum ada %s %s%s.", noun, label, suffix)
			break
		}
		line("%s %s%s: %s dari %d transaksi.", capitalize(noun), label, suffix, f.Result.Total, f.Result.Count)
		if f.Result.Split != nil {
			line("%s", splitLine(f.Result.Split))
		}
	case MetricCount:
		if f.Result == nil || f.Result.Count == 0 {
			line("Tidak ada %s %s%s.", noun, label, suffix)
			break
		}
		if f.Type == TypeAll {
			line("Ada %d transaksi %s%s, total nilainya %s.", f.Result.Count, label, suffix, f.Result.Total)
		} else {
			line("Ada %d transaksi %s %s%s, total %s.", f.Result.Count, noun, label, suffix, f.Result.Total)
		}
	case MetricAveragePerDay:
		if f.Result == nil || f.Average == nil || f.Result.Count == 0 {
			line("Belum ada %s %s%s, jadi rata-ratanya Rp0.", noun, label, suffix)
			break
		}
		line("Rata-rata %s per hari %s%s: %s.", noun, label, suffix, f.Average.PerDay)
		line("Total %s selama %d hari (%d transaksi).", f.Result.Total, f.Average.Days, f.Result.Count)
		if f.Result.Split != nil {
			line("%s", splitLine(f.Result.Split))
		}
	case MetricAveragePerTransaction:
		if f.Result == nil || f.Average == nil || f.Result.Count == 0 {
			line("Belum ada %s %s%s.", noun, label, suffix)
			break
		}
		line("Rata-rata per transaksi %s %s%s: %s (%d transaksi, total %s).", noun, label, suffix, f.Average.PerTransaction, f.Result.Count, f.Result.Total)
	case MetricMax, MetricMin, MetricBreakdown:
		word := "terbesar"
		if f.Metric == MetricMin {
			word = "terkecil"
		}
		if len(f.Groups) > 0 {
			if f.Metric == MetricBreakdown {
				total := Money(0)
				if f.Result != nil {
					total = f.Result.Total
				}
				line("%s %s%s per %s (total %s):", capitalize(noun), label, suffix, groupNoun(f.GroupBy), total)
			} else {
				line("%s dengan %s %s %s%s:", capitalize(groupNoun(f.GroupBy)), noun, word, label, suffix)
			}
			for i, g := range f.Groups {
				if f.Metric == MetricBreakdown && (f.GroupBy == GroupCategory || f.GroupBy == GroupAccount) {
					line("%d. %s — %s (%d%%, %d transaksi)", i+1, g.Label, g.Amount, g.Share, g.Count)
				} else {
					line("%d. %s — %s (%d transaksi)", i+1, g.Label, g.Amount, g.Count)
				}
			}
			break
		}
		if len(f.Transactions) > 0 {
			line("Transaksi %s %s %s%s:", noun, word, label, suffix)
			for i, t := range f.Transactions {
				line("%s", txLine(i, t))
			}
			break
		}
		line("Belum ada %s %s%s.", noun, label, suffix)
	case MetricList:
		singleDay := f.Period != nil && f.Period.Days == 1
		emptyLabel := label
		if singleDay {
			var relative bool
			label, relative = f.dayLabel()
			emptyLabel = label
			if !relative {
				emptyLabel = "pada " + label
			}
		}
		count := int64(len(f.Transactions))
		if f.Result != nil {
			count = f.Result.Count
		}
		if count == 0 || len(f.Transactions) == 0 {
			line("Tidak ada %s %s%s.", noun, emptyLabel, suffix)
			break
		}
		var summary string
		if f.Type == TypeAll && f.Totals != nil {
			summary = fmt.Sprintf("Keluar %s, masuk %s", f.Totals.Spending, f.Totals.Income)
			if f.Totals.Saving > 0 {
				summary += ", tabungan " + f.Totals.Saving.String()
			}
		} else if f.Result != nil {
			summary = "Total " + f.Result.Total.String()
		}
		line("%s %s%s: %d transaksi. %s.", capitalize(noun), label, suffix, count, summary)
		shown := int64(len(f.Transactions))
		if !singleDay && count > shown {
			line("%d terbaru:", shown)
		}
		for i, t := range f.Transactions {
			if singleDay {
				line("%s", dayTxLine(i, t, f.Type == TypeAll))
			} else {
				line("%s", txLine(i, t))
			}
		}
		if singleDay && count > shown {
			line("Masih ada %d transaksi lainnya.", count-shown)
		}
	case MetricCompare:
		if f.Compare == nil {
			break
		}
		c := f.Compare
		line("%s %s%s: %s (%d transaksi).", capitalize(noun), c.Current.Label, suffix, c.Current.Total, c.Current.Count)
		line("%s %s: %s (%d transaksi).", capitalize(noun), c.Previous.Label, c.Previous.Total, c.Previous.Count)
		switch {
		case c.Difference == 0:
			line("Jumlahnya sama.")
		case c.ChangePct != nil:
			direction := "naik"
			diff := c.Difference
			if diff < 0 {
				direction, diff = "turun", -diff
			}
			line("Selisih: %s %s (%+d%%).", direction, diff, *c.ChangePct)
		default:
			line("Selisih: %s.", c.Difference)
		}
		if c.CurrentInProgress && c.PreviousToDate != nil {
			line("Catatan: periode sekarang masih berjalan. Sampai titik yang sama, %s %s %s.", noun, c.PreviousToDate.Label, c.PreviousToDate.Total)
		}
	case MetricBalance:
		if f.Balances == nil || len(f.Balances.Accounts) == 0 {
			line("Belum ada akun aktif.")
			break
		}
		line("Total saldo: %s", f.Balances.Total)
		for _, a := range f.Balances.Accounts {
			line("• %s: %s", a.Name, a.Balance)
		}
	case MetricBills:
		if f.Bills == nil || f.Bills.Active == 0 {
			line("Belum ada tagihan aktif.")
			break
		}
		bl := f.Bills
		line("Tagihan %s: %d aktif, total %s.", MonthLabel(bl.Month), bl.Active, bl.Total)
		if bl.UnpaidCount == 0 {
			line("Semua tagihan sudah dibayar.")
		} else {
			line("Belum dibayar: %d tagihan (%s):", bl.UnpaidCount, bl.UnpaidTotal)
			for _, item := range bl.Items {
				if item.Status != "paid" {
					line("• %s %s — %s", item.Name, item.Amount, billStatusLabel(item.Status, item.DueDay))
				}
			}
		}
		if bl.PaidCount > 0 {
			line("Sudah dibayar: %d tagihan (%s).", bl.PaidCount, bl.PaidTotal)
		}
	case MetricBudgets:
		if f.Budgets == nil || len(f.Budgets.Items) == 0 {
			month := ""
			if f.Budgets != nil {
				month = " untuk " + MonthLabel(f.Budgets.Month)
			}
			line("Belum ada budget%s.", month)
			break
		}
		bg := f.Budgets
		line("Budget %s: terpakai %s dari %s (sisa %s).", MonthLabel(bg.Month), bg.Spent, bg.Budget, bg.Remaining)
		for _, item := range bg.Items {
			line("• %s: %s / %s (%d%%)", item.Category, item.Spent, item.Budget, item.Pct)
		}
	case MetricSafeToSpend:
		s := f.SafeToSpend
		if s == nil {
			break
		}
		switch {
		case s.SafeToSpend > 0 && s.DaysLeft > 0:
			line("Masih aman. Aman dibelanjakan sampai akhir bulan: %s (sisa %d hari termasuk hari ini, sekitar %s per hari).", s.SafeToSpend, s.DaysLeft, s.SafePerDay)
		case s.SafeToSpend > 0:
			line("Aman dibelanjakan %s: %s.", MonthLabel(s.Month), s.SafeToSpend)
		default:
			line("Hati-hati: tidak ada lagi yang aman dibelanjakan %s (aman dibelanjakan %s).", MonthLabel(s.Month), s.SafeToSpend)
		}
		line("Sisa bulan ini: %s (pemasukan %s, pengeluaran %s, tabungan %s).", s.Remaining, s.Income, s.Spending, s.Saving)
		var reserved []string
		if s.UnpaidBillsCount > 0 {
			reserved = append(reserved, fmt.Sprintf("%d tagihan belum dibayar %s", s.UnpaidBillsCount, s.UnpaidBills))
		}
		if s.SavingsTarget > 0 {
			reserved = append(reserved, "target tabungan "+s.SavingsTarget.String())
		}
		if len(reserved) > 0 {
			line("Sudah dikurangi %s.", strings.Join(reserved, " dan "))
		}
		if s.BudgetTotal > 0 {
			line("Budget kategori: terpakai %s dari %s (sisa %s).", s.BudgetSpent, s.BudgetTotal, s.BudgetRemaining)
		}
	}
	if b.Len() == 0 {
		line("Ringkasan bulan ini: pemasukan %s, pengeluaran %s.", f.Baseline.ThisMonth.Income, f.Baseline.ThisMonth.Spending)
	}
	return b.String()
}
