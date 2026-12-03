package schematron

import (
	"math"
	"math/big"
	"strconv"
	"strings"
)

// fnFormatNumber implements format-number() of XSLT 2.0 with the default
// decimal format: a number formatted by a picture string. The number is an
// xs:double when untyped, NaN for the empty sequence. The picture has a
// positive sub-picture and an optional negative one after a semicolon;
// each has a prefix and a suffix of passive characters around a mantissa
// of digits (0 to 9 mandatory, # optional), grouping separators (,) and a
// decimal separator (.). A % or ‰ in the prefix or the suffix multiplies
// the number by 100 or 1000.
//
// As Saxon does, an xs:double is first converted to the xs:decimal of its
// shortest representation, without a run of nine zeros or nines that the
// conversion back to xs:double would ignore, then rounded half to even to
// the decimals of the picture: 2.675 gives 2.68, 1.005 gives 1.00. A
// negative number, negative zero included, gets the negative sub-picture
// or a minus sign, even when it rounds to zero: -0.001 gives -0.00 with
// the picture 0.00.
func fnFormatNumber(_ *ctx, c *call, a []seq) (seq, error) {
	pic, ok, err := oneAtomic(a[1], c.name)
	if err != nil {
		return nil, err
	}
	if !ok || pic.k != kString && pic.k != kUntyped {
		return nil, dynErr("format-number: the picture is not a string")
	}
	i, ok, err := oneAtomic(a[0], c.name)
	if err != nil {
		return nil, err
	}
	num := item{k: kDouble, f: math.NaN()}
	switch {
	case !ok:
	case i.numeric():
		num = i
	case i.k == kUntyped:
		if num, err = toDouble(i); err != nil {
			return nil, err
		}
	default:
		return nil, dynErr("format-number: %s is not a number", typeName(i))
	}
	s, err := formatNumber(num, pic.s)
	if err != nil {
		return nil, err
	}
	return strItem(s), nil
}

// subPicture is a sub-picture of format-number.
type subPicture struct {
	prefix, suffix string
	minInt         int   // mandatory digits of the integer part
	minFrac        int   // mandatory digits of the fractional part
	maxFrac        int   // digits of the fractional part
	groups         []int // positions of the grouping separators, in digits from the decimal separator
	scale          int   // 2 for %, 3 for ‰
}

func isPictureActive(r rune) bool {
	return r == '#' || r == '.' || r == ',' || r >= '0' && r <= '9'
}

func parseSubPicture(p string) (subPicture, error) {
	var sp subPicture
	first, last := -1, -1
	for i, r := range p {
		if isPictureActive(r) {
			if first < 0 {
				first = i
			}
			last = i + len(string(r))
		}
	}
	if first < 0 {
		return sp, dynErr("format-number: picture %q has no digit", p)
	}
	sp.prefix, sp.suffix = p[:first], p[last:]
	for _, part := range []string{sp.prefix, sp.suffix} {
		if strings.ContainsRune(part, '%') {
			sp.scale = 2
		}
		if strings.ContainsRune(part, '‰') {
			sp.scale = 3
		}
	}
	mantissa := p[first:last]
	if strings.Count(mantissa, ".") > 1 {
		return sp, dynErr("format-number: picture %q has two decimal separators", p)
	}
	intPart, fracPart, _ := strings.Cut(mantissa, ".")
	digits, optional := 0, false
	for i := len(intPart) - 1; i >= 0; i-- {
		switch ch := intPart[i]; {
		case ch == ',':
			if digits == 0 || i == 0 {
				return sp, dynErr("format-number: picture %q has a misplaced grouping separator", p)
			}
			sp.groups = append(sp.groups, digits)
		case ch >= '0' && ch <= '9':
			if optional {
				return sp, dynErr("format-number: picture %q has a mandatory digit before an optional one", p)
			}
			sp.minInt++
			digits++
		case ch == '#':
			optional = true
			digits++
		default:
			return sp, dynErr("format-number: picture %q has a passive character in its mantissa", p)
		}
	}
	optional = false
	for i := 0; i < len(fracPart); i++ {
		switch ch := fracPart[i]; {
		case ch >= '0' && ch <= '9':
			if optional {
				return sp, dynErr("format-number: picture %q has a mandatory digit after an optional one", p)
			}
			sp.minFrac++
			sp.maxFrac++
		case ch == '#':
			optional = true
			sp.maxFrac++
		default:
			return sp, dynErr("format-number: picture %q has a misplaced character in its fractional part", p)
		}
	}
	if sp.minInt == 0 && sp.maxFrac == 0 {
		sp.minInt = 1
	}
	return sp, nil
}

