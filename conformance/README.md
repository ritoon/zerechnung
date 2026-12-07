# Conformité

Ce dossier mesure l'exactitude du package sur les artefacts officiels, à chaque push et à chaque pull request, dans le workflow [Conformité](../.github/workflows/conformance.yml).
Rien ici ne fait partie du package `zerechnung`, qui reste en pur Go : Java ne sert qu'à exécuter les validateurs de référence dans la CI.

| Fichier | Rôle |
|---|---|
| [`fetch.sh`](fetch.sh) | Récupère les artefacts officiels à des versions figées et les vérifie, puis affiche les variables `FX_*` qui activent les tests optionnels |
| [`fetch-nl.sh`](fetch-nl.sh) | Récupère les seuls artefacts des règles néerlandaises (`FX_NL`, `FX_NL_TESTS`) ; `fetch.sh` l'appelle, et le job *Tests NLCIUS sur les artefacts officiels* du workflow [CI](../.github/workflows/ci.yml) l'exécute seul, en quelques secondes |
| [`verapdf.sh`](verapdf.sh) | Convertit en PDF/A-3 les fichiers PDF/A-2b et PDF/A-3b du corpus veraPDF et les PDF non conformes des tests, signe en PAdES une facture hybride PDF/A-3, puis vérifie ces fichiers avec veraPDF |
| [`parity.sh`](parity.sh) | Exécute KoSIT et Mustang sur les factures du corpus et de la suite KoSIT, KoSIT sur les variants des tests de mutation EN 16931 et XRechnung, les XSLT de la NPa sur les factures NLCIUS, les XSLT EXTENDED-CTC-FR de la FNFE-MPE sur les factures EXTENDED-CTC-FR, sa XSLT BR-FR-CDV sur les statuts du cycle de vie (CDAR), le schematron CIUS-PT d'eSPap, compilé par SchXslt, sur les factures CIUS-PT, la phase ROmodel du schematron CIUS-RO de l'ANAF, compilée de même, sur les factures CIUS-RO en UBL et le schematron CIUS-HR de la Porezna uprava, compilé de même, sur les factures CIUS-HR, puis compare leurs règles à celles du package |
| [`parity/`](parity) | Outil Go de comparaison (module séparé) et lanceurs Java de Mustang, des XSLT de la NPa et de la FNFE-MPE, et des schematrons CIUS-PT, CIUS-RO et CIUS-HR |
| [`parity/known.txt`](parity/known.txt) | Écarts connus et justifiés, règles attendues par un variant que la référence ne lève pas, et assertions NLCIUS qu'aucune facture ne déclenche ; tout autre écart fait échouer le job |
| [`qr/`](qr) | Tests Go (module séparé) qui font lire les QR codes du package `internal/qr` par gozxing, portage de ZXing, et par le décodeur de piglig/go-qr, dont l'encodeur est issu ; job *Lecture des QR codes par deux décodeurs* |
| [`signature.sh`](signature.sh) | Fait vérifier par OpenSSL, xmlsec1 et EU DSS les signatures CAdES et XAdES du package `fatturapa`, par xmlsec1 et EU DSS les signatures XAdES-EPES du package `facturae` et les cachets XAdES-BES du package `ubltr`, par pdfsig et EU DSS les signatures PAdES du package `zerechnung`, et fait vérifier par les packages les fichiers que ces outils signent |
| [`signature/`](signature) | Projet Maven d'EU DSS 6.5.1 et ses lanceurs, qui valident et signent : [`DssCheck.java`](signature/DssCheck.java) (CAdES, XAdES, PAdES), [`FacturaeCheck.java`](signature/FacturaeCheck.java) (XAdES-EPES de Facturae) et [`UbltrCheck.java`](signature/UbltrCheck.java) (cachet XAdES-BES des factures UBL-TR) |

## Artefacts

`fetch.sh` vérifie chaque dépôt par son commit et chaque fichier téléchargé par son SHA-256 ; il garde ce qui est déjà présent et vérifié.
Les dépôts phive-rules, qui embarque les fichiers de test de tous ses jeux de règles (1,4 Go), et veraPDF-corpus, qui couvre aussi PDF/A-1, PDF/A-4 et PDF/UA, ne sont récupérés que pour les dossiers utiles, par un clone partiel (`fetch_git_sparse` de [`lib.sh`](lib.sh)).

