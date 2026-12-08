#!/usr/bin/env bash
# Fetches the official artefacts used by the optional tests of the package
# (README, section Tests) at pinned versions, and checks them: the git
# repositories by commit, the downloaded files by SHA-256.
#
#   conformance/fetch.sh [dir]
#
# dir defaults to conformance/.artifacts; what is already there and checks out
# is kept. The script prints the FX_* variables to export, so that
#
#   eval "$(conformance/fetch.sh)" && go test ./...
#
# runs every test; under GitHub Actions it also appends them to $GITHUB_ENV.
# It needs git, curl and pdfdetach (poppler-utils), which extracts the
# reference XML of the corpus PDFs (FX_CORPUS_XML) independently of this
# package. The tests also need xmllint (libxml2-utils), which checks the
# FatturaPA documents against FX_FATTURAPA_XSD.
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)
. "$here/lib.sh"

DEST=${1:-$here/.artifacts}
mkdir -p "$DEST"
DEST=$(cd "$DEST" && pwd)

for tool in git curl pdfdetach; do
	command -v "$tool" >/dev/null || die "$tool is required (pdfdetach comes with poppler-utils)"
done

# One block per artefact follows, sorted by the smallest FX_* variable it
# sets, as are the variables printed at the end: a new artefact goes at its
# place in that order, not at the end.

# The public copies, under Apache-2.0 and at pinned commits, of the packages
# that FeRD (ZUGFeRD 2.5.2) and FNFE-MPE (Factur-X 1.09) hand out through a
# form only: the Factur-X schematrons and XSD below come from them.
FERD=https://raw.githubusercontent.com/LandrixSoftware/validator-configuration-zugferd/8399f5459df34b2af9cae0d613870649b3f17a58/Schema/factur-x-1.09.2
FNFE=https://raw.githubusercontent.com/backoffice-plus/e-invoice-validator/38cb7fea4417cc038cb93ae3f73e74bee15b71de/configuration/factur-x/1.09/Schema/factur-x-1.09

# ZUGFeRD/corpus: PDF and XML invoices, valid and invalid (FX_CORPUS).
CORPUS_COMMIT=02d4b5684738cb2d9faac2cec6599dc0e86c16d5
fetch_git "$DEST/corpus" https://github.com/ZUGFeRD/corpus.git "$CORPUS_COMMIT"

# Reference XML of the valid PDFs of the corpus (FX_CORPUS_XML), extracted by
# pdfdetach: the attachment named factur-x.xml, xrechnung.xml or
# zugferd-invoice.xml (any case), else the only XML attachment. Each file has
# the relative path of its PDF, with .xml for .pdf. Rebuilt when the corpus
# commit changes.
XML=$DEST/corpus-xml
if [ "$(cat "$XML/.commit" 2>/dev/null)" != "$CORPUS_COMMIT" ]; then
	log "pdfdetach: corpus PDFs → corpus-xml"
	rm -rf "$XML"
	mkdir -p "$XML"
	(cd "$DEST/corpus" && find ZUGFeRDv1/correct ZUGFeRDv2/correct XML-Rechnung/FX -type f -iname '*.pdf' | LC_ALL=C sort) |
		while IFS= read -r rel; do
			pdf=$DEST/corpus/$rel
			list=$(pdfdetach -list "$pdf" 2>/dev/null | sed -n 's/^\([0-9][0-9]*\): //p') || continue
			n=$(printf '%s\n' "$list" | grep -n -i -x -E 'factur-x\.xml|xrechnung\.xml|zugferd-invoice\.xml' | head -1 | cut -d: -f1 || true)
			if [ -z "$n" ] && [ "$(printf '%s\n' "$list" | grep -c -i '\.xml$' || true)" = 1 ]; then
				n=$(printf '%s\n' "$list" | grep -n -i '\.xml$' | cut -d: -f1)
			fi
			[ -n "$n" ] || continue
			out=$XML/${rel%.*}.xml
			mkdir -p "$(dirname "$out")"
			pdfdetach -save "$n" -o "$out" "$pdf" 2>/dev/null || rm -f "$out"
		done
	echo "$CORPUS_COMMIT" >"$XML/.commit"
fi

# OIOUBL 2.1 of Erhvervsstyrelsen: the schematron archive 1.17.2 of 1 May
# 2026 (FX_DK, OIOUBL_Schematron_2026-05-01_v1.17.2.ec0bcd89.zip) that
# internal/rules/dk/gen reads, which checks the same sum, from the repository
# openebusiness/common of git.erst.dk at a pinned commit. Its directory
# Eksempelfiler holds the examples of invoices and credit notes that the tests
# of internal/rules/dk and validate check.
ERST=https://git.erst.dk/openebusiness/common/-/raw/43bc563ef00845511db3176161398750b10eda6d/released/oioubl
fetch_file "$DEST/oioubl/OIOUBL_Schematron_2026-05-01_v1.17.2.ec0bcd89.zip" \
	"$ERST/OIOUBL_Schematron_2026-05-01_v1.17.2.ec0bcd89.zip" \
	d8b84ac521abacebde7d15f799f2fcb6dfce01f98ca706fe3c09b7c13c5d4bff

# e-arve, the Estonian e-invoice of ITL (FX_EARVE, the directory): the schema
# of version 1.2.EN of 28.08.2018, from which
# internal/schema/earve_tables_gen.go is generated, and the archive of the
# examples of version 1.2, which the tests of package earve read. Not copied
# into the repository: ITL states no licence for them.
ITL=https://wp.itl.ee/files
fetch_file "$DEST/earve/e-invoice_ver1.2.EN.xsd" "$ITL/IoB/uued/e-invoice_ver1.2.EN.xsd" \
	f62932cd7ad2ebe28f7403d1ecaab13e95dcceb5c8f36993cbaeb5ccafec73c7
