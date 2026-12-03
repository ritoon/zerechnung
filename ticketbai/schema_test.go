package ticketbai

import (
	"archive/zip"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ritoon/zerechnung/internal/xmltree"
)

// TestSchemaLists compares the code lists of the package with the
// enumerations of the schemas 1.2.2 of Álava and of Gipuzkoa (FX_TBAI,
// conformance/fetch.sh), those of the invoice and of the cancellation: the
// four files declare the same lists, which Check applies.
func TestSchemaLists(t *testing.T) {
	dir := os.Getenv("FX_TBAI")
	if dir == "" {
		t.Skip("FX_TBAI not set (conformance/fetch.sh)")
	}
	want := map[string][]string{
		"IDVersionTicketBaiType":                   {Version},
		"IDTypeType":                               idTypes,
		"ClaveTipoFacturaType":                     correctiveCodes,
		"ClaveTipoRectificativaType":               correctiveTypes,
		"IdOperacionesTrascendenciaTributariaType": regimes,
		"CausaExencionType":                        exemptCauses,
		"TipoOperacionSujetaNoExentaType":          notExemptTypes,
		"EmitidaPorTercerosType":                   issuedBy,
		"SiNoType":                                 yesNo,
		"CausaNoSujetaType":                        notSubject,
		"CountryType2":                             strings.Fields(countries),
	}
	schemas := 0
	for _, archive := range []string{"araba-esquemas-1_2_2.zip", "gipuzkoa-esquemas-1_2_2.zip"} {
		r, err := zip.OpenReader(filepath.Join(dir, archive))
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range r.File {
			name := strings.ToLower(f.Name[strings.LastIndexByte(f.Name, '/')+1:])
			if name != "ticketbaiv1-2-2.xsd" && name != "anula_ticketbaiv1-2-2.xsd" {
				continue
			}
			schemas++
			rc, err := f.Open()
			if err != nil {
				t.Fatal(err)
			}
			data, err := io.ReadAll(rc)
			rc.Close()
			if err != nil {
				t.Fatal(err)
			}
			root, err := xmltree.Parse(data)
			if err != nil {
				t.Fatal(err)
			}
			lists := 0
			for _, st := range root.Elems("simpleType") {
				var values []string
				for _, e := range st.FindAll("restriction/enumeration") {
					values = append(values, e.Attr("value"))
				}
				if len(values) == 0 {
					continue
				}
				lists++
				typ := st.Attr("name")
				w, ok := want[typ]
				if !ok {
					t.Errorf("%s, %s: the package has no list for %s", archive, f.Name, typ)
					continue
				}
				if typ == "CountryType2" {
					values, w = slices.Sorted(slices.Values(values)), slices.Sorted(slices.Values(w))
				}
				if !slices.Equal(values, w) {
					t.Errorf("%s, %s: %s is %v, the package has %v", archive, f.Name, typ, values, w)
				}
			}
			if strings.HasPrefix(name, "anula") && lists != 3 || !strings.HasPrefix(name, "anula") && lists != len(want) {
				t.Errorf("%s, %s: %d lists", archive, f.Name, lists)
			}
		}
		r.Close()
	}
	if schemas != 4 {
		t.Errorf("%d schemas, want 4", schemas)
	}
}
