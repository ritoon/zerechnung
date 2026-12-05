package main

import (
	"bytes"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestGenerateUBLTR compiles the small UBL package of the UBL tests as the
// UBL-TR package, which has the same layout: the Invoice document alone,
// without the CreditNote nor the Croatian extension, in a schema set of its
// own.
func TestGenerateUBLTR(t *testing.T) {
	src, err := compileUBLTR(ublFS(t))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parser.ParseFile(token.NewFileSet(), "ubltr_tables_gen.go", src, 0); err != nil {
		t.Fatalf("generated source does not parse: %v\n%s", err, src)
	}
	for _, want := range []string{
		`const ubltrSchemaVersion = "1.2.1"`,
		`var ubltrRoots = [...]particle{`,
		`{"Invoice", `,
		`var ubltrTypes = [...]ctype{`,
		"Gelir İdaresi Başkanlığı (GİB), " + ubltrURL,
		`xsdrt/common/extcontent.xsd`,
	} {
		if !bytes.Contains(src, []byte(want)) {
			t.Errorf("generated source lacks %s\n%s", want, src)
		}
	}
	for _, bad := range []string{`{"CreditNote", `, "HRFISK20Data", "var ublRoots"} {
		if bytes.Contains(src, []byte(bad)) {
			t.Errorf("generated source holds %s", bad)
		}
	}
	again, err := compileUBLTR(ublFS(t))
	if err != nil || !bytes.Equal(src, again) {
		t.Errorf("second generation differs (err %v)", err)
	}
}

func TestUBLTRArchiveChecksum(t *testing.T) {
	path := filepath.Join(t.TempDir(), ubltrArchive)
	if err := os.WriteFile(path, []byte("not the UBL-TR package"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := generateUBLTR(path); err == nil || !strings.Contains(err.Error(), ubltrArchive) || !strings.Contains(err.Error(), "SHA-256") {
		t.Errorf("error = %v", err)
	}
}

// TestUpToDateUBLTR checks that ubltr_tables_gen.go matches the UBL-TR
// package of the GİB named by FX_UBLTR (UBL-TR1.2.1_Paketi.zip).
func TestUpToDateUBLTR(t *testing.T) {
	path := os.Getenv("FX_UBLTR")
	if path == "" {
		t.Skip("FX_UBLTR not set")
	}
	src, err := generateUBLTR(path)
	if err != nil {
		t.Fatal(err)
	}
	cur, err := os.ReadFile(filepath.Join("..", "ubltr_tables_gen.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(src, cur) {
		t.Error("ubltr_tables_gen.go is out of date: run go generate -run -ubltr in internal/schema")
	}
}
