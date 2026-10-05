package freeradius

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/CiscoLearning/cml-docker-containers/tools/service-provisioner/internal/app"
)

func TestGenerateWritesDebugMarker(t *testing.T) {
	for _, tc := range []struct {
		name  string
		debug bool
		want  string
	}{
		{"enabled", true, "enabled\n"},
		{"disabled by default", false, "disabled\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := `{"clients":[],"users":[],"authentication":{"mode":"local-pap"},"debug":` + strconv.FormatBool(tc.debug) + `}`
			d := t.TempDir()
			if err := runGenerate(input, d); err != nil {
				t.Fatal(err)
			}
			got, err := os.ReadFile(filepath.Join(d, "cml-debug"))
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != tc.want {
				t.Fatalf("marker = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestGeneratePAPOutputOrdering(t *testing.T) {
	p := `{"clients":[],"users":[{"username":"alice","password":"pw","replyAttrSetRefs":["first","second"],"replyAttrs":[{"attribute":"Reply-Message","operator":"+=","value":"inline"}]}],"replyAttrSets":[{"id":"first","label":"","attrs":[{"attribute":"Reply-Message","operator":"+=","value":"one"}]},{"id":"second","label":"","attrs":[{"attribute":"Reply-Message","operator":"+=","value":"two"}]}],"authentication":{"mode":"local-pap"}}`
	got := generateJSON(t, p)
	want := "alice Cleartext-Password := \"pw\"\n\tReply-Message += \"one\"\n\tReply-Message += \"two\"\n\tReply-Message += \"inline\"\n"
	if got != want {
		t.Fatalf("authorize = %q, want %q", got, want)
	}
}

func TestGenerateCheckOrderingAndOperators(t *testing.T) {
	p := `{"clients":[],"users":[{"username":"alice","password":"pw","checkAttrSetRefs":["first"],"checkAttrs":[{"attribute":"User-Name","operator":":=","value":"alice"}]}],"checkAttrSets":[{"id":"first","label":"","attrs":[{"attribute":"NAS-Port-Type","operator":"!=","value":"Wireless-802.11"}]}],"authentication":{"mode":"local-pap"}}`
	got := generateJSON(t, p)
	want := "alice NAS-Port-Type != \"Wireless-802.11\", User-Name := \"alice\", Cleartext-Password := \"pw\"\n"
	if got != want {
		t.Fatalf("authorize = %q, want %q", got, want)
	}
}

func TestGenerateRejectsContextSpecificAVPOperators(t *testing.T) {
	for _, input := range []string{
		`{"clients":[],"users":[{"username":"a","password":"p","checkAttrs":[{"attribute":"User-Name","operator":"+=","value":"a"}]}],"authentication":{"mode":"local-pap"}}`,
		`{"clients":[],"users":[{"username":"a","password":"p","replyAttrs":[{"attribute":"Reply-Message","operator":"==","value":"x"}]}],"authentication":{"mode":"local-pap"}}`,
	} {
		if err := generateErr(t, input); err == nil {
			t.Fatal("expected context-specific validation error")
		}
	}
}

func TestGenerateRejectsBareAndExplicitHostDuplicate(t *testing.T) {
	input := `{"clients":[{"id":"bare","address":"192.0.2.1","secret":"s"},{"id":"explicit","address":"192.0.2.1/32","secret":"s"}],"users":[],"authentication":{"mode":"local-pap"}}`
	if err := generateErr(t, input); err == nil || !strings.Contains(err.Error(), "duplicate client address") {
		t.Fatalf("error = %v, want duplicate client address", err)
	}
}

func TestGenerateSupportsIPv6ClientAddresses(t *testing.T) {
	input := `{"clients":[{"id":"host","address":"2001:db8::1","secret":"s"},{"id":"network","address":"2001:db8:1::/48","secret":"s"}],"users":[],"authentication":{"mode":"local-pap"}}`
	d := t.TempDir()
	if err := runGenerate(input, d); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(d, "clients.conf"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(got)
	if !strings.Contains(text, "ipaddr = 2001:db8::1") || !strings.Contains(text, "ipaddr = 2001:db8:1::/48") {
		t.Fatalf("clients.conf missing IPv6 addresses: %q", text)
	}
}

func TestGenerateRejectsNormalizedIPv6ClientDuplicate(t *testing.T) {
	input := `{"clients":[{"id":"bare","address":"2001:DB8::1","secret":"s"},{"id":"explicit","address":"2001:db8::1/128","secret":"s"}],"users":[],"authentication":{"mode":"local-pap"}}`
	if err := generateErr(t, input); err == nil || !strings.Contains(err.Error(), "duplicate client address") {
		t.Fatalf("error = %v, want duplicate client address", err)
	}
}

func TestGenerateQuotesClientSecretAndRejectsControlText(t *testing.T) {
	input := `{"clients":[{"id":"router","address":"192.0.2.1","secret":"a\\b\"c"}],"users":[],"authentication":{"mode":"local-pap"}}`
	d := t.TempDir()
	if err := runGenerate(input, d); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(d, "clients.conf"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), `secret = "a\\b\"c"`) {
		t.Fatalf("clients.conf does not safely quote secret: %q", got)
	}
	for _, field := range []string{"secret", "username", "password", "value", "address", "id"} {
		var input string
		switch field {
		case "secret":
			input = `{"clients":[{"id":"c","address":"192.0.2.1","secret":"bad\nsecret"}],"users":[],"authentication":{"mode":"local-pap"}}`
		case "username":
			input = `{"clients":[],"users":[{"username":"bad\nname","password":"p"}],"authentication":{"mode":"local-pap"}}`
		case "password":
			input = `{"clients":[],"users":[{"username":"name","password":"bad\npass"}],"authentication":{"mode":"local-pap"}}`
		case "value":
			input = `{"clients":[],"users":[{"username":"name","password":"p","replyAttrs":[{"attribute":"Reply-Message","operator":"+=","value":"bad\nvalue"}]}],"authentication":{"mode":"local-pap"}}`
		case "address":
			input = `{"clients":[{"id":"c","address":"192.0.2.1\n","secret":"s"}],"users":[],"authentication":{"mode":"local-pap"}}`
		case "id":
			input = `{"clients":[{"id":"c\n","address":"192.0.2.1","secret":"s"}],"users":[],"authentication":{"mode":"local-pap"}}`
		}
		if err := generateErr(t, input); err == nil {
			t.Fatalf("expected control character rejection for %s", field)
		}
	}
}

func TestGenerateRejectsMissingInnerTunnelAnchor(t *testing.T) {
	d := t.TempDir()
	if err := os.MkdirAll(filepath.Join(d, "sites-enabled"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(d, "sites-enabled/inner-tunnel"), []byte("server {}\n"), 0644); err != nil {
		t.Fatal(err)
	}
	ca, cert, key := certificateFixture(t, "radius.example")
	input := `{"clients":[],"users":[],"authentication":{"mode":"peap-mschapv2","peap":{"serverName":"radius.example","caCertificatePem":` + quoteJSON(ca) + `,"serverCertificatePem":` + quoteJSON(cert) + `,"serverPrivateKeyPem":` + quoteJSON(key) + `}}}`
	if err := runGenerate(input, d); err == nil || !strings.Contains(err.Error(), "anchor") {
		t.Fatalf("error = %v", err)
	}
}

func TestGenerateRejectsInvalidReferenceAndValue(t *testing.T) {
	cases := []string{
		`{"clients":[],"users":[{"username":"a","password":"p","replyAttrSetRefs":["missing"]}],"authentication":{"mode":"local-pap"}}`,
		`{"clients":[],"users":[{"username":"a","password":"p","checkAttrSetRefs":["missing"]}],"authentication":{"mode":"local-pap"}}`,
		`{"clients":[],"users":[{"username":"a","password":"p","replyAttrs":[{"attribute":"Reply-Message","operator":"+=","value":""}]}],"authentication":{"mode":"local-pap"}}`,
	}
	for _, input := range cases {
		if err := generateErr(t, input); err == nil {
			t.Fatal("expected validation error")
		}
	}
}

func TestGenerateRejectsIncompletePEAP(t *testing.T) {
	input := `{"clients":[],"users":[],"authentication":{"mode":"peap-mschapv2","peap":{"serverName":"radius.example"}}}`
	if err := generateErr(t, input); err == nil || !strings.Contains(err.Error(), "incomplete PEAP") {
		t.Fatalf("error = %v", err)
	}
}

func TestGenerateRejectsInvalidAndMismatchedPEMKey(t *testing.T) {
	invalid := `{"clients":[],"users":[],"authentication":{"mode":"peap-mschapv2","peap":{"serverName":"radius.example","caCertificatePem":"bad","serverCertificatePem":"bad","serverPrivateKeyPem":"bad"}}}`
	if err := generateErr(t, invalid); err == nil || !strings.Contains(err.Error(), "invalid CA") {
		t.Fatalf("error = %v", err)
	}
	ca, cert, _ := certificateFixture(t, "radius.example")
	otherKey := newKeyPEM(t)
	mismatch := `{"clients":[],"users":[],"authentication":{"mode":"peap-mschapv2","peap":{"serverName":"radius.example","caCertificatePem":` + quoteJSON(ca) + `,"serverCertificatePem":` + quoteJSON(cert) + `,"serverPrivateKeyPem":` + quoteJSON(otherKey) + `}}}`
	if err := generateErr(t, mismatch); err == nil || !strings.Contains(err.Error(), "do not match") {
		t.Fatalf("error = %v", err)
	}
}

func TestGenerateRejectsCertificateWithoutSAN(t *testing.T) {
	ca, cert, key := certificateFixture(t, "other.example")
	input := `{"clients":[],"users":[],"authentication":{"mode":"peap-mschapv2","peap":{"serverName":"radius.example","caCertificatePem":` + quoteJSON(ca) + `,"serverCertificatePem":` + quoteJSON(cert) + `,"serverPrivateKeyPem":` + quoteJSON(key) + `}}}`
	if err := generateErr(t, input); err == nil || !strings.Contains(err.Error(), "certificate SAN") {
		t.Fatalf("error = %v", err)
	}
}

func generateJSON(t *testing.T, input string) string {
	t.Helper()
	d := t.TempDir()
	if err := runGenerate(input, d); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(d, "mods-config/files/authorize"))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
func generateErr(t *testing.T, input string) error {
	t.Helper()
	return runGenerate(input, t.TempDir())
}
func runGenerate(input, d string) error {
	var p app.Provision
	if err := json.Unmarshal([]byte(input), &p); err != nil {
		return err
	}
	return (Renderer{}).Generate(p, d)
}

func quoteJSON(s string) string { b, _ := json.Marshal(s); return string(b) }
func certificateFixture(t *testing.T, name string) (string, string, string) {
	t.Helper()
	key := newKey(t)
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: name}, DNSNames: []string{name}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), KeyUsage: x509.KeyUsageDigitalSignature}
	der, _ := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	cert := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	ca := cert
	return string(ca), string(cert), string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)}))
}
func newKey(t *testing.T) *rsa.PrivateKey {
	t.Helper()
	k, e := rsa.GenerateKey(rand.Reader, 1024)
	if e != nil {
		t.Fatal(e)
	}
	return k
}
func newKeyPEM(t *testing.T) string {
	return string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(newKey(t))}))
}
