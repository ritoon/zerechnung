package ticketbai_test

import (
	"archive/zip"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/ritoon/zerechnung/internal/xmltree"
	"github.com/ritoon/zerechnung/ticketbai"
)

// official returns the files of an archive of FX_TBAI (conformance/fetch.sh)
// whose names end with suffix, by base name.
func official(t *testing.T, archive, suffix string) map[string][]byte {
	t.Helper()
	dir := os.Getenv("FX_TBAI")
	if dir == "" {
		t.Skip("FX_TBAI not set (conformance/fetch.sh)")
	}
	r, err := zip.OpenReader(filepath.Join(dir, archive))
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	files := make(map[string][]byte)
	for _, f := range r.File {
		if !strings.HasSuffix(f.Name, suffix) || strings.Contains(f.Name, "Respuesta") {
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
		files[f.Name[strings.LastIndexByte(f.Name, '/')+1:]] = data
	}
	return files
}

// examples returns the official examples of Álava and Gipuzkoa: an invoice,
// a corrective invoice and a cancellation of Álava, an invoice, the next
// one and a cancellation of Gipuzkoa.
func examples(t *testing.T) (araba, gipuzkoa map[string][]byte) {
	araba = official(t, "araba-ejemplos.zip", ".xml")
	gipuzkoa = official(t, "gipuzkoa-esquemas-1_2_2.zip", ".xml")
	if len(araba) != 3 || len(gipuzkoa) != 3 {
		t.Fatalf("%d examples of Álava, %d of Gipuzkoa, want 3 and 3", len(araba), len(gipuzkoa))
	}
	return araba, gipuzkoa
}

// TestOfficialExamples reads the official examples without issue, checks
// them, and writes them back: what Marshal writes reads as the example
// does, but the value of the signature, which it does not write.
func TestOfficialExamples(t *testing.T) {
	araba, gipuzkoa := examples(t)
	for name, data := range merge(araba, gipuzkoa) {
		f, err := ticketbai.Parse(data)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if err := f.Check(); err != nil {
			t.Errorf("%s: Check: %v", name, err)
		}
		if f.Signature() == "" {
			t.Errorf("%s: no signature value", name)
		}
		back := parse(t, marshal(t, f, true))
		switch f := f.(type) {
		case *ticketbai.Invoice:
			f.SignatureValue = ""
			id, err := ticketbai.ParseIdentifier(mustIdentifier(t, data))
			if err != nil {
				t.Errorf("%s: identifier: %v", name, err)
			}
			if id.NIF != f.Issuer.NIF || id.Date != f.Date {
				t.Errorf("%s: identifier %+v", name, id)
			}
		case *ticketbai.Cancellation:
			f.SignatureValue = ""
		}
		if !reflect.DeepEqual(back, f) {
			t.Errorf("%s: written back\n%+v\nwant\n%+v", name, back, f)
		}
	}
}

func merge(a, b map[string][]byte) map[string][]byte {
	m := make(map[string][]byte, len(a)+len(b))
	for k, v := range a {
		m[k] = v
	}
	for k, v := range b {
		m[k] = v
	}
	return m
}

// mustIdentifier returns the identifier of the invoice of data, and checks
// its QR code for each territory.
func mustIdentifier(t *testing.T, data []byte) string {
	t.Helper()
	inv := parse(t, data).(*ticketbai.Invoice)
	id, err := inv.Identifier()
	if err != nil {
		t.Fatal(err)
	}
	for _, ter := range []ticketbai.Territory{ticketbai.Araba, ticketbai.Bizkaia, ticketbai.Gipuzkoa} {
		q, err := inv.QR(ter)
		if err != nil {
			t.Fatal(err)
		}
		if r, err := ticketbai.ParseQR(q.String()); err != nil || *r != *q {
			t.Errorf("QR %s: %+v, %v", q, r, err)
		}
	}
	return id.String()
}

// TestOfficialSignatures verifies the signatures of the examples of Álava,
// made under the policy of Álava of January 2022, whose digest
// ReadSignature accepts with that of the current document. The examples
// of Gipuzkoa were indented and edited after they were signed: their
// signature does not verify, but it identifies the policy of Gipuzkoa by
// the identifier and the digest that Sign writes.
func TestOfficialSignatures(t *testing.T) {
	araba, gipuzkoa := examples(t)
	for name, data := range araba {
		s, err := ticketbai.ReadSignature(data)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if err := s.Check(ticketbai.Araba); err != nil {
			t.Errorf("%s: Check: %v", name, err)
		}
		if s.Territory != ticketbai.Araba || s.Value != parse(t, data).Signature() {
			t.Errorf("%s: %+v", name, s)
		}
	}
	for name, data := range gipuzkoa {
		if _, err := ticketbai.ReadSignature(data); err == nil {
			t.Errorf("%s: the signature verifies: the test can verify it", name)
		}
		root, err := xmltree.Parse(data)
		if err != nil {
			t.Fatal(err)
		}
		policy := ticketbai.Policy{
			Identifier: root.Value(sigPolicy + "SigPolicyId/Identifier"),
			Digest:     root.Value(sigPolicy + "SigPolicyHash/DigestValue"),
		}
		if policy != ticketbai.Gipuzkoa.Policy() {
			t.Errorf("%s: policy %+v, want %+v", name, policy, ticketbai.Gipuzkoa.Policy())
		}
	}
}

// sigPolicy is the path of xades:SignaturePolicyId from the root.
const sigPolicy = "Signature/Object/QualifyingProperties/SignedProperties/SignedSignatureProperties/SignaturePolicyIdentifier/SignaturePolicyId/"
