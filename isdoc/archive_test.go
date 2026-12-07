package isdoc_test

import (
	"archive/zip"
	"bytes"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ritoon/zerechnung/invoice"
	"github.com/ritoon/zerechnung/isdoc"
)

const (
	manifest = `<?xml version="1.0"?>` + "\n" +
		`<manifest xmlns="http://isdoc.cz/namespace/2013/manifest"><maindocument filename="faktura.isdoc"/></manifest>`
	sha1URI = "http://www.w3.org/2000/09/xmldsig#sha1"
	pdf     = "%PDF-1.7\n%âãÏÓ\n1 0 obj\n<<>>\nendobj\ntrailer\n<<>>\n%%EOF\n"
)

// zipOf returns a ZIP archive of the files, given as pairs of a name and a
// content.
func zipOf(t testing.TB, files ...string) []byte {
	t.Helper()
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	for i := 0; i < len(files); i += 2 {
		w, err := zw.Create(files[i])
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(w, files[i+1]); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// supplement returns the SupplementsList of an invoice that lists the file
// name with the digest of content.
func supplement(name, content string) string {
	sum := sha256.Sum256([]byte(content))
	return `<SupplementsList><Supplement><Filename>` + name + `</Filename>` +
		`<DigestMethod Algorithm="http://www.w3.org/2001/04/xmlenc#sha256"/>` +
		`<DigestValue>` + base64.StdEncoding.EncodeToString(sum[:]) + `</DigestValue></Supplement></SupplementsList>`
}

// withSupplement returns the example test001 with a SupplementsList.
func withSupplement(t *testing.T, list string) string {
	t.Helper()
	return string(edit(t, read(t, examples[0]), "</PaymentMeans>\n</Invoice>", "</PaymentMeans>\n"+list+"</Invoice>"))
}

// attached is the invoice domestic with two attached files: its visual form
// in PDF and a breakdown in CSV, in a folder of the package.
func attached() *invoice.Invoice {
	inv := domestic()
	inv.AdditionalDocuments = []invoice.AdditionalDocument{
		{ID: "faktura.pdf", AttachmentFilename: "faktura.pdf", Attachment: []byte(pdf), AttachmentMimeCode: "application/pdf",
			Czechia: &invoice.CzechiaAttachment{Preview: true}},
		{ID: "prilohy/rozpis.csv", AttachmentFilename: "prilohy/rozpis.csv", Attachment: []byte("položka;množství\npapír;10\n"),
			AttachmentMimeCode: "text/csv"},
	}
	return inv
}

// TestArchive writes a package .isdocx and reads it back: the manifest names
// the invoice, the files are deflated, marked UTF-8 and dated from the issue
// date, the invoice lists the attached files with their digest, and the
// package read back gives the same package.
func TestArchive(t *testing.T) {
	inv := attached()
	data, err := isdoc.MarshalArchive(inv, &isdoc.MarshalOptions{Strict: true})
	if err != nil {
		t.Fatal(err)
	}
	if !isdoc.IsArchive(data) || isdoc.IsArchive(read(t, examples[0])) {
		t.Error("IsArchive")
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	content := map[string][]byte{}
	for _, f := range zr.File {
		names = append(names, f.Name)
		if f.Method != zip.Deflate || f.Flags&0x800 == 0 || !f.Modified.Equal(time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)) {
			t.Errorf("%s: method %d, flags %#x, modified %v", f.Name, f.Method, f.Flags, f.Modified)
		}
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		content[f.Name], _ = io.ReadAll(rc)
		rc.Close()
	}
	want := []string{"manifest.xml", "FV-2026_0042.isdoc", "faktura.pdf", "prilohy/rozpis.csv"}
	if !slices.Equal(names, want) {
		t.Fatalf("files %q, want %q", names, want)
	}
	if !bytes.Contains(content["manifest.xml"], []byte(`<maindocument filename="FV-2026_0042.isdoc"/>`)) {
		t.Errorf("manifest:\n%s", content["manifest.xml"])
	}
	doc := content["FV-2026_0042.isdoc"]
	if f := findings(t, doc); len(f) > 0 {
		t.Errorf("the invoice is not valid:\n%s", strings.Join(f, "\n"))
	}
	if got, err := isdoc.ArchiveDocument(data); err != nil || !bytes.Equal(got, doc) {
		t.Errorf("ArchiveDocument: %v", err)
	}
	if _, err := isdoc.ArchiveDocument(doc); !errors.Is(err, isdoc.ErrNotArchive) {
		t.Errorf("ArchiveDocument of an invoice: %v", err)
	}
	sum := sha256.Sum256([]byte(pdf))
	if !bytes.Contains(doc, []byte(`<Supplement preview="true"><Filename>faktura.pdf</Filename><DigestMethod Algorithm="http://www.w3.org/2001/04/xmlenc#sha256"></DigestMethod><DigestValue>`+base64.StdEncoding.EncodeToString(sum[:])+`</DigestValue></Supplement>`)) {
		t.Errorf("Supplement of the PDF not found:\n%s", doc)
	}

	back, err := isdoc.ParseArchive(data)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.EqualFunc(back.AdditionalDocuments, inv.AdditionalDocuments, func(a, b invoice.AdditionalDocument) bool {
		return a.ID == b.ID && a.AttachmentFilename == b.AttachmentFilename && bytes.Equal(a.Attachment, b.Attachment) &&
			a.AttachmentMimeCode == b.AttachmentMimeCode && (a.Czechia == nil) == (b.Czechia == nil) && (a.Czechia == nil || *a.Czechia == *b.Czechia)
	}) {
		t.Errorf("attachments read back %+v", back.AdditionalDocuments)
	}
	again, err := isdoc.MarshalArchive(back, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(again, data) {
		t.Error("the package written again differs")
	}
	if _, err := isdoc.Marshal(back, &isdoc.MarshalOptions{Strict: true}); err == nil || !strings.Contains(err.Error(), "BT-125") {
		t.Errorf("Marshal does not report the attached files as lost: %v", err)
	}
}

// TestArchiveDigest writes an attached file with the digest method of the
// national block: the package uses it, and reads back with the method kept
// and the digest, computed again, dropped.
func TestArchiveDigest(t *testing.T) {
	inv := attached()
	inv.AdditionalDocuments = inv.AdditionalDocuments[1:]
	inv.AdditionalDocuments[0].Czechia = &invoice.CzechiaAttachment{DigestMethod: sha1URI}
	data, err := isdoc.MarshalArchive(inv, &isdoc.MarshalOptions{Strict: true})
	if err != nil {
		t.Fatal(err)
	}
	back, err := isdoc.ParseArchive(data)
	if err != nil {
		t.Fatal(err)
	}
	if c := back.AdditionalDocuments[0].Czechia; c == nil || *c != (invoice.CzechiaAttachment{DigestMethod: sha1URI}) {
		t.Errorf("national block %+v", c)
	}
	sum := sha1.Sum(inv.AdditionalDocuments[0].Attachment)
	out, err := isdoc.Marshal(back, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(out, []byte(`<DigestValue>`+base64.StdEncoding.EncodeToString(sum[:])+`</DigestValue>`)) {
		t.Errorf("SHA-1 digest not written:\n%s", out)
	}
}

// TestArchiveWithoutManifest reads a package of ISDOC 5 and before, without a
// manifest: its single file .isdoc at the root is the invoice.
func TestArchiveWithoutManifest(t *testing.T) {
	doc := withSupplement(t, supplement("faktura.pdf", pdf))
	inv, err := isdoc.ParseArchive(zipOf(t, "faktura.pdf", pdf, "FV-1-2021.ISDOC", doc))
	if err != nil {
		t.Fatal(err)
	}
	if inv.Number != "FV-1/2021" || string(inv.AdditionalDocuments[0].Attachment) != pdf || inv.AdditionalDocuments[0].Czechia != nil {
		t.Errorf("invoice %s, attachments %+v", inv.Number, inv.AdditionalDocuments)
	}
	for _, files := range [][]string{
		{"a.isdoc", doc, "b.isdoc", doc},
		{"faktury/a.isdoc", doc},
		{"faktura.pdf", pdf},
	} {
		if inv, err := isdoc.ParseArchive(zipOf(t, files...)); inv != nil || !errors.Is(err, isdoc.ErrNotArchive) {
			t.Errorf("%q: %v", files[0], err)
		}
	}
}

// TestArchiveErrors checks the packages that ParseArchive cannot read.
func TestArchiveErrors(t *testing.T) {
	doc := string(read(t, examples[0]))
	for _, tc := range []struct {
		name string
		data []byte
	}{
		{"not ZIP", []byte(doc)},
		{"manifest not XML", zipOf(t, "manifest.xml", "manifest", "faktura.isdoc", doc)},
		{"manifest namespace", zipOf(t, "manifest.xml", strings.Replace(manifest, "2013/manifest", "2013", 1), "faktura.isdoc", doc)},
		{"two main documents", zipOf(t, "manifest.xml", strings.Replace(manifest, "/></manifest>", `/><maindocument filename="faktura.isdoc"/></manifest>`, 1), "faktura.isdoc", doc)},
		{"main document missing", zipOf(t, "manifest.xml", manifest, "invoice.isdoc", doc)},
	} {
		if inv, err := isdoc.ParseArchive(tc.data); inv != nil || !errors.Is(err, isdoc.ErrNotArchive) {
			t.Errorf("%s: %v", tc.name, err)
		}
	}
	if inv, err := isdoc.ParseArchive(zipOf(t, "manifest.xml", manifest, "faktura.isdoc", "<Invoice/>")); inv != nil || !errors.Is(err, isdoc.ErrNotISDOC) {
		t.Errorf("not ISDOC: %v", err)
	}

	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	for _, f := range []struct{ name, content string }{{"manifest.xml", manifest}, {"faktura.isdoc", doc}} {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: f.name, Method: zip.Store, Flags: 1})
		if err != nil {
			t.Fatal(err)
		}
		io.WriteString(w, f.content)
	}
	zw.Close()
	if _, err := isdoc.ParseArchive(b.Bytes()); err == nil || !strings.Contains(err.Error(), "encrypted") {
		t.Errorf("encrypted: %v", err)
	}

	old := isdoc.SetMaxUnpacked(int64(len(manifest) + len(doc) - 1))
	defer isdoc.SetMaxUnpacked(old)
	if _, err := isdoc.ParseArchive(zipOf(t, "manifest.xml", manifest, "faktura.isdoc", doc)); err == nil || !strings.Contains(err.Error(), "exceed") {
		t.Errorf("too large: %v", err)
	}
}

// TestArchiveIssues reads packages whose files do not match SupplementsList:
// ParseArchive returns the invoice with the issues.
func TestArchiveIssues(t *testing.T) {
	for _, tc := range []struct {
		name  string
		data  []byte
		issue string
	}{
		{"missing", zipOf(t, "manifest.xml", manifest, "faktura.isdoc", withSupplement(t, supplement("faktura.pdf", pdf))),
			`the package holds no file "faktura.pdf", which SupplementsList lists`},
		{"not listed", zipOf(t, "manifest.xml", manifest, "faktura.isdoc", string(read(t, examples[0])), "podpis.p7s", "sig"),
			`the file "podpis.p7s" of the package is not listed in SupplementsList: it is not read`},
		{"digest", zipOf(t, "manifest.xml", manifest, "faktura.isdoc", withSupplement(t, supplement("faktura.pdf", "other")), "faktura.pdf", pdf),
			`the digest of the file "faktura.pdf" does not match its content`},
	} {
		inv, err := isdoc.ParseArchive(tc.data)
		var ie *isdoc.IssuesError
		if inv == nil || !errors.As(err, &ie) || len(ie.Issues) != 1 || ie.Issues[0].Message != tc.issue {
			t.Errorf("%s: %v", tc.name, err)
		}
	}
	// The digest that does not match is kept, and reported as lost.
	inv, _ := isdoc.ParseArchive(zipOf(t, "manifest.xml", manifest, "faktura.isdoc", withSupplement(t, supplement("faktura.pdf", "other")), "faktura.pdf", pdf))
	if c := inv.AdditionalDocuments[0].Czechia; c == nil || c.DigestValue == "" {
		t.Fatalf("digest not kept: %+v", c)
	}
	if got := losses(t, inv); !slices.Contains(got, "EXT AdditionalDocuments[0].Czechia.DigestValue") {
		t.Errorf("losses %q", got)
	}
}

// TestMarshalArchiveNames checks the names of the attached files that
// MarshalArchive refuses, and the MIME code that the name does not give.
func TestMarshalArchiveNames(t *testing.T) {
	for _, name := range []string{"", "../faktura.pdf", "/faktura.pdf", `prilohy\faktura.pdf`, "prilohy/../faktura.pdf",
		"./faktura.pdf", "prilohy/", "manifest.xml", "FV-2026_0042.isdoc", "prilohy/rozpis.csv"} {
		inv := attached()
		inv.AdditionalDocuments[0].ID, inv.AdditionalDocuments[0].AttachmentFilename = name, name
		if _, err := isdoc.MarshalArchive(inv, nil); err == nil {
			t.Errorf("%q: no error", name)
		}
	}
	inv := attached()
	inv.AdditionalDocuments[0].AttachmentMimeCode = "image/png"
	_, err := isdoc.MarshalArchive(inv, &isdoc.MarshalOptions{Strict: true})
	var le *isdoc.LossError
	if !errors.As(err, &le) || !slices.Equal(le.Terms, []string{"BT-125-1"}) {
		t.Errorf("MIME code: %v", err)
	}
	inv = attached()
	inv.Number = "../"
	data, err := isdoc.MarshalArchive(inv, nil)
	if err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	if zr.File[1].Name != "_.isdoc" {
		t.Errorf("main document named %q, want _.isdoc", zr.File[1].Name)
	}
}

func FuzzParseArchive(f *testing.F) {
	data, err := isdoc.MarshalArchive(attached(), nil)
	if err != nil {
		f.Fatal(err)
	}
	f.Add(data)
	f.Add(zipOf(f, "faktura.isdoc", string(read(f, examples[0]))))
	f.Fuzz(func(t *testing.T, data []byte) {
		inv, err := isdoc.ParseArchive(data)
		if inv == nil {
			return
		}
		var ie *isdoc.IssuesError
		if err != nil && !errors.As(err, &ie) {
			t.Fatalf("invoice with error %v", err)
		}
		out, err := isdoc.MarshalArchive(inv, nil)
		if err != nil {
			return // a name that is not a path inside the package
		}
		if back, err := isdoc.ParseArchive(out); back == nil {
			t.Fatalf("written package does not read back: %v", err)
		}
	})
}
