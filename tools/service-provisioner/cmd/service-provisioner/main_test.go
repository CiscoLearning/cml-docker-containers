package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestGenerateFreeRADIUSDefaultProvision(t *testing.T) {
	t.Parallel()

	tempDir := t.TempDir()
	inputPath := filepath.Join(tempDir, "provision.json")
	input := `{"provisioningVersion":1,"clients":[],"users":[],"replyAttrSets":[],"checkAttrSets":[],"authentication":{"mode":"local-pap"}}`
	if err := os.WriteFile(inputPath, []byte(input), 0o644); err != nil {
		t.Fatal(err)
	}

	outputDir := filepath.Join(tempDir, "generated")
	if err := run(
		[]string{"generate", "--service", "freeradius", "--input", inputPath, "--output-dir", outputDir},
		&bytes.Buffer{},
		&bytes.Buffer{},
	); err != nil {
		t.Fatalf("run() error = %v", err)
	}
	if _, err := os.Stat(filepath.Join(outputDir, "clients.conf")); err != nil {
		t.Fatalf("generated clients.conf: %v", err)
	}
}

func TestValidateAcceptsValidInputWithoutOutputDir(t *testing.T) {
	t.Parallel()

	tempDir := t.TempDir()
	inputPath := filepath.Join(tempDir, "provision.json")
	input := `{"provisioningVersion":1,"interfaces":["eth1"],"dns":{}}`
	if err := os.WriteFile(inputPath, []byte(input), 0o644); err != nil {
		t.Fatal(err)
	}

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	err := run([]string{"validate", "--service", "dnsmasq", "--input", inputPath}, &stdout, &stderr)
	if err != nil {
		t.Fatalf("run() error = %v; stderr = %s", err, stderr.String())
	}
	if got, want := stdout.String(), "validated dnsmasq provisioning\n"; got != want {
		t.Errorf("stdout = %q, want %q", got, want)
	}
	if _, err := os.Stat(filepath.Join(tempDir, "generated")); !os.IsNotExist(err) {
		t.Errorf("validate created output directory: %v", err)
	}
}