fetch_file "$DEST/earve/EE_einvoice_1.2.zip" "$ITL/EE_einvoice_1.2.zip" \
	3b28246c95368f78126160cc3ec5023ef5e8c9343b35fb051a0450fb412f49c3

# ebInterface 4.3, 5.0, 6.0 and 6.1 of AUSTRIAPRO, repository
# ebinterface-standards (FX_EBINTERFACE): the XML schemas, from which
# internal/schema/ebinterface_tables_gen.go is generated, and the official
# examples, not copied into the repository as the repository states no
# licence.
EBINTERFACE_COMMIT=f7e4e4ec8778b7da2bc3468ed976a396fa8b6b29
fetch_git_sparse "$DEST/ebinterface-standards" https://github.com/austriapro/ebinterface-standards.git "$EBINTERFACE_COMMIT" \
	schemas/ebInterface4p3 schemas/ebInterface5p0 schemas/ebInterface6p0 schemas/ebInterface6p1

# The e-Fatura package of the GİB (FX_EFATURA, the archive), whose
# schematron of UBL-TR (UBL-TR_Main_Schematron.xml, history ending on 1 July
# 2026) internal/rules/tr/rules_gen.go is generated from
# (internal/rules/tr/gen checks the same sum), and whose signed invoices
# the tests of package internal/xmldsig verify. Not copied into the
# repository: the GİB states no licence for it.
fetch_file "$DEST/ubltr/e-FaturaPaketi-29.zip" "https://ebelge.gib.gov.tr/dosyalar/kilavuzlar/e-FaturaPaketi%20(29).zip" \
	12901476cd424fd65c779a4fb44cee798f9921ce55b003f8a076c936ddf8b583

# e-SLOG 2.0, the Slovenian e-invoice of GZS (FX_ESLOG, the archive): the
# English documentation of August 2020 published by ePOS, which holds the
# schema eSLOG20_INVOIC_v200.xsd, from which
# internal/schema/eslog_tables_gen.go is generated, and the two examples
# that the tests of packages eslog and internal/schema read. Not copied into
# the repository: GZS does not allow the modification of its schemas.
fetch_file "$DEST/eslog/e-SLOG-2.0-08-2020-EN.zip" https://epos.si/assets/docs/e-SLOG-2.0-08-2020-EN.zip \
	02094e3b114ccd0a130574f433357e82925c64d042d5ccade135d10fff6e1e47

# Facturae 3.2, 3.2.1 and 3.2.2 XML schemas of facturae.gob.es
# (FX_FACTURAE_XSD); internal/schema/gen checks the same sums.
FACTURAE=https://www.facturae.gob.es/content/dam/facturae/formato/versiones
while read -r name sum; do
	fetch_file "$DEST/facturae-xsd/$name" "$FACTURAE/$name" "$sum"
done <<EOF
Facturaev3_2.xml    05f390ac7e2fd36da6567185cd0e420764e304b6ba491af51a8a100b07283396
Facturaev3_2_1.xml  f0f24f27729db91fdd90b715a5dc16f2d779612b4e9e9f193c2903f0e67dc6a6
Facturaev3_2_2.xml  b4bbcd587f5fb0a8a906336cca09b0a40d06ffaa78c6a62f6e438c4e6ea86e07
EOF

# Factur-X 1.09.2 schematrons of the five profiles and their code lists
# (FX_FACTURX_SCH), from the copy of the FeRD package (FERD): the code list
# assertions of internal/rules/facturx are generated from them, the tests of
# the package compare its MINIMUM, BASIC WL and EXTENDED rules with them, and
# internal/rules/facturx/gen checks the same sums (line ends normalized to
# LF; the official package and Mustang 2.26.0 have CRLF).
while read -r dir name sum; do
	fetch_file "$DEST/facturx-sch/$name" "$FERD/$dir/$name" "$sum"
done <<EOF
0_Factur-X_1.09.2_MINIMUM   FACTUR-X_MINIMUM.sch          c570a628498e0b633a3dd66dd745653a8a2bc66fc6ee346b1971b9dc2d5f6778
0_Factur-X_1.09.2_MINIMUM   FACTUR-X_MINIMUM_codedb.xml   5c575cf37533a12a758f08b6b9691841c1691f2af214f21e040a07ec892e1f20
1_Factur-X_1.09.2_BASICWL   FACTUR-X_BASIC-WL.sch         c32dd6eb4ef9c3e88772726ff86aca796476b719152edd6d95aa96ddb17a63f0
1_Factur-X_1.09.2_BASICWL   FACTUR-X_BASIC-WL_codedb.xml  a34cd66dda00a9260368fa02dad97e966ded1c1ad100787a5318074328d20abb
2_Factur-X_1.09.2_BASIC     FACTUR-X_BASIC.sch            b2a84cee0e497733bf595c435db18ba720a9f2e16f6741a972667a2f277f6bed
2_Factur-X_1.09.2_BASIC     FACTUR-X_BASIC_codedb.xml     a150b48359a72e1c1629edddb147d5133aabd03adb6ce8b3d287d0c2a6936d21
3_Factur-X_1.09.2_EN16931   FACTUR-X_EN16931.sch          ef8c8380b499d1267b2dcf1fa709b45631a77d6d5f220c6cc2ade2fdade59473
3_Factur-X_1.09.2_EN16931   FACTUR-X_EN16931_codedb.xml   70339a41d71b02bb97683f8eea04acbd764e077a88a446b32860d89c3351b62f
4_Factur-X_1.09.2_EXTENDED  FACTUR-X_EXTENDED.sch         5b9039e31f86e90f1a34925e84d3fad206efa3ca5639bb98a0cefd3661d3e36a
4_Factur-X_1.09.2_EXTENDED  FACTUR-X_EXTENDED_codedb.xml  6e23aedbba0e3b32b3b1211d145186193215f56f755201555306c42327e75fbc
EOF

