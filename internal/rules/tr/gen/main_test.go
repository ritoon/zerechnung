package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"testing"
)

// TestUpToDate checks that rules_gen.go is the output of the generator for
// the e-Fatura package of FX_EFATURA (conformance/fetch.sh).
func TestUpToDate(t *testing.T) {
	name := os.Getenv("FX_EFATURA")
	if name == "" {
		t.Skip("FX_EFATURA not set")
	}
	data, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	if h := sha256.Sum256(data); hex.EncodeToString(h[:]) != sum {
		t.Fatalf("%s: SHA-256 %x, want %s", name, h, sum)
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	s, err := read(zr)
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.generate()
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile("../rules_gen.go")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Error("rules_gen.go is not up to date: run go generate in internal/rules/tr")
	}
}

// TestRead checks what the generator keeps of the schematron: the rules
// outside any pattern as the pattern codes, before the pattern invoice,
// and the patterns of the other documents left out.
func TestRead(t *testing.T) {
	name := os.Getenv("FX_EFATURA")
	if name == "" {
		t.Skip("FX_EFATURA not set")
	}
	zr, err := zip.OpenReader(name)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	s, err := read(&zr.Reader)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.codes.rules) != 9 || s.codes.rules[0].context != "//cbc:IdentificationCode" || s.codes.rules[8].context != "//@mimeCode" {
		t.Errorf("rules outside any pattern: %v", s.codes.rules)
	}
	if s.invoice.id != kept || len(s.invoice.rules) == 0 {
		t.Errorf("pattern invoice: %s, %d rules", s.invoice.id, len(s.invoice.rules))
	}
	if len(s.left) != 8 {
		t.Errorf("patterns left out: %v", s.left)
	}
}