| Artefact | Version | Vérification | Variable |
|---|---|---|---|
| [ZUGFeRD/corpus](https://github.com/ZUGFeRD/corpus) | commit `84f8d8f` | commit | `FX_CORPUS` |
| XML des PDF valides du corpus, extraits par `pdfdetach` (poppler-utils) | — | — | `FX_CORPUS_XML` |
| Schematron OIOUBL 2.1 d'Erhvervsstyrelsen (dépôt [openebusiness/common](https://git.erst.dk/openebusiness/common/-/tree/master/released/oioubl) de git.erst.dk, à un commit figé : `OIOUBL_Schematron_2026-05-01_v1.17.2.ec0bcd89.zip`, avec ses feuilles XSLT compilées et ses exemples `Eksempelfiler`, que leurs conditions d'utilisation, non publiées, ne permettent pas de copier dans le dépôt), dont `internal/rules/dk/rules_gen.go` est généré par `internal/rules/dk/gen`, qui vérifie la même somme | 1.17.2 du 01.05.2026 | SHA-256 de l'archive | `FX_DK` |
| e-arve, facture électronique estonienne de l'ITL (Eesti Infotehnoloogia ja Telekommunikatsiooni Liit, wp.itl.ee) : schéma XML de la version 1.2.EN du 28.08.2018 (`e-invoice_ver1.2.EN.xsd`), dont `internal/schema/earve_tables_gen.go` est généré, et archive des exemples officiels de la version 1.2 (`EE_einvoice_1.2.zip` : tous les champs, champs obligatoires) ; l'ITL ne publie aucune licence, ni le schéma ni les exemples ne sont donc copiés dans le dépôt | 1.2.EN du 28.08.2018 | SHA-256 du schéma (aussi vérifiée par `internal/schema/gen`) et de l'archive | `FX_EARVE` |
| Schémas XML ebInterface 4.3, 5.0, 6.0 et 6.1 d'AUSTRIAPRO et leurs exemples officiels (dépôt [austriapro/ebinterface-standards](https://github.com/austriapro/ebinterface-standards), dossiers `schemas/ebInterface4p3` à `schemas/ebInterface6p1`), dont `internal/schema/ebinterface_tables_gen.go` est généré ; le dépôt ne publie aucune licence, les exemples ne sont donc pas copiés dans celui-ci | commit `f7e4e4e` | commit (clone partiel des 4 dossiers), et SHA-256 de chacun des 4 schémas par `internal/schema/gen` | `FX_EBINTERFACE` |
| Paquet e-Fatura de la GİB (`e-FaturaPaketi (29).zip`, publié sur [ebelge.gib.gov.tr](https://ebelge.gib.gov.tr/efaturamevzuat.html)) : le schematron UBL-TR (`UBL-TR_Main_Schematron.xml`, avec `UBL-TR_Common_Schematron.xml` et `UBL-TR_Codelist.xml`), dont `internal/rules/tr/rules_gen.go` est généré par `internal/rules/tr/gen`, qui vérifie la même somme, et les factures signées de son dossier `xml`, sur lesquelles `TestGIBSamples` (`internal/xmldsig`) vérifie la valeur de signature et les propriétés signées du cachet financier. La GİB n'indique aucune licence : rien n'est copié dans le dépôt | fichiers du 21.08.2026, historique arrêté au 01.07.2026 | SHA-256 de l'archive | `FX_EFATURA` |
| e-SLOG 2.0, facture électronique slovène de la GZS (Gospodarska zbornica Slovenije) : archive de la documentation anglaise d'août 2020 publiée par ePOS (`e-SLOG-2.0-08-2020-EN.zip`), qui contient le schéma `eSLOG20_INVOIC_v200.xsd`, dont `internal/schema/eslog_tables_gen.go` est généré, et les deux exemples officiels ; la GZS permet le libre usage de ses schémas pour le commerce électronique mais pas la modification de leur contenu, ni le schéma ni les exemples ne sont donc copiés dans le dépôt | 2.0 d'août 2020 | SHA-256 de l'archive et du schéma (vérifiées par `internal/schema/gen`) | `FX_ESLOG` |
| Schémas XML Facturae 3.2, 3.2.1 et 3.2.2 de [facturae.gob.es](https://www.facturae.gob.es/) (`Facturaev3_2.xml`, `Facturaev3_2_1.xml`, `Facturaev3_2_2.xml`), dont `internal/schema/facturae_tables_gen.go` est généré ; origine des données : Ministerio de Hacienda y Administraciones Públicas - Ministerio de Industria, Energía y Turismo | 3.2.2 | SHA-256 de chacun des 3 fichiers | `FX_FACTURAE_XSD` |
| Schematrons Factur-X des cinq profils et leurs listes de codes (`FACTUR-X_<profil>.sch`, `FACTUR-X_<profil>_codedb.xml`) du paquet FeRD ZUGFeRD 2.5.2 | 1.09.2 | SHA-256 de chacun des 10 fichiers | `FX_FACTURX_SCH` |
| Six exemples FatturaPA 1.2 de l'Agenzia delle Entrate ([fatturapa.gov.it](https://www.fatturapa.gov.it/it/norme-e-regole/documentazione-fattura-elettronica/formato-fatturapa/), `IT01234567890_FPA01.xml` à `FPA03` et `FPR01` à `FPR03`), que leurs conditions d'utilisation interdisent de copier dans le dépôt | 1.2 | SHA-256 de chacun des 6 fichiers | `FX_FATTURAPA` |
| Schémas XML FatturaPA de l'Agenzia delle Entrate ([fatturapa.gov.it](https://www.fatturapa.gov.it/it/norme-e-regole/documentazione-fattura-elettronica/formato-fatturapa/), `Schema_VFPA12_v1.2.4.xsd` dont `internal/schema/fatturapa_tables_gen.go` est généré, et `Schema_VFPA12_V1.2.3.xsd`, en vigueur jusqu'au 10/01/2027) et schéma xmldsig du W3C ([`xmldsig-core-schema.xsd`](https://www.w3.org/TR/2002/REC-xmldsig-core-20020212/xmldsig-core-schema.xsd)) qu'ils importent ; xmllint (libxml2-utils) y vérifie les mêmes documents que le paquet | 1.2.4 et 1.2.3 | SHA-256 de chacun des 3 fichiers | `FX_FATTURAPA_XSD` |
| Schémas XML Finvoice 3.0 et 2.01 de Finanssiala ([page Finvoice](https://www.finanssiala.fi/en/topics/finvoice-standard/), dont le matériel est « freely usable »), dont `internal/schema/finvoice_tables_gen.go` et `finvoice201_tables_gen.go` sont générés, exemples 2.01 de Finanssiala (`Mallilaskut.zip`) et exemples 3.0 du guide d'application des factures d'électricité d'Energiateollisuus (`energia-esimerkit.zip`) ; la licence de ces derniers n'est pas indiquée, les exemples ne sont donc pas copiés dans le dépôt | schémas modifiés le 17.12.2020 (3.0) et le 1.4.2013 (2.01), exemples de 2016 (2.01) et du 21.9.2020 (3.0) | SHA-256 de chacun des 4 fichiers, et des 2 schémas par `internal/schema/gen` | `FX_FINVOICE` |
| [fnfempe/France_RFE](https://github.com/fnfempe/France_RFE) | `v1.4.0.04`, commit `97ba0f3` | commit | `FX_FNFE` |
| Exemples CIUS-HR de la Porezna uprava (page [eRačun](https://porezna.gov.hr/fiskalizacija/bezgotovinski-racuni/eracun), document 158 : `Primjeri eRacuna.zip`, 18 factures et 2 notes de crédit UBL), que leurs conditions d'utilisation, non publiées, ne permettent pas de copier dans le dépôt | CIUS-HR et EXT-HR 2025 | SHA-256 de l'archive | `FX_HR` |
| Schematron CIUS-HR et EXT-HR 2025 de la Porezna uprava (même page, document 197 : `HRUBLSchematron_13032026-2.zip`), dont `internal/rules/hr/rules_gen.go` est généré par `internal/rules/hr/gen`, qui vérifie la même somme | 13.03.2026 | SHA-256 de l'archive | `FX_HR_SCH` |
| Schémas UBL 2.1 de la Porezna uprava avec l'extension croate `HRExtensionAggregateComponents-1` (même page, document 198 : `UBL2.1 eRačun.zip`), dont `internal/schema/gen` compile le schéma de l'extension, avec les schémas UBL de `FX_UBL_ZIP`, dans `internal/schema/ubl_tables_gen.go`, et vérifie la même somme | 15.04.2026 | SHA-256 de l'archive | `FX_HR_XSD` |
| ISDOC 6.0.2, norme nationale tchèque de facture électronique : archive des schémas du 23.03.2022 publiée sur [isdoc.cz](https://isdoc.cz/) (`isdoc-schema-6.0.2-20220323.zip`), dont `internal/schema/gen` compile `xsd/isdoc-invoice-dsig-6.0.2.xsd` et `xsd/isdoc-invoice-6.0.2.xsd` dans `internal/schema/isdoc_tables_gen.go`. Leur notice permet de les utiliser, copier, modifier et distribuer avec la notice de copyright du MVČR, d'ICT UNIE et du SPIS ; le dépôt ne copie pas le schéma, comme aucun artefact officiel, et les exemples de `isdoc/testdata` viennent des dépôts [isdoc/isdoc.pdf](https://github.com/isdoc/isdoc.pdf) et [isdoc/isdoc2ubl](https://github.com/isdoc/isdoc2ubl), sous licence Apache 2.0 | 6.0.2 du 23.03.2022 | SHA-256 de l'archive et des 2 schémas (vérifiées par `internal/schema/gen`) | `FX_ISDOC` |
| [itplr-kosit/xrechnung-testsuite](https://github.com/itplr-kosit/xrechnung-testsuite) | `v2026-08-31` (XRechnung 3.0.2), commit `44c3905` | commit | `FX_KOSIT` |
| [Configuration du validateur KoSIT](https://github.com/itplr-kosit/validator-configuration-xrechnung/releases/tag/v2026-08-31) XRechnung 3.0.2 | release 2026-08-31 | SHA-256 | `FX_KOSIT_CONF` |
| Exemples de factures FA(3) du ministère des Finances (archive `przyklady-fa3.zip` publiée sur [gov.pl](https://www.gov.pl/web/kas/krajowy-system-e-faktur) : 26 factures, dont des corrections, des factures d'acompte et de règlement), dont les conditions d'utilisation ne sont pas indiquées : non copiés dans le dépôt, dont `ksef/testdata` tient l'exemple du générateur PDF du ministère (MIT) et des factures fictives | FA(3) | SHA-256 de l'archive | `FX_KSEF` (le dossier) |
| Schémas XML de la facture structurée FA(3) et de la facture VAT RR FA_RR(1) du KSeF du ministère des Finances polonais : `schemat_FA(3)_v1-0E.xsd`, `schemat_FA_RR(1)_v1-1E.xsd` et les trois schémas qu'ils importent (`StrukturyDanych_v10-0E.xsd`, `ElementarneTypyDanych_v10-0E.xsd`, `KodyKrajow_v10-0E.xsd`) du dépôt [CIRFMF/ksef-docs](https://github.com/CIRFMF/ksef-docs), sous licence MIT, dont `internal/schema/ksef_tables_gen.go` est généré par `internal/schema/gen`, qui vérifie les mêmes sommes ; xmllint (libxml2-utils) y vérifie les mêmes documents que le paquet | FA(3) 1-0E et FA_RR(1) 1-1E, commit `dc1b4a2` | SHA-256 de chacun des 5 schémas | `FX_KSEF_XSD` |
| [peppolautoriteit-nl/validation](https://github.com/peppolautoriteit-nl/validation) (artefacts de l'autorité Peppol néerlandaise, licence MIT) | release 2026-05-21 (SI-UBL 2.0.3.13, NLCIUS-CII 1.0.3.13, extension G-rekening 1.0.2.13), commit `4e93ae8` | commit | `FX_NL` |
| Fichiers de test SimplerInvoicing de [phax/phive-rules](https://github.com/phax/phive-rules) (`phive-rules-simplerinvoicing/src/test/resources/external/test-files/simplerinvoicing`, Apache-2.0) | commit `bab0629` | commit (clone partiel de ce seul dossier) | `FX_NL_TESTS` |
| Exemples de données de facture de la NAV (dossier `sample/Data sample` du dépôt [nav-gov-hu/Online-Invoice](https://github.com/nav-gov-hu/Online-Invoice), licence MIT : 30 documents, factures, modifications et un document qui modifie plusieurs factures), dont 7 sont copiés dans `onlineszamla/testdata` | commit `cc7a775` | commit (clone partiel du dossier) | `FX_ONLINESZAMLA` |
| Schémas XML des données de facture d'Online Számla 3.0 de la NAV (Hongrie) : `invoiceData.xsd` et `invoiceBase.xsd` du dépôt [nav-gov-hu/Online-Invoice](https://github.com/nav-gov-hu/Online-Invoice), `common.xsd` du dépôt [nav-gov-hu/Common](https://github.com/nav-gov-hu/Common) (tag `Common-1.0.RC3`), sous licence MIT, dont `internal/schema/onlineszamla_tables_gen.go` est généré par `internal/schema/gen`, qui vérifie les mêmes sommes | commits `cc7a775` et `1f37f99` | SHA-256 de chacun des 3 schémas | `FX_ONLINESZAMLA_XSD` |
| [OpenPEPPOL/peppol-bis-invoice-3](https://github.com/OpenPEPPOL/peppol-bis-invoice-3) | 3.1.0, commit `7f776f3` (branche `2026-Q4-QA2`, la release n'a pas encore de tag) | commit | `FX_PEPPOL` |
| Schematron Peppol BIS Self-Billing du 23/11/2026 (`PEPPOL-EN16931-UBL-SB.sch`), dont `internal/rules/peppol` compare les assertions aux siennes, et ses 9 exemples officiels (`BIS-SelfBilling-Examples.zip`), copies de [docs.peppol.eu](https://docs.peppol.eu/poacc/self-billing/3.0/) gardées par [phax/phive-rules](https://github.com/phax/phive-rules) (`phive-rules-peppol/docs/BIS-Self-Billing`, Apache-2.0), car docs.peppol.eu les publie sous des noms non versionnés ; ce sont, octet pour octet, ceux de la branche `selfbilling-2026-Q4-QA2` d'OpenPEPPOL (commit `e93df91`) | 3.1.0 (fichiers 2026-11), commit `c1d9510` | SHA-256 de chacun des 2 fichiers | `FX_PEPPOL_SB` (le dossier) |
| Exemples CIUS-PT d'eSPap (page [Normas](https://www.espap.gov.pt/spfin/normas/Paginas/normas.aspx), document 254 : 13 factures, une note de débit et une note de crédit), que leurs conditions d'utilisation, non publiées, ne permettent pas de copier dans le dépôt | 2.1.1 | SHA-256 de l'archive | `FX_PT` |
| Schematron CIUS-PT d'eSPap (même page, document 267), dont `internal/rules/pt/rules_gen.go` est généré par `internal/rules/pt/gen`, qui vérifie la même somme | 2.1.1 | SHA-256 de l'archive | `FX_PT_SCH` |
| Exemples CIUS-RO de l'ANAF : 11 factures UBL (`eFactura_UBL2.1_exempleXML.zip`), une facture et une note de crédit UBL (`exemple_Invoice_CreditNote.zip`), 10 factures CII (`eFactura_CII_exempleXML.zip`), non copiés dans le dépôt | CIUS-RO 1.0.0 | SHA-256 de chacune des 3 archives | `FX_RO` (le dossier) |
| Schematron CIUS-RO de l'ANAF (`ro16931-ubl-1.0.9.zip`, EUPL-1.2), dont `internal/rules/ro/rules_gen.go` est généré par `internal/rules/ro/gen`, qui vérifie la même somme | 1.0.9 | SHA-256 de l'archive | `FX_RO_SCH` |
| TicketBAI : schémas 1.2.2 et exemples de la Diputación Foral de Gipuzkoa (gipuzkoa.eus, archive « Esquemas Alta y Anulacion - 1_2_2 » : une facture, la suivante et une annulation), exemples signés de la Diputación Foral de Álava (web.araba.eus, archive « Ejemplos xmls - politicaNueva » : une facture, une facture rectificative et une annulation, signées sous la politique de janvier 2022) et ses schémas 1.2.2, que leurs conditions d'utilisation, non publiées, ne permettent pas de copier dans le dépôt ; Bizkaia publie les mêmes schémas sur batuz.eus, qui refuse les téléchargements automatisés | 1.2.2 | SHA-256 de chacune des trois archives | `FX_TBAI` |
| TEAPPSXML 3.0 de Tieto : schéma XML des factures (`teappsxmlv30_schema_invoices.xsd`, page TEAPPSXML de tieto.com), dont `internal/schema/teappsxml_tables_gen.go` est généré ; il porte « Copyright Tieto Finland Oy, Value Networks » sans licence indiquée, ni lui ni les exemples du guide d'implémentation ne sont donc copiés dans le dépôt, et les factures de test de `teappsxml/testdata` sont fictives | du 26.3.2018, modifié le 30.9.2019 | SHA-256 (aussi vérifiée par `internal/schema/gen`) | `FX_TEAPPSXML` |
| Paquet UBL-TR 1.2.1 de l'administration fiscale turque (Gelir İdaresi Başkanlığı, GİB), pour les factures e-Fatura et e-Arşiv (`UBL-TR1.2.1_Paketi.zip`, publié sur [ebelge.gib.gov.tr](https://ebelge.gib.gov.tr/efaturamevzuat.html)) : schémas, exemples et feuilles de style. `internal/schema/ubltr_tables_gen.go` est généré du schéma de la facture, et les tests des paquets `ubltr` et `internal/schema` lisent ses 28 exemples de factures. La GİB n'indique aucune licence : rien n'est copié dans le dépôt, dont `ubltr/testdata` tient des factures fictives | 1.2.1 | SHA-256 de l'archive (vérifiée par `internal/schema/gen`) | `FX_UBLTR` |
| Paquet OASIS [UBL-2.1.zip](https://docs.oasis-open.org/ubl/os-UBL-2.1/UBL-2.1.zip) | 2.1 | SHA-256 | `FX_UBL_ZIP` |
| [veraPDF/veraPDF-corpus](https://github.com/veraPDF/veraPDF-corpus) (CC BY 4.0) | branche `staging`, commit `bb75f4f` | commit (clone partiel de `PDF_A-2b` et `PDF_A-3b`) | `FX_VERAPDF` |
| XSD Factur-X : BASIC, EN 16931 et EXTENDED du paquet FeRD ZUGFeRD 2.5.2, MINIMUM et BASIC WL du paquet FNFE-MPE 1.09 | 1.09.2 | SHA-256 de chacun des 20 fichiers | `FX_XSD`, `FX_XSD_DIR` |

Le site du ministère des Finances roumain (mfinante.gov.ro) refuse les téléchargements automatisés : le schematron et les exemples CIUS-RO viennent de la copie des archives de l'ANAF que tient [phax/phive-rules](https://github.com/phax/phive-rules) (`phive-rules-cius-ro/docs`), à un commit figé (`07840eb`), chaque archive vérifiée par son SHA-256.

FeRD et FNFE-MPE ne distribuent leurs paquets qu'au travers d'un formulaire : les 20 XSD et les 6 fichiers de schematron viennent de deux copies publiques de ces paquets sous Apache-2.0 ([LandrixSoftware/validator-configuration-zugferd](https://github.com/LandrixSoftware/validator-configuration-zugferd), [backoffice-plus/e-invoice-validator](https://github.com/backoffice-plus/e-invoice-validator)), à des commits figés.
Chaque XSD est vérifié par le SHA-256 du fichier officiel, celui-là même dont `internal/schema/tables_gen.go` a été généré.
Les schematrons et leurs listes de codes sont ceux que Mustang 2.26.0 embarque (`schematron/ZF_250`) et que contient le paquet officiel, aux fins de ligne près (CRLF dans le paquet et dans Mustang, LF dans la copie git) : leur SHA-256, sur le texte en LF, est vérifié par `fetch.sh` et par le générateur `internal/rules/facturx/gen`, dont `codedb_gen.go` est la sortie.

Les validateurs de référence, téléchargés par `parity.sh` depuis leurs publications GitHub, et Saxon et SchXslt depuis Maven Central, sont vérifiés de la même façon ; KoSIT s'exécute avec la configuration XRechnung 3.0.2 du 2026-08-31 récupérée par `fetch.sh`, Saxon avec les XSLT du dépôt de la NPa (`FX_NL`), avec les XSLT EXTENDED-CTC-FR et BR-FR-CDV du paquet France_RFE (`FX_FNFE`) et avec celles que SchXslt compile des schematrons CIUS-PT (`FX_PT_SCH`), CIUS-RO (`FX_RO_SCH`) et CIUS-HR (`FX_HR_SCH`) :

| Validateur | Fichier | SHA-256 |
|---|---|---|
| KoSIT validator 1.6.3 | `validator-1.6.3-standalone.jar` | `799e64be…` |
| Mustang 2.26.0 | `Mustang-CLI-2.26.0.jar` | `42d7868c…` |
| Saxon-HE 12.10 | `Saxon-HE-12.10.jar` | `b571af28…` |
| XML Resolver 5.3.3, que Saxon 12 demande | `xmlresolver-5.3.3.jar`, `xmlresolver-5.3.3-data.jar` | `1fe4d5b9…`, `b0c487ad…` |
| SchXslt 1.10.1, qui compile les schematrons CIUS-PT, CIUS-RO et CIUS-HR en XSLT | `schxslt-1.10.1.jar` | `4f4f21ed…` |

## Tests sur les artefacts

Le job *Tests sur les artefacts officiels* lance `go test ./...` avec toutes les variables `FX_*` définies (voir la page [Testing](https://github.com/ritoon/zerechnung/wiki/Testing) du wiki) et échoue si un test est ignoré : chaque test optionnel tourne donc à chaque pull request.

### Règles levées par la suite

Le job compile aussi la suite avec l'étiquette `ruletrace` : chaque binaire de test écrit alors dans `rules.txt` les règles des findings qu'il rapporte (`ZERECHNUNG_RULE_TRACE`, voir [`internal/rules/trace_ruletrace.go`](../internal/rules/trace_ruletrace.go)), et `TestRuleCoverage` ([`rulecoverage_test.go`](../rulecoverage_test.go)) vérifie ensuite que chaque règle des catalogues (`validate.Catalog` de tous les jeux de règles, `ContainerCatalog` et `SignatureCatalog`), plus `XML`, `CII` et les règles de `fatturapa.VerifySignature`, est levée par au moins un test.
C'est la version dynamique des tests `TestCatalogComplete`, qui lisent les sources : une règle écrite qu'aucun test ne fait échouer peut être inatteignable, ou fausse sans qu'aucun test ne le voie.

La suite lève 4 386 des 4 591 règles.
Les 205 autres sont listées, par famille, dans [`testdata/rule-coverage.txt`](../testdata/rule-coverage.txt).
Le test échoue sur une règle qu'aucun test ne lève et que la liste ne cite pas, comme sur une règle de la liste qu'un test lève : la liste ne peut que raccourcir.
Les règles du schéma XSD, du conteneur PDF et de ses signatures (SIG-01 à SIG-14), de syntaxe CII et UBL du CEN (CII-SR, CII-DT, UBL-CR, UBL-SR et UBL-DT, voir les tests `TestSyntaxTables` de [`internal/rules/en16931`](../internal/rules/en16931/syntax_test.go) et de [`internal/rules/ubl`](../internal/rules/ubl/syntax_test.go)) et de tous les jeux nationaux (BR-FR, BR-DE, Chorus Pro, Peppol, BR-NL, BR-IT, SK, HR-BR) sont toutes levées.
Les manques sont dans :

| Jeu de règles | Non levées | Familles |
|---|---|---|
| EN 16931 | 4 sur 1 689 | BR-CO-05 à 08, que le schematron UBL EXTENDED-CTC-FR réduit à `true()` |
| Factur-X | 6 sur 589 | listes de codes des schematrons Factur-X 1.09.2 d'EN 16931 et d'EXTENDED (FX-SCH-A) qui ne peuvent pas échouer : leur contexte est le type d'un document additionnel que leur prédicat fixe à 130, 50 ou 916, un code de leur liste. `TestLightCodeLists` ([`codedb_test.go`](../internal/rules/facturx/codedb_test.go)) lève toutes celles de MINIMUM et BASIC WL, `TestEachCodeList` ([`codelists_test.go`](../internal/rules/facturx/codelists_test.go)) toutes les autres de BASIC, EN 16931 et EXTENDED |
| CIUS-PT | 29 sur 369 | formats DT-CIUS-PT (26), BR-AA, UBL-SR-38 |
| CIUS-RO | 7 sur 123 | assertions du schematron 1.0.9 qui ne peuvent pas échouer : BR-DEC-RO-13, BR-DEC-RO-15, BR-DEC-RO-23, BR-RO-A051, BR-RO-A052, BR-RO-A500, BR-RO-L1019 |
| Statuts CDAR (BR-FR-CDV) | 6 sur 43 | assertions du schematron qui ne peuvent pas échouer : cinq testent l'élément de contexte lui-même (BR-FR-CDV-01_MDG-3, BR-FR-CDV-04_MDG-4, BR-FR-CDV-05_MDG-9, BR-FR-CDV-06_MDT-21, BR-FR-CDV-10_MDT-87), BR-FR-CDV-07_MDT-38_no contient `count(…) ge 0` |
| OIOUBL | 149 sur 603 | assertions du schematron OIOUBL 1.17.2 qu'aucune variante de `internal/rules/dk` ne lève : surtout des éléments facultatifs absents des six documents de test (lignes d'avoir détaillées, représentant fiscal, taux de change) et des combinaisons de valeurs |
| FatturaPA (signature) | 1 | IT-SIG-06, que seul le job d'interopérabilité des signatures lève |

```bash
eval "$(conformance/fetch.sh)"
ZERECHNUNG_RULE_TRACE=$PWD/rules.txt go test -tags ruletrace ./...
go test -run '^TestRuleCoverage$' . -rule-coverage rules.txt
```

### Catalogues écrits à la main

La plupart des catalogues de règles sont générés par `go generate` à partir de l'artefact officiel, et leur générateur vérifie celui-ci.
Les règles BR-DE, BR-FR et BR-FXEXT, et celles des profils Factur-X MINIMUM et BASIC WL, sont réécrites à la main : un test compare leur catalogue aux assertions de l'artefact.
Ce test vérifie les identifiants et le niveau de chaque assertion, ainsi que leur ordre pour BR-DE et BR-FR, dont les catalogues suivent l'ordre du schematron.
Une nouvelle version qui ajoute, retire, renomme ou réordonne une assertion, ou qui change son niveau, fait échouer le test jusqu'à ce que le paquet suive.
Le jeu néerlandais a le même test, `TestSchematron` dans [`internal/rules/nl`](../internal/rules/nl/artefacts_test.go).

| Jeu de règles | Test | Artefact |
|---|---|---|
| BR-DE, XRechnung 3.0.2, CII et UBL | `TestSchematron` dans [`internal/rules/de`](../internal/rules/de/schematron_test.go) | XSLT de validation XRechnung de la configuration KoSIT (`FX_KOSIT_CONF`) |
| BR-FR, CII et UBL | `TestSchematron` dans [`internal/rules/fr`](../internal/rules/fr/schematron_test.go) | chaque copie de `BR-FR-Flux2-Schematron-CII.sch` et `BR-FR-Flux2-Schematron-UBL.sch` dans France_RFE (`FX_FNFE`) |
| BR-FXEXT, Factur-X EXTENDED | `TestExtendedSchematron` dans [`internal/rules/facturx`](../internal/rules/facturx/schematron_test.go) | `FACTUR-X_EXTENDED.sch` 1.09.2 (`FX_FACTURX_SCH`) |
| Factur-X MINIMUM et BASIC WL | `TestLightSchematrons` dans [`internal/rules/facturx`](../internal/rules/facturx/schematron_test.go) | `FACTUR-X_MINIMUM.sch` et `FACTUR-X_BASIC-WL.sch` 1.09.2 (`FX_FACTURX_SCH`) |

Les schematrons MINIMUM et BASIC WL n'ont pas de niveau : toutes leurs assertions sont des erreurs.
Leurs listes de codes sont générées dans `codedb_gen.go`, comme celles des trois autres profils.
`TestLightSchematrons` admet deux écarts, chacun justifié dans la table `lightUnimplemented` de [`schematron_test.go`](../internal/rules/facturx/schematron_test.go).
D'abord, les assertions que le paquet n'implémente pas : celles que le XSD du profil impose déjà, celles qui ne peuvent pas échouer, et celles sur BT-24, que vérifient FX-PROFILE et FX-SCH-A-000026.
Ensuite, les règles du paquet absentes des schematrons : FX-DATE, FX-MIN-CO-15 et FX-NOT-USED.

## veraPDF sur les PDF convertis

Le job *veraPDF sur les PDF convertis* exécute [`verapdf.sh`](verapdf.sh), qui vérifie avec veraPDF 1.30.3 les fichiers qu'écrit `ConvertPDFA`. veraPDF tourne depuis l'image Docker du consortium veraPDF, figée par son empreinte (`verapdf/cli:v1.30.3@sha256:d74b7026…`) : le package reste en pur Go.
Le script :

1. récupère le corpus veraPDF au commit de `fetch.sh` (`FX_VERAPDF`) ;
2. lance `TestConvertCorpus`, `TestConvertPDFA`, `TestEmbedConvertPDFA` et `TestSignPDFA` avec `FX_PDFA_OUT` : les 998 fichiers PDF/A-2b et PDF/A-3b du corpus, valides et invalides, sont convertis (ou refusés), comme les PDF non conformes que génèrent les tests de [`convert_test.go`](../convert_test.go) (actions et JavaScript, LZW, états graphiques, annotations sans le drapeau Print, ressources héritées, fichiers incorporés incomplets, métadonnées refusées par PDF/A…) et la facture hybride de `testdata` ; `TestSignPDFA` signe une facture hybride PDF/A-3 en PAdES B-B, B-T, B-LTA (DSS et horodatage de document) et par une certification suivie d'une signature d'approbation, pour les règles de signature de PDF/A (6.4.3 et 6.3.3) ; les fichiers sont écrits dans `conformance/.artifacts/pdfa/out` ;
3. exécute veraPDF sur ce dossier, qui détecte la conformité déclarée (PDF/A-3B) ;
4. relance les mêmes tests avec `FX_PDFA_REPORT` : chaque fichier converti doit passer veraPDF, sauf les échecs connus que liste `convertKnownFailures` dans [`convert_corpus_test.go`](../convert_corpus_test.go).
   Un échec non listé, un fichier listé qui passe ou n'est plus converti, un fichier absent du rapport font échouer le job.

### Résultats de la conversion

| Fichiers | Convertis | Refusés | Convertis qui passent veraPDF | Échecs connus |
|---|---|---|---|---|
| Corpus veraPDF, PDF/A-2b et PDF/A-3b (998) | 836 | 162 | 835 | 1 |
| PDF non conformes générés par les tests (10) | 10 | — | 10 | 0 |
| Factures hybrides signées en PAdES par `TestSignPDFA` (4) | — | — | 4 | 0 |

Des 162 refus, un seul porte sur un fichier valide du corpus : un document signé, que la réécriture invaliderait (`convertRefusedValid`).
Les autres sont des fichiers invalides que la conversion ne sait pas réparer sans moteur PDF : police non incorporée, glyphe absent du programme de police ou de largeur différente, glyphe `.notdef`, nom de glyphe hors de l'Adobe Glyph List, valeur de CID hors limites, données JPEG 2000 refusées par PDF/A, DeviceCMYK sans profil CMYK, annotation masquée ou sans apparence, opérateur inconnu, profil ICC de l'intention de sortie inutilisable, chiffrement…

Le seul échec connu porte sur ce que la conversion ne lit pas : un type de valeur d'un schéma d'extension XMP sans `pdfaType:field`.

## Parité avec KoSIT et Mustang

Le job *Parité avec KoSIT, Mustang, la NPa, eSPap et l'ANAF*, qui compare aussi avec la Porezna uprava (voir plus bas), exécute les deux validateurs de référence et le package sur le même jeu de 282 factures :

- corpus ZUGFeRD : `XML-Rechnung/CII`, `XML-Rechnung/UBL`, `XML-Rechnung/FX`, `ZUGFeRDv2/correct` et `ZUGFeRDv2/fail` (factures invalides à dessein) ;
- suite de tests KoSIT : `src/test` (cas métier et cas techniques, toutes valides).

Sont laissés de côté ZUGFeRD 1.0 (Mustang lui applique un schematron dont les assertions n'ont pas d'identifiant : seules les erreurs de schéma seraient comparables), les factures Peppol de 25 et 61 Mo, fatturaPA et les dossiers non triés du corpus.

KoSIT reçoit les factures XML et ne vérifie que celles qu'un scénario de sa configuration reconnaît (XRechnung, et EN 16931 en CII et en UBL) ; Mustang reçoit toutes les factures, XML et PDF.
Les deux s'exécutent chacun dans une seule JVM ; Mustang par [`parity/MustangBatch.java`](parity/MustangBatch.java), qui appelle `ZUGFeRDValidator` sans notices, comme l'option `--no-notices` de sa ligne de commande.

Pour chaque facture et chaque référence, l'outil compare les règles levées **en erreur** de part et d'autre, celles qui décident du verdict :

- les règles des schematrons officiels, sous leur identifiant : EN 16931 (BR, BR-CO, BR-CL, BR-DEC, règles par catégorie de TVA, CII-SR, CII-DT, UBL-CR, UBL-SR, UBL-DT), Factur-X (FX-SCH, BR-FXEXT), XRechnung (BR-DE, BR-DEX, BR-TMP) et Peppol (dont les règles que reprennent les schematrons XRechnung) ;
- les assertions du schematron Factur-X 1.09.2 d'EN 16931 qui vérifient une liste de codes (codedb), que Mustang applique à un XML EN 16931 seul, rapprochées de la règle BR-CL du CEN sur le même élément, que le package lui applique comme KoSIT, et celles sur BT-24, rapprochées de FX-PROFILE (table `equivalents` de [`parity/compare.go`](parity/compare.go)) ;
- les erreurs de schéma XSD, dont les messages diffèrent d'un validateur à l'autre, qui comptent pour une seule règle, `SCHEMA`.

Les niveaux sont ceux que donne chaque validateur ; pour KoSIT, ceux que fixe le scénario (`customLevel`, CII-SR-465 en erreur et BR-CL-21 en avertissement pour XRechnung par exemple), comme dans son évaluation du document.
Une règle en erreur d'un côté et en avertissement de l'autre est un écart.

Restent hors de la comparaison : le conteneur PDF (Mustang vérifie PDF/A avec veraPDF, le package a ses propres contrôles PDF-xx), les contrôles propres à chacun (calculs de Mustang, FR-PROFILE du package) et les règles BR-FR, que Mustang 2.26.0 applique en version 1.3.0 aux factures entre deux parties françaises, quand le package applique la version 1.4.0.04 sur option.

Le job écrit le tableau de résultats dans le résumé du run et dépose les rapports bruts (KoSIT, Mustang, JSON) en artefact.
Un écart absent de [`parity/known.txt`](parity/known.txt) le fait échouer.

Sur `main`, le job `parity-badge` résume `report.json` en un badge shields.io (`go run . badge -report report.json -o badge-parity.json` dans `parity/`) : nombre de validateurs de référence et de factures comparées, vert si tous les écarts sont justifiés, rouge avec le nombre de comparaisons en écart inattendu sinon.
Il pousse ce seul fichier, en force, sur la branche orpheline `badges`, que lit le badge du README.

### Résultats

| Référence | Factures comparées | Mêmes erreurs | Écarts justifiés |
|---|---|---|---|
| KoSIT validator 1.6.3, configuration XRechnung 3.0.2 du 2026-08-31 | 128 | 128 | 0 |
| Mustang 2.26.0 | 282 | 239 | 43 |

Avec KoSIT, toutes les factures comparées ont les mêmes erreurs.

Les écarts avec Mustang viennent de différences entre les références elles-mêmes : Mustang n'applique pas Peppol BIS 3.0 aux factures UBL Peppol du corpus, ni la configuration KoSIT aux factures XRechnung (niveaux des règles, et XSD CII D16B complet là où Mustang garde le XSD Factur-X EN 16931), et embarque le schematron XRechnung 2.4.0, quand KoSIT et le package appliquent la version 2.6.0.
Enfin, le package range dans le profil XRECHNUNG les factures qui déclarent XRechnung 1.2 ou 2.1, et leur applique les règles de XRechnung 3.0.2, règles Peppol des schematrons XRechnung comprises, que Mustang n'y lève pas ; KoSIT refuse ces factures sans les évaluer.

Le package applique les schematrons Factur-X 1.09.2 comme Mustang à MINIMUM, à BASIC WL, à BASIC, à EXTENDED et à EN 16931 dans un PDF Factur-X : mêmes erreurs sur toutes ces factures du corpus, les assertions sur BT-24 étant rapprochées de FX-PROFILE et de FX-SCH-A-000026.
À un XML EN 16931 seul, il applique les règles CEN 1.3.17 et le XSD CII D16B comme KoSIT, là où Mustang garde le schematron et le XSD Factur-X (voir [Factur-X or CEN rules](https://github.com/ritoon/zerechnung/wiki/Validating-invoices#factur-x-or-cen-rules) sur le wiki) ; sur le corpus, la table `equivalents` rapproche les deux constats (FX-SCH-A-000571 et BR-CL-25 sur les deux exemples au schéma 9958), sans écart.

### Cas négatifs

Le tableau *Cas négatifs officiels* du rapport donne, pour chaque facture invalide à dessein du corpus, les erreurs levées par le package et par chaque référence.
La suite de tests KoSIT ne contient que des factures valides.

Le test `TestOfficialNegativeCases` ([`negative_test.go`](../negative_test.go)), exécuté par le job *Tests sur les artefacts officiels*, fige ces verdicts : chacune des 24 factures de `ZUGFeRDv2/fail` et des 2 exemples `not_validating` doit lever les règles que lèvent les références (sous le même identifiant ou, pour le même défaut, sous celui du package).
Le défaut PDF/A que Mustang relève avec veraPDF sur `ZUGFeRD_2_fully_compliant_complete.pdf`, un CIDSet de police incomplet, est relevé par PDF-72.
Sept factures n'ont pas d'erreur, pour une raison donnée dans le test : les cinq exemples FNFE-MPE que le corpus a déplacés sans dire ce qui est faux, où Mustang ne trouve pas d'erreur non plus, un prix net incohérent qu'aucune règle EN 16931 ne contrôle, et un exemple où aucune référence ne trouve d'erreur.

### Variants des tests de mutation EN 16931 et XRechnung

Le corpus et la suite KoSIT contiennent surtout des factures valides : sur ces 128 factures, KoSIT ne lève que 17 de ses 1 936 assertions.
Pour comparer aussi les chemins d'erreur, le job fait passer à KoSIT les documents des tests de mutation de trois paquets de règles, que leur test `TestVariants` écrit avec `-variants DIR` (paquet [`internal/variants`](../internal/variants)) :

```bash
go test ./internal/rules/de -run '^TestVariants$' -variants DIR
```

| Paquet | Variants | Documents |
|---|---|---|
| `internal/rules/de` | 293 | les cas de mutation des factures XRechnung CII et UBL du dépôt, factures de départ comprises ; ceux dont le BT-24 n'est retenu par aucun scénario de la configuration KoSIT (BR-DE-21, extension sur un avoir) sont laissés de côté |
| `internal/rules/en16931` | 116 | les cas des règles CEN en CII sans profil Factur-X, au BT-24 CEN ou XRechnung |
| `internal/rules/ubl` | 66 | les cas du contrôle des factures UBL, sauf ceux de l'extension G-rekening |

Chaque variant casse une ou plusieurs règles d'une facture valide (360 variants), ou vérifie qu'un cas limite n'en casse aucune (115) ; le fichier `expected.tsv` que le test écrit à côté donne les règles attendues.
KoSIT seul les reçoit.
L'outil compare les règles à tous les niveaux, erreurs, avertissements et informations, car beaucoup des règles cassées sont des avertissements.
Il vérifie aussi que KoSIT lève chaque règle attendue : sinon l'écart `?RÈGLE` signale un variant qui ne teste plus sa règle chez la référence, et fait échouer le job comme les autres.

Deux comportements de KoSIT demandent un traitement à part :

- il n'exécute pas les schematrons sur un document que le XSD rejette : seules les règles qu'il lève, le schéma, sont alors comparées ;
- quand un schematron s'arrête sur une erreur dynamique XPath (plusieurs valeurs là où le test en attend une), son rapport XML montre une étape valide, sans message ; seul le tableau final de `kosit.log` indique `UNDEFINED`.
  L'outil lit ce tableau, et ne compare pour ces documents que les règles que KoSIT lève.

Le rapport donne enfin, pour chaque XSLT de la configuration KoSIT, la part des assertions levées au moins une fois, à n'importe quel niveau, sur le corpus ou sur les variants, par famille de règles, et la liste de celles qui ne le sont jamais.

### Résultats des variants

| Référence | Variants comparés | Mêmes règles | Écarts justifiés | Même verdict |
|---|---|---|---|---|
| KoSIT validator 1.6.3, configuration XRechnung 3.0.2 du 2026-08-31 | 475 | 460 | 15 | 474 |

| XSLT de la configuration KoSIT | Assertions | Levées sur le corpus et la suite KoSIT | Levées sur les variants | Levées au total |
|---|---|---|---|---|
| `EN16931-CII-validation.xsl` (CEN 1.3.16) | 806 | 10 | 172 | 176 (21,8 %) |
| `EN16931-UBL-validation.xsl` (CEN 1.3.16) | 979 | 4 | 71 | 71 (7,3 %) |
| `XRechnung-CII-validation.xsl` | 74 | 2 | 70 | 70 (94,6 %) |
| `XRechnung-UBL-validation.xsl` | 77 | 1 | 73 | 73 (94,8 %) |
| Total | 1 936 | 17 | 386 | 390 (20,1 %) |

Les variants portent les assertions XRechnung exercées de 3 à 143 sur 151, dont les 43 assertions Peppol (22 en CII, 21 en UBL), et celles du CEN de 14 à 247 sur 1 785.
Restent jamais levées en CII BR-DE-21 (un BT-24 qu'aucun scénario ne retient n'est pas évalué), BR-DE-23-a, BR-DEX-05 et BR-TMP-CVD-01, en UBL BR-DE-21, BR-DE-1, BR-DE-2 et BR-TMP-6.
Ces chiffres mesurent ce que la référence a confirmé, pas la couverture des tests du package : les familles CII-SR et UBL-CR (482 et 678 assertions) interdisent chacune un élément du schéma, et presque aucune n'est levée ; en CII, les variants lèvent 83 des 98 assertions de catégorie de TVA, 19 des 23 listes de codes BR-CL et 17 des 21 règles de décimales BR-DEC ; les règles BR, et en UBL les règles BR-CO et de catégorie de TVA, restent en majorité à exercer par de nouveaux variants.

Les écarts justifiés de [`parity/known.txt`](parity/known.txt) viennent de la version CEN 1.3.16 de la configuration KoSIT, quand le package applique la 1.3.17 : règles IGIC et IPSI renommées en CII de BR-AF en BR-IP et de BR-AG en BR-IG, CII-SR-476 comptée par document, contexte de CII-SR-036 corrigé, CII-DT-105 ajoutée, préfixe de BR-CO-09 entouré d'espaces (15 variants).
Le package valide comme KoSIT un XML EN 16931 seul contre le XSD CII D16B complet, et ne garde le XSD Factur-X EN 16931, plus strict, que pour le XML d'un PDF Factur-X : les variants EN 16931 ont les mêmes erreurs de schéma de part et d'autre.
Leurs tests insèrent les éléments dans l'ordre du XSD CII D16B, pour que KoSIT exécute le schematron et lève la règle visée : le XSD ne rejette que le variant de CII-SR-010, dont le second identifiant de spécification (BT-24) est interdit par le schéma lui-même.

Un variant n'a pas le même verdict : celui de CII-SR-477, que KoSIT n'a pas pu évaluer.

Le package applique aux factures XRechnung les assertions Peppol que les schematrons XRechnung exécutent avant les leurs (`internal/rules/de`, voir sa documentation) : leurs contextes, leurs tests et leurs niveaux diffèrent par endroits de Peppol BIS 3.0 (élément vide de livraison en CII ou de référence de commande en UBL admis, R120 en avertissement, tolérance de 0,5 pour le forint).
Leurs variants couvrent chaque assertion et ses cas limites (règle qui s'applique en premier dans un motif, tolérance, quantité de base du prix brut) ; KoSIT lève les mêmes règles sur chacun, sauf sur ceux que son XSD rejette (indicateur `False` ou vide), où seul le schéma est comparé.

Ces variants ont aussi révélé deux écarts, corrigés.
En UBL, BR-CO-14 comparait la TVA de chaque `cac:TaxTotal` à la somme des ventilations de tous, alors que le schematron UBL la compare à celle de ses propres `cac:TaxSubtotal` (voir `taxTotal` dans [`business.go`](../internal/rules/ubl/business.go)).
En UBL encore, les règles BR-S-01, BR-AE-01, BR-E-01, BR-G-01, BR-IC-01, BR-IG-01, BR-IP-01, BR-O-01 et BR-Z-01 suivaient les tests du schematron CII, alors que ceux du schematron UBL diffèrent.
En UBL, une ventilation S exige une ligne, remise ou charge S, et inversement ; il en va de même pour L et M, sur les seules catégories de type TVA ; pour les autres catégories, dès que la catégorie apparaît, il faut exactement une ventilation (voir `categoryPresentUBL` dans [`vat.go`](../internal/rules/en16931/vat.go)).

## Parité NLCIUS avec les XSLT de la NPa

Le même job exécute les XSLT que l'autorité Peppol néerlandaise (NPa) compile de ses schematrons, `xsl/nlcius-cii-1.0.xsl` (NLCIUS-CII 1.0.3.13), `xsl/si-ubl-2.0.xsl` (SI-UBL 2.0.3.13) et `xsl/si-ubl-2.0-ext-gaccount.xsl` (extension G-rekening 1.0.2.13) du dépôt `FX_NL`, sur 290 fichiers :

- les 107 fichiers de test de SimplerInvoicing pour SI-UBL 2.0.3.2, NLCIUS-CII 1.0.3 et l'extension G-rekening 1.0, repris par phive-rules (`FX_NL_TESTS`) ;
- les 3 factures NLCIUS du dépôt (`internal/rules/nl/testdata` : CII, UBL et G-rekening) ;
- 180 variantes de ces factures : les documents des tests de mutation de `internal/rules/nl`, que `go test ./internal/rules/nl -run '^TestVariants$' -variants DIR` écrit, et qui enfreignent ou frôlent chacun une règle (condition sur le pays du fournisseur, valeur normalisée, code de type comparé comme un nombre, élément vide, montant illisible…).

Chaque fichier reçoit la XSLT qu'un validateur choisit : NLCIUS-CII pour une facture CII ; pour une facture UBL, celle de l'extension G-rekening quand le `cbc:CustomizationID` enfant de la racine la déclare, celle de SI-UBL 2.0 sinon.
[`parity/NPaBatch.java`](parity/NPaBatch.java) les exécute avec Saxon-HE 12.10 dans une seule JVM, chaque XSLT compilée une fois, et écrit le rapport SVRL de chaque fichier.
Le Saxon-HE 9.6 que fournit le dépôt de la NPa n'est pas utilisé : il s'arrête sur une erreur interne en comparant une valeur non typée à un nombre (`" 0389 " = 380`).

Pour chaque fichier, l'outil compare les règles levées **en erreur et en avertissement**, sous leur identifiant :

- côté NPa, chaque assertion échouée du rapport SVRL, au niveau de son `flag` (`fatal` : erreur, `warning` : avertissement) : celles des motifs NLCIUS (`nlcius`, `SI-UBL-VERSION`, `g-account-extension`) et les règles EN 16931 que chaque XSLT inclut (CEN 1.3.16), syntaxe CII et UBL comprise ;
- côté package, les constats des jeux `EN16931` et `Netherlands` de `validate.XML` avec `Rules: validate.Default | validate.Netherlands`, comme si le validateur avait été choisi ; ses constats de schéma XSD, de profil Factur-X et Peppol, que les XSLT n'ont pas, restent hors de la comparaison.

Une règle levée d'un seul côté, ou à des niveaux différents, est un écart.
Quand la transformation s'arrête sur une erreur dynamique (une valeur qui ne se convertit pas en `xs:decimal`, plusieurs valeurs là où le test n'en attend qu'une), le rapport ne contient que l'erreur et sa ligne dans la XSLT : l'outil retrouve l'assertion dont le test l'a levée, la tient pour échouée, comme le package (voir la documentation de `internal/rules/nl`), et ne compare qu'elle.

L'outil liste enfin les assertions des motifs NLCIUS qu'aucun fichier ne fait échouer, chacune désignée par son identifiant et son message (deux assertions BR-NL-8 en UBL, trois au message de BR-NL-34 sous les identifiants de BR-NL-32) : chacune doit être justifiée dans `known.txt` par une ligne `npa syntaxe/motif ~RÈGLE raison`, sans quoi le job échoue.

### Résultats NLCIUS

| Référence | Fichiers comparés | Mêmes règles | Écarts justifiés |
|---|---|---|---|
| XSLT de la NPa (Saxon-HE 12.10) : NLCIUS-CII 1.0.3.13, SI-UBL 2.0.3.13, G-rekening 1.0.2.13 | 290 | 283 | 7 |

Sur chacun des 290 fichiers, le package et les XSLT lèvent les mêmes règles BR-NL, BR-GA, SI-V20-INV-R000, BII2-T10-R001 et de contrôle des éléments vides, au même niveau, et rendent le même verdict.
Les 7 écarts justifiés portent sur des règles EN 16931 :

- UBL-SR-57 (une seule `cac:PartyLegalEntity` par partie), ajoutée par les artefacts CEN 1.3.17 que le package applique, absente de la version 1.3.16 des XSLT : 2 fichiers de test, qui lèvent par ailleurs de part et d'autre la règle qu'ils testent ;
- 5 arrêts de la XSLT sur une erreur de type XPath dans une règle CEN (BR-06, BR-07, BR-DEC-18, BR-CO-16, BR-61), sur un élément répété que le schéma n'admet qu'une fois : le package lit la première valeur et signale la répétition par sa règle de syntaxe (UBL-SR-09, UBL-SR-15, CII-SR-487) ou par le schéma XSD, et la règle NLCIUS du cas.

Les 5 autres arrêts sont rendus à l'identique : BR-NL-7 sur un code de type `38O`, BR-GA-3 sur un montant `3.025E2` ou répété, BR-CO-16 sur un montant dû `1e3`, en CII comme en UBL.
Les 8 assertions NLCIUS qu'aucun fichier ne déclenche sont celles qu'écarte l'ordre des règles, que le package n'écrit pas : BR-NL-9 et BR-NL-31 en CII ; en UBL, BR-NL-32-2, BR-NL-32-3 et les trois assertions au message de BR-NL-34 ; et SI-INV-R000, qui vérifie que la racine est une `Invoice` ou une `CreditNote`, les seuls documents qu'un validateur donne à la XSLT SI-UBL 2.0.

## Parité EXTENDED-CTC-FR avec les XSLT de la FNFE-MPE

Le même job exécute les XSLT que la FNFE-MPE compile de ses schematrons EXTENDED-CTC-FR, `FNFE_RFE_INVOICE/CII/EXTENDED-CTC-FR/2xslt/EXTENDED-CTC-FR-CII.xslt` et `FNFE_RFE_INVOICE/UBL/EXTENDED-CTC-FR/2xslt/EXTENDED-CTC-FR-UBL.xslt` du paquet France_RFE 1.4.0.04 (`FX_FNFE`), sur 227 fichiers :

- les 10 exemples EXTENDED-CTC-FR du paquet (`Z.example/TEST/CII/EXTENDED-CTC-FR` et `Z.example/TEST/UBL/EXTENDED-CTC-FR`), qui déclarent le profil ;
- les 4 factures EXTENDED-CTC-FR du dépôt (`internal/rules/fr/testdata`, en CII et en UBL), parmi les factures françaises de ce répertoire, celles qui déclarent le profil ;
- 213 variantes : les documents des tests de mutation EXTENDED-CTC-FR de `internal/rules/en16931` (106, en CII) et de `internal/rules/ubl` (107, en UBL), que leur test `TestCTCFRVariants` écrit avec `-variants DIR` (paquet [`internal/variants`](../internal/variants)), et qui enfreignent ou frôlent chacun une règle du schematron (sous-lignes DETAIL, GROUP et INFORMATION, tolérances des totaux et des ventilations de TVA, listes de codes, règles de syntaxe…).

Chaque fichier reçoit la XSLT de sa syntaxe, que [`parity/NPaBatch.java`](parity/NPaBatch.java) exécute avec Saxon-HE 12.10, comme celles de la NPa.
Pour chaque fichier, l'outil compare les règles levées **en erreur et en avertissement**, sous leur identifiant : côté FNFE-MPE, chaque assertion échouée du rapport SVRL, au niveau de son `flag` ; côté package, les constats du jeu `EN16931` de `validate.XML` avec les jeux par défaut, qui portent les règles EXTENDED-CTC-FR pour une facture qui déclare le profil ; ses constats de schéma XSD et des autres jeux, que les XSLT n'ont pas, restent hors de la comparaison.
Un arrêt de la transformation sur une erreur dynamique est traité comme pour la NPa : seule l'assertion dont le test l'a levée est comparée.
Comme pour les variants KoSIT, l'outil vérifie aussi que la XSLT lève chaque règle que le test de mutation d'une variante attend (`expected.tsv`) : sinon l'écart `?RÈGLE` fait échouer le job.

### Résultats EXTENDED-CTC-FR

| Référence | Fichiers comparés | Mêmes règles | Écarts justifiés |
|---|---|---|---|
| XSLT EXTENDED-CTC-FR de la FNFE-MPE, France_RFE 1.4.0.04 (Saxon-HE 12.10) | 227 | 226 | 1 |

Le seul écart justifié est un arrêt de la XSLT CII sur une erreur de type XPath dans le test de BR-FREXT-CO-10, sur une variante qui répète `ram:LineTotalAmount` : le package lit la première valeur et lève CII-SR-477, la règle que la variante teste.

## Parité des statuts CDAR avec la XSLT BR-FR-CDV de la FNFE-MPE

Le même job exécute la XSLT que la FNFE-MPE compile de son schematron des statuts du cycle de vie, `FNFE_RFE_INVOICE/CDAR/2xslt/BR-FR-CDV-Schematron-CDAR.xslt` du paquet France_RFE 1.4.0.04 (`FX_FNFE`), que le package reproduit dans `internal/rules/cdv`, sur 2 149 statuts CDAR :

- les 59 exemples du paquet (`Z.example/TEST/CDAR`), des cas d'usage UC1 à UC5 ; les statuts de `cdar/testdata` en sont des copies ;
- 2 090 variantes : les documents des tests de mutation de `internal/rules/cdv`, que son test `TestVariants` écrit avec `-variants DIR` à partir de six statuts d'exemple (déposé pour le PPF, encaissé, rejeté, refusé, refusé B2G, en litige), en changeant un à un les codes, les rôles, les identifiants, les formats et les éléments que les règles contrôlent.

[`parity/NPaBatch.java`](parity/NPaBatch.java) exécute la XSLT avec Saxon-HE 12.10, comme celles de la NPa.
Pour chaque statut, l'outil compare les règles levées **en erreur et en avertissement**, sous leur identifiant : côté FNFE-MPE, chaque assertion échouée du rapport SVRL, au niveau de son `flag` ; côté package, les constats BR-FR-CDV de `validate.XML` avec les jeux par défaut ; ses constats du schéma CDAR D22B, que la XSLT n'a pas, restent hors de la comparaison.
Un arrêt de la transformation sur une erreur dynamique serait traité comme pour la NPa ; aucun statut n'en provoque.

### Résultats des statuts CDAR

| Référence | Fichiers comparés | Mêmes règles | Écarts justifiés |
|---|---|---|---|
| XSLT BR-FR-CDV des statuts CDAR de la FNFE-MPE, France_RFE 1.4.0.04 (Saxon-HE 12.10) | 2 149 | 2 149 | 0 |

Les variantes lèvent 37 des 43 assertions de la XSLT ; les 6 autres ne peuvent pas échouer (voir [Règles levées par la suite](#règles-levées-par-la-suite)).

## Parité CIUS-PT avec le schematron d'eSPap

Le validateur de l'administration publique portugaise applique aux factures CIUS-PT le schematron d'eSPap (`FX_PT_SCH`), que le package reproduit dans `internal/rules/pt` avec un interpréteur du sous-ensemble de XPath 2.0 qu'il emploie.
Le même job compile ce schematron (`urn_feap.gov.pt_CIUS-PT_2.1.1.sch` et les motifs qu'il inclut) en XSLT avec SchXslt 1.10.1, dont Saxon exécute le pipeline `xslt/2.0/pipeline-for-svrl.xsl`, puis [`parity/CiusPtBatch.java`](parity/CiusPtBatch.java) exécute cette XSLT avec Saxon-HE 12.10, dans une seule JVM et sur un fil par processeur, sur 5 783 fichiers :

- les 15 exemples d'eSPap (`FX_PT`), lus dans l'archive : 13 factures, une note de débit et une note de crédit ;
- les 3 factures CIUS-PT du dépôt (`internal/rules/pt/testdata` : une facture, une note de crédit et une facture plus complète) ;
- les 5 765 variantes de ces factures que `go test ./internal/rules/pt -run '^TestVariants$' -variants DIR` écrit, avec leur liste (`manifest.tsv`, déposée en artefact : document de base, élément remplacé et remplacement) ; chacune supprime, répète, vide ou remplace un élément ou un attribut (nombres voisins, codes d'autres listes, notes structurées mal formées, éléments que la syntaxe UBL interdit).

Le lanceur ne garde du rapport SVRL que les assertions échouées et les rapports déclenchés, avec leur identifiant, leur `flag` et leur emplacement.
Pour chaque fichier, l'outil compare les règles levées **en erreur et en avertissement**, chacune **sur l'élément où elle est levée** :

- côté Saxon, chaque assertion échouée au niveau de son `flag` (`fatal` : erreur, `warning` : avertissement), sur l'élément que donne son attribut `location` (`/Q{…}Invoice[1]/Q{…}InvoiceLine[2]/…`) ;
- côté package, les constats de `validate.XML` avec `Profile: invoice.ProfileCIUSPT` et `Rules: validate.EN16931 | validate.Portugal`, sur l'élément que donne leur `Path` : ceux du jeu EN 16931, que le schematron remplace pour une facture CIUS-PT, et ceux du jeu `Portugal`, sauf les contrôles propres au package (PT-NIF, PT-SYNTAX).
  Le profil est imposé : une variante peut retirer ou changer BT-24, et Saxon applique le schematron à tout fichier qu'il reçoit.

Les deux emplacements sont ramenés à la même forme, un pas par élément avec son nom local et son rang parmi ses frères de même nom (`/Invoice[1]/InvoiceLine[2]/ID[1]`).
Une règle levée d'un seul côté, à un autre niveau ou sur un autre élément est un écart, noté `+RÈGLE@ÉLÉMENT` (package seul, ou niveau plus élevé) ou `-RÈGLE@ÉLÉMENT` dans le rapport et dans `known.txt`.

Quand Saxon s'arrête sur une erreur de type XPath dans le test d'une assertion (plusieurs valeurs là où le test n'en attend qu'une, `XPTY0004` ; une valeur qui ne se convertit pas en nombre, `FORG0001`), son rapport ne contient que l'erreur et la ligne de la XSLT où elle survient.
L'outil retrouve l'assertion dont l'`xsl:if` occupe cette ligne, ou celle de la règle dont l'élément `schxslt:rule` l'occupe, quand cette règle n'en a qu'une ; à défaut, celle d'une ligne que le message de Saxon nomme (l'usage d'une variable de règle, évaluée à la demande, dont la déclaration porte l'erreur), puis celle d'une ligne de la pile d'appels, que le lanceur écrit dans l'attribut `stack` du rapport d'erreur (l'appel d'une `xsl:function`, comme `u:ctrlOIB` du schematron CIUS-HR) ; à défaut encore, quand la ligne est celle d'une variable de règle, ou de la balise ouvrante de l'`xsl:template` de la règle, la première assertion de la règle dont le test utilise la variable, directement ou par une autre variable, là où le package lève l'erreur.
Quand la balise du template laisse le choix entre plusieurs variables, l'outil retient l'assertion que le package lève, à défaut la première.
Le package tient cette assertion pour échouée (voir la documentation de `internal/schematron`), et seule elle est comparée, sans son élément, que Saxon ne donne pas.
L'arrêt n'est pas un écart quand le package lève l'assertion ; il en est un quand le package ne la lève pas, ou quand la ligne ne désigne aucune assertion.
Une erreur dans le contexte d'une règle n'arrête pas Saxon, qui considère que l'élément ne correspond pas à la règle (XSLT 3.0) : le package fait de même.

### Résultats CIUS-PT

| Fichiers | Comparés | Mêmes règles, aux mêmes éléments | Arrêts de Saxon, assertion tenue pour échouée par le package | Écarts |
|---|---|---|---|---|
| Exemples d'eSPap (`FX_PT`) | 15 | 15 (aucune règle levée) | 0 | 0 |
| Factures du dépôt (`internal/rules/pt/testdata`) | 3 | 3 (aucune règle levée) | 0 | 0 |
| Variantes de ces factures | 5 765 | 5 462 | 303 | 0 |

Des 5 462 variantes que Saxon mène à terme, 3 878 lèvent au moins une règle : 10 546 constats, 8 699 en erreur et 1 847 en avertissement, chacun sur le même élément de part et d'autre.
Les 303 arrêts portent sur 31 assertions : 171 `FORG0001`, une valeur vide ou textuelle convertie en `xs:decimal` ou en `xs:double` (règles de calcul et de tolérance des totaux DT-CIUS-PT-157 à DT-CIUS-PT-175, BR-27, BR-28, BR-S-06, BR-E-05…), et 132 `XPTY0004`, un élément répété dont le test attend une seule valeur (BR-61, BR-AA-01 à BR-AA-04, BR-E-02 à BR-E-04, DT-CIUS-PT-157 à DT-CIUS-PT-175) ; le package lève chaque fois l'assertion.
Le rapport du job les compte par erreur et par assertion.
Pendant le développement, environ 18 000 autres variantes ont été comparées de la même façon, sans écart.

Les 1 077 cas de `internal/rules/pt/cases_gen_test.go`, chacun une variante et les règles que Saxon lève pour elle, figent en plus ce résultat dans `go test`, sans Java (1 105 des 1 154 identifiants du schematron) ; `go test ./internal/rules/pt -run '^TestUpdateCases$' -variants DIR` les régénère à partir des rapports SVRL des variantes.
Les 49 autres identifiants n'ont pas de variante à une seule modification qui les lève : ils demandent deux modifications à la fois (BR-CO-03 : date et code de date d'exigibilité de la TVA ; BR-42, BR-44, BR-CO-23, BR-CO-24 : motif et code de motif d'une remise ou d'une charge de ligne), ou portent sur un élément qu'aucune des trois factures ne contient (devise de TVA BT-6 et notes structurées `#SOURCECURRENCYCODE#` et `#CALCULATIONRATE#`, répétitions que vérifient certaines règles de syntaxe UBL-SR).
`cases_gen_test.go` les liste.

## Parité CIUS-RO avec le schematron de l'ANAF

L'ANAF valide les factures CIUS-RO déposées dans e-Factura avec son schematron (`FX_RO_SCH`), dont le package reproduit les règles roumaines dans `internal/rules/ro`, avec le même interpréteur XPath 2.0 que le CIUS-PT (`internal/schematron`).
Le même job compile la phase `romodel_phase` de ce schematron, le seul motif ROmodel, celui des règles BR-RO et BR-DEC-RO (`EN16931-CIUS_RO-UBL-validation.sch`), avec SchXslt 1.10.1, puis `CiusPtBatch.java` exécute cette XSLT avec Saxon-HE 12.10 sur 2 907 fichiers UBL :

- les 13 exemples UBL de l'ANAF (`FX_RO`), lus dans leurs archives : 11 factures B2G, une facture et une note de crédit ;
- les 2 factures UBL du dépôt (`internal/rules/ro/testdata` : une facture et une note de crédit ; la facture CII n'a pas de référence) ;
- les 2 892 variantes de ces factures que `go test ./internal/rules/ro -run '^TestVariants$' -variants DIR` écrit, avec leur liste (`manifest.tsv`, déposée en artefact).

Les motifs EN 16931 du schematron complet sont laissés de côté : le job KoSIT les compare déjà, et Saxon s'arrête sur beaucoup de variantes dans leurs tests.
Pour chaque fichier, l'outil compare les règles BR-RO et BR-DEC-RO levées en erreur et en avertissement, chacune sur l'élément où elle est levée, comme pour le CIUS-PT :

- côté Saxon, chaque assertion échouée de la phase, sauf BR-27, règle d'EN 16931 que le motif ROmodel reprend ;
- côté package, les constats de `validate.XML` avec `Profile: invoice.ProfileCIUSRO` et `Rules: validate.Romania`, sauf les contrôles du CIF propres au package (RO-CIF-01, RO-CIF-02), que le schematron n'a pas.
  Le profil est imposé : une variante peut retirer ou changer BT-24, et BR-RO-001 le signale de part et d'autre.

Un arrêt de Saxon dans le test d'une règle du CIUS-RO se traite comme pour le CIUS-PT : le package tient l'assertion pour échouée, et seule elle est comparée.
Un arrêt dans le test de BR-27 ne compare rien.

### Résultats CIUS-RO

| Fichiers | Comparés | Mêmes règles, aux mêmes éléments | Arrêts de Saxon | Écarts |
|---|---|---|---|---|
| Exemples UBL de l'ANAF (`FX_RO`) | 13 | 13 | 0 | 0 |
| Factures UBL du dépôt (`internal/rules/ro/testdata`) | 2 | 2 (aucune règle levée) | 0 | 0 |
| Variantes de ces factures | 2 892 | 2 703 | 189 | 0 |

Les exemples de l'ANAF déclarent le CIUS-RO 1.0.0 et lèvent tous BR-RO-001 (identifiant de spécification) ; certains lèvent aussi BR-RO-030 (devise de comptabilisation de la TVA, BT-6, autre que RON pour une facture dans une autre devise) ou BR-RO-110, BR-RO-111 et BR-RO-170 (département du vendeur, de l'acheteur ou du représentant fiscal hors de la liste ISO 3166-2:RO).
Des 2 703 variantes que Saxon mène à terme, 563 lèvent au moins une règle du CIUS-RO : 601 constats, tous en erreur, chacun sur le même élément de part et d'autre.
Les 189 arrêts portent sur 88 assertions : 168 `XPTY0004`, un élément répété dont le test attend une seule valeur, sur 87 règles BR-RO et BR-DEC-RO que le package lève chaque fois, et 21 `FORG0001` dans le test de BR-27 (un prix qui ne se convertit pas en nombre).

Les 114 cas de `internal/rules/ro/cases_gen_test.go` figent en plus ce résultat dans `go test`, sans Java (114 des 121 règles du schematron) ; `go test ./internal/rules/ro -run '^TestUpdateCases$' -variants DIR` les régénère à partir des rapports SVRL des variantes.
Les 7 autres ne peuvent pas échouer sur un document que le schéma UBL accepte : le contexte de BR-DEC-RO-13 et BR-DEC-RO-15 (`/ubl:Invoice | cac:CreditNote`) ne désigne aucun élément qu'une règle précédente du motif n'a pas pris, BR-DEC-RO-23 et BR-RO-L1019 viennent après une règle sur les mêmes éléments, BR-RO-A051 et BR-RO-A052 comptent l'élément de contexte lui-même, BR-RO-A500 un enfant que UBL ne répète pas.
Les règles transposées en CII (`internal/rules/ro/cii.go`) sont vérifiées par les tests du paquet et par les 10 exemples CII de l'ANAF (`validate/ro_test.go`).

## Parité CIUS-HR avec le schematron de la Porezna uprava

L'administration fiscale croate (Porezna uprava) publie pour Fiskalizacija 2.0 le schematron du CIUS-HR et de son extension EXT-HR 2025 (`FX_HR_SCH`), dont le package reproduit les règles dans `internal/rules/hr`, avec le même interpréteur XPath 2.0 que le CIUS-PT et le CIUS-RO (`internal/schematron`).
Le schematron ne contient que les règles croates (HR-BR) : les deux motifs de `HR-CIUS-EXT-EN16931-UBL.sch` et le motif HRCodesmodel du fichier de listes de codes qu'il inclut.
Le même job le compile en entier avec SchXslt 1.10.1, puis `CiusPtBatch.java` exécute cette XSLT avec Saxon-HE 12.10 sur 5 685 fichiers UBL :

- les 20 exemples de la Porezna uprava (`FX_HR`), lus dans l'archive : 18 factures et 2 notes de crédit ;
- les 3 factures du dépôt (`internal/rules/hr/testdata` : une facture avec la ventilation croate de la TVA et tous les éléments du CIUS-HR, une note de crédit avec TVA sur les encaissements, la facture d'un vendeur hors du système de TVA) ;
- les 5 662 variantes de ces factures que `go test ./internal/rules/hr -run '^TestVariants$' -variants DIR` écrit, avec leur liste (`manifest.tsv`, déposée en artefact).

Pour chaque fichier, l'outil compare les règles HR-BR levées en erreur et en avertissement, chacune sur l'élément où elle est levée, comme pour le CIUS-PT :

- côté Saxon, chaque assertion échouée du schematron ;
- côté package, les constats de `validate.XML` avec `Profile: invoice.ProfileCIUSHR` et `Rules: validate.Croatia`, sauf les contrôles propres au package, que le schematron n'a pas : HR-OIB-01 (l'OIB d'une adresse électronique du schéma 9934) et HR-SYNTAX-01 (une facture CII).
  Le profil est imposé : une variante peut retirer ou changer BT-24, et HR-BR-5 le signale de part et d'autre.

Un arrêt de Saxon se traite comme pour le CIUS-PT : le package tient pour échouée l'assertion dont le test a levé l'erreur, et seule elle est comparée.
Saxon situe l'erreur sur la ligne de son test, ou, pour 21 variantes, dans le corps de la fonction `u:ctrlOIB` (11 variantes : le chiffre de contrôle d'un OIB répété) ou sur la variable `$payableAmount` de HR-BR-4 (10 variantes : un montant à payer répété ou qui n'est pas un nombre) : l'outil retrouve alors l'assertion par la pile d'appels, par la ligne que nomme le message, ou par la variable.
Selon l'environnement, Saxon situe l'erreur de `$payableAmount` sur l'usage de la variable, sur sa déclaration ou sur la balise ouvrante du template de la règle.

### Résultats CIUS-HR

| Fichiers | Comparés | Mêmes règles, aux mêmes éléments | Arrêts de Saxon, assertion tenue pour échouée par le package | Écarts |
|---|---|---|---|---|
| Exemples de la Porezna uprava (`FX_HR`) | 20 | 20 | 0 | 0 |
| Factures du dépôt (`internal/rules/hr/testdata`) | 3 | 3 (aucune règle levée) | 0 | 0 |
| Variantes de ces factures | 5 662 | 5 128 | 534 | 0 |

Les exemples de la Porezna uprava sont datés de 2025 et lèvent tous HR-BR-40 (date d'émission antérieure au 01.01.2026) et HR-BR-9 (OIB de l'opérateur absent ou invalide) ; 19 lèvent HR-BR-53 (identifiant de TVA d'une partie en Croatie qui n'est pas un OIB valide), et la facture de leasing HR-BR-25 (une ligne sans code KPD).
Des 5 128 variantes que Saxon mène à terme, 1 623 lèvent au moins une règle : 1 932 constats, tous en erreur, chacun sur le même élément de part et d'autre, pour les 62 règles du schematron.
Les 534 arrêts portent sur 33 assertions : 377 `FORG0001`, une valeur vide ou textuelle convertie en nombre ou en date (montants, taux et dates des règles HR-BR-4, HR-BR-20, HR-BR-27, HR-BR-29, HR-BR-40 à HR-BR-55…), et 157 `XPTY0004`, un élément répété dont le test attend une seule valeur ; le package lève chaque fois l'assertion.

Les cas de `internal/rules/hr/cases_gen_test.go` figent en plus ce résultat dans `go test`, sans Java, pour les 62 règles du schematron ; `go test ./internal/rules/hr -run '^TestUpdateCases$' -variants DIR` les régénère à partir des rapports SVRL des variantes.
Les tests de `validate/hr_test.go` vérifient les exemples de la Porezna uprava avec `FX_HR`.

## Comparaison OIOUBL avec les feuilles XSLT d'Erhvervsstyrelsen

L'Agence danoise des entreprises (Erhvervsstyrelsen) publie avec le schematron OIOUBL 2.1 (`FX_DK`) ses feuilles XSLT 2.0 compilées, `OIOUBL_Invoice_Schematron.xsl` et `OIOUBL_CreditNote_Schematron.xsl`.
Le package reproduit le schematron dans `internal/rules/dk`, avec le même interpréteur XPath 2.0 que le CIUS-PT, le CIUS-RO et le CIUS-HR (`internal/schematron`).
La comparaison n'est pas encore un job du workflow Conformité : elle a été faite en local, avec Saxon-HE 12.10 en mode répertoire, sur :

- les 5 factures et avoirs OIOUBL des exemples de l'archive (`Eksempelfiler`) ;
- les 6 documents du dépôt (`internal/rules/dk/testdata` : une facture, une facture avec les parties facultatives du document, une facture en euros avec taux de change, représentant fiscal et ligne détaillée, et l'avoir de chacune) ;
- les 24 690 variantes de ces documents que `go test ./internal/rules/dk -run '^TestVariants$' -variants DIR` écrit, avec leur liste (`manifest.tsv`) : chacune supprime, vide ou remplace un élément ou un attribut, met un code hors liste ou une date invalide, ou insère un élément qu'une règle teste.

Pour chaque variante, `go test ./internal/rules/dk -run '^TestParity$' -variants DIR` compare les règles que la feuille écrit (`Error`, l'identifiant entre crochets en tête de `Description`) à celles des constats du package.
La feuille n'écrit pas de niveau : celui du package suit le préfixe de l'identifiant (W- : avertissement, sinon erreur), comme le validateur de NemHandel.
Quand Saxon s'arrête sur une erreur dynamique, sa sortie est incomplète et la variante n'est pas comparée.

### Résultats OIOUBL

| Fichiers | Comparés | Mêmes règles | Arrêts de Saxon | Écarts |
|---|---|---|---|---|
| Exemples d'Erhvervsstyrelsen (`FX_DK`) | 5 | 5 (aucune règle levée) | 0 | 0 |
| Documents du dépôt (`internal/rules/dk/testdata`) | 6 | 6 (aucune règle levée) | 0 | 0 |
| Variantes de ces documents | 24 690 | 21 911 | 2 779 | 0 |

Les variantes que Saxon mène à terme lèvent 453 des 603 règles du schematron.
Les 453 cas de `internal/rules/dk/cases_gen_test.go`, chacun la variante qui lève une règle avec le moins d'autres, figent ce résultat dans `go test`, sans Java ; `go test ./internal/rules/dk -run '^TestUpdateCases$' -variants DIR` les régénère à partir des sorties de Saxon (`DIR/invoice/out`, `DIR/creditnote/out`).
Les 150 autres règles y sont listées ; W-LIB223, que les variantes ne lèvent pas, l'est par `validate/dk_test.go`, qui vérifie aussi les exemples avec `FX_DK`.

## Comparaison UBL-TR avec le schematron de la GİB

La GİB publie le schematron UBL-TR (`FX_EFATURA`) sans feuille compilée ni identifiant d'assertion.
Le package le reproduit dans `internal/rules/tr`, avec l'interpréteur XPath de `internal/schematron` : le schematron ne déclarant pas de `queryBinding`, la feuille que le squelette ISO en compile est en XSLT 1.0, que Saxon exécute en mode de compatibilité XPath 1.0, et le package fait de même (`Schema.Compat`).
La référence se construit en local, faute de Java dans le workflow Conformité :

- chaque assertion des règles abstraites de `UBL-TR_Common_Schematron.xml` reçoit l'identifiant de sa règle abstraite, pour que le rapport SVRL la nomme, comme le package ;
- `iso_dsdl_include.xsl`, `iso_abstract_expand.xsl` et `iso_svrl_for_xslt2.xsl`, le squelette ISO que fournit le dépôt de la NPa (`FX_NL`, dossier `convert/convert_xsl`), compilent `UBL-TR_Main_Schematron.xml` en feuille XSLT avec le Saxon-HE 9.6 du même dépôt ;
- Saxon-HE 12.10 exécute la feuille sur chaque facture, avec le paramètre `type` à `earchive` pour les factures du scénario EARSIVFATURA, comme le package.

La comparaison porte sur :

- les 28 factures d'exemple du paquet UBL-TR 1.2.1 (`FX_UBLTR`) ;
- les 3 factures fictives de `ubltr/testdata` (commerciale, avec retenue de TVA, d'exportation) ;
- les 13 194 variantes que `go test ./internal/rules/tr -run '^TestVariants$' -variants DIR` écrit de six factures tirées de ces trois-là (les trois, une facture e-Arşiv, une facture de retour, une facture signée), avec leur liste (`manifest.tsv`) : chacune supprime, vide ou remplace un élément ou un attribut, met un code hors liste, insère un élément qu'une règle teste, ou combine un scénario et un type de facture.

Pour chaque variante, `go test ./internal/rules/tr -run '^TestParity$' -variants DIR` compare les règles des `svrl:failed-assert` à celles des constats du package.
Quand Saxon s'arrête sur une erreur dynamique (date impossible convertie par `xs:date`), sa sortie est incomplète et la variante n'est pas comparée.

### Résultats UBL-TR

| Fichiers | Comparés | Mêmes règles, chemins et messages | Arrêts de Saxon | Écarts |
|---|---|---|---|---|
| Exemples de la GİB (`FX_UBLTR`) | 28 | 28 (10 lèvent des règles) | 0 | 0 |
| Factures du dépôt (`ubltr/testdata`) | 3 | 3 (aucune règle levée) | 0 | 0 |
| Variantes de six factures tirées de celles-ci | 13 194 | 13 017 (mêmes règles) | 177 | 0 |

Les variantes lèvent 69 des 75 règles du package.
Les 60 cas de `internal/rules/tr/cases_gen_test.go`, chacun la variante qui lève une ou plusieurs règles avec le moins d'autres, figent ce résultat dans `go test`, sans Java ; `go test ./internal/rules/tr -run '^TestUpdateCases$' -variants DIR` les régénère à partir des rapports SVRL.
Les six autres règles y sont listées.
Trois d'entre elles, propres aux factures du régime d'incitation à l'investissement (YATIRIMTESVIK), sont levées par `TestExampleEdits`, qui modifie un exemple de la GİB : Saxon et le package y lèvent la même règle, et elle seule.
Les trois dernières sont dans [testdata/rule-coverage.txt](../testdata/rule-coverage.txt) : DocumentSenderCheck et DocumentReceiverCheck comparent les parties de la facture à celles de l'enveloppe, hors du périmètre, et ne peuvent pas échouer sans elle ; IhracKayitliPartyIdentificationIDTypeCheck porte sur une déclaration en douane qu'aucune facture de test ni aucun exemple ne contient.
Les tests de `internal/rules/tr/tr_test.go` vérifient aussi les règles levées sur chaque exemple avec `FX_UBLTR`.

## Interopérabilité des signatures

Le job *Interopérabilité des signatures FatturaPA, Facturae et PAdES* exécute [`signature.sh`](signature.sh), qui croise les signatures du package `fatturapa` (`SignCAdES`, `SignXAdES`, `Unwrap`, `VerifySignature`) avec trois implémentations de référence, dans les deux sens.
Aucun certificat réel n'intervient : `TestWriteInteropFiles`, avec `FX_SIG_OUT`, génère une PKI de test (racine, autorité intermédiaire, certificats de signature qualifiés RSA et ECDSA) valide à la date du jour.

| Outil | Vérifie les fichiers du package | Signe des fichiers que le package vérifie |
|---|---|---|
| OpenSSL 3.5 (runner Ubuntu 26.04) | `openssl cms -verify -cades`, qui exige l'attribut signing-certificate-v2 ; contenu identique à la facture signée | `openssl cms -sign` avec et sans `-cades`, RSA, RSA-PSS (sel maximal, en PEM), ECDSA en BER (`-stream`) |
| xmlsec1 1.3.9 (paquet Ubuntu) | `xmlsec1 --verify`, RSA, RSA-PSS et ECDSA (xmlsec1 1.2 ne connaît pas RSA-PSS : le script passe alors ce fichier) | `xmlsec1 --sign` : C14N exclusive, C14N 1.1 avec ECDSA, transformation XPath et C14N avec commentaires |
| EU DSS 6.5.1 (Maven Central) | `DssCheck.java verify` : format CAdES-BASELINE-B ou XAdES-BASELINE-B, structure XSD, condensats, valeur de signature, référence signée au certificat, chaîne jusqu'à la racine de test, blocs FC, ISC, VCI, CV et SAV de la validation ETSI EN 319 102-1 à PASSED | `DssCheck.java sign` : XAdES Baseline B enveloppée (transformation XPath Filter 2.0) et CAdES Baseline B enveloppante, RSA, RSA-PSS et ECDSA |

La conclusion de DSS reste INDETERMINATE, faute de données de révocation pour la PKI de test : seule la validation du certificat (bloc XCV) en dépend, et le script ne la contrôle pas.

`TestForeignSignatures`, avec `FX_SIG_FOREIGN`, vérifie enfin chacun des 13 fichiers signés par les outils : `Unwrap` doit rendre la facture (à l'octet près en CAdES, à l'identique une fois lue en XAdES, que les outils réécrivent) et `VerifySignature` ne lever que les règles attendues de l'outil (`foreignExpect` dans [`interop_test.go`](../fatturapa/interop_test.go)) : aucune pour DSS et `openssl cms -sign -cades`, IT-SIG-06 pour une signature CMS sans signing-certificate-v2 ou une signature XML sans propriétés XAdES, 00103 pour une signature sans heure de signature (riferimento temporale).
Tous lèvent IT-SIG-05, faute de données de révocation.

Le script croise ensuite les signatures PAdES de `Sign`, `AddValidationData`, `AddDocumentTimestamp` et `VerifySignatures`.
`TestWritePAdESInteropFiles`, avec `FX_PADES_OUT`, génère sa propre PKI de test, avec une autorité d'horodatage (RFC 3161), une facture hybride non signée et sept PDF signés : B-B en RSA, RSA-PSS SHA-384 et ECDSA, certification (DocMDP 2) suivie d'une signature d'approbation, B-T, et B-LTA (chaîne, CRL et réponse OCSP dans le DSS, puis horodatage de document).

| Outil | Vérifie les PDF du package | Signe des PDF que le package vérifie |
|---|---|---|
| pdfsig (Poppler 24.02, paquet Ubuntu) | `pdfsig -nocert` : chaque signature ETSI.CAdES.detached valide (pdfsig ne vérifie pas les horodatages de document) | — |
| EU DSS 6.5.1 (Maven Central) | `DssCheck.java verify-pades` : niveau PAdES-BASELINE-B, -T ou -LTA selon le nom du fichier, plage d'octets, dictionnaire de signature, aucune modification indéfinie après chaque signature, mêmes contrôles que plus haut, et chaque horodatage (empreinte, signature, chaîne jusqu'à la racine) | `DssCheck.java sign-pades` : PAdES Baseline B de la facture hybride, RSA, RSA-PSS et ECDSA |

Le fichier B-LTA, qui porte ses données de révocation, atteint TOTAL_PASSED chez DSS ; les autres restent INDETERMINATE, faute de données de révocation.
`TestForeignPAdES`, avec `FX_PADES_FOREIGN`, vérifie les trois PDF signés par DSS : une signature PAdES B-B valide, couvrant tout le fichier, de confiance avec la racine de test, sans aucun constat SIG en erreur ou en avertissement, et la facture toujours extractible.

### Cachet des factures UBL-TR

Le même job croise enfin le cachet financier électronique (mali mühür) des factures turques, que `ubltr.Sign` écrit en XAdES-BES dans la première extension UBL, avec xmlsec1 et EU DSS, dans les deux sens.
`TestWriteInteropFiles` du package `ubltr`, avec `FX_SIG_OUT`, génère une PKI de test dont les certificats de cachet RSA et ECDSA portent le VKN du vendeur en numéro de série du sujet, et scelle la facture commerciale de test (`ticari.xml`) en RSA, RSA-PSS et ECDSA.

| Outil | Vérifie les factures scellées par le package | Scelle des factures que le package vérifie |
|---|---|---|
| xmlsec1 1.3.9 (paquet Ubuntu) | `xmlsec1 --verify`, RSA, RSA-PSS et ECDSA (xmlsec1 1.2 ne connaît pas RSA-PSS : le script passe alors ce fichier) | `xmlsec1 --sign` dans la première `ext:ExtensionContent` : un gabarit avec les propriétés XAdES-BES qu'exige la GİB et la seule transformation enveloped-signature (RSA), le même avec la C14N exclusive après elle (ECDSA), et une signature XML sans propriétés XAdES (ECDSA) |
| EU DSS 6.5.1 (Maven Central) | `UbltrCheck.java verify` : format XAdES-BES ou XAdES-BASELINE-B (DSS trouve XAdES-BASELINE-B), structure XSD, condensats, valeur de signature, heure de signature, référence signée au certificat, chaîne jusqu'à la racine de test, blocs FC, ISC, VCI, CV et SAV à PASSED | `UbltrCheck.java sign` : XAdES Baseline B enveloppée dans la première `ext:ExtensionContent`, en XAdES 1.3.2 (`xades:SigningCertificate`) avec la seule transformation enveloped-signature, RSA, RSA-PSS et ECDSA, et avec les réglages par défaut de DSS (EN 319 132-1 : `xades:SigningCertificateV2`, filtre XPath 2.0 suivi de la C14N exclusive) |

DSS vérifie aussi les factures qu'il a scellées.
`TestForeignSignatures`, avec `FX_SIG_FOREIGN`, vérifie chacune des 7 factures scellées par les outils : `ReadSignature` doit lire le cachet, la facture rester celle de `ticari.xml` une fois lue, extensions UBL mises à part, et `VerifySignature`, avec la racine de test, ne lever que les règles attendues (`foreignExpect` dans [`interop_test.go`](../ubltr/interop_test.go)) : aucune pour le gabarit XAdES-BES de xmlsec1, TR-SIG-03 deux fois pour la signature sans propriétés XAdES (ni heure de signature, ni référence au certificat), TR-SIG-04 pour DSS, qui ne permet pas de donner à `ds:Signature` l'Id auquel renvoie `cac:Signature`.
Tous lèvent TR-SIG-10, faute de données de révocation.

Le test relève aussi ce qu'en dit le schematron UBL-TR de la GİB, appliqué par `validate.XML`.
Il n'admet qu'une transformation par référence (`TransformCountCheck`) et exige `xades:SigningCertificate` (`XadesSignatureCheckForInvoice`), là où XML Signature et XAdES admettent les deux.
Il refuse donc la canonicalisation explicite après la transformation enveloped-signature, que xmlsec1 écrit si on la lui demande et DSS par défaut, et la signature EN 319 132-1 de DSS, que `VerifySignature` accepte, comme il refuse la signature sans propriétés XAdES.
Il ne lève rien sur le gabarit XAdES-BES de xmlsec1 ni sur les cachets de DSS en XAdES 1.3.2 avec la seule transformation enveloped-signature.

## En local

```bash
eval "$(conformance/fetch.sh)"
go test ./...
```

```bash
conformance/parity.sh
```

```bash
conformance/signature.sh
```

`fetch.sh` demande git, curl et `pdfdetach` (poppler-utils) ; `parity.sh` demande en plus Java 17 ou suivant et unzip, et exécute KoSIT, Mustang, les XSLT de la NPa et de la FNFE-MPE (EXTENDED-CTC-FR et BR-FR-CDV) et les schematrons CIUS-PT, CIUS-RO et CIUS-HR ; `signature.sh` demande Go, OpenSSL 3, xmlsec1, pdfsig (poppler-utils), Java 21 et Maven.
Les artefacts vont dans `conformance/.artifacts`, ignoré par git.
