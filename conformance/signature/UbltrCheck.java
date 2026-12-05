import eu.europa.esig.dss.detailedreport.DetailedReport;
import eu.europa.esig.dss.detailedreport.jaxb.XmlBasicBuildingBlocks;
import eu.europa.esig.dss.detailedreport.jaxb.XmlConstraintsConclusion;
import eu.europa.esig.dss.diagnostic.DiagnosticData;
import eu.europa.esig.dss.diagnostic.SignatureWrapper;
import eu.europa.esig.dss.diagnostic.jaxb.XmlDigestMatcher;
import eu.europa.esig.dss.enumerations.DigestAlgorithm;
import eu.europa.esig.dss.enumerations.EncryptionAlgorithm;
import eu.europa.esig.dss.enumerations.Indication;
import eu.europa.esig.dss.enumerations.SignatureLevel;
import eu.europa.esig.dss.enumerations.SignaturePackaging;
import eu.europa.esig.dss.model.DSSDocument;
import eu.europa.esig.dss.model.FileDocument;
import eu.europa.esig.dss.model.SignatureValue;
import eu.europa.esig.dss.model.ToBeSigned;
import eu.europa.esig.dss.model.x509.CertificateToken;
import eu.europa.esig.dss.spi.DSSUtils;
import eu.europa.esig.dss.spi.validation.CommonCertificateVerifier;
import eu.europa.esig.dss.spi.x509.CommonCertificateSource;
import eu.europa.esig.dss.spi.x509.CommonTrustedCertificateSource;
import eu.europa.esig.dss.token.DSSPrivateKeyEntry;
import eu.europa.esig.dss.token.Pkcs12SignatureToken;
import eu.europa.esig.dss.validation.SignedDocumentValidator;
import eu.europa.esig.dss.validation.reports.Reports;
import eu.europa.esig.dss.xades.XAdESSignatureParameters;
import eu.europa.esig.dss.xades.reference.DSSReference;
import eu.europa.esig.dss.xades.reference.EnvelopedSignatureTransform;
import eu.europa.esig.dss.xades.signature.XAdESService;

import java.io.File;
import java.security.KeyStore;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.List;

/**
 * UbltrCheck runs EU DSS on the financial electronic seal (mali mühür) of
 * the Turkish UBL-TR invoices of package ubltr, for conformance/signature.sh.
 * It stands apart from DssCheck and FacturaeCheck.
 *
 * <pre>
 * java UbltrCheck.java verify root.pem intermediate.pem file...
 * java UbltrCheck.java sign signer.p12 password ticari.xml outdir name [pss] [en319132]
 * </pre>
 *
 * verify validates the signed invoices with root.pem as the only trust
 * anchor, without revocation data, and fails unless DSS finds in each one a
 * single XAdES-BES or XAdES Baseline B signature whose format, signing
 * certificate reference, digests and signature value pass. The certificate
 * validation stays indeterminate, since the test PKI publishes no
 * revocation data.
 *
 * sign seals ticari.xml in XAdES Baseline B, enveloped, in the first UBL
 * extension (ext:UBLExtensions/ext:UBLExtension/ext:ExtensionContent), with
 * RSA-PSS when pss is given. By default it writes the signature that the
 * GİB requires (dss-ubltr-name.xml): XAdES 1.3.2 (xades:SigningCertificate)
 * and a reference to the document with the enveloped-signature transform
 * alone, the UBL-TR schematron admitting one transform per reference. With
 * en319132, it keeps the defaults of DSS (dss-en319132-name.xml):
 * EN 319 132-1 (xades:SigningCertificateV2) and the transforms DSS chooses.
 */
public class UbltrCheck {
    /** EXTENSION_CONTENT selects the element that receives the signature. */
    static final String EXTENSION_CONTENT = "/*/*[local-name()='UBLExtensions']/*[local-name()='UBLExtension'][1]"
            + "/*[local-name()='ExtensionContent']";

    public static void main(String[] args) throws Exception {
        if (args.length >= 4 && args[0].equals("verify")) {
            int failed = 0;
            for (int i = 3; i < args.length; i++) {
                List<String> errors = verify(args[1], args[2], args[i]);
                if (errors.isEmpty()) {
                    System.out.println("PASS " + args[i]);
                } else {
                    failed++;
                    System.out.println("FAIL " + args[i]);
                    for (String e : errors) {
                        System.out.println("  " + e);
                    }
                }
            }
            System.exit(failed == 0 ? 0 : 1);
        } else if (args.length >= 6 && args[0].equals("sign")) {
            List<String> flags = Arrays.asList(args).subList(6, args.length);
            sign(args[1], args[2], args[3], args[4], args[5], flags.contains("pss"), flags.contains("en319132"));
        } else {
            System.err.println("usage: UbltrCheck verify root.pem intermediate.pem file...");
            System.err.println("       UbltrCheck sign signer.p12 password ticari.xml outdir name [pss] [en319132]");
            System.exit(2);
        }
    }