func TestValidateAcceptsDHCPv4SchemaSliceWithoutOutputDir(t *testing.T) {
	t.Parallel()

	tempDir := t.TempDir()
	inputPath := filepath.Join(tempDir, "provision.json")
	input := `{
  "provisioningVersion": 1,
  "interfaces": ["eth0", "eth1"],
  "dns": {},
  "dhcp": {
    "authoritative": true,
    "pools": [{
      "id": "users",
      "interface": "eth1",
      "subnet": "192.0.2.0/24",
      "start": "192.0.2.100",
      "end": "192.0.2.200",
      "leaseTime": "12h",
      "options": {
        "routers": ["192.0.2.1"],
        "dnsServers": ["192.0.2.53"],
        "domainSearch": ["lab.example"],
        "ntpServers": ["192.0.2.123"],
        "classlessStaticRoutes": [{"destination": "198.51.100.0/24", "gateway": "192.0.2.1"}]
      }
    }],
    "reservations": [{
      "id": "router",
      "macAddress": "52:54:00:12:34:56",
      "address": "192.0.2.10",
      "hostname": "router.lab.example",
      "leaseTime": "infinite"
    }]
  }
}`
	if err := os.WriteFile(inputPath, []byte(input), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := run([]string{"validate", "--service", "dnsmasq", "--input", inputPath}, &bytes.Buffer{}, &bytes.Buffer{}); err != nil {
		t.Fatalf("run() error = %v", err)
	}
}

func TestValidateRejectsDHCPReservationWithBothIdentifiers(t *testing.T) {
	t.Parallel()

	tempDir := t.TempDir()
	inputPath := filepath.Join(tempDir, "provision.json")
	input := `{
  "provisioningVersion": 1,
  "interfaces": ["eth1"],
  "dns": {},
  "dhcp": {
    "pools": [{"id": "users", "interface": "eth1", "subnet": "192.0.2.0/24", "start": "192.0.2.100", "end": "192.0.2.200", "leaseTime": "12h"}],
    "reservations": [{"id": "router", "macAddress": "52:54:00:12:34:56", "clientId": "router", "address": "192.0.2.10"}]
  }
}`
	if err := os.WriteFile(inputPath, []byte(input), 0o644); err != nil {
		t.Fatal(err)
	}

	err := run([]string{"validate", "--service", "dnsmasq", "--input", inputPath}, &bytes.Buffer{}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "oneOf") {
		t.Errorf("run() error = %v, want DHCP reservation oneOf validation failure", err)
	}
}

func TestValidateRejectsInvalidInputWithoutWriting(t *testing.T) {
	t.Parallel()

	tempDir := t.TempDir()
	inputPath := filepath.Join(tempDir, "provision.json")
	if err := os.WriteFile(inputPath, []byte(`{"provisioningVersion":1,"interfaces":["eth1"],"dns":{"unexpected":true}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	outputDir := filepath.Join(tempDir, "generated")
	err := run([]string{"validate", "--service", "dnsmasq", "--input", inputPath}, &bytes.Buffer{}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "additional properties 'unexpected' not allowed") {
		t.Errorf("run() error = %v", err)
	}
	if _, statErr := os.Stat(outputDir); !os.IsNotExist(statErr) {
		t.Errorf("output directory exists after validation failure: %v", statErr)
	}
}

func TestCommandArgumentBehavior(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		args []string
		want string
	}{
		{name: "unknown command", args: []string{"inspect"}, want: `unknown command "inspect"`},
		{name: "missing input", args: []string{"validate", "--service", "dnsmasq"}, want: "--service and --input are required"},
		{name: "generate requires output", args: []string{"generate", "--service", "dnsmasq", "--input", "input.json"}, want: "--output-dir is required for generate"},
		{name: "unexpected argument", args: []string{"validate", "--service", "dnsmasq", "--input", "input.json", "extra"}, want: "unexpected arguments: [extra]"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			err := run(testCase.args, &bytes.Buffer{}, &bytes.Buffer{})
			if err == nil || !strings.Contains(err.Error(), testCase.want) {
				t.Errorf("run() error = %v, want containing %q", err, testCase.want)
			}
		})
	}
}

func TestSchemaEmbedTargetAndContainerLinkAreValid(t *testing.T) {
	t.Parallel()

	_, sourceFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	root := filepath.Clean(filepath.Join(filepath.Dir(sourceFile), "..", "..", "..", ".."))
	for _, service := range []string{"dnsmasq", "freeradius"} {
		t.Run(service, func(t *testing.T) {
			embedTarget := filepath.Join(root, "tools", "service-provisioner", "internal", "schema", service+".json")
			containerSchema := filepath.Join(root, "containers", service+"-ng", "schema.json")
			info, err := os.Lstat(embedTarget)
			if err != nil {
				t.Fatal(err)
			}
			if info.Mode()&os.ModeSymlink != 0 {
				t.Fatalf("embed target is a symlink: %s", embedTarget)
			}

			linkInfo, err := os.Lstat(containerSchema)
			if err != nil {
				t.Fatal(err)
			}
			if linkInfo.Mode()&os.ModeSymlink != 0 {
				t.Fatalf("container schema is a symlink: %s", containerSchema)
			}
			containerSchemaBytes, err := os.ReadFile(containerSchema)
			if err != nil {
				t.Fatal(err)
			}
			embedSchemaBytes, err := os.ReadFile(embedTarget)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(containerSchemaBytes, embedSchemaBytes) {
				t.Fatalf("container and embedded schemas differ")
			}

			nodeDefinitionPath := filepath.Join(root, "containers", service+"-ng", "node-definition")
			nodeDefinition, err := os.ReadFile(nodeDefinitionPath)
			if err != nil {
				t.Fatalf("read node-definition: %v", err)
			}
			nodeSchema, err := extractNodeSchema(nodeDefinition)
			if err != nil {
				t.Fatalf("extract schema.json from node-definition: %v", err)
			}
			if !bytes.Equal(nodeSchema, containerSchemaBytes) {
				t.Fatalf("inline node-definition schema differs from canonical schema")
			}
		})
	}
}

func extractNodeSchema(nodeDefinition []byte) ([]byte, error) {
	const startMarker = "      - name: schema.json\n        editable: false\n        content: |\n"
	const endMarker = "      - name: provision.json\n"
	start := bytes.Index(nodeDefinition, []byte(startMarker))
	if start < 0 {
		return nil, fmt.Errorf("cannot locate schema.json entry")
	}
	start += len(startMarker)
	end := bytes.Index(nodeDefinition[start:], []byte(endMarker))
	if end < 0 {
		return nil, fmt.Errorf("cannot locate provision.json entry")
	}
	end += start
	const contentIndent = "          "
	var schema bytes.Buffer
	for _, line := range bytes.Split(nodeDefinition[start:end], []byte("\n")) {
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		if !bytes.HasPrefix(line, []byte(contentIndent)) {
			return nil, fmt.Errorf("schema.json content has unexpected indentation")
		}
		schema.Write(bytes.TrimPrefix(line, []byte(contentIndent)))
		schema.WriteByte('\n')
	}
	return schema.Bytes(), nil
}

func TestGenerateWritesCanonicalProvision(t *testing.T) {
	t.Parallel()

	tempDir := t.TempDir()
	inputPath := filepath.Join(tempDir, "provision.json")
	input := `{
  "provisioningVersion": 1,
  "interfaces": ["eth1"],
  "dns": {
    "bogusPrivate": true,
    "cacheSize": 150,
    "domain": "lab.example",
    "domainNeeded": true,
    "expandHosts": true,
    "localRecords": [{"name": "router.lab.example", "aliases": ["router"], "addresses": ["192.0.2.1"]}],
    "upstreams": [{"address": "1.1.1.1"}]
  }
}`
	if err := os.WriteFile(inputPath, []byte(input), 0o644); err != nil {
		t.Fatal(err)
	}

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	outputDir := filepath.Join(tempDir, "generated")
	err := run(
		[]string{"generate", "--service", "dnsmasq", "--input", inputPath, "--output-dir", outputDir},
		&stdout,
		&stderr,
	)
	if err != nil {
		t.Fatalf("run() error = %v; stderr = %s", err, stderr.String())
	}

	got, err := os.ReadFile(filepath.Join(outputDir, "dnsmasq.conf"))
	if err != nil {
		t.Fatal(err)
	}
	want := "# Generated by service-provisioner; do not edit.\ninterface=eth1\nbind-interfaces\ndomain-needed\nbogus-priv\nexpand-hosts\ndomain=lab.example\nlocal=/lab.example/\nno-hosts\ncache-size=150\nserver=1.1.1.1\nhost-record=router.lab.example,router,192.0.2.1\n"
	if string(got) != want {
		t.Errorf("generated JSON = %q, want %q", got, want)
	}
	if !strings.Contains(stdout.String(), "generated dnsmasq configuration") {
		t.Errorf("stdout = %q", stdout.String())
	}
}

func TestGenerateDebugLogging(t *testing.T) {
	t.Parallel()

	tempDir := t.TempDir()
	inputPath := filepath.Join(tempDir, "provision.json")
	input := `{"provisioningVersion":1,"interfaces":["eth2","eth1"],"debug":true,"dns":{}}`
	if err := os.WriteFile(inputPath, []byte(input), 0o644); err != nil {
		t.Fatal(err)
	}
	outputDir := filepath.Join(tempDir, "generated")
	if err := run([]string{"generate", "--service", "dnsmasq", "--input", inputPath, "--output-dir", outputDir}, &bytes.Buffer{}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	generated, err := os.ReadFile(filepath.Join(outputDir, "dnsmasq.conf"))
	if err != nil {
		t.Fatal(err)
	}
	want := "# Generated by service-provisioner; do not edit.\ninterface=eth1\ninterface=eth2\nbind-interfaces\nno-resolv\nno-hosts\nlog-queries\nlog-dhcp\n"
	if got := string(generated); got != want {
		t.Errorf("generated config = %q, want %q", got, want)
	}
}

func TestGenerateCacheSizeZeroDisablesCaching(t *testing.T) {
	t.Parallel()

	tempDir := t.TempDir()
	inputPath := filepath.Join(tempDir, "provision.json")
	if err := os.WriteFile(inputPath, []byte(`{"provisioningVersion":1,"interfaces":["eth1"],"dns":{"cacheSize":0}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	outputDir := filepath.Join(tempDir, "generated")
	if err := run([]string{"generate", "--service", "dnsmasq", "--input", inputPath, "--output-dir", outputDir}, &bytes.Buffer{}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}

	generated, err := os.ReadFile(filepath.Join(outputDir, "dnsmasq.conf"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(generated), "cache-size=0\n") {
		t.Errorf("generated config = %q, want cache-size=0", generated)
	}
}

func TestGenerateOmitsCacheSizeWhenUnset(t *testing.T) {
	t.Parallel()

	tempDir := t.TempDir()
	inputPath := filepath.Join(tempDir, "provision.json")
	if err := os.WriteFile(inputPath, []byte(`{"provisioningVersion":1,"interfaces":["eth1"],"dns":{}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	outputDir := filepath.Join(tempDir, "generated")
	if err := run([]string{"generate", "--service", "dnsmasq", "--input", inputPath, "--output-dir", outputDir}, &bytes.Buffer{}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}

	generated, err := os.ReadFile(filepath.Join(outputDir, "dnsmasq.conf"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(generated), "cache-size=") {
		t.Errorf("generated config = %q, did not expect cache-size", generated)
	}
}

func TestGenerateRejectsMissingOrUnknownVersion(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		input string
		want  string
	}{
		{name: "missing", input: `{}`, want: "provisioningVersion is required"},
		{name: "unknown", input: `{"provisioningVersion":2}`, want: "unsupported provisioningVersion 2"},
		{name: "wrong type", input: `{"provisioningVersion":"1"}`, want: "provisioningVersion must be an integer"},
		{name: "decimal", input: `{"provisioningVersion":1.5}`, want: "provisioningVersion must be an integer"},
		{name: "not object", input: `[]`, want: "provisioning document must be an object"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			tempDir := t.TempDir()
			inputPath := filepath.Join(tempDir, "provision.json")
			if err := os.WriteFile(inputPath, []byte(testCase.input), 0o644); err != nil {
				t.Fatal(err)
			}

			err := run(
				[]string{"generate", "--service", "dnsmasq", "--input", inputPath, "--output-dir", filepath.Join(tempDir, "generated")},
				&bytes.Buffer{},
				&bytes.Buffer{},
			)
			if err == nil || !strings.Contains(err.Error(), testCase.want) {
				t.Errorf("run() error = %v, want containing %q", err, testCase.want)
			}
		})
	}
}

func TestGenerateRejectsInvalidFreeRADIUSClientAddress(t *testing.T) {
	t.Parallel()

	tempDir := t.TempDir()
	inputPath := filepath.Join(tempDir, "provision.json")
	input := `{"provisioningVersion":1,"clients":[{"id":"router","address":"999.999.999.999","secret":"test"}],"users":[],"authentication":{"mode":"local-pap"}}`
	if err := os.WriteFile(inputPath, []byte(input), 0o644); err != nil {
		t.Fatal(err)
	}

	err := run(
		[]string{"generate", "--service", "freeradius", "--input", inputPath, "--output-dir", filepath.Join(tempDir, "generated")},
		&bytes.Buffer{},
		&bytes.Buffer{},
	)
	if err == nil || !strings.Contains(err.Error(), "not valid ipv4") {
		t.Errorf("run() error = %v, want invalid IPv4 validation failure", err)
	}
}

func TestGenerateRejectsInvalidDNSValues(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		input string
		want  string
	}{
		{name: "missing interface", input: `{"provisioningVersion":1,"dns":{}}`, want: "missing property 'interfaces'"},
		{name: "invalid upstream", input: `{"provisioningVersion":1,"interfaces":["eth1"],"dns":{"upstreams":[{"address":"not-an-ip"}]}}`, want: "not valid ipv4"},
		{name: "invalid local record", input: `{"provisioningVersion":1,"interfaces":["eth1"],"dns":{"localRecords":[{"name":"router","addresses":["not-an-ip"]}]}}`, want: "not valid"},
		{name: "unknown property", input: `{"provisioningVersion":1,"interfaces":["eth1"],"dns":{"unexpected":true}}`, want: "additional properties 'unexpected' not allowed"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			tempDir := t.TempDir()
			inputPath := filepath.Join(tempDir, "provision.json")
			if err := os.WriteFile(inputPath, []byte(testCase.input), 0o644); err != nil {
				t.Fatal(err)
			}
			outputDir := filepath.Join(tempDir, "generated")
			err := run(
				[]string{"generate", "--service", "dnsmasq", "--input", inputPath, "--output-dir", outputDir},
				&bytes.Buffer{},
				&bytes.Buffer{},
			)
			if err == nil || !strings.Contains(err.Error(), testCase.want) {
				t.Errorf("run() error = %v, want containing %q", err, testCase.want)
			}
			if _, statErr := os.Stat(outputDir); !os.IsNotExist(statErr) {
				t.Errorf("output directory exists after schema failure: %v", statErr)
			}
		})
	}
}

func TestGenerateAcceptsIPv6DNSValues(t *testing.T) {
	t.Parallel()

	tempDir := t.TempDir()
	inputPath := filepath.Join(tempDir, "provision.json")
	input := `{"provisioningVersion":1,"interfaces":["eth1"],"dns":{"upstreams":[{"address":"2001:db8::1"}],"localRecords":[{"name":"router","aliases":["gw"],"addresses":["2001:db8::2"]}]}}`
	if err := os.WriteFile(inputPath, []byte(input), 0o644); err != nil {
		t.Fatal(err)
	}
	outputDir := filepath.Join(tempDir, "generated")
	if err := run([]string{"generate", "--service", "dnsmasq", "--input", inputPath, "--output-dir", outputDir}, &bytes.Buffer{}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	generated, err := os.ReadFile(filepath.Join(outputDir, "dnsmasq.conf"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"server=2001:db8::1", "no-hosts", "host-record=router,gw,2001:db8::2"} {
		if !strings.Contains(string(generated), want) {
			t.Errorf("generated config = %q, want %q", generated, want)
		}
	}
}

func TestGenerateRejectsTrailingJSON(t *testing.T) {
	t.Parallel()

	tempDir := t.TempDir()
	inputPath := filepath.Join(tempDir, "provision.json")
	if err := os.WriteFile(inputPath, []byte(`{"provisioningVersion":1} {}`), 0o644); err != nil {
		t.Fatal(err)
	}

	err := run(
		[]string{"generate", "--service", "dnsmasq", "--input", inputPath, "--output-dir", filepath.Join(tempDir, "generated")},
		&bytes.Buffer{},
		&bytes.Buffer{},
	)
	if err == nil || !strings.Contains(err.Error(), "multiple JSON values") {
		t.Errorf("run() error = %v, want multiple JSON values", err)
	}
}

func TestGenerateDHCPv4WritesConfiguration(t *testing.T) {
	t.Parallel()
	tempDir := t.TempDir()
	inputPath := filepath.Join(tempDir, "provision.json")
	input := `{"provisioningVersion":1,"interfaces":["eth1"],"dns":{},"dhcp":{"authoritative":true,"pools":[{"id":"users","interface":"eth1","subnet":"192.0.2.0/24","start":"192.0.2.100","end":"192.0.2.200","leaseTime":"12h","options":{"routers":["192.0.2.1"],"dnsServers":["192.0.2.53"],"domainSearch":["lab.example"],"ntpServers":["192.0.2.123"],"classlessStaticRoutes":[{"destination":"198.51.100.0/24","gateway":"192.0.2.1"}]} }],"reservations":[{"id":"router","clientId":"router-1","address":"192.0.2.10","hostname":"router.lab.example","leaseTime":"infinite"}]}}`
	if err := os.WriteFile(inputPath, []byte(input), 0o644); err != nil {
		t.Fatal(err)
	}
	outputDir := filepath.Join(tempDir, "generated")
	if err := run([]string{"generate", "--service", "dnsmasq", "--input", inputPath, "--output-dir", outputDir}, &bytes.Buffer{}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(outputDir, "dnsmasq.conf"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"dhcp-authoritative", "dhcp-range=set:pool-users,192.0.2.100,192.0.2.200,255.255.255.0,12h", "dhcp-host=id:router-1,router.lab.example,192.0.2.10,infinite", "dhcp-option=tag:pool-users,option:router,192.0.2.1"} {
		if !strings.Contains(string(got), want) {
			t.Errorf("generated config missing %q:\n%s", want, got)
		}
	}
}

func TestGenerateRejectsNonContainerInterfaceName(t *testing.T) {
	t.Parallel()
	tempDir := t.TempDir()
	inputPath := filepath.Join(tempDir, "provision.json")
	input := `{"provisioningVersion":1,"interfaces":["ens3"],"dns":{}}`
	if err := os.WriteFile(inputPath, []byte(input), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"generate", "--service", "dnsmasq", "--input", inputPath, "--output-dir", filepath.Join(tempDir, "generated")}, &bytes.Buffer{}, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "does not match pattern '^eth[0-9]+$'") {
		t.Fatalf("run() error = %v, want container interface validation error", err)
	}
}

func TestGenerateAcceptsEmptyDHCPWithoutDirectives(t *testing.T) {
	t.Parallel()
	tempDir := t.TempDir()
	inputPath := filepath.Join(tempDir, "provision.json")
	input := `{"provisioningVersion":1,"interfaces":["eth1"],"dns":{},"dhcp":{"pools":[],"reservations":[],"options":{}}}`
	if err := os.WriteFile(inputPath, []byte(input), 0o644); err != nil {
		t.Fatal(err)
	}
	outputDir := filepath.Join(tempDir, "generated")
	if err := run([]string{"generate", "--service", "dnsmasq", "--input", inputPath, "--output-dir", outputDir}, &bytes.Buffer{}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(outputDir, "dnsmasq.conf"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(got), "dhcp-") {
		t.Errorf("empty DHCP block emitted directives:\n%s", got)
	}
}

func TestGenerateRejectsGlobalDHCPOptionsWithoutPools(t *testing.T) {
	t.Parallel()
	tempDir := t.TempDir()
	inputPath := filepath.Join(tempDir, "provision.json")
	input := `{"provisioningVersion":1,"interfaces":["eth1"],"dns":{},"dhcp":{"options":{"dnsServers":["192.0.2.53"]}}}`
	if err := os.WriteFile(inputPath, []byte(input), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"generate", "--service", "dnsmasq", "--input", inputPath, "--output-dir", filepath.Join(tempDir, "generated")}, &bytes.Buffer{}, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "missing property 'pools'") {
		t.Fatalf("run() error = %v, want global options pool error, got %v", err, err)
	}
}

func TestGenerateDHCPv4WritesGlobalOptionsOnceAcrossPools(t *testing.T) {
	t.Parallel()
	tempDir := t.TempDir()
	inputPath := filepath.Join(tempDir, "provision.json")
	input := `{"provisioningVersion":1,"interfaces":["eth1","eth2"],"dns":{},"dhcp":{"options":{"dnsServers":["192.0.2.53"]},"pools":[{"id":"users","interface":"eth1","subnet":"192.0.2.0/24","start":"192.0.2.100","end":"192.0.2.110","leaseTime":"12h","options":{"routers":["192.0.2.1"]}},{"id":"guests","interface":"eth2","subnet":"198.51.100.0/24","start":"198.51.100.100","end":"198.51.100.110","leaseTime":"12h","options":{"routers":["198.51.100.1"]}}]}}`
	if err := os.WriteFile(inputPath, []byte(input), 0o644); err != nil {
		t.Fatal(err)
	}
	outputDir := filepath.Join(tempDir, "generated")
	if err := run([]string{"generate", "--service", "dnsmasq", "--input", inputPath, "--output-dir", outputDir}, &bytes.Buffer{}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(outputDir, "dnsmasq.conf"))
	if err != nil {
		t.Fatal(err)
	}
	config := string(got)
	for _, want := range []string{
		"dhcp-option=option:dns-server,192.0.2.53",
		"dhcp-option=tag:pool-users,option:router,192.0.2.1",
		"dhcp-option=tag:pool-guests,option:router,198.51.100.1",
	} {
		if strings.Count(config, want) != 1 {
			t.Errorf("generated config contains %d copies of %q, want exactly one:\n%s", strings.Count(config, want), want, config)
		}
	}
}

func TestGenerateRejectsDuplicateDHCPReservationIDs(t *testing.T) {
	t.Parallel()
	tempDir := t.TempDir()
	inputPath := filepath.Join(tempDir, "provision.json")
	input := `{"provisioningVersion":1,"interfaces":["eth1"],"dns":{},"dhcp":{"pools":[{"id":"users","interface":"eth1","subnet":"192.0.2.0/24","start":"192.0.2.100","end":"192.0.2.110","leaseTime":"12h"}],"reservations":[{"id":"duplicate","macAddress":"52:54:00:12:34:56","address":"192.0.2.10"},{"id":"duplicate","clientId":"client-2","address":"192.0.2.11"}]}}`
	if err := os.WriteFile(inputPath, []byte(input), 0o644); err != nil {
		t.Fatal(err)
	}
	outputDir := filepath.Join(tempDir, "generated")
	if err := run([]string{"generate", "--service", "dnsmasq", "--input", inputPath, "--output-dir", outputDir}, &bytes.Buffer{}, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "duplicate DHCP reservation id") {
		t.Fatalf("run() error = %v, want duplicate reservation ID error", err)
	}
	if _, statErr := os.Stat(outputDir); !os.IsNotExist(statErr) {
		t.Fatalf("output directory exists after rejection: %v", statErr)
	}
}

func TestGenerateRejectsInvalidDHCPBeforeWriting(t *testing.T) {
	t.Parallel()
	tempDir := t.TempDir()
	inputPath := filepath.Join(tempDir, "provision.json")
	input := `{"provisioningVersion":1,"interfaces":["eth1"],"dns":{},"dhcp":{"pools":[{"id":"users","interface":"eth1","subnet":"192.0.2.0/24","start":"192.0.2.200","end":"192.0.2.100","leaseTime":"12h"}]}}`
	if err := os.WriteFile(inputPath, []byte(input), 0o644); err != nil {
		t.Fatal(err)
	}
	outputDir := filepath.Join(tempDir, "generated")
	if err := run([]string{"generate", "--service", "dnsmasq", "--input", inputPath, "--output-dir", outputDir}, &bytes.Buffer{}, &bytes.Buffer{}); err == nil {
		t.Fatal("expected invalid DHCP range error")
	}
	if _, statErr := os.Stat(outputDir); !os.IsNotExist(statErr) {
		t.Fatalf("output directory exists after rejection: %v", statErr)
	}
}
