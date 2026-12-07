package isdoc

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/ritoon/zerechnung/internal/xmltree"
	"github.com/ritoon/zerechnung/invoice"
)

// ManifestNamespace is the namespace of the manifest of a package .isdocx
// (the file manifest.xml at the root of the archive).
const ManifestNamespace = "http://isdoc.cz/namespace/2013/manifest"

// ErrNotArchive is returned (wrapped) by ParseArchive when data is not a
// package .isdocx: a ZIP archive whose manifest.xml names the invoice, or,
// as the packages of ISDOC 5 and before, without a manifest, with a single
// file .isdoc at its root.
var ErrNotArchive = errors.New("isdoc: not a package .isdocx (ZIP archive with manifest.xml or a single file .isdoc at its root)")

// manifestName is the name of the manifest in the archive.
const manifestName = "manifest.xml"

// maxUnpacked bounds the total size of the files that ParseArchive
// decompresses, as a protection against decompression bombs.
var maxUnpacked int64 = 256 << 20

// IsArchive reports whether data starts like a ZIP archive, the container of
// a package .isdocx. It does not look inside the archive.
func IsArchive(data []byte) bool {
	return bytes.HasPrefix(data, []byte("PK\x03\x04"))
}

// ParseArchive reads a package .isdocx: a ZIP archive that holds the ISDOC
// invoice, which its manifest (manifest.xml) names, and the files that the
// invoice attaches (SupplementsList). A package without a manifest, as ISDOC
// 5 and before wrote them, is read when a single file .isdoc lies at the
// root of the archive.
//
// The invoice is read by Parse. Each attached file goes to the supporting
// document (BG-24) of its Supplement: its content to BT-125, its MIME code
// (BT-125-1) from the extension of its name when EN 16931 admits it (PDF,
// PNG, JPEG, CSV, XLSX, ODS). The digest of a file that matches its content
// is not kept in the national block, since MarshalArchive computes it again;
// a digest that does not match is kept and reported as an issue. A file that
// SupplementsList lists and the package lacks, and a file of the package
// that SupplementsList does not list, which is not read, are issues too:
// the invoice is then returned with an *IssuesError.
//
// ParseArchive fails, with a nil invoice, when data is not a ZIP archive,
// when the archive has neither a valid manifest nor a single file .isdoc at
// its root (the error then wraps ErrNotArchive), when a file is encrypted,
// compressed by another method than deflate, or beyond 256 MiB in all, or
// when Parse fails on the invoice.
func ParseArchive(data []byte) (*invoice.Invoice, error) {
	a, err := openArchive(data)
	if err != nil {
		return nil, err
	}
	files, main, budget := a.files, a.main, a.budget
	inv, err := Parse(a.doc)
	if inv == nil {
		return nil, err
	}
	var issues []Issue
	if ie := (*IssuesError)(nil); errors.As(err, &ie) {
		issues = ie.Issues
	}
	listed := map[string]bool{manifestName: true, main: true}
	for i := range inv.AdditionalDocuments {
		d := &inv.AdditionalDocuments[i]
		name := d.AttachmentFilename
		listed[name] = true
		f := files[name]
		if f == nil {
			issues = append(issues, Issue{Message: "the package holds no file " + strconv.Quote(name) + ", which SupplementsList lists"})
			continue
		}
		if d.Attachment, err = unpack(f, &budget); err != nil {
			return nil, err
		}
		d.AttachmentMimeCode = mimeOf(name)
		if c := d.Czechia; c != nil && c.DigestValue != "" {
			if v, err := digest(c.DigestMethod, d.Attachment); err != nil || v != c.DigestValue {
				issues = append(issues, Issue{Message: "the digest of the file " + strconv.Quote(name) + " does not match its content"})
				continue
			}
			c.DigestValue = ""
			if c.DigestMethod == digestSHA256 {
				c.DigestMethod = ""
			}
			if isZero(c) {
				d.Czechia = nil
			}
		}
	}
	for _, f := range a.zip.File {
		if !listed[f.Name] && !strings.HasSuffix(f.Name, "/") {
			issues = append(issues, Issue{Message: "the file " + strconv.Quote(f.Name) + " of the package is not listed in SupplementsList: it is not read"})
		}
	}
	if len(issues) > 0 {
		return inv, &IssuesError{Issues: issues}
	}
	return inv, nil
}

