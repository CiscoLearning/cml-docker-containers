package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/cisco-open/cml-docker-containers/tools/service-provisioner/internal/app"
	"github.com/cisco-open/cml-docker-containers/tools/service-provisioner/internal/render"
	"github.com/cisco-open/cml-docker-containers/tools/service-provisioner/internal/schema"
)

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintf(os.Stderr, "service-provisioner: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		return errors.New("expected command: validate or generate")
	}
	if args[0] != "validate" && args[0] != "generate" {
		return fmt.Errorf("unknown command %q", args[0])
	}

	flags := flag.NewFlagSet(args[0], flag.ContinueOnError)
	flags.SetOutput(stderr)
	service := flags.String("service", "", "service name")
	input := flags.String("input", "", "provisioning JSON path")
	outputDir := flags.String("output-dir", "", "generated-file directory")
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("unexpected arguments: %v", flags.Args())
	}
	if *service == "" || *input == "" {
		return errors.New("--service and --input are required")
	}
	if args[0] == "generate" && *outputDir == "" {
		return errors.New("--output-dir is required for generate")
	}

	provision, err := app.Load(*input)
	if err != nil {
		return err
	}
	if err := app.ValidateVersion(provision); err != nil {
		return err
	}
	if err := schema.Validate(*service, provision); err != nil {
		return err
	}
	if args[0] == "validate" {
		if _, err := fmt.Fprintf(stdout, "validated %s provisioning\n", *service); err != nil {
			return fmt.Errorf("write status: %w", err)
		}
		return nil
	}
	if err := os.MkdirAll(*outputDir, 0o755); err != nil {
		return fmt.Errorf("create output directory: %w", err)
	}

	renderer, err := render.ForService(*service)
	if err != nil {
		return err
	}
	if err := renderer.Generate(provision, *outputDir); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(stdout, "generated %s configuration in %s\n", *service, filepath.Clean(*outputDir)); err != nil {
		return fmt.Errorf("write status: %w", err)
	}
	return nil
}
