package schema

import (
	_ "embed"
	"encoding/json"
	"fmt"

	"github.com/cisco-open/cml-docker-containers/tools/service-provisioner/internal/app"
	"github.com/santhosh-tekuri/jsonschema/v6"
)

//go:embed dnsmasq.json
var embeddedSchema []byte

func Validate(service string, provision app.Provision) error {
	if service != "dnsmasq" {
		return fmt.Errorf("unsupported service %q", service)
	}
	compiler := jsonschema.NewCompiler()
	compiler.AssertFormat()
	var document any
	if err := json.Unmarshal(embeddedSchema, &document); err != nil {
		return fmt.Errorf("decode dnsmasq schema: %w", err)
	}
	if err := compiler.AddResource("https://cml.dev/schemas/dnsmasq-provisioning-v1.json", document); err != nil {
		return fmt.Errorf("load dnsmasq schema: %w", err)
	}
	sch, err := compiler.Compile("https://cml.dev/schemas/dnsmasq-provisioning-v1.json")
	if err != nil {
		return fmt.Errorf("compile dnsmasq schema: %w", err)
	}
	data, err := json.Marshal(provision)
	if err != nil {
		return fmt.Errorf("encode provisioning document: %w", err)
	}
	var value any
	if err := json.Unmarshal(data, &value); err != nil {
		return fmt.Errorf("decode provisioning document: %w", err)
	}
	if err := sch.Validate(value); err != nil {
		return fmt.Errorf("schema validation failed: %w", err)
	}
	return nil
}