# FatturaPA 1.2 examples of the Agenzia delle Entrate (FX_FATTURAPA): three
# invoices to public administrations (FPA12) and three between private
# parties (FPR12). Their terms of use do not allow copying them into the
# repository; the tests of package fatturapa check the same sums.
FPA=https://www.fatturapa.gov.it/export/documenti/fatturapa/v1.2
while read -r name sum; do
	fetch_file "$DEST/fatturapa/$name" "$FPA/$name" "$sum"
done <<EOF
IT01234567890_FPA01.xml  e26b32f39ac87824d3255f3a9d2b5f06de6cd52dfba705ad057227a5a6d8c30b
IT01234567890_FPA02.xml  872befe17bad12323d0091b664bd8341dbd758b90511873b7badc563f167f3e2
IT01234567890_FPA03.xml  3acfe0322b4cc6312f397d2d40f7e6d2bf79e734779eddf13784185db57c506b
IT01234567890_FPR01.xml  73e61f2f71ca83937fdc2b64dfa71e45f025087b44ad73d835d8c080dc70b286
IT01234567890_FPR02.xml  f75334471b7411f4dbd9c05c403e6c6c06cbeb5f4d0d832851bc84adebdc0cf4
IT01234567890_FPR03.xml  3a9001230c6a7a0d76004a7eacecb025589ee3a3369d6d995b06eda165b6f358
EOF

# FatturaPA XML schemas (FX_FATTURAPA_XSD): 1.2.4, from which
# internal/schema/fatturapa_tables_gen.go is generated, 1.2.3, in force until
# 10/01/2027, which differs from it only by the tax regime RF21, and the
# schema of xmldsig that they import, with which xmllint checks the same
# documents as the package. The schemas of the Agenzia delle Entrate are not
# copied into the repository.
while read -r name sum url; do
	fetch_file "$DEST/fatturapa-xsd/$name" "$url" "$sum"
done <<EOF
Schema_VFPA12_V1.2.3.xsd  152944f6eef9f5d69ef6e955ee173b32142b00a8c1c5222fc97dfab5910e8a8c  https://www.fatturapa.gov.it/export/documenti/fatturapa/v1.4/Schema_VFPA12_V1.2.3.xsd
Schema_VFPA12_v1.2.4.xsd  0b238434b0ad24c4cfc543afd6d1adcabc5978cdeab0b4235b0bc72f748e7b31  https://www.fatturapa.gov.it/export/documenti/fatturapa/v1.5/Schema_VFPA12_v1.2.4.xsd
xmldsig-core-schema.xsd   35cf8197da812c85e40d57891b35c94187569ed474a2dac813ce5090dafcd35c  https://www.w3.org/TR/2002/REC-xmldsig-core-20020212/xmldsig-core-schema.xsd
EOF

# Finvoice 3.0 and 2.01 of Finanssiala (Finance Finland), page
# www.finanssiala.fi/en/topics/finvoice-standard/, whose materials "are
# freely usable" (FX_FINVOICE, the directory): the XML schemas, from which
# internal/schema/finvoice_tables_gen.go and finvoice201_tables_gen.go are
# generated (internal/schema/gen checks the same sums), the examples of
# invoices in version 2.01 of Finanssiala, and the examples in version 3.0
# of the application guide of Energiateollisuus for electricity invoices,
# not copied into the repository as their licence is not stated.
FINVOICE=https://file.finanssiala.fi/finvoice
while read -r file url sum; do
	fetch_file "$DEST/finvoice/$file" "$url" "$sum"
done <<EOF
Finvoice3.0.xsd       $FINVOICE/Finvoice3.0.xsd  03ba971b4eeb002e06e7d503a89ed58b67cf0516284b206bf25f664799d3b4c8
Finvoice2.01.xsd      $FINVOICE/Finvoice2.01.xsd 7165e571e12dba404b77edd8b7660f9960560883e8d82a6257a140f478e9adc6
Mallilaskut.zip       $FINVOICE/Mallilaskut.zip  480ee50f2801da85367ff8df6af877d60b4697d7c06a2831ff9bdbd1a9ab5caa
energia-esimerkit.zip https://energia.fi/wp-content/uploads/2023/08/Sahkolasku_soveltamisohje_Finvoice3_esimerkit_2020_09-1.zip b9ac517d4a24e81c43d46f40cee74ba9b228ed8735ea19569c47bbc8f92e1796
EOF

# FNFE-MPE France_RFE, tag v1.4.0.04: CII and Factur-X examples and the CII
# D22B schema (FX_FNFE).
RFE_COMMIT=97ba0f3d4ef2abed5780e9490d5c3a2be832ab1d
fetch_git "$DEST/France_RFE" https://github.com/fnfempe/France_RFE.git "$RFE_COMMIT"

# CIUS-HR and EXT-HR 2025 of the Porezna uprava (Fiskalizacija 2.0, page
# eRačun of porezna.gov.hr): the schematron archive of 13.03.2026
# (FX_HR_SCH, HRUBLSchematron_13032026-2.zip) that internal/rules/hr/gen
# reads, the package of the UBL 2.1 schemas with the Croatian extension
# HRExtensionAggregateComponents-1 of 15/04/2026 (FX_HR_XSD, "UBL2.1
# eRačun.zip") that internal/schema/gen reads with FX_UBL_ZIP, both checking
# the same sums, and the examples of invoices and credit notes (FX_HR,
# Primjeri eRacuna.zip: 20 UBL files at its root), not copied into the
# repository as their terms of use are not stated.
POREZNA=https://porezna.gov.hr/fiskalizacija/api/dokumenti
fetch_file "$DEST/cius-hr/primjeri-eracuna.zip" "$POREZNA/158" \
	4ee27e233b8f803e900029c8617d5a2d78f47d262c4e25a9980e424be2b28695
