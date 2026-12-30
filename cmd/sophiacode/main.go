package main

import (
	"context"
	"os"

	"github.com/DI3G0Amador/sophiacode-go/internal/adapters/inbound/cli"
	httpapi "github.com/DI3G0Amador/sophiacode-go/internal/adapters/inbound/http"
	"github.com/DI3G0Amador/sophiacode-go/internal/adapters/outbound/ai"
	"github.com/DI3G0Amador/sophiacode-go/internal/adapters/outbound/blueprints"
	"github.com/DI3G0Amador/sophiacode-go/internal/adapters/outbound/fs"
	"github.com/DI3G0Amador/sophiacode-go/internal/adapters/outbound/mcpregistry"
	"github.com/DI3G0Amador/sophiacode-go/internal/adapters/outbound/parsers"
	"github.com/DI3G0Amador/sophiacode-go/internal/core/services/discovery"
	"github.com/DI3G0Amador/sophiacode-go/internal/core/services/harness"
	"github.com/DI3G0Amador/sophiacode-go/internal/core/services/mapper"
	"github.com/DI3G0Amador/sophiacode-go/internal/core/services/specs"
)

// version is overridden at build time via -ldflags="-X main.version=...".
var version = "0.3.1"

type apiServerRunner struct {
	version    string
	store      *fs.LocalStore
	mapSvc     *mapper.MapService
	initSvc    *discovery.Service
	harnessSvc *harness.Service
	specsSvc   *specs.Service
}

func (a *apiServerRunner) Serve(ctx context.Context, rootDir, addr string) error {
	srv := httpapi.NewServer(httpapi.Deps{
		RootDir:        rootDir,
		Version:        a.version,
		Mapper:         a.mapSvc,
		GraphLoader:    a.store,
		HotspotUpdater: a.initSvc,
		Harness:        a.harnessSvc,
		Specs:          a.specsSvc,
		MapReader:      a.store,
	})
	return srv.ListenAndServe(ctx, addr)
}

func main() {
	scanner := fs.NewLocalScanner()
	store := fs.NewLocalStore()
	aiFactory := ai.NewBYOKFactory()
	mcpReg := mcpregistry.NewLocalMCPRegistry()
	bpReg := blueprints.NewRegistry()
	embeddedBPs, _ := bpReg.List("")

	mapSvc := mapper.NewMapService(scanner, parsers.DefaultParsersWithBlueprints(embeddedBPs), store)
	mapSvc.SetBlueprintRegistry(bpReg)
	initSvc := discovery.NewService(mapSvc, store, store, store, aiFactory)
	harnessSvc := harness.NewService(store, store, store, mcpReg)
	initSvc.SetHarnessSyncer(harnessSvc)
	specsSvc := specs.NewService(store)
	specsSvc.SetGeneratorDeps(store, mapSvc, store, store, aiFactory)
	specsSvc.SetBlueprintRegistry(bpReg)
	prompter := cli.NewTerminalPrompter(os.Stdin, os.Stdout)
	srvRunner := &apiServerRunner{
		version:    version,
		store:      store,
		mapSvc:     mapSvc,
		initSvc:    initSvc,
		harnessSvc: harnessSvc,
		specsSvc:   specsSvc,
	}

	router := cli.NewRouter(mapSvc, initSvc, harnessSvc, srvRunner, prompter, os.Stdout, os.Stderr)
	router.SetTaskManager(specsSvc)
	router.SetBlueprintManager(bpReg)
	router.SetVersion(version)
	os.Exit(router.Execute(os.Args[1:]))
}