// formatNumber formats a numeric item with picture pic.
func formatNumber(num item, pic string) (string, error) {
	parts := strings.Split(pic, ";")
	if len(parts) > 2 {
		return "", dynErr("format-number: picture %q has more than two sub-pictures", pic)
	}
	pos, err := parseSubPicture(parts[0])
	if err != nil {
		return "", err
	}
	prefix, suffix := pos.prefix, pos.suffix
	var r *big.Rat
	negative := false
	if num.k == kDouble {
		switch {
		case math.IsNaN(num.f):
			return "NaN", nil
		case math.IsInf(num.f, 0):
		default:
			r, _ = new(big.Rat).SetString(adjustToDecimal(num.f))
		}
		negative = num.f < 0 || num.f == 0 && math.Signbit(num.f)
	} else {
		r = num.r
		negative = r.Sign() < 0
	}
	if negative {
		if len(parts) == 2 {
			neg, err := parseSubPicture(parts[1])
			if err != nil {
				return "", err
			}
			prefix, suffix = neg.prefix, neg.suffix
		} else {
			prefix = "-" + prefix
		}
	}
	if r == nil {
		return prefix + "Infinity" + suffix, nil
	}
	abs := new(big.Rat).Abs(r)
	if pos.scale > 0 {
		abs.Mul(abs, new(big.Rat).SetInt(new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(pos.scale)), nil)))
	}
	// Round half to even to pos.maxFrac decimals.
	unit := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(pos.maxFrac)), nil)
	scaled := new(big.Rat).Mul(abs, new(big.Rat).SetInt(unit))
	q, m := new(big.Int).QuoRem(scaled.Num(), scaled.Denom(), new(big.Int))
	switch c := new(big.Int).Lsh(m, 1).Cmp(scaled.Denom()); {
	case c > 0, c == 0 && q.Bit(0) == 1:
		q.Add(q, big.NewInt(1))
	}
	ip, fp := new(big.Int).QuoRem(q, unit, new(big.Int))
	frac := ""
	if pos.maxFrac > 0 {
		frac = fp.String()
		frac = strings.Repeat("0", pos.maxFrac-len(frac)) + frac
		frac = strings.TrimRight(frac, "0")
		if len(frac) < pos.minFrac {
			frac += strings.Repeat("0", pos.minFrac-len(frac))
		}
	}
	ints := ""
	if ip.Sign() > 0 {
		ints = ip.String()
	}
	if len(ints) < pos.minInt {
		ints = strings.Repeat("0", pos.minInt-len(ints)) + ints
	}
	ints = group(ints, pos.groups)
	if frac != "" {
		return prefix + ints + "." + frac + suffix, nil
	}
	return prefix + ints + suffix, nil
}

// group inserts the grouping separators in the digits of an integer part:
// at the positions of the picture, repeated when they are regular (all
// multiples of the first).
func group(digits string, groups []int) string {
	if len(groups) == 0 || len(digits) == 0 {
		return digits
	}
	at := map[int]bool{}
	for _, g := range groups {
		at[g] = true
	}
	regular := true
	for _, g := range groups {
		if g%groups[0] != 0 {
			regular = false
		}
	}
	var b strings.Builder
	n := len(digits)
	for i := range n {
		pos := n - i // digits from here to the decimal separator
		if i > 0 && (at[pos] || regular && pos%groups[0] == 0) {
			b.WriteByte(',')
		}
		b.WriteByte(digits[i])
	}
	return b.String()
}

// adjustToDecimal returns the decimal digits of an xs:double for
// format-number, as Saxon chooses them (FormatNumber.adjustToDecimal): the
// shortest representation of f, unless a run of nine zeros or nines in it
// can be removed, or rounded up, without changing the xs:double it reads
// as.
func adjustToDecimal(f float64) string {
	const zeros, nines = "000000000", "999999999"
	s := strconv.FormatFloat(f, 'f', -1, 64)
	start := 0
	if s[0] == '-' {
		start = 1
	}
	p := strings.IndexByte(s, '.')
	mapDigits := func(from int) string {
		var b strings.Builder
		for _, ch := range s[from:] {
			if ch == '.' {
				b.WriteByte('.')
			} else {
				b.WriteByte('0')
			}
		}
		return b.String()
	}
	trial := ""
	if i := strings.LastIndex(s, zeros); i > 0 {
		if p < 0 || i < p {
			trial = s[:i] + mapDigits(i)
		} else {
			trial = s[:i]
		}
	} else if i := strings.Index(s, nines); i >= 0 {
		if i == start {
			trial = s[:start] + "1" + mapDigits(start)
		} else {
			for i >= 0 && (s[i] == '9' || s[i] == '.') {
				i--
			}
			switch {
			case i < 0 || s[i] == '-':
			case p < 0 || i < p:
				trial = s[:i] + string(s[i]+1) + mapDigits(i+1)
			default:
				trial = s[:i] + string(s[i]+1)
			}
		}
	}
	if trial = strings.TrimSuffix(trial, "."); trial != "" && trial != "-" {
		if g, err := strconv.ParseFloat(trial, 64); err == nil && g == f {
			return trial
		}
	}
	return s
}
