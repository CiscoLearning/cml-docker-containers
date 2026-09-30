package render

import (
	"fmt"

	"github.com/cisco-open/cml-docker-containers/tools/service-provisioner/internal/app"
	"github.com/cisco-open/cml-docker-containers/tools/service-provisioner/internal/render/dnsmasq"
)

type Renderer interface {
	Generate(app.Provision, string) error
}

func ForService(name string) (Renderer, error) {
	switch name {
	case "dnsmasq":
		return dnsmasq.Renderer{}, nil
	default:
		return nil, fmt.Errorf("unsupported service %q", name)
	}
}
