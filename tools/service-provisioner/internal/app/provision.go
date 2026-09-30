package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
)

const CurrentProvisioningVersion = 1

type Provision map[string]json.RawMessage

func Load(path string) (Provision, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read input: %w", err)
	}

	decoder := json.NewDecoder(bytes.NewReader(data))

	var raw json.RawMessage
	if err := decoder.Decode(&raw); err != nil {
		return nil, fmt.Errorf("decode input JSON: %w", err)
	}
	if len(raw) == 0 || raw[0] != '{' {
		return nil, fmt.Errorf("provisioning document must be an object")
	}

	var provision Provision
	if err := json.Unmarshal(raw, &provision); err != nil {
		return nil, fmt.Errorf("decode input JSON: %w", err)
	}
	var extra json.RawMessage
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		if err == nil {
			return nil, fmt.Errorf("decode input JSON: multiple JSON values")
		}
		return nil, fmt.Errorf("decode input JSON: %w", err)
	}
	return provision, nil
}

func ValidateVersion(provision Provision) error {
	rawVersion, ok := provision["provisioningVersion"]
	if !ok {
		return fmt.Errorf("provisioningVersion is required")
	}

	var version int
	if err := json.Unmarshal(rawVersion, &version); err != nil {
		return fmt.Errorf("provisioningVersion must be an integer: %w", err)
	}
	if version != CurrentProvisioningVersion {
		return fmt.Errorf(
			"unsupported provisioningVersion %d (expected %d)",
			version,
			CurrentProvisioningVersion,
		)
	}
	return nil
}

func Decode(provision Provision, target any) error {
	data, err := json.Marshal(provision)
	if err != nil {
		return fmt.Errorf("encode provisioning document: %w", err)
	}

	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("decode service provisioning: %w", err)
	}
	return nil
}