fetch_file "$DEST/cius-hr/hr-ubl-schematron.zip" "$POREZNA/197" \
	d6250b00b1cd385c835e3dd4c3abc71a683e9b890f04f41c0ae1e04f3c3e790c
fetch_file "$DEST/cius-hr/ubl21-eracun.zip" "$POREZNA/198" \
	549ced211d2b463db0e5821ed9e604580140aa1870ee8636d207206d872c8388

# ISDOC 6.0.2, the Czech national standard for e-invoicing (FX_ISDOC, the
# archive): the schemas of 2022-03-23 published on isdoc.cz, whose files
# xsd/isdoc-invoice-dsig-6.0.2.xsd and xsd/isdoc-invoice-6.0.2.xsd
# internal/schema/gen compiles into internal/schema/isdoc_tables_gen.go,
# checking the same sums. Not copied into the repository, as no official
# artefact is.
fetch_file "$DEST/isdoc/isdoc-schema-6.0.2-20220323.zip" https://isdoc.cz/dist/isdoc-schema-6.0.2-20220323.zip \
	028e248a39f23e18d2ecdfa41b6d36ef62488221ee48a4b729e47cc09898cfda

# KoSIT XRechnung test suite, release v2026-08-31 for XRechnung 3.0.2 (FX_KOSIT).
KOSIT_COMMIT=44c3905c69ca236aa3b94c04be1b7e9bd066ba03
fetch_git "$DEST/xrechnung-testsuite" https://github.com/itplr-kosit/xrechnung-testsuite.git "$KOSIT_COMMIT"

# KoSIT validator configuration for XRechnung 3.0.2, release 2026-08-31: the
# CII D16B schema (FX_KOSIT_CONF), and the scenarios that parity.sh runs.
fetch_file "$DEST/xrechnung-3.0.2-validator-configuration-2026-08-31.zip" \
	https://github.com/itplr-kosit/validator-configuration-xrechnung/releases/download/v2026-08-31/xrechnung-3.0.2-validator-configuration-2026-08-31.zip \
	2530cd107c414511c5d0462ec10f886910395abfca820db82e83d70bf01221a8

# KSeF, the Polish national system of e-invoices of the Ministry of Finance:
# the XML schemas of the logical structures FA(3) and FA_RR(1), the VAT RR
# invoice of a purchase from a flat-rate farmer (FX_KSEF_XSD), from the
# repository CIRFMF/ksef-docs of the ministry under the MIT licence, from
# which internal/schema/ksef_tables_gen.go is generated with the same sums,
# and the archive of the examples of the ministry published on gov.pl
# (FX_KSEF, the directory: 26 invoices), which the tests of package ksef
# read; not copied into the repository, whose testdata holds the example of
# the PDF generator of the ministry (MIT) and fictitious invoices instead.
KSEF_RAW=https://raw.githubusercontent.com/CIRFMF/ksef-docs/dc1b4a21c698fef964d3ce6484012552874cb0e6/faktury/schemy
while read -r name path sum; do
	fetch_file "$DEST/ksef-xsd/$name" "$KSEF_RAW/$path" "$sum"
done <<EOF
schemat_FA(3)_v1-0E.xsd           FA/schemat_FA%283%29_v1-0E.xsd              b646b6b525f51adf1bb2545f111fc8ca6e7aa6dd2f98948f1667d3695c06d958
StrukturyDanych_v10-0E.xsd        FA/bazowe/StrukturyDanych_v10-0E.xsd        cb08348374598e1e716e086c40d740390fb9e1bfa3aba1f4ec4cba0e1ef6d60f
ElementarneTypyDanych_v10-0E.xsd  FA/bazowe/ElementarneTypyDanych_v10-0E.xsd  8daf4d3771de200b26b697294cc906a2add3de9acfbbd97f4b1bd4fc0e5ecb2f
KodyKrajow_v10-0E.xsd             FA/bazowe/KodyKrajow_v10-0E.xsd             48be2a9f181d7ff80f185c62491ba12604c5cacbbe21af8e2aaaf2c585bbd214
schemat_FA_RR(1)_v1-1E.xsd        RR/schemat_FA_RR%281%29_v1-1E.xsd           3edf1c313bbb38d933ca73c0d054f72aa3b7ecba3bf2b9b57847269b4f290c45
EOF
fetch_file "$DEST/ksef/przyklady-fa3.zip" https://www.gov.pl/attachment/937002fa-c6b5-477d-8b56-22105fa728c2 \
	41ebd3c57144951c65d68a36fbe433285b5791a86a8bd46cb059503e3f8b1e10

# Artefacts of the Dutch rules (FX_NL, FX_NL_TESTS), pinned in fetch-nl.sh,
# which the CI workflow runs alone.
"$here/fetch-nl.sh" "$DEST"

# Online Számla 3.0 of the NAV (Hungarian tax administration), repositories
# nav-gov-hu/Online-Invoice and nav-gov-hu/Common, under the MIT licence: the
# XML schemas of the invoice data (FX_ONLINESZAMLA_XSD), from which
# internal/schema/onlineszamla_tables_gen.go is generated with the same sums,
# and the examples of invoice data (FX_ONLINESZAMLA), some of them copied
# into onlineszamla/testdata.
ONLINESZAMLA_COMMIT=cc7a775d6dce361311e409abb9934eb755f2749c
NAV_COMMON_COMMIT=1f37f991fd9fb606b29aac9d8e367d52616e3d69
NAV_RAW=https://raw.githubusercontent.com/nav-gov-hu
while read -r name path sum; do
	fetch_file "$DEST/onlineszamla-xsd/$name" "$NAV_RAW/$path" "$sum"
