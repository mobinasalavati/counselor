// Package jalali converts Gregorian calendar dates to the Jalali (Solar Hijri) calendar and formats dates and
// numbers with Persian digits. The conversion is the standard jalaali algorithm (the leap-year breaks table
// of jalaali-js, valid for the Jalali years -61..3177), so no dependency is needed.
package jalali

import (
	"math"
	"strconv"
	"strings"
	"time"
)

// breaks holds the Jalali years at which the 33-year leap cycle shifts.
var breaks = [...]int{-61, 9, 38, 199, 426, 686, 756, 818, 1111, 1181, 1210, 1635, 2060, 2097, 2192, 2262, 2324, 2394, 2456, 3178}

// FromGregorian returns the Jalali year, month (1..12) and day of the calendar date of t (the date as t's
// own location shows it; domain dates are UTC midnights).
func FromGregorian(t time.Time) (year, month, day int) {
	gy, gm, gd := t.Date()
	return d2j(g2d(gy, int(gm), gd))
}

// ToGregorian returns the Gregorian date of the Jalali date jy/jm/jd as a UTC midnight. The input is not
// validated: callers pass a real Jalali date (month 1..12, day within the month).
func ToGregorian(jy, jm, jd int) time.Time {
	gy, gm, gd := d2g(j2d(jy, jm, jd))
	return time.Date(gy, time.Month(gm), gd, 0, 0, 0, 0, time.UTC)
}

// MonthBounds returns the first and last days (UTC midnights) of the Jalali month that contains t's
// calendar date.
func MonthBounds(t time.Time) (first, last time.Time) {
	y, m, _ := FromGregorian(t)
	first = ToGregorian(y, m, 1)
	ny, nm := y, m+1
	if m == 12 {
		ny, nm = y+1, 1
	}
	return first, ToGregorian(ny, nm, 1).AddDate(0, 0, -1)
}

// FormatDate is the Jalali date of t as "۱۴۰۵/۰۷/۱۶" (Persian digits, zero-padded month and day).
func FormatDate(t time.Time) string {
	y, m, d := FromGregorian(t)
	return PersianDigits(strconv.Itoa(y) + "/" + pad2(m) + "/" + pad2(d))
}

func pad2(n int) string {
	if n < 10 {
		return "0" + strconv.Itoa(n)
	}
	return strconv.Itoa(n)
}

var digits = strings.NewReplacer("0", "۰", "1", "۱", "2", "۲", "3", "۳", "4", "۴", "5", "۵", "6", "۶", "7", "۷", "8", "۸", "9", "۹")

// PersianDigits replaces every ASCII digit of s with its Persian one.
func PersianDigits(s string) string { return digits.Replace(s) }

// FormatNumber writes v with Persian digits, at most 2 decimals (the separator is the Persian «٫»), no
// trailing zeros and no thousands separator: 150 is "۱۵۰" and 12.5 is "۱۲٫۵". A number that is not finite is
// "۰".
func FormatNumber(v float64) string {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return "۰"
	}
	s := strconv.FormatFloat(v, 'f', 2, 64)
	s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	if s == "-0" {
		s = "0"
	}
	return strings.Replace(PersianDigits(s), ".", "٫", 1)
}

// jalCal returns, for the Jalali year jy, the number of years since the last leap year (0 for a leap year),
// the Gregorian year in which it begins and the day of March on which its first day falls.
func jalCal(jy int) (leap, gy, march int) {
	gy = jy + 621
	leapJ := -14
	jp := breaks[0]
	jump := 0
	for _, jm := range breaks[1:] {
		jump = jm - jp
		if jy < jm {
			break
		}
		leapJ += jump/33*8 + (jump%33)/4
		jp = jm
	}
	n := jy - jp

	// Leap years from AD 621 to the beginning of the Jalali year, in the Jalali calendar...
	leapJ += n/33*8 + (n%33+3)/4
	if jump%33 == 4 && jump-n == 4 {
		leapJ++
	}
	// ...and the same in the Gregorian calendar up to the year gy.
	leapG := gy/4 - (gy/100+1)*3/4 - 150
	march = 20 + leapJ - leapG

	if jump-n < 6 {
		n = n - jump + (jump+4)/33*33
	}
	leap = ((n+1)%33 - 1) % 4
	if leap == -1 {
		leap = 4
	}
	return leap, gy, march
}

// g2d is the Julian day number of a Gregorian date.
func g2d(gy, gm, gd int) int {
	d := (gy+(gm-8)/6+100100)*1461/4 + (153*((gm+9)%12)+2)/5 + gd - 34840408
	return d - (gy+100100+(gm-8)/6)/100*3/4 + 752
}

// d2g is the Gregorian year of a Julian day number, with month and day.
func d2g(jdn int) (gy, gm, gd int) {
	j := 4*jdn + 139361631
	j += (4*jdn+183187720)/146097*3/4*4 - 3908
	i := (j%1461)/4*5 + 308
	gd = (i%153)/5 + 1
	gm = (i/153)%12 + 1
	gy = j/1461 - 100100 + (8-gm)/6
	return gy, gm, gd
}

// j2d is the Julian day number of a Jalali date (jalaali-js), the inverse of d2j.
func j2d(jy, jm, jd int) int {
	_, gy, march := jalCal(jy)
	return g2d(gy, 3, march) + (jm-1)*31 - jm/7*(jm-7) + jd - 1
}

// d2j is the Jalali date of a Julian day number.
func d2j(jdn int) (jy, jm, jd int) {
	gy, _, _ := d2g(jdn)
	jy = gy - 621
	leap, _, march := jalCal(jy)
	k := jdn - g2d(gy, 3, march)
	if k >= 0 {
		if k <= 185 {
			return jy, 1 + k/31, k%31 + 1
		}
		k -= 186
	} else {
		jy--
		k += 179
		if leap == 1 {
			k++
		}
	}
	return jy, 7 + k/30, k%30 + 1
}