    static List<String> verify(String root, String intermediate, String file) {
        CommonTrustedCertificateSource trusted = new CommonTrustedCertificateSource();
        trusted.addCertificate(DSSUtils.loadCertificate(new File(root)));
        CommonCertificateSource adjunct = new CommonCertificateSource();
        adjunct.addCertificate(DSSUtils.loadCertificate(new File(intermediate)));
        CommonCertificateVerifier cv = new CommonCertificateVerifier();
        cv.setTrustedCertSources(trusted);
        cv.setAdjunctCertSources(adjunct);
        cv.setCrlSource(null);
        cv.setOcspSource(null);
        cv.setAIASource(null);

        SignedDocumentValidator validator = SignedDocumentValidator.fromDocument(new FileDocument(file));
        validator.setCertificateVerifier(cv);
        Reports reports = validator.validateDocument();
        DiagnosticData dd = reports.getDiagnosticData();
        DetailedReport dr = reports.getDetailedReport();

        List<String> errors = new ArrayList<>();
        List<SignatureWrapper> sigs = dd.getSignatures();
        if (sigs.size() != 1) {
            errors.add(sigs.size() + " signatures, want 1");
            return errors;
        }
        SignatureWrapper sig = sigs.get(0);
        SignatureLevel level = sig.getSignatureFormat();
        System.out.println("  " + file + ": " + level + ", " + sig.getSignatureAlgorithm()
                + ", indication " + reports.getSimpleReport().getIndication(sig.getId()) + " "
                + reports.getSimpleReport().getSubIndication(sig.getId()));
        if (level != SignatureLevel.XAdES_BES && level != SignatureLevel.XAdES_BASELINE_B) {
            errors.add("format " + level + ", want XAdES-BES or XAdES-BASELINE-B");
        }
        if (!sig.isSignatureIntact() || !sig.isSignatureValid()) {
            errors.add("signature value does not verify");
        }
        if (!sig.isStructuralValidationValid()) {
            errors.add("structure (XSD): " + sig.getStructuralValidationMessages());
        }
        if (!sig.isBLevelTechnicallyValid()) {
            errors.add("B-level not valid");
        }
        for (XmlDigestMatcher m : sig.getDigestMatchers()) {
            if (!m.isDataFound() || !m.isDataIntact()) {
                errors.add("digest " + m.getType() + " " + m.getUri() + ": found "
                        + m.isDataFound() + ", intact " + m.isDataIntact());
            }
        }
        if (sig.getClaimedSigningTime() == null) {
            errors.add("no signing time");
        }
        if (!sig.isSigningCertificateIdentified()) {
            errors.add("signing certificate not identified");
        }
        if (sig.getSigningCertificate() == null || !sig.getSigningCertificate().isTrustedChain()) {
            errors.add("no chain to the trusted root");
        }
        XmlBasicBuildingBlocks bbb = dr.getBasicBuildingBlockById(sig.getId());
        check(errors, "format checking (FC)", bbb.getFC());
        check(errors, "identification of the signing certificate (ISC)", bbb.getISC());
        check(errors, "validation context initialization (VCI)", bbb.getVCI());
        check(errors, "cryptographic verification (CV)", bbb.getCV());
        check(errors, "signature acceptance validation (SAV)", bbb.getSAV());
        return errors;
    }

    static void check(List<String> errors, String name, XmlConstraintsConclusion block) {
        if (block == null) {
            errors.add(name + ": not run");
            return;
        }
        Indication ind = block.getConclusion().getIndication();
        if (ind != Indication.PASSED) {
            errors.add(name + ": " + ind + " " + block.getConclusion().getSubIndication()
                    + " " + block.getConclusion().getErrors());
        }
    }

    static void sign(String p12, String password, String docPath, String outDir, String name, boolean pss,
            boolean en319132) throws Exception {
        DSSDocument doc = new FileDocument(docPath);
        try (Pkcs12SignatureToken token = new Pkcs12SignatureToken(new File(p12),
                new KeyStore.PasswordProtection(password.toCharArray()))) {
            DSSPrivateKeyEntry key = token.getKeys().get(0);
            CertificateToken cert = key.getCertificate();

            XAdESSignatureParameters xp = new XAdESSignatureParameters();
            xp.setSignatureLevel(SignatureLevel.XAdES_BASELINE_B);
            xp.setSignaturePackaging(SignaturePackaging.ENVELOPED);
            xp.setDigestAlgorithm(DigestAlgorithm.SHA256);
            xp.setSigningCertificate(cert);
            xp.setCertificateChain(key.getCertificateChain());
            xp.setXPathLocationString(EXTENSION_CONTENT);
            if (pss) {
                xp.setEncryptionAlgorithm(EncryptionAlgorithm.RSASSA_PSS);
            }
            String prefix = "dss-en319132-";
            if (!en319132) {
                prefix = "dss-ubltr-";
                xp.setEn319132(false);
                DSSReference ref = new DSSReference();
                ref.setId("r-" + xp.getDeterministicId() + "-1");
                ref.setUri("");
                ref.setContents(doc);
                ref.setDigestMethodAlgorithm(DigestAlgorithm.SHA256);
                ref.setTransforms(List.of(new EnvelopedSignatureTransform()));
                xp.setReferences(List.of(ref));
            }

            XAdESService xs = new XAdESService(new CommonCertificateVerifier());
            ToBeSigned tbs = xs.getDataToSign(doc, xp);
            SignatureValue sv = token.sign(tbs, xp.getSignatureAlgorithm(), key);
            File out = new File(outDir, prefix + name + ".xml");
            xs.signDocument(doc, xp, sv).save(out.getPath());
            System.out.println("wrote " + out);
        }
    }
}
