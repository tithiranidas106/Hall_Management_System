package main

import "testing"

func TestValidAcademicYear(t *testing.T) {
	valid := []string{"2026-2027", "1999-2000"}
	for _, year := range valid {
		if !validAcademicYear(year) {
			t.Errorf("expected %q to be valid", year)
		}
	}
	invalid := []string{"", "2026", "2026-2028", "26-2027", "2026/2027", "2026-27"}
	for _, year := range invalid {
		if validAcademicYear(year) {
			t.Errorf("expected %q to be invalid", year)
		}
	}
}

func TestPaymentStatus(t *testing.T) {
	cases := []struct {
		fee, paid int64
		want      string
	}{
		{12000, 0, "Unpaid"},
		{12000, 3500, "Partial"},
		{12000, 12000, "Paid"},
		{12000, 14000, "Paid"},
		{0, 0, "Unpaid"},
	}
	for _, tc := range cases {
		if got := paymentStatus(tc.fee, tc.paid); got != tc.want {
			t.Errorf("paymentStatus(%d,%d) = %q, want %q", tc.fee, tc.paid, got, tc.want)
		}
	}
}
