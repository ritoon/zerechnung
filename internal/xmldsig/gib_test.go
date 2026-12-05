package xmldsig

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"os"
	"path"
	"strings"
	"testing"

	"github.com/ritoon/zerechnung/internal/sigalg"
)

// TestGIBSamples checks the signed invoices of the e-Fatura package of the
// GİB (the archive named by FX_EFATURA, conformance/fetch.sh), sealed with
// a test certificate of financial seal of Kamu SM: VerifyAt finds their
// ds:Signature in the UBL extension, their signed properties verify, and
// their signature value verifies on ds:SignedInfo canonicalized inclusively
// in its place in the document, with the namespaces it inherits. Their
// document digest does not: the examples were edited after they were
// signed, which VerifyAt reports. In TEKNOLOJI_DESTEK.xml, the Ids of the
// signature were renamed too, but the one its reference to the signed
// properties designates: VerifyAt only reports it invalid. The other
// documents of the package (application responses, one of which is not
// well-formed, and envelopes) are not invoices. The package is not copied
// into the repository, as the GİB states no licence for it.
func TestGIBSamples(t *testing.T) {
	file := os.Getenv("FX_EFATURA")
	if file == "" {
		t.Skip("FX_EFATURA not set (conformance/fetch.sh)")
	}
	zr, err := zip.OpenReader(file)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	n, edited := 0, 0
	for _, f := range zr.File {
		if path.Dir(f.Name) != "e-FaturaPaketi/xml" || path.Ext(f.Name) != ".xml" || strings.HasSuffix(f.Name, "_ZARF.xml") {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		name := path.Base(f.Name)
		d, err := parse(data)
		if err != nil && !bytes.Contains(data, []byte("<Invoice")) {
			continue
		}
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if d.root.local != "Invoice" {
			continue
		}
		if name == "TEKNOLOJI_DESTEK.xml" {
			edited++
			if _, err := VerifyAt(data, extensionContent...); !errors.Is(err, ErrInvalid) {
				t.Errorf("%s: VerifyAt: %v", name, err)
			}
			continue
		}
		var sigs []*node
		for _, p := range at(d.root, extensionContent) {
			sigs = append(sigs, p.elems(NSDS, "Signature")...)
		}
		if len(sigs) != 1 {
			t.Errorf("%s: %d signatures in the UBL extension", name, len(sigs))
			continue
		}
		n++
		sig := sigs[0]
		v := &verifier{doc: d, sig: sig}
		si := sig.elem(NSDS, "SignedInfo")
		kids := si.childElements()
		for _, ref := range kids[2:] {
			uri, _ := ref.attrValue("URI")
			err := v.reference(ref)
			switch {
			case uri == "" && (err == nil || !strings.Contains(err.Error(), "the document does not match the signed digest")):
				t.Errorf("%s: document reference: %v, want a digest that does not match", name, err)
			case uri != "" && err != nil:
				t.Errorf("%s: reference %q: %v", name, uri, err)
			}
		}
		if v.props == nil {
			t.Errorf("%s: no reference to the signed properties", name)
		}
		certs, err := certificates(sig.elem(NSDS, "KeyInfo"))
		if err != nil || len(certs) != 1 {
			t.Errorf("%s: certificates %v, %v", name, certs, err)
			continue
		}
		cm, err := methodOf(kids[0])
		if err != nil {
			t.Fatal(err)
		}
		algURI, _ := kids[1].attrValue("Algorithm")
		alg, ok := algFromURI(algURI)
		if !ok || alg.Weak() {
			t.Errorf("%s: signature method %q", name, algURI)
			continue
		}
		siC14N, err := canonicalize(d, si, nil, cm, true)
		if err != nil {
			t.Fatal(err)
		}
		value, err := decodeBase64(sig.elem(NSDS, "SignatureValue").text())
		if err != nil {
			t.Fatal(err)
		}
		if err := sigalg.Verify(certs[0].PublicKey, alg, sigalg.Digest(alg.Hash, siC14N), value); err != nil {
			t.Errorf("%s: the signature value does not verify: %v", name, err)
		}
		if _, err := VerifyAt(data, extensionContent...); !errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), "the document does not match the signed digest") {
			t.Errorf("%s: VerifyAt: %v", name, err)
		}
	}
	if n != 6 || edited != 1 {
		t.Errorf("%d signed invoices and %d with renamed Ids in %s, want 6 and 1", n, edited, file)
	}
}
