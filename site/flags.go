package main

import (
	"fmt"
	"html/template"
)

// flagBox is the view box of every flag: 27 × 18, the 3:2 shape of most
// flags of Europe. The others (Switzerland, Belgium, Denmark…) are drawn in
// it too, so that they line up in a table.
const flagBox = "0 0 27 18"

// flags is the flag of each country of the site (compliance page, formats
// of the home page) and of each language, keyed by ISO 3166-1 alpha-2 code,
// EU for the European Union: the content of an SVG image of flagBox. The flags are shown at the size of a letter, so the
// coats of arms are simplified. They are inline images, not emoji, which
// Windows shows as two letters.
var flags = map[string]string{
	// Stripes.
	"AT": `<path fill="#c8102e" d="M0 0h27v18H0z"/><path fill="#fff" d="M0 6h27v6H0z"/>`,
	"BE": `<path d="M0 0h9v18H0z"/><path fill="#fdda24" d="M9 0h9v18H9z"/><path fill="#ef3340" d="M18 0h9v18h-9z"/>`,
	"BG": `<path fill="#fff" d="M0 0h27v6H0z"/><path fill="#00966e" d="M0 6h27v6H0z"/><path fill="#d62612" d="M0 12h27v6H0z"/>`,
	"DE": `<path d="M0 0h27v6H0z"/><path fill="#d00" d="M0 6h27v6H0z"/><path fill="#ffce00" d="M0 12h27v6H0z"/>`,
	"EE": `<path fill="#0072ce" d="M0 0h27v6H0z"/><path d="M0 6h27v6H0z"/><path fill="#fff" d="M0 12h27v6H0z"/>`,
	"FR": `<path fill="#002654" d="M0 0h9v18H0z"/><path fill="#fff" d="M9 0h9v18H9z"/><path fill="#ce1126" d="M18 0h9v18h-9z"/>`,
	"HU": `<path fill="#ce2939" d="M0 0h27v6H0z"/><path fill="#fff" d="M0 6h27v6H0z"/><path fill="#477050" d="M0 12h27v6H0z"/>`,
	"IE": `<path fill="#169b62" d="M0 0h9v18H0z"/><path fill="#fff" d="M9 0h9v18H9z"/><path fill="#ff883e" d="M18 0h9v18h-9z"/>`,
	"IT": `<path fill="#009246" d="M0 0h9v18H0z"/><path fill="#fff" d="M9 0h9v18H9z"/><path fill="#ce2b37" d="M18 0h9v18h-9z"/>`,
	"LT": `<path fill="#fdb913" d="M0 0h27v6H0z"/><path fill="#006a44" d="M0 6h27v6H0z"/><path fill="#c1272d" d="M0 12h27v6H0z"/>`,
	"LU": `<path fill="#ef3340" d="M0 0h27v6H0z"/><path fill="#fff" d="M0 6h27v6H0z"/><path fill="#00a3e0" d="M0 12h27v6H0z"/>`,
	"LV": `<path fill="#9e3039" d="M0 0h27v18H0z"/><path fill="#fff" d="M0 7.2h27v3.6H0z"/>`,
	"NL": `<path fill="#ae1c28" d="M0 0h27v6H0z"/><path fill="#fff" d="M0 6h27v6H0z"/><path fill="#21468b" d="M0 12h27v6H0z"/>`,
	"PL": `<path fill="#fff" d="M0 0h27v9H0z"/><path fill="#dc143c" d="M0 9h27v9H0z"/>`,
	"RO": `<path fill="#002b7f" d="M0 0h9v18H0z"/><path fill="#fcd116" d="M9 0h9v18H9z"/><path fill="#ce1126" d="M18 0h9v18h-9z"/>`,
	"UA": `<path fill="#0057b7" d="M0 0h27v9H0z"/><path fill="#ffd700" d="M0 9h27v9H0z"/>`,
	"CZ": `<path fill="#fff" d="M0 0h27v9H0z"/><path fill="#d7141a" d="M0 9h27v9H0z"/><path fill="#11457e" d="M0 0l13.5 9L0 18z"/>`,
	"GR": `<path fill="#0d5eaf" d="M0 0h27v18H0z"/><path fill="#fff" d="M10 2h17v2H10zM10 6h17v2H10zM0 10h27v2H0zM0 14h27v2H0zM4 0h2v10H4zM0 4h10v2H0z"/>`,
	"LI": `<path fill="#002b7f" d="M0 0h27v9H0z"/><path fill="#ce1126" d="M0 9h27v9H0z"/><path fill="#ffd83d" d="M4.2 6.8h4.6l.4-3.4-1.5 1.3-1.2-2.2-1.2 2.2-1.5-1.3z"/>`,
	"MT": `<path fill="#fff" d="M0 0h13.5v18H0z"/><path fill="#cf142b" d="M13.5 0H27v18H13.5z"/><path fill="#a0a0a0" stroke="#cf142b" stroke-width=".35" d="M3.6 1.6H5v1.6h1.6v1.4H5v1.6H3.6V4.6H2V3.2h1.6z"/>`,

	// Crosses.
	"CH": `<path fill="#da291c" d="M0 0h27v18H0z"/><path fill="#fff" d="M11.75 3.38h3.5v11.25h-3.5zM7.88 7.25h11.25v3.5H7.88z"/>`,
	"DK": `<path fill="#c8102e" d="M0 0h27v18H0z"/><path fill="#fff" d="M8.7 0h2.8v18H8.7zM0 7.6h27v2.8H0z"/>`,
	"FI": `<path fill="#fff" d="M0 0h27v18H0z"/><path fill="#002f6c" d="M7.5 0H12v18H7.5zM0 6.55h27v4.9H0z"/>`,
	"IS": `<path fill="#02529c" d="M0 0h27v18H0z"/><path fill="#fff" d="M7.56 0h4.32v18H7.56zM0 7h27v4H0z"/><path fill="#dc1e35" d="M8.64 0h2.16v18H8.64zM0 8h27v2H0z"/>`,
	"NO": `<path fill="#ba0c2f" d="M0 0h27v18H0z"/><path fill="#fff" d="M7.36 0h4.91v18H7.36zM0 6.75h27v4.5H0z"/><path fill="#00205b" d="M8.59 0h2.45v18H8.59zM0 7.88h27v2.25H0z"/>`,
	"SE": `<path fill="#006aa7" d="M0 0h27v18H0z"/><path fill="#fecc00" d="M8.4 0h3.4v18H8.4zM0 7.2h27v3.6H0z"/>`,
	// The red saltire is counterchanged: on the hoist side, the broad white
	// is above it.
	"GB": `<path fill="#012169" d="M0 0h27v18H0z"/><path stroke="#fff" stroke-width="3.6" d="M0 0l27 18M27 0 0 18"/><path fill="#c8102e" d="M0 0l13.5 9-.67 1L-.67 1zM0 18l13.5-9 .67 1L.67 19zM27 0 13.5 9l-.67-1L26.33-1zM27 18 13.5 9l.67-1 13.5 9z"/><path fill="#fff" d="M10.5 0h6v18h-6zM0 6h27v6H0z"/><path fill="#c8102e" d="M11.7 0h3.6v18h-3.6zM0 7.2h27v3.6H0z"/>`,

	// A sun: eight rays that widen to the edges and the corners, around a
	// disc in a red ring.
	"MK": `<path fill="#d20000" d="M0 0h27v18H0z"/><path fill="#ffe600" d="M13.5 9 0 7.2v3.6zM13.5 9 27 7.2v3.6zM13.5 9 11.3 0h4.4zM13.5 9 11.3 18h4.4zM13.5 9 0 1.6V0h2.6zM13.5 9 27 1.6V0h-2.6zM13.5 9 0 16.4V18h2.6zM13.5 9 27 16.4V18h-2.6z"/><circle cx="13.5" cy="9" r="3.2" fill="#d20000"/><circle cx="13.5" cy="9" r="2.6" fill="#ffe600"/>`,

	// A crescent and a star.
	"TR": `<path fill="#e30a17" d="M0 0h27v18H0z"/><circle cx="9.56" cy="9" r="4.5" fill="#fff"/><circle cx="10.69" cy="9" r="3.6" fill="#e30a17"/><path fill="#fff" d="M13.13 9 17.2 10.32 14.68 6.86v4.28L17.2 7.68z"/>`,

	// The European Union: twelve stars on a circle of a third of the height,
	// each of a ninth.
	"EU": `<path fill="#039" d="M0 0h27v18H0z"/><path fill="#fc0" d="M13.5 2 13.72 2.69 14.45 2.69 13.86 3.12 14.09 3.81 13.5 3.38 12.91 3.81 13.14 3.12 12.55 2.69 13.28 2.69zM16.5 2.8 16.72 3.49 17.45 3.49 16.86 3.92 17.09 4.61 16.5 4.19 15.91 4.61 16.14 3.92 15.55 3.49 16.28 3.49zM18.7 5 18.92 5.69 19.65 5.69 19.06 6.12 19.28 6.81 18.7 6.38 18.11 6.81 18.33 6.12 17.75 5.69 18.47 5.69zM19.5 8 19.72 8.69 20.45 8.69 19.86 9.12 20.09 9.81 19.5 9.38 18.91 9.81 19.14 9.12 18.55 8.69 19.28 8.69zM18.7 11 18.92 11.69 19.65 11.69 19.06 12.12 19.28 12.81 18.7 12.38 18.11 12.81 18.33 12.12 17.75 11.69 18.47 11.69zM16.5 13.2 16.72 13.89 17.45 13.89 16.86 14.31 17.09 15.01 16.5 14.58 15.91 15.01 16.14 14.31 15.55 13.89 16.28 13.89zM13.5 14 13.72 14.69 14.45 14.69 13.86 15.12 14.09 15.81 13.5 15.38 12.91 15.81 13.14 15.12 12.55 14.69 13.28 14.69zM10.5 13.2 10.72 13.89 11.45 13.89 10.86 14.31 11.09 15.01 10.5 14.58 9.91 15.01 10.14 14.31 9.55 13.89 10.28 13.89zM8.3 11 8.53 11.69 9.25 11.69 8.67 12.12 8.89 12.81 8.3 12.38 7.72 12.81 7.94 12.12 7.35 11.69 8.08 11.69zM7.5 8 7.72 8.69 8.45 8.69 7.86 9.12 8.09 9.81 7.5 9.38 6.91 9.81 7.14 9.12 6.55 8.69 7.28 8.69zM8.3 5 8.53 5.69 9.25 5.69 8.67 6.12 8.89 6.81 8.3 6.38 7.72 6.81 7.94 6.12 7.35 5.69 8.08 5.69zM10.5 2.8 10.72 3.49 11.45 3.49 10.86 3.92 11.09 4.61 10.5 4.19 9.91 4.61 10.14 3.92 9.55 3.49 10.28 3.49z"/>`,
	// Coats of arms.
	// The double-headed eagle of Albania, as a silhouette.
	"AL": `<path fill="#e41e20" d="M0 0h27v18H0z"/><path d="M13.5 5.2 12.9 4.4 12.5 3.2 11.7 2.9 10.9 3.6 11.7 3.8 12 4.6 12.2 5.8 10.6 5 8.7 4.2 6.8 4 7.4 5 6.9 5.5 7.9 6.3 7.4 6.9 8.4 7.6 8 8.2 9.3 8.8 9.1 9.4 10.7 9.8 11.9 10.3 12 11.2 11.2 12.2 11.8 12.4 12.4 11.9 12.3 13.2 12.9 14.6 13.5 14 14.1 14.6 14.7 13.2 14.6 11.9 15.2 12.4 15.8 12.2 15 11.2 15.1 10.3 16.3 9.8 17.9 9.4 17.7 8.8 19 8.2 18.6 7.6 19.6 6.9 19.1 6.3 20.1 5.5 19.6 5 20.2 4 18.3 4.2 16.4 5 14.8 5.8 15 4.6 15.3 3.8 16.1 3.6 15.3 2.9 14.5 3.2 14.1 4.4z"/>`,
	"CY": `<path fill="#fff" d="M0 0h27v18H0z"/><path fill="#d57800" stroke="#d57800" stroke-width=".4" stroke-linejoin="round" d="M7.2 8.6 8.6 7.3l2.4-.7 4-.4 5-2-2.8 2.6-.6 1.4-2.1 1.4-2.5.4-2.8-.2-1.8-.7z"/><path fill="none" stroke="#4e5b31" stroke-width=".6" stroke-linecap="round" d="M9.5 12q1.8 2.4 4 2.6M17.5 12q-1.8 2.4-4 2.6"/><path fill="#4e5b31" d="M10.43 13.06a.6.6 0 0 1-.53-.86.6.6 0 0 1 .53.86zM11.4 13.85a.6.6 0 0 1-.4-.9.6.6 0 0 1 .4.9zM12.43 14.36a.6.6 0 0 1-.18-.91.6.6 0 0 1 .18.91zM10.43 13.06a.6.6 0 0 1-.45.75.6.6 0 0 1 .45-.75zM11.4 13.85a.6.6 0 0 1-.25.8.6.6 0 0 1 .25-.8zM16.57 13.06a.6.6 0 0 1 .53-.86.6.6 0 0 1-.53.86zM15.6 13.85a.6.6 0 0 1 .4-.9.6.6 0 0 1-.4.9zM14.57 14.36a.6.6 0 0 1 .18-.91.6.6 0 0 1-.18.91zM16.57 13.06a.6.6 0 0 1 .45.75.6.6 0 0 1-.45-.75zM15.6 13.85a.6.6 0 0 1 .25.8.6.6 0 0 1-.25-.8z"/>`,
	"ES": `<path fill="#aa151b" d="M0 0h27v18H0z"/><path fill="#f1bf00" d="M0 4.5h27v9H0z"/><path fill="#9c9c9c" d="M5.9 6.4h.7V12h-.7zM11.4 6.4h.7V12h-.7z"/><path fill="#c8102e" d="M7.2 6.4h3.6v3.2c0 1.3-.8 2.1-1.8 2.5-1-.4-1.8-1.2-1.8-2.5z"/><path fill="#fff" d="M9 6.4h1.8V9H9z"/><path fill="#f1bf00" d="M7.2 9H9v2.4H7.2z"/><path fill="#b8860b" d="M7.4 6.2l-.2-1.3.9.5.9-.9.9.9.9-.5-.2 1.3z"/>`,
	"HR": `<path fill="#f00" d="M0 0h27v6H0z"/><path fill="#fff" d="M0 6h27v6H0z"/><path fill="#171796" d="M0 12h27v6H0z"/><path fill="#f00" d="M10.5 4.5h6v5a3 3 0 0 1-6 0z"/><path fill="#fff" d="M12 4.5h1.5V6H12zM15 4.5h1.5V6H15zM10.5 6H12v1.5h-1.5zM13.5 6H15v1.5h-1.5zM12 7.5h1.5V9H12zM15 7.5h1.5V9H15zM10.5 9H12v1.5h-1.5zM13.5 9H15v1.5h-1.5zM12 10.5h1.5V12H12zM15 10.5h1.5V12H15z"/>`,
	"MD": `<path fill="#0046ae" d="M0 0h9v18H0z"/><path fill="#ffd200" d="M9 0h9v18H9z"/><path fill="#cc092f" d="M18 0h9v18h-9z"/><path fill="#a77b3b" d="M13.5 2.9c.4 0 .7.3.7.7l-.2.5 2.8-1.3-.3 1.6.4.2-.5 1.4.3.3-1.2 3-1.1.9.5 2.4-1.4 1-1.4-1 .5-2.4-1.1-.9-1.2-3 .3-.3-.5-1.4.4-.2-.3-1.6 2.8 1.3-.2-.5c0-.4.3-.7.7-.7z"/><path fill="#cc092f" d="M12.4 6h2.2v1.8h-2.2z"/><path fill="#0046ae" d="M12.4 7.8h2.2v1.2c0 .5-.4.8-1.1 1-.7-.2-1.1-.5-1.1-1z"/><path fill="#ffd200" d="M13.1 6.3h.8l.1 1-.5.3-.5-.3z"/>`,
	"ME": `<path fill="#d4af3a" d="M0 0h27v18H0z"/><path fill="#c40308" d="M.9.9h25.2v16.2H.9z"/><path fill="#d4af3a" d="M13.5 6.9 12.5 7.5 9.3 5.3l.2 3.4 1.1 1.8 1.7.4.3 1.6-.8.8 2-.4 2 .4-.8-.8.3-1.6 1.7-.4 1.1-1.8.2-3.4-3.2 2.2zM12.4 4l.5.5.6-.6.6.6.5-.5-.2 1.2h-1.8zM12.5 7.5l-1-1.6.6-.5 1.2 1.6zM14.5 7.5l1-1.6-.6-.5-1.2 1.6zM11.2 5.3l-.8.4.8.3zM15.8 5.3l.8.4-.8.3z"/><circle cx="11.7" cy="5.6" r=".6" fill="#d4af3a"/><circle cx="15.3" cy="5.6" r=".6" fill="#d4af3a"/><path fill="#1d5e91" d="M12.75 8.1h1.5v1.5c0 .7-.35 1.05-.75 1.3-.4-.25-.75-.6-.75-1.3z"/>`,
	"PT": `<path fill="#060" d="M0 0h10.8v18H0z"/><path fill="#f00" d="M10.8 0H27v18H10.8z"/><circle cx="10.8" cy="9" r="3.6" fill="none" stroke="#ffd700"/><path fill="#f00" stroke="#fff" stroke-width=".25" d="M9.2 6.6h3.2v2.8a1.6 1.6 0 0 1-3.2 0z"/><path fill="#fff" d="M9.8 7.2h2v2.2a1 1 0 0 1-2 0z"/><path fill="#039" d="M10.55 7.6h.5v.5h-.5zM10.55 8.4h.5v.5h-.5zM10.55 9.2h.5v.5h-.5zM9.95 8.4h.5v.5h-.5zM11.15 8.4h.5v.5h-.5z"/>`,
	// Serbia: the lesser coat of arms, shifted toward the hoist by a
	// seventh of the length.
	"RS": `<path fill="#c6363c" d="M0 0h27v6H0z"/><path fill="#0c4076" d="M0 6h27v6H0z"/><path fill="#fff" d="M0 12h27v6H0z"/><path fill="#edb92e" d="M7.6 4.4V2.8l1 .8 1-1.2 1 1.2 1-.8v1.6z"/><path fill="#c6363c" stroke="#edb92e" stroke-width=".4" d="M7.4 4.8h4.4v4.4a2.2 2.2 0 0 1-4.4 0z"/><path fill="#fff" d="M7.9 6.2l1.7 1.2 1.7-1.2v2.2l-1.7 1.4-1.7-1.4z"/>`,
	"SI": `<path fill="#fff" d="M0 0h27v6H0z"/><path fill="#005da4" d="M0 6h27v6H0z"/><path fill="#ed1c24" d="M0 12h27v6H0z"/><path fill="#005da4" stroke="#ed1c24" stroke-width=".35" d="M4.6 3h4.8v3.6c0 1.6-1.1 2.5-2.4 3-1.3-.5-2.4-1.4-2.4-3z"/><path fill="#fff" d="M5.1 6.9 6.2 5.1l.4.5.4-.9.4.9.4-.5 1.1 1.8z"/><path fill="none" stroke="#fff" stroke-width=".35" d="M5.3 7.6q.43-.3.85 0t.85 0 .85 0 .85 0"/>`,
	"SK": `<path fill="#fff" d="M0 0h27v6H0z"/><path fill="#0b4ea2" d="M0 6h27v6H0z"/><path fill="#ee1c25" d="M0 12h27v6H0z"/><path fill="#fff" d="M5.5 3.4h6.6v6c0 2.6-1.7 3.9-3.3 4.8-1.6-.9-3.3-2.2-3.3-4.8z"/><path fill="#ee1c25" d="M5.95 3.85h5.7v5.5c0 2.3-1.4 3.4-2.85 4.2-1.45-.8-2.85-1.9-2.85-4.2z"/><path fill="#fff" d="M8.45 5h.7v6.3h-.7zM7.6 6.3H10v.6H7.6zM7.1 7.9h3.4v.7H7.1z"/><path fill="#0b4ea2" d="M6.7 11.8a.9.9 0 0 1 1.35-.5.75.75 0 0 1 1.5 0A.9.9 0 0 1 10.9 11.8c-.6.7-1.2 1.1-2.1 1.5-.9-.4-1.5-.8-2.1-1.5z"/>`,
}

// Flag returns the flag of a country as an inline SVG image. The image is
// decorative: the name of the country or of the language follows it.
func (p *page) Flag(code string) (template.HTML, error) {
	f, ok := flags[code]
	if !ok {
		return "", fmt.Errorf("no flag for %q in flags.go", code)
	}
	return template.HTML(`<svg class="flag-icon" viewBox="` + flagBox + `" aria-hidden="true">` + f + `</svg>`), nil
}

// NamedFlag returns the flag of a country for a place where its name is not
// written next to it: the name, the text country_<code>, shows on hover
// and is read by screen readers.
func (p *page) NamedFlag(code string) (template.HTML, error) {
	f, err := p.Flag(code)
	if err != nil {
		return "", err
	}
	name, ok := p.P["country_"+code]
	if !ok {
		return "", fmt.Errorf("no text country_%s", code)
	}
	name = template.HTMLEscapeString(name)
	return `<span class="flag-named" title="` + template.HTML(name) + `">` + f + `<span class="sr">` + template.HTML(name) + `</span></span>`, nil
}
