package render

import (
	"fmt"

	"github.com/CiscoLearning/cml-docker-containers/tools/service-provisioner/internal/app"
	"github.com/CiscoLearning/cml-docker-containers/tools/service-provisioner/internal/render/dnsmasq"
	"github.com/CiscoLearning/cml-docker-containers/tools/service-provisioner/internal/render/freeradius"
)

type Renderer interface {
	Generate(app.Provision, string) error
}

func ForService(name string) (Renderer, error) {
	switch name {
	case "dnsmasq":
		return dnsmasq.Renderer{}, nil
	case "freeradius":
		return freeradius.Renderer{}, nil
	default:
		return nil, fmt.Errorf("unsupported service %q", name)
	}
}