done <<EOF
invoiceData.xsd  Online-Invoice/$ONLINESZAMLA_COMMIT/src/schemas/nav/gov/hu/OSA/invoiceData.xsd  e9053b21904c406adb8fce87cb83361f888247e6cd6409eac4aa651de7a86c1d
invoiceBase.xsd  Online-Invoice/$ONLINESZAMLA_COMMIT/src/schemas/nav/gov/hu/OSA/invoiceBase.xsd  49362a6ede64afcfeba1c5c3726f6216e3a8cd1dbad0c071b85811759ad4acc9
common.xsd       Common/$NAV_COMMON_COMMIT/src/schemas/nav/gov/hu/NTCA/common.xsd                9b323063773718c0bbd9ce3cb22e30e6fac409fb3b6327e39d59e7aab9759541
EOF
fetch_git_sparse "$DEST/online-invoice" https://github.com/nav-gov-hu/Online-Invoice.git "$ONLINESZAMLA_COMMIT" "sample/Data sample"

# Peppol BIS Billing 3.0, release 3.1.0 of 23/11/2026, mandatory from
# 22/02/2027: the schematrons, their unit tests and the examples
# (FX_PEPPOL). The commit is the one of tag 3.1.0 of 02/12/2026: the merge of
# branch 2026-Q4-QA2 into master, whose files are those of the head of that
# branch (commit 7f776f3). Its UBL schematron is the one phive-rules publishes
# as release 2026.11 (commit c1d9510 below), byte for byte.
PEPPOL_COMMIT=35f81dfd97a01043af84e4c546686fd6ff824877
fetch_git "$DEST/peppol-bis-invoice-3" https://github.com/OpenPEPPOL/peppol-bis-invoice-3.git "$PEPPOL_COMMIT"

# Peppol BIS Self-Billing 3.0, release 3.1.0 of 23/11/2026, mandatory from
# 22/02/2027 (FX_PEPPOL_SB): the schematron, whose assertions
# internal/rules/peppol checks against its own, and the official examples,
# which it validates. docs.peppol.eu publishes them under unversioned names,
# and the release has no tag yet: they are the copies of release 2026.11
# kept by phive-rules (phax), at a pinned commit, under the names the tests
# open. They are those of branch selfbilling-2026-Q4-QA2 of
# OpenPEPPOL/peppol-bis-invoice-3 (commit e93df91), byte for byte.
PHIVE_SB=https://raw.githubusercontent.com/phax/phive-rules/c1d95102b95c620dca46876f08513069eee7c651/phive-rules-peppol/docs/BIS-Self-Billing
fetch_file "$DEST/peppol-sb/PEPPOL-EN16931-UBL-SB.sch" "$PHIVE_SB/PEPPOL-EN16931-UBL-SB-2026-11.sch" \
	4a6f5df7e6369661505aa93c03bcc252c732aa4f54d0ed89b6d5138098f74eb0
fetch_file "$DEST/peppol-sb/BIS-SelfBilling-Examples.zip" "$PHIVE_SB/BIS-SelfBilling-Examples-2026-11.zip" \
	9dde415d532a674e0c56c0e201e91bc21d3cf173acefee25dcafd6f94bafbf4b

# CIUS-PT 2.1.1 of eSPap, page Normas of www.espap.gov.pt: the examples of
# invoices and credit notes (FX_PT), not copied into the repository as their
# terms of use are not stated, and the schematron archive (FX_PT_SCH) that
# internal/rules/pt/gen reads, which checks the same sum.
ESPAP=https://www.espap.gov.pt/Imagens/Documento.ashx
fetch_file "$DEST/cius-pt/urn_feap.gov.pt_cius-pt_examples.zip" "$ESPAP?id=254" \
	c7380610bf80e3fdaf8543846f96ffade2150432f1ac12df2041e3b2d8ed51b0
fetch_file "$DEST/cius-pt/urn_feap.gov.pt_cius-pt_schematron.zip" "$ESPAP?id=267" \
	89e908d2290d361a3ed9fc5c3dd5c7a661da249d4a3c4515b53a8f4b8cb6d005

# CIUS-RO of ANAF: the schematron 1.0.9 (FX_RO_SCH) that internal/rules/ro/gen
# reads, which checks the same sum, and the examples of invoices and credit
# notes in UBL and CII (FX_RO, the directory). mfinante.gov.ro refuses
# automated downloads: they are the copies of the archives of ANAF kept by
# phive-rules (phax), at a pinned commit.
PHIVE=https://raw.githubusercontent.com/phax/phive-rules/07840eb381ea43b0f3f8c9f346c826186afcdc4b/phive-rules-cius-ro/docs
while read -r path sum; do
	fetch_file "$DEST/cius-ro/${path##*/}" "$PHIVE/$path" "$sum"
done <<EOF
1.0.9/ro16931-ubl-1.0.9.zip          818e7dd77e429f5dbde7c60b43dddbdf1a9a82a1773c359caa80a36ef89ea7f2
eFactura_UBL2.1_exempleXML.zip       7b21c46122a3b9963167904f7fbe9f5e06b9de68d7efa7d245b1fb05f2de68a1
exemple_Invoice_CreditNote.zip       3c1ddcfc8be8ca3ee7f70d9996f24ede401b3ae4e11124221dd23d369c991c4c
eFactura_CII_exempleXML.zip          b74f662264397f9a9afab68553866a51a7bb9163333e50113e67cf1982381727
EOF

# CIUS-RS, the Serbian CIUS of SRPS EN 16931-1 of the Ministry of Finance for
# the SEF (Sistem e-Faktura): the 17 examples of invoices, advance invoices,
# credit and debit notes of 11.07.2025 published on page
# www.efaktura.gov.rs/tekst/en/5392/ (FX_RS, the directory), which the tests
# of package validate read. The rules of internal/rules/rs are written from
# the specification of 22.08.2024 (no schematron, validator or XSD of its
# own is published). Not copied into the repository: the content of
# efaktura.gov.rs is licensed CC BY-NC-ND 3.0 Serbia, which forbids
# derivatives; testdata holds fictitious invoices instead.
EFAKTURA=https://www.efaktura.gov.rs/extfile/en
while read -r name path sum; do
	fetch_file "$DEST/cius-rs/$name" "$EFAKTURA/$path" "$sum"
