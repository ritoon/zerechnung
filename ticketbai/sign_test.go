package ticketbai_test

import (
	"bytes"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/ritoon/zerechnung/internal/sigtest"
	"github.com/ritoon/zerechnung/ticketbai"
)

var signingTime = sigtest.Epoch.Add(-time.Hour)

// signer returns a signing certificate of a test PKI, with the
// intermediate authority, and its key: the shared RSA key of 2048 bits
// when key is nil.
func signer(t *testing.T, key crypto.Signer) ([]*x509.Certificate, crypto.Signer) {
	t.Helper()
	p := sigtest.New(t)
	cert, k := p.Leaf(t, sigtest.LeafOptions{Key: key, QC: sigtest.QcSeal})
	return []*x509.Certificate{cert, p.Intermediate}, k
}

func sign(t *testing.T, f ticketbai.File, o *ticketbai.SignOptions) []byte {
	t.Helper()
	out, err := ticketbai.Sign(marshal(t, f, true), o)
	if err != nil {
		t.Fatalf("Sign: %v", err)
	}
	return out
}

// TestSignAndRead signs an invoice and a cancellation for each territory,
// with the keys that its policy admits, then verifies the signature and
// reads its value back.
func TestSignAndRead(t *testing.T) {
	for _, keyType := range []string{"RSA", "RSA-PSS", "ECDSA"} {
		var key crypto.Signer
		if keyType == "ECDSA" {
			key = sigtest.ECKey(t)
		}
		chain, key := signer(t, key)
		for _, ter := range []ticketbai.Territory{ticketbai.Araba, ticketbai.Bizkaia, ticketbai.Gipuzkoa} {
			if ter == ticketbai.Araba && keyType == "ECDSA" {
				continue
			}
			for _, f := range []ticketbai.File{sample(), cancellation()} {
				o := &ticketbai.SignOptions{Territory: ter, Signer: key, Chain: chain, SigningTime: signingTime, PSS: keyType == "RSA-PSS", Role: "emisor"}
				signed := sign(t, f, o)
				s, err := ticketbai.ReadSignature(signed)
				if err != nil {
					t.Fatalf("%s, %v: ReadSignature: %v", keyType, ter, err)
				}
				if err := s.Check(ter); err != nil {
					t.Errorf("%s, %v: Check: %v", keyType, ter, err)
				}
				if s.Territory != ter || s.Policy != ter.Policy() || s.PolicyHash != crypto.SHA256 || !s.SigningTime.Equal(signingTime) ||
					s.SigningCertificate != "SigningCertificate" || !s.Certificate.Equal(chain[0]) || len(s.Certificates) != 1 ||
					len(s.Roles) != 1 || s.Roles[0] != "emisor" {
					t.Errorf("%s, %v: %+v", keyType, ter, s)
				}
				read := parse(t, signed)
				if s.Value == "" || read.Signature() != s.Value {
					t.Errorf("%s, %v: value %q, read %q", keyType, ter, s.Value, read.Signature())
				}
				if inv, ok := read.(*ticketbai.Invoice); ok {
					if _, err := inv.Identifier(); err != nil {
						t.Error(err)
					}
				}
				for _, other := range []ticketbai.Territory{ticketbai.Araba, ticketbai.Bizkaia, ticketbai.Gipuzkoa} {
					if other != ter && s.Check(other) == nil {
						t.Errorf("%s: a signature under the policy of %v passes Check(%v)", keyType, ter, other)
					}
				}
			}
		}
	}
}

// TestSignChain signs a chain of three invoices: each is linked to the
// value of the signature of the previous one, read from its signed file.
func TestSignChain(t *testing.T) {
	chain, key := signer(t, nil)
	o := &ticketbai.SignOptions{Territory: ticketbai.Gipuzkoa, Signer: key, Chain: chain, SigningTime: signingTime}
	var invoices []*ticketbai.Invoice
	var prev *ticketbai.Invoice
	for _, n := range []string{"1", "2", "3"} {
		inv := sample()
		inv.Number = n
		if err := inv.Chain(prev); err != nil {
			t.Fatal(err)
		}
		prev = parse(t, sign(t, inv, o)).(*ticketbai.Invoice)
		invoices = append(invoices, prev)
	}
	if err := ticketbai.VerifyChain(invoices...); err != nil {
		t.Error(err)
	}
	if invoices[0].Previous != nil || invoices[2].Previous.Signature != invoices[1].SignatureValue[:100] {
		t.Errorf("links %+v, %+v", invoices[0].Previous, invoices[2].Previous)
	}
}

