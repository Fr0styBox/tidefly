package ca

import (
	"crypto/tls"
	"fmt"
	"sync"
	"time"
)

// PlaneCertificate returns a tls.Config.GetCertificate function that issues the
// certificate of the plane and replaces it before it expires.
func (s *Service) PlaneCertificate(dnsNames []string) func(*tls.ClientHelloInfo) (*tls.Certificate, error) {
	var (
		mu      sync.Mutex
		current *tls.Certificate
	)
	return func(*tls.ClientHelloInfo) (*tls.Certificate, error) {
		mu.Lock()
		defer mu.Unlock()
		if current != nil && time.Until(current.Leaf.NotAfter) > renewBeforeDays*24*time.Hour {
			return current, nil
		}
		_, certPEM, keyPEM, err := s.IssuePlaneCert(dnsNames)
		if err != nil {
			return nil, fmt.Errorf("issue plane cert: %w", err)
		}
		cert, err := tls.X509KeyPair([]byte(certPEM), []byte(keyPEM))
		if err != nil {
			return nil, fmt.Errorf("load plane cert: %w", err)
		}
		current = &cert
		return current, nil
	}
}