done <<EOF
Avansna_faktura.xml                                  5462/Avansna%20faktura.xml                                            c31a610d76d78c66b6ef052a95ea96df2fbc22f822bd06b287d18580e50ccc32
Faktura_sa_oslobodjenjem_od_PDV-a.xml                5463/Faktura%20sa%20oslobo%C4%91enjem%20od%20PDV-a.xml                8c2d339c732c6c1f390429cb9d421cde3a14281f9b00e3551ca645c708770d07
Faktura_za_javnu_nabavku.xml                         5464/Faktura%20za%20javnu%20nabavku.xml                               baf3ef6d65053d8777b3e4f14a277a4bac50e2a064a10d459b0b9c99e0c06c19
Faktura.xml                                          5465/Faktura.xml                                                      68e0c0e87c1a4c5af3a04d2176e86fec736f6be1a25b94a43e5794dccd75b65c
Dokument_o_smanjenju.xml                             5466/Dokument%20o%20smanjenju.xml                                     c91c4cf5d3b1a06901b054c1dfdcb46a1112bbfdb16ff893471360b608c33623
Dokument_o_povecanju.xml                             5467/Dokument%20o%20pove%C4%87anju.xml                                47936b4f00382003fc6ce6d0f2dc3837ee3fa43c15c0694d8e763fa10cd45057
Konacna_faktura.xml                                  5469/Kona%C4%8Dna%20faktura.xml                                       dd47c05edb78d907fb259cdeb266912c71992f921c5fb7c28a7638f5dc9c4632
Dokument_o_smanjenju_u_periodu.xml                   5470/Dokument%20o%20smanjenju%20u%20periodu.xml                       952b30b31077ffe22618f8f7a0f060e9e826245db4375ba5f7d7a9d8dce440b6
Dokument_o_smanjenju_za_vise_faktura.xml             5471/Dokument%20o%20smanjenju%20za%20vise%20faktura.xml               126fa031a81bb36e6278624739714db41ebeefc08887e0a2943aedd0032d01db
Faktura_sa_prilogom.xml                              5472/Faktura%20sa%20prilogom.xml                                      7265a41265edf0112f2a4211689459f24f628841191614fb7ac36ba97409d6d1
Faktura_sa_popustom.xml                              5473/Faktura%20sa%20popustom.xml                                      8e5d8f1a86042d2de7a2332718ca276f29a7d2d59162b74325e1ad1e719bc0c6
Faktura_sa_anuliranjem.xml                           5474/Faktura%20sa%20anuliranjem.xml                                   a286e9f0fd4bda7688a71c07c13e42474f41ac10d3cff67563480fd0ee761175
Faktura_sa_valutom.xml                               5475/Faktura%20sa%20valutom.xml                                       8eab236979b41995ae437827503150650164a99ab260475010db75061b61e69a
Konacna_faktura_sa_valutom.xml                       5476/Kona%C4%8Dna%20faktura%20sa%20valutom.xml                        badaeb24103e9948d241d4232dcb7564f9b460755bb12e7207582fc4082aeef5
Dokument_o_smanjenju_po_osnovu_smanjenja_avansa.xml  5479/Dokument%20o%20smanjenju%20po%20osnovu%20smanjenja%20avansa.xml  234855e334cb1455ee0921ab177c059cb22e9d2f81de5daf3d94f6539e5fbe30
Fiskalizacija_promet_prodaja.xml                     7506/Fiskalizacija%20promet%20prodaja.xml                             16fef8f1b88757b9d61deedbd4355fe2b2fc18dea11d337c3c55deb252f0e942
Fiskalizacija_promet_refundacija.xml                 7512/Fiskalizacija%20promet%20refundacija.xml                         bd84a4d546bfb368f19110842bdc54856966c42be6053eb92e6082440b87ea78
EOF

# TicketBAI, schemas 1.2.2 of the provincial councils of the Basque Country
# (FX_TBAI, the directory), which the tests of package ticketbai read: the
# archive of the schemas and examples of Gipuzkoa (files of an invoice, of
# the next one and of a cancellation), the archive of the examples of Álava
# (signed files of an invoice, a corrective invoice and a cancellation, under
# the policy of January 2022) and that of its schemas. Not copied into the
# repository as their terms of use are not stated. The schemas of Bizkaia,
# the same, are on batuz.eus, which refuses automated downloads.
GIPUZKOA=https://www.gipuzkoa.eus/documents/2456431/13761107
ARABA=https://web.araba.eus/documents/1247685/1249204
fetch_file "$DEST/ticketbai/gipuzkoa-esquemas-1_2_2.zip" \
	"$GIPUZKOA/TicketBAI%20-%20Alta%20eta%20Baliogabetze%20eskemak%20-%20Esquemas%20Alta%20y%20Anulacion%20-%201_2_2.zip/e63f6d26-aca8-8fce-c71c-d47e9c664dc2" \
	2c331c7b37cb4805eee7e8044996463f7ccbe8e2429e9d32c0b97660520c7c31
fetch_file "$DEST/ticketbai/araba-ejemplos.zip" \
	"$ARABA/Ejemplos+xmls+-+politicaNueva.zip/5cf5c02f-fb43-4a20-1d65-349f983b9b6c" \
	7bf557debf37805c5e70a56f35baef8b639779354de41f8b9376dfd8971a2b0a
