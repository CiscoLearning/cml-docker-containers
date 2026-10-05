package schema

import (
	"embed"
	"encoding/json"
	"fmt"

	"github.com/CiscoLearning/cml-docker-containers/tools/service-provisioner/internal/app"
	"github.com/santhosh-tekuri/jsonschema/v6"
)

//go:embed dnsmasq.json freeradius.json
var embeddedSchemas embed.FS

func Validate(service string, provision app.Provision) error {
	if service != "dnsmasq" && service != "freeradius" {
		return fmt.Errorf("unsupported service %q", service)
	}
	compiler := jsonschema.NewCompiler()
	embeddedSchema, err := embeddedSchemas.ReadFile(service + ".json")
	if err != nil {
		return fmt.Errorf("read %s schema: %w", service, err)
	}
	compiler.AssertFormat()
	var document any
	if err := json.Unmarshal(embeddedSchema, &document); err != nil {
		return fmt.Errorf("decode %s schema: %w", service, err)
	}
	id := fmt.Sprintf("https://cml.dev/schemas/%s-provisioning-v1.json", service)
	if err := compiler.AddResource(id, document); err != nil {
		return fmt.Errorf("load %s schema: %w", service, err)
	}
	sch, err := compiler.Compile(id)
	if err != nil {
		return fmt.Errorf("compile %s schema: %w", service, err)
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
