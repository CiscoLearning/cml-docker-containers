include ../../templates/debian-trixie.mk

VERSION      := $(shell bash ../../scripts/get_version.sh deb $(DEBIAN_TRIXIE_INDEXES) "dnsmasq")
NAME         := dnsmasq-ng
DESC         := Dnsmasq-ng server
FULLDESC     := $(DESC) (DHCP, DNS, TFTP) $(VERSION)
BUILD_CONTEXTS := --build-context service-provisioner=$(TOP_REL)/tools/service-provisioner
