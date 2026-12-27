package ca_test

import (
	"crypto"
	"crypto/mldsa"
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/codifystudios/tidefly/internal/plane/models"
	"github.com/codifystudios/tidefly/internal/plane/platform/ca"
	secrets "github.com/codifystudios/tidefly/internal/plane/platform/crypto"
	"github.com/codifystudios/tidefly/internal/renewal"
)

var key = make([]byte, 32)

func fresh(t *testing.T) *gorm.DB {
	t.Helper()
	db := open(t)
	for _, table := range []string{"issued_certificates", "certificate_authorities"} {
		if err := db.Exec("DELETE FROM " + table).Error; err != nil {
			t.Fatal(err)
		}
	}
	return db
}

func initCA(t *testing.T, db *gorm.DB) *ca.Service {
	t.Helper()
	svc := ca.New(db, key)
	if err := svc.Init(); err != nil {
		t.Fatal(err)
	}
	return svc
}

func TestCertificatesUseMLDSA(t *testing.T) {
	svc := initCA(t, fresh(t))
	_, certPEM, keyPEM, err := svc.IssueWorkerCert(uuid.NewString())
	if err != nil {
		t.Fatal(err)
	}
	cert, err := tls.X509KeyPair([]byte(certPEM), []byte(keyPEM))
	if err != nil {
		t.Fatal(err)
	}
	if cert.Leaf.SignatureAlgorithm != x509.MLDSA65 {
		t.Errorf("signature = %s", cert.Leaf.SignatureAlgorithm)
	}
	if _, ok := cert.PrivateKey.(*mldsa.PrivateKey); !ok {
		t.Errorf("key = %T", cert.PrivateKey)
	}
}

func TestClassicCAIsReplaced(t *testing.T) {
	db := fresh(t)

	rsaKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "old"},
		NotBefore: time.Now(), NotAfter: time.Now().Add(time.Hour), IsCA: true, BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &rsaKey.PublicKey, rsaKey)
	if err != nil {
		t.Fatal(err)
	}
	sealed, err := secrets.EncryptString(key, string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})))
	if err != nil {
		t.Fatal(err)
	}
	old := &models.CertificateAuthority{CertPEM: sealed, KeyPEM: "x", Subject: "old", Serial: "1"}
	worker := uuid.NewString()
	cert := &models.IssuedCertificate{
		OwnerType: "worker", OwnerID: worker, CertPEM: "x", KeyPEM: "x", Subject: "w", Serial: "2",
		NotBefore: time.Now(), NotAfter: time.Now().Add(time.Hour),
	}
	for _, v := range []any{old, cert} {
		if err := db.Create(v).Error; err != nil {
			t.Fatal(err)
		}
	}

	svc := initCA(t, db)
	caPEM, err := svc.GetCACertPEM()
	if err != nil {
		t.Fatal(err)
	}
	block, _ := pem.Decode([]byte(caPEM))
	parsed, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	if parsed.SignatureAlgorithm != x509.MLDSA65 {
		t.Errorf("CA signature = %s", parsed.SignatureAlgorithm)
	}
	if valid, err := svc.HasValidCert(worker); err != nil || valid {
		t.Errorf("old certificate still valid: %v, %v", valid, err)
	}
}

func TestVerifyWorkerSignature(t *testing.T) {
	svc := initCA(t, fresh(t))
	worker := uuid.NewString()
	_, certPEM, keyPEM, err := svc.IssueWorkerCert(worker)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := tls.X509KeyPair([]byte(certPEM), []byte(keyPEM))
	if err != nil {
		t.Fatal(err)
	}
	message := renewal.Message(worker, time.Now().Unix())
	signature, err := cert.PrivateKey.(crypto.Signer).Sign(nil, message, crypto.Hash(0))
	if err != nil {
		t.Fatal(err)
	}

	if err := svc.VerifyWorkerSignature(worker, message, signature); err != nil {
		t.Errorf("own signature refused: %v", err)
	}
	if err := svc.VerifyWorkerSignature(uuid.NewString(), message, signature); err == nil {
		t.Error("signature accepted for another worker")
	}
	if err := svc.VerifyWorkerSignature(worker, renewal.Message(worker, 1), signature); err == nil {
		t.Error("signature accepted for another message")
	}
	if err := svc.RevokeWorkerCert(worker, "test"); err != nil {
		t.Fatal(err)
	}
	if err := svc.VerifyWorkerSignature(worker, message, signature); err == nil {
		t.Error("revoked certificate accepted")
	}
}