// ArchiveDocument returns the ISDOC invoice that a package .isdocx holds:
// the file that its manifest names, or the single file .isdoc at the root of
// a package without a manifest. It fails as ParseArchive does when data is
// not a package or the invoice cannot be decompressed; it does not read the
// invoice.
func ArchiveDocument(data []byte) ([]byte, error) {
	a, err := openArchive(data)
	if err != nil {
		return nil, err
	}
	return a.doc, nil
}

// archive is a package .isdocx being read.
type archive struct {
	zip    *zip.Reader
	files  map[string]*zip.File // the files of the archive, by name, without the directories
	main   string               // the name of the invoice
	doc    []byte               // the invoice
	budget int64                // the bytes that can still be decompressed
}

// openArchive opens the package data and decompresses its invoice.
func openArchive(data []byte) (*archive, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrNotArchive, err)
	}
	a := &archive{zip: zr, files: map[string]*zip.File{}, budget: maxUnpacked}
	for _, f := range zr.File {
		if strings.HasSuffix(f.Name, "/") {
			continue // a directory
		}
		a.files[f.Name] = f
	}
	if a.main, err = mainDocument(a.files, &a.budget); err != nil {
		return nil, err
	}
	if a.doc, err = unpack(a.files[a.main], &a.budget); err != nil {
		return nil, err
	}
	return a, nil
}

// mainDocument returns the name of the invoice in the archive: the file that
// the manifest names, or the single file .isdoc at the root of an archive
// without a manifest.
func mainDocument(files map[string]*zip.File, budget *int64) (string, error) {
	f := files[manifestName]
	if f == nil {
		main := ""
		for name := range files {
			if !strings.Contains(name, "/") && strings.HasSuffix(strings.ToLower(name), ".isdoc") {
				if main != "" {
					return "", fmt.Errorf("%w: no manifest.xml, and several files .isdoc at the root", ErrNotArchive)
				}
				main = name
			}
		}
		if main == "" {
			return "", fmt.Errorf("%w: no manifest.xml", ErrNotArchive)
		}
		return main, nil
	}
	data, err := unpack(f, budget)
	if err != nil {
		return "", err
	}
	root, err := xmltree.Parse(data)
	if err != nil {
		return "", fmt.Errorf("%w: manifest.xml: %w", ErrNotArchive, err)
	}
	if root.Name != "manifest" || root.Space != ManifestNamespace {
		return "", fmt.Errorf("%w: the root of manifest.xml is not manifest in the namespace %s", ErrNotArchive, ManifestNamespace)
	}
	var main []*xmltree.Node
	for _, c := range root.Children {
		if c.Name == "maindocument" && c.Space == ManifestNamespace {
			main = append(main, c)
		}
	}
	if len(main) != 1 {
		return "", fmt.Errorf("%w: manifest.xml has %d elements maindocument instead of one", ErrNotArchive, len(main))
	}
	name, _ := main[0].LookupAttr("filename")
	name = strings.TrimSpace(name)
	if files[name] == nil {
		return "", fmt.Errorf("%w: the package holds no file %q, which manifest.xml names", ErrNotArchive, name)
	}
	return name, nil
}

// unpack returns the content of the file f, within the budget of
// decompressed bytes left, which it reduces.
func unpack(f *zip.File, budget *int64) ([]byte, error) {
	if f.Flags&1 != 0 {
		return nil, fmt.Errorf("isdoc: the file %q of the package is encrypted", f.Name)
	}
	rc, err := f.Open()
	if err != nil {
		return nil, fmt.Errorf("isdoc: the file %q of the package: %w", f.Name, err)
	}
	defer rc.Close()
	data, err := io.ReadAll(io.LimitReader(rc, *budget+1))
	if err != nil {
		return nil, fmt.Errorf("isdoc: the file %q of the package: %w", f.Name, err)
	}
	if *budget -= int64(len(data)); *budget < 0 {
		return nil, fmt.Errorf("isdoc: the files of the package exceed %d bytes", maxUnpacked)
	}
	return data, nil
}