fetch_file "$DEST/ticketbai/araba-esquemas-1_2_2.zip" \
	"$ARABA/Version+1.2.2.zip/76fbe33b-aab5-26a9-d14c-37931c8ae67b" \
	2f0a9600e809b849fed3c2aaf91673f772e3bece5087ed56a8cff1d3b309f3c9

# TEAPPSXML 3.0 of Tieto (Tieto Finland Oy, Value Networks), page
# www.tieto.com/en/products-and-services/industry-software/teappsxml/
# (FX_TEAPPSXML, the directory): the invoice schema of 26.3.2018, updated
# 30.9.2019, from which internal/schema/teappsxml_tables_gen.go is
# generated (internal/schema/gen checks the same sum). Not copied into the
# repository: it bears "Copyright Tieto Finland Oy, Value Networks" and
# states no licence.
fetch_file "$DEST/teappsxml/teappsxmlv30_schema_invoices.xsd" \
	https://www.tieto.com/siteassets/04-indtech/teappsxml/teappsxmlv30_schema_invoices.xsd \
	0175e0977828ab9d008ba65c5d04ac0b9577a60fe26cac69eb03feb5518d20cd

# UBL-TR 1.2.1, the customization of UBL 2.1 of the Turkish Revenue
# Administration (Gelir İdaresi Başkanlığı, GİB) for the e-Fatura and
# e-Arşiv invoices (FX_UBLTR, the archive): the package of its schemas,
# examples and style sheets, from which internal/schema/ubltr_tables_gen.go
# is generated (internal/schema/gen checks the same sum), and whose 28
# examples of invoices the tests of packages ubltr and internal/schema read.
# Not copied into the repository: the GİB states no licence for it.
fetch_file "$DEST/ubltr/UBL-TR1.2.1_Paketi.zip" https://ebelge.gib.gov.tr/dosyalar/kilavuzlar/UBL-TR1.2.1_Paketi.zip \
	cb583941b8a8a239c59902c6bc455c0f75d48f2bb81d7d3fbe1ae827f981f7db

# OASIS UBL 2.1 package (FX_UBL_ZIP); internal/schema/gen checks the same sum.
fetch_file "$DEST/UBL-2.1.zip" https://docs.oasis-open.org/ubl/os-UBL-2.1/UBL-2.1.zip \
	60b80d76394a8a2add90723ecb8e0e2e9d826775de9749df37a72d60703f86ed

# veraPDF corpus, staging branch (CC BY 4.0): the PDF/A-2b and PDF/A-3b test
# files only (FX_VERAPDF).
VERAPDF_COMMIT=bb75f4f0073d9350dfd058c0162a367e6fadf25e
fetch_git_sparse "$DEST/verapdf-corpus" https://github.com/veraPDF/veraPDF-corpus.git "$VERAPDF_COMMIT" PDF_A-2b PDF_A-3b

# Factur-X 1.09.2 XSD (FX_XSD and FX_XSD_DIR), one directory per profile:
# BASIC, EN 16931 and EXTENDED from the FeRD ZUGFeRD 2.5.2 package, MINIMUM
# and BASIC WL from the FNFE-MPE Factur-X 1.09 package (unchanged by the
# 1.09.2 corrigendum). FeRD and FNFE-MPE hand their packages out through a
# form only, so the files come from two public copies of those packages under
# Apache-2.0, at pinned commits; each file is checked against the SHA-256 of
# the official one (internal/schema/tables_gen.go lists the same sums).
Q=_urn_un_unece_uncefact_data_standard_QualifiedDataType_100
R=_urn_un_unece_uncefact_data_standard_ReusableAggregateBusinessInformationEntity_100
U=_urn_un_unece_uncefact_data_standard_UnqualifiedDataType_100
while read -r profile base name sum; do
	fetch_file "$DEST/xsd/$profile/$name" "$base/$name" "$sum"
