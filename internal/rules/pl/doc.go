// Package pl checks the content rules that the Polish Ministry of Finance
// gives for the structured invoice FA(3) of the KSeF (Krajowy System
// e-Faktur), beyond its XML schema.
//
// The rules restate the brochure of the ministry on the logical structure
// FA(3): "Broszura informacyjna dotycząca struktury logicznej FA(3)",
// Warsaw, September 2025, published at
// https://ksef.podatki.gov.pl/media/0ivha0ua/broszura-informacyjna-dotyczaca-struktury-logicznej-fa-3.pdf
// (SHA-256 46250614ca218c2538380c2141228fa5d796217f50bca5224f68b3609db8c172).
// The brochure gives no rule identifiers: the rules follow the numbering
// KSF-xx of the KSeF check of package validate (KSF-01, an unreadable value;
// KSF-02, the scope of the check), and the description of each rule names
// the section, the table and the page of the brochure it restates.
//
// The brochure calls a field obligatory, optional (opcjonalny: required
// when a condition of the VAT act is met, without which the file is still
// correct) or facultative. The KSeF does not check these conditions on
// reception: an invoice that breaks them is accepted. The rules are errors
// when the invoice contradicts itself or a value the brochure prescribes
// (a sum, a flag, a role), and warnings when data that the brochure asks
// for is missing but the invoice stays consistent (KSF-03, KSF-04 and
// KSF-10).
//
// Only the rules that the brochure states without ambiguity and that the
// data of the invoice decide are checked; the XML schema already checks
// the choices between elements (P_19 or P_19N, NrKSeF or NrKSeFN…) and the
// fixed prefix PL of the seller. Not checked, as they need an
// interpretation of the brochure or data outside the invoice:
//
//   - the advance invoices that a settlement invoice (ROZ) lists
//     (FakturaZaliczkowa, table 45, p. 85): ROZ is also the mark of an
//     invoice issued without advance invoice under article 106b(1a) of the
//     VAT act (table 28, p. 54);
//   - P_6 or P_6A (tables 24 and 46, p. 45 and 88): the brochure keeps P_6A
//     for lines of different dates, but its own examples (Przykład 22 and
//     23 of the ministry) give P_6A on an invoice of one line;
//   - the lines (FaWiersz) of a correction (KOR, KOR_ROZ): a correction of
//     all the supplies of a period (article 106j(3)) needs none, and the
//     invoice does not say whether it is one, OkresFaKorygowanej being
//     optional (p. 86);
//   - the order data (Zamowienie) of an advance invoice, which the brochure
//     ties to article 106f(1)(4) of the VAT act without saying when it
//     applies (p. 134);
//   - the totals P_13_x of a settlement invoice, which hold the amounts
//     left to pay, not those of its lines (p. 52 and 86), those of a
//     simplified invoice (UPR), which article 106e(5)(3) of the VAT act
//     lets leave out (the example Przykład 16 of the ministry has none),
//     and the rates of 4 and 3 %, which the brochure does not tie to the
//     lump sum of taxis of P_13_4 (p. 49 and 92);
//   - the split payment P_18A (p. 55), which depends on the status of the
//     buyer and on the conversion of the amount into złotys; the reverse
//     charge P_18 of the services of article 100(1)(4) (np II), which the
//     brochure does not tie to P_18; the buyer's VAT number of an
//     intra-Community supply, not required for new means of transport sold
//     to a person who is not a taxable person (p. 18 and 64);
//   - any sum that the brochure does not define: the total P_15, the VAT of
//     a rate, the net amount of a line, the partial payments of an invoice
//     paid in full (ZnacznikZaplatyCzesciowej 2), whose amount due may be
//     that of Rozliczenie;
//   - the annotations that depend on the facts of the sale (P_16, P_17,
//     P_23, TP, GTU, procedures) and the checks of the KSeF on reception
//     (KSeF number, sender, date of sending).
package pl
