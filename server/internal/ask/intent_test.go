package ask

import "testing"

func TestClassify(t *testing.T) {
	tests := []struct {
		text string
		want Intent
	}{
		{"berapa pengeluaran hari ini?", IntentQuestion},
		{"berapa pengeluaran hari ini", IntentQuestion},
		{"rata-rata pengeluaran minggu ini berapa?", IntentQuestion},
		{"rata2 jajan bulan ini", IntentQuestion},
		{"how much did I spend this week?", IntentQuestion},
		{"how many transactions today", IntentQuestion},
		{"what is my biggest expense this month", IntentQuestion},
		{"show my last 5 transactions", IntentQuestion},
		{"kategori paling boros bulan ini apa?", IntentQuestion},
		{"tagihan apa yang belum dibayar?", IntentQuestion},
		{"tagihan yang belum dibayar", IntentQuestion},
		{"udah bayar listrik belum", IntentQuestion},
		{"bandingkan pengeluaran bulan ini vs bulan lalu", IntentQuestion},
		{"compare spending this month vs last month", IntentQuestion},
		{"kalau minggu lalu?", IntentQuestion},
		{"gimana keuanganku bulan ini?", IntentQuestion},
		{"ringkasan bulan ini", IntentQuestion},
		{"sisa budget bulan ini", IntentQuestion},
		{"saldo", IntentQuestion},
		{"pengeluaran 7 hari terakhir", IntentQuestion},
		{"minggu lalu", IntentQuestion},
		{"berapa transaksi di atas 100rb?", IntentQuestion},
		{"total pengeluaran bulan ini?", IntentQuestion},
		{"laporan desember 2026", IntentQuestion},
		{"rata2 jajan seminggu ini berapa ya", IntentQuestion},
		{"masih aman gak buat belanja sampai akhir bulan?", IntentQuestion},
		{"masih aman gak buat belanja", IntentQuestion},
		{"jajan sepekan ini", IntentQuestion},
		{"makan siang kemarin", IntentUnknown},
		{"berapa total pengeluaran hari ini?", IntentQuestion},
		{"aku paling boros di kategori apa bulan ini?", IntentQuestion},
		{"how much did I spend on food last month?", IntentQuestion},
		{"kemarin aku beli apa aja?", IntentQuestion},
		{"td beli bensin 50rb", IntentTransaction},
		{"makan siang 25rb", IntentTransaction},
		{"gajian 10jt", IntentTransaction},
		{"saya hari ini makan gorengan 20K", IntentTransaction},
		{"bensin 50k kemarin", IntentTransaction},
		{"kopi 15.000", IntentTransaction},
		{"parkir 2000", IntentTransaction},
		{"Rp 35.000 nasi padang", IntentTransaction},
		{"makan siang dua puluh lima ribu", IntentTransaction},
		{"bayar tagihan listrik 300rb", IntentTransaction},
		{"top up gopay 100rb", IntentTransaction},
		{"total belanja 150rb", IntentTransaction},
		{"sudah bayar wifi 350rb", IntentTransaction},
		{"transfer ke tabungan 1jt", IntentTransaction},
		{"pengeluaran hari ini 50rb", IntentUnknown},
		{"kapan terakhir beli kopi?", IntentQuestion},
		{"akun mana yang paling sering dipakai?", IntentQuestion},
		{"apa kabar?", IntentUnknown},
		{"how are you", IntentUnknown},
		{"halo", IntentUnknown},
		{"makasih", IntentUnknown},
		{"", IntentUnknown},
	}
	for _, tt := range tests {
		t.Run(tt.text, func(t *testing.T) {
			if got := Classify(tt.text); got != tt.want {
				t.Errorf("Classify(%q) = %s, want %s", tt.text, got, tt.want)
			}
		})
	}
}