func TestSignErrors(t *testing.T) {
	chain, key := signer(t, nil)
	ecChain, ecKey := signer(t, sigtest.ECKey(t))
	doc := marshal(t, sample(), false)
	small, err := rsa.GenerateKey(rand.Reader, 1024)
	if err != nil {
		t.Fatal(err)
	}
	smallChain, smallKey := signer(t, small)
	for _, c := range []struct {
		name string
		doc  []byte
		o    *ticketbai.SignOptions
		msg  string
	}{
		{"no options", doc, nil, "no signing options"},
		{"no territory", doc, &ticketbai.SignOptions{Signer: key, Chain: chain}, "is not a territory"},
		{"ECDSA in Araba", doc, &ticketbai.SignOptions{Territory: ticketbai.Araba, Signer: ecKey, Chain: ecChain}, "admits RSA keys only"},
		{"RSA 1024 in Araba", doc, &ticketbai.SignOptions{Territory: ticketbai.Araba, Signer: smallKey, Chain: smallChain}, "requires more than 1024"},
		{"SHA-1", doc, &ticketbai.SignOptions{Territory: ticketbai.Bizkaia, Signer: key, Chain: chain, Hash: crypto.SHA1}, "SHA-256, SHA-384 or SHA-512"},
		{"other root", []byte(`<a/>`), &ticketbai.SignOptions{Territory: ticketbai.Bizkaia, Signer: key, Chain: chain}, "not a TicketBAI file"},
		{"not XML", []byte(`<a`), &ticketbai.SignOptions{Territory: ticketbai.Bizkaia, Signer: key, Chain: chain}, "ticketbai: xml"},
		{"no chain", doc, &ticketbai.SignOptions{Territory: ticketbai.Bizkaia, Signer: key}, "no signing certificate"},
	} {
		if _, err := ticketbai.Sign(c.doc, c.o); err == nil || !strings.Contains(err.Error(), c.msg) {
			t.Errorf("%s: %v, want %q", c.name, err, c.msg)
		}
	}
	signed, err := ticketbai.Sign(doc, &ticketbai.SignOptions{Territory: ticketbai.Bizkaia, Signer: key, Chain: chain})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ticketbai.Sign(signed, &ticketbai.SignOptions{Territory: ticketbai.Bizkaia, Signer: key, Chain: chain}); err == nil {
		t.Error("signed twice")
	}
	// The ECDSA signature of Gipuzkoa does not meet the policy of Araba;
	// SigningTime defaults to now.
	ec, err := ticketbai.Sign(doc, &ticketbai.SignOptions{Territory: ticketbai.Gipuzkoa, Signer: ecKey, Chain: ecChain})
	if err != nil {
		t.Fatal(err)
	}
	s, err := ticketbai.ReadSignature(ec)
	if err != nil {
		t.Fatal(err)
	}
	if time.Since(s.SigningTime) > time.Minute {
		t.Errorf("signing time %v", s.SigningTime)
	}
	if err := s.Check(ticketbai.Araba); !hasFieldError(err, "ds:SignatureMethod", "admits RSA keys only") ||
		!hasFieldError(err, "xades:SignaturePolicyIdentifier", "is not the identifier of the policy of Araba") {
		t.Errorf("Check(Araba): %v", err)
	}
	if err := s.Check(0); !hasFieldError(err, "", "is not a territory") {
		t.Errorf("Check(0): %v", err)
	}
}

func TestReadSignatureErrors(t *testing.T) {
	chain, key := signer(t, nil)
	doc := marshal(t, cancellation(), false)
	if _, err := ticketbai.ReadSignature(doc); !errors.Is(err, ticketbai.ErrNotSigned) {
		t.Errorf("not signed: %v", err)
	}
	signed := sign(t, cancellation(), &ticketbai.SignOptions{Territory: ticketbai.Araba, Signer: key, Chain: chain, SigningTime: signingTime})
	tampered := bytes.Replace(signed, []byte("000127"), []byte("000128"), 1)
	if _, err := ticketbai.ReadSignature(tampered); err == nil || errors.Is(err, ticketbai.ErrNotSigned) {
		t.Errorf("tampered: %v", err)
	}
	if _, err := ticketbai.ReadSignature([]byte(`<a/>`)); !errors.Is(err, ticketbai.ErrNotTicketBAI) {
		t.Errorf("other root: %v", err)
	}
	// A signature without policy, signing time or signing certificate.
	if err := (&ticketbai.Signature{}).Check(ticketbai.Gipuzkoa); !hasFieldError(err, "xades:SigningTime", "missing") ||
		!hasFieldError(err, "xades:SigningCertificate", "missing") || !hasFieldError(err, "xades:SignaturePolicyIdentifier", "missing") {
		t.Errorf("empty signature: %v", err)
	}
	s := &ticketbai.Signature{SigningTime: signingTime, SigningCertificate: "SigningCertificateV2",
		Policy: ticketbai.Policy{Identifier: ticketbai.Bizkaia.Policy().Identifier, Digest: "AAAA"}, PolicyHash: crypto.SHA256}
	if err := s.Check(ticketbai.Bizkaia); !hasFieldError(err, "xades:SignaturePolicyIdentifier", "is not the SHA-256 digest") {
		t.Errorf("other digest: %v", err)
	}
	s.PolicyHash = crypto.SHA512
	if err := s.Check(ticketbai.Bizkaia); !hasFieldError(err, "xades:SignaturePolicyIdentifier", "not SHA-256") {
		t.Errorf("other hash: %v", err)
	}
}
