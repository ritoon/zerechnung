package validate

import (
	"errors"
	"fmt"
	"strconv"

	"github.com/ritoon/zerechnung/cii"
	"github.com/ritoon/zerechnung/earve"
	"github.com/ritoon/zerechnung/ebinterface"
	"github.com/ritoon/zerechnung/eslog"
	"github.com/ritoon/zerechnung/facturae"
	"github.com/ritoon/zerechnung/fatturapa"
	"github.com/ritoon/zerechnung/finvoice"
	"github.com/ritoon/zerechnung/internal/xmltree"
	"github.com/ritoon/zerechnung/invoice"
	"github.com/ritoon/zerechnung/isdoc"
	"github.com/ritoon/zerechnung/ksef"
	"github.com/ritoon/zerechnung/onlineszamla"
	"github.com/ritoon/zerechnung/teappsxml"
	ublxml "github.com/ritoon/zerechnung/ubl"
	"github.com/ritoon/zerechnung/ubltr"
)

// ErrNotInvoice is returned by Parse for an XML document whose root element
// is not that of an invoice of a syntax it reads.
var ErrNotInvoice = errors.New("validate: not a CII, UBL, UBL-TR, FatturaPA, Facturae, ebInterface, Finvoice, TEAPPSXML, e-arve, Online Számla, e-SLOG, ISDOC or KSeF invoice")

// Parse reads and validates an invoice, parsing the XML once instead of
// twice for a Parse function followed by XML. The report is the one XML
// returns. The invoice and the error are those of the Parse function of
// the syntax of the document:
//   - cii.Parse for a CII invoice (ZUGFeRD 1.0 included)
//   - earve.Parse
//   - ebinterface.Parse
//   - eslog.Parse
//   - facturae.Parse
//   - fatturapa.Parse
//   - finvoice.Parse
//   - isdoc.Parse
//   - ksef.Parse
//   - onlineszamla.Parse
//   - teappsxml.Parse
//   - ubl.Parse
//   - ubltr.Parse
//
// As with them, an invoice with values that cannot be read comes with an
// *IssuesError of its package, which lists them. An XML that cannot be
// parsed, or whose root element is none of these, gives no invoice, an
// error (ErrNotInvoice for the latter) and the report that says why.
func Parse(data []byte, opts *Options) (*invoice.Invoice, *Report, error) {
	root, err := xmltree.Parse(data)
	r := xmlReport(data, root, err, opts)
	if err != nil {
		return nil, r, fmt.Errorf("validate: %w", err)
	}
	inv, err := readTree(root)
	return inv, r, err
}

// readTree reads the invoice of root as the Parse function of its syntax
// does.
func readTree(root *xmltree.Node) (*invoice.Invoice, error) {
	switch {
	case root.Name == "CrossIndustryInvoice" && root.Space == cii.NamespaceRSM, cii.IsZUGFeRD1(root):
		inv, issues := cii.ParseTree(root)
		if len(issues) > 0 {
			return inv, &cii.IssuesError{Issues: issues}
		}
		return inv, nil
	case ubltr.IsUBLTR(root):
		inv, issues := ubltr.ParseTree(root)
		if len(issues) > 0 {
			return inv, &ubltr.IssuesError{Issues: issues}
		}
		return inv, nil
	case ublxml.IsUBL(root):
		inv, issues := ublxml.ParseTree(root)
		if len(issues) > 0 {
			return inv, &ublxml.IssuesError{Issues: issues}
		}
		return inv, nil
	case fatturapa.IsFatturaPA(root):
		// As fatturapa.Parse: the first invoice of a batch (lotto).
		invs, issues := fatturapa.ParseTree(root)
		if len(invs) > 1 {
			issues = append(issues, fatturapa.Issue{Message: "the document holds " + strconv.Itoa(len(invs)) +
				" invoices (lotto); only the first is read, ParseAll reads them all"})
		}
		var err error
		if len(issues) > 0 {
			err = &fatturapa.IssuesError{Issues: issues}
		}
		if len(invs) == 0 {
			return nil, err
		}
		return invs[0], err
	case facturae.IsFacturae(root):
		// As facturae.Parse: the first invoice of a batch.
		invs, issues := facturae.ParseTree(root)
		if len(invs) > 1 {
			issues = append(issues, facturae.Issue{Message: "the document holds " + strconv.Itoa(len(invs)) +
				" invoices (batch); only the first is read, ParseAll reads them all"})
		}
		var err error
		if len(issues) > 0 {
			err = &facturae.IssuesError{Issues: issues}
		}
		if len(invs) == 0 {
			return nil, err
		}
		return invs[0], err
	case ebinterface.IsEbInterface(root):
		inv, issues := ebinterface.ParseTree(root)
		if len(issues) > 0 {
			return inv, &ebinterface.IssuesError{Issues: issues}
		}
		return inv, nil
	case finvoice.IsFinvoice(root):
		inv, issues := finvoice.ParseTree(root)
		if len(issues) > 0 {
			return inv, &finvoice.IssuesError{Issues: issues}
		}
		return inv, nil
	case teappsxml.IsTEAPPSXML(root):
		// As teappsxml.Parse: the first invoice of the document.
		invs, issues := teappsxml.ParseTree(root)
		if len(invs) > 1 {
			issues = append(issues, teappsxml.Issue{Message: "the document holds " + strconv.Itoa(len(invs)) +
				" invoices; only the first is read, ParseAll reads them all"})
		}
		var err error
		if len(issues) > 0 {
			err = &teappsxml.IssuesError{Issues: issues}
		}
		if len(invs) == 0 {
			return nil, err
		}
		return invs[0], err
	case earve.IsEArve(root):
		// As earve.Parse: the first invoice of the file.
		invs, issues := earve.ParseTree(root)
		if len(invs) > 1 {
			issues = append(issues, earve.Issue{Message: "the file holds " + strconv.Itoa(len(invs)) +
				" invoices; only the first is read, ParseAll reads them all"})
		}
		var err error
		if len(issues) > 0 {
			err = &earve.IssuesError{Issues: issues}
		}
		if len(invs) == 0 {
			return nil, err
		}
		return invs[0], err
	case onlineszamla.IsInvoiceData(root):
		// As onlineszamla.Parse: the first invoice of a batch modification
		// (batchInvoice).
		return onlineszamla.ParseTreeFirst(root)
	case eslog.IsESLOG(root):
		inv, issues := eslog.ParseTree(root)
		if len(issues) > 0 {
			return inv, &eslog.IssuesError{Issues: issues}
		}
		return inv, nil
	case isdoc.IsISDOC(root):
		inv, issues := isdoc.ParseTree(root)
		if len(issues) > 0 {
			return inv, &isdoc.IssuesError{Issues: issues}
		}
		return inv, nil
	case ksef.IsFaktura(root):
		inv, issues := ksef.ParseTree(root)
		if len(issues) > 0 {
			return inv, &ksef.IssuesError{Issues: issues}
		}
		return inv, nil
	}
	return nil, fmt.Errorf("%w: root element <%s> in namespace %q", ErrNotInvoice, root.Name, root.Space)
}
