include ../../templates/debian-trixie.mk

VERSION      := $(shell bash ../../scripts/get_version.sh deb $(DEBIAN_TRIXIE_INDEXES) "freeradius")
NAME         := radius
BUILD_CONTEXTS := --build-context service-provisioner=../../tools/service-provisioner
DESC         := FreeRADIUS server
FULLDESC     := $(DESC) $(VERSION)