// MarshalArchive writes inv as a package .isdocx: a ZIP archive that holds
// its manifest (manifest.xml), the ISDOC 6.0.2 invoice that Marshal writes
// and the files that the invoice attaches (BT-125), each under its name
// (BT-125-2, or the identifier BT-122 without one), which SupplementsList
// gives with its SHA-256 digest (or that of the method of the national
// block).
//
// The invoice is named after its number (BT-1), its characters outside
// letters, digits, "-", "_" and "." replaced by "_", with the extension
// .isdoc. The files are compressed by deflate, their names marked as UTF-8,
// and dated from the issue date (BT-2), so that the same invoice always
// gives the same package.
//
// MarshalArchive reports the same losses as Marshal, without BT-125, and the
// MIME codes (BT-125-1) that the extension of the name of their file does
// not give. It fails when the name of an attached file is not a relative
// path inside the archive (empty, absolute, with "." or ".." among its
// elements or a backslash), names the manifest or the invoice, or is shared
// by two files.
func MarshalArchive(inv *invoice.Invoice, opts *MarshalOptions) ([]byte, error) {
	doc, err := marshal(inv, opts, true)
	if err != nil {
		return nil, err
	}
	main := mainName(inv.Number)
	names := map[string]bool{manifestName: true, main: true}
	for i, d := range inv.AdditionalDocuments {
		if len(d.Attachment) == 0 || d.TypeCode == "50" || d.TypeCode == "130" {
			continue
		}
		name := d.AttachmentFilename
		if name == "" {
			name = d.ID
		}
		switch {
		case !validName(name):
			return nil, fmt.Errorf("isdoc: the name %q of the attached file AdditionalDocuments[%d] is not a relative path inside the package", name, i)
		case names[name]:
			return nil, fmt.Errorf("isdoc: the name %q of the attached file AdditionalDocuments[%d] is already used in the package", name, i)
		}
		names[name] = true
	}
	modified := time.Date(1980, 1, 1, 0, 0, 0, 0, time.UTC)
	if inv.IssueDate.Valid() && inv.IssueDate.Year() >= 1980 && inv.IssueDate.Year() < 2108 {
		modified = inv.IssueDate.Time(nil)
	}
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	add := func(name string, data []byte) error {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: modified, Flags: 0x800})
		if err != nil {
			return err
		}
		_, err = w.Write(data)
		return err
	}
	manifest := xmlDeclaration + `<manifest xmlns="` + ManifestNamespace + `"><maindocument filename="` + main + `"/></manifest>` + "\n"
	if err := add(manifestName, []byte(manifest)); err != nil {
		return nil, err
	}
	if err := add(main, doc); err != nil {
		return nil, err
	}
	for _, d := range inv.AdditionalDocuments {
		if len(d.Attachment) == 0 || d.TypeCode == "50" || d.TypeCode == "130" {
			continue
		}
		name := d.AttachmentFilename
		if name == "" {
			name = d.ID
		}
		if err := add(name, d.Attachment); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// mainName returns the name of the invoice in the package: its number, its
// characters outside letters, digits, "-", "_" and "." replaced by "_", with
// the extension .isdoc.
func mainName(id string) string {
	var b strings.Builder
	for _, r := range id {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_', r == '.':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	name := strings.Trim(b.String(), ".")
	if name == "" {
		name = "invoice"
	}
	return name + ".isdoc"
}

// validName reports whether name is a relative path inside an archive,
// without "." or ".." among its elements.
func validName(name string) bool {
	if name == "" || strings.HasPrefix(name, "/") || strings.Contains(name, `\`) || strings.HasSuffix(name, "/") {
		return false
	}
	return path.Clean(name) == name && !strings.HasPrefix(name, "../") && name != ".." && name != "."
}

// The MIME codes that EN 16931 admits for an attached file (BT-125-1), by
// the extension of its name.
var mimeCodes = map[string]string{
	".csv":  "text/csv",
	".jpeg": "image/jpeg",
	".jpg":  "image/jpeg",
	".ods":  "application/vnd.oasis.opendocument.spreadsheet",
	".pdf":  "application/pdf",
	".png":  "image/png",
	".xlsx": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
}

// mimeOf returns the MIME code of the file name by its extension, or "" when
// EN 16931 admits none for it.
func mimeOf(name string) string {
	return mimeCodes[strings.ToLower(path.Ext(name))]
}