done <<EOF
MINIMUM  $FNFE/0_Factur-X_1.09_MINIMUM     Factur-X_1.09_MINIMUM.xsd       dbd1e4cafb4e8c5a3e58c05649ab7009b0c8fcbc5c41b652f3b3fc96207e87f3
MINIMUM  $FNFE/0_Factur-X_1.09_MINIMUM     Factur-X_1.09_MINIMUM$Q.xsd     7830de0041e47dd035fb482d369414422768ff215a3cf668f9fa83f720cec2cc
MINIMUM  $FNFE/0_Factur-X_1.09_MINIMUM     Factur-X_1.09_MINIMUM$R.xsd     f669cd8fc2adb1ebbc983bbfe0beed56d0bdf40e5792eb2d79f7256bcc65ab3a
MINIMUM  $FNFE/0_Factur-X_1.09_MINIMUM     Factur-X_1.09_MINIMUM$U.xsd     06d4245cc75927b3cf016fae8162249c95167158ed2e512dc63d6e7e5c89fed3
BASICWL  $FNFE/1_Factur-X_1.09_BASICWL     Factur-X_1.09_BASICWL.xsd       d3b7fbffa49a3f24289f8c3eff0a7322cd0b7c8d2d3d4ca360dcc26fc7228303
BASICWL  $FNFE/1_Factur-X_1.09_BASICWL     Factur-X_1.09_BASICWL$Q.xsd     fd6958ad55567fbffb127b62b80d9cc76039a6f90315b81cba890646b824743f
BASICWL  $FNFE/1_Factur-X_1.09_BASICWL     Factur-X_1.09_BASICWL$R.xsd     5e26c4724def9aae349865d8ad35c9bf583f16decbf59376893ff79363f0c415
BASICWL  $FNFE/1_Factur-X_1.09_BASICWL     Factur-X_1.09_BASICWL$U.xsd     412f67846ce8d9af2c83e55b83a9aed8d56a0939135a38a61fbe641b3dd99814
BASIC    $FERD/2_Factur-X_1.09.2_BASIC     Factur-X_1.09.2_BASIC.xsd       808f07370fbbeaaceabbd674ee4d7d2cb358894112366989ff7d600d0432d444
BASIC    $FERD/2_Factur-X_1.09.2_BASIC     Factur-X_1.09.2_BASIC$Q.xsd     5d72dd3f0df511b2994ea41b199685f9cc538e9ce57d50c84d21988fe1455c6e
BASIC    $FERD/2_Factur-X_1.09.2_BASIC     Factur-X_1.09.2_BASIC$R.xsd     2ca9ab167afd99ae0455db1d7119007ab1de27941752dcc55e9e24bec0511c61
BASIC    $FERD/2_Factur-X_1.09.2_BASIC     Factur-X_1.09.2_BASIC$U.xsd     ad32b1828200bdb0afd24fbe92fe90880bf357c6a51a9da95cddbdf593e3e35b
EN16931  $FERD/3_Factur-X_1.09.2_EN16931   Factur-X_1.09.2_EN16931.xsd     cb98b34e59398fcd8d48f29963a3fd6f4c49af9a8307569f4a1ced634f1aa885
EN16931  $FERD/3_Factur-X_1.09.2_EN16931   Factur-X_1.09.2_EN16931$Q.xsd   4bd1753b1f078ecc50468ec90e505a63a72c6c1f2449a893f37c72a2e933fe04
EN16931  $FERD/3_Factur-X_1.09.2_EN16931   Factur-X_1.09.2_EN16931$R.xsd   d6bf8e38c3d5595c670655ccb7ee89655ae244943aaf09a31758160caabc7894
EN16931  $FERD/3_Factur-X_1.09.2_EN16931   Factur-X_1.09.2_EN16931$U.xsd   60ee4d11da40c7ec42a4da1fb77b5d7bbffcdce42afd863fcd9da9334765315c
EXTENDED $FERD/4_Factur-X_1.09.2_EXTENDED  Factur-X_1.09.2_EXTENDED.xsd    2accff44dbdc405f38fd35d789ff5e6262396940356ed362009509cd024556c6
EXTENDED $FERD/4_Factur-X_1.09.2_EXTENDED  Factur-X_1.09.2_EXTENDED$Q.xsd  ece13000d4f99c97ef09b909e9f8646d45415c46fd24d19d3c9b771c72ae2b34
EXTENDED $FERD/4_Factur-X_1.09.2_EXTENDED  Factur-X_1.09.2_EXTENDED$R.xsd  83cef3c48a6c83149733ffdced362e230e9ae482f62acdfb8c0fb3a919452fdb
EXTENDED $FERD/4_Factur-X_1.09.2_EXTENDED  Factur-X_1.09.2_EXTENDED$U.xsd  c6c9f7b3f36c821999f20d7b7fff30db64112bc7b2a8f132e3d048d859855d00
EOF

vars=(
	"FX_CORPUS=$DEST/corpus"
	"FX_CORPUS_XML=$XML"
	"FX_DK=$DEST/oioubl/OIOUBL_Schematron_2026-05-01_v1.17.2.ec0bcd89.zip"
	"FX_EARVE=$DEST/earve"
	"FX_EBINTERFACE=$DEST/ebinterface-standards/schemas"
	"FX_EFATURA=$DEST/ubltr/e-FaturaPaketi-29.zip"
	"FX_ESLOG=$DEST/eslog/e-SLOG-2.0-08-2020-EN.zip"
	"FX_FACTURAE_XSD=$DEST/facturae-xsd"
	"FX_FACTURX_SCH=$DEST/facturx-sch"
	"FX_FATTURAPA=$DEST/fatturapa"
	"FX_FATTURAPA_XSD=$DEST/fatturapa-xsd"
	"FX_FINVOICE=$DEST/finvoice"
	"FX_FNFE=$DEST/France_RFE"
	"FX_HR=$DEST/cius-hr/primjeri-eracuna.zip"
	"FX_HR_SCH=$DEST/cius-hr/hr-ubl-schematron.zip"
	"FX_HR_XSD=$DEST/cius-hr/ubl21-eracun.zip"
	"FX_ISDOC=$DEST/isdoc/isdoc-schema-6.0.2-20220323.zip"
	"FX_KOSIT=$DEST/xrechnung-testsuite"
	"FX_KOSIT_CONF=$DEST/xrechnung-3.0.2-validator-configuration-2026-08-31.zip"
	"FX_KSEF=$DEST/ksef"
	"FX_KSEF_XSD=$DEST/ksef-xsd"
	"FX_ONLINESZAMLA=$DEST/online-invoice/sample/Data sample"
	"FX_ONLINESZAMLA_XSD=$DEST/onlineszamla-xsd"
	"FX_PEPPOL=$DEST/peppol-bis-invoice-3"
	"FX_PEPPOL_SB=$DEST/peppol-sb"
	"FX_PT=$DEST/cius-pt/urn_feap.gov.pt_cius-pt_examples.zip"
	"FX_PT_SCH=$DEST/cius-pt/urn_feap.gov.pt_cius-pt_schematron.zip"
	"FX_RO=$DEST/cius-ro"
	"FX_RO_SCH=$DEST/cius-ro/ro16931-ubl-1.0.9.zip"
	"FX_RS=$DEST/cius-rs"
	"FX_TBAI=$DEST/ticketbai"
	"FX_TEAPPSXML=$DEST/teappsxml"
	"FX_UBLTR=$DEST/ubltr/UBL-TR1.2.1_Paketi.zip"
	"FX_UBL_ZIP=$DEST/UBL-2.1.zip"
	"FX_VERAPDF=$DEST/verapdf-corpus"
	"FX_XSD=$DEST/xsd"
	"FX_XSD_DIR=$DEST/xsd"
)
export_vars "${vars[@]}"
