package main

import (
	"context"
	"os"

	"sophiacode/internal/adapters/inbound/cli"
	httpapi "sophiacode/internal/adapters/inbound/http"
	"sophiacode/internal/adapters/outbound/ai"
	"sophiacode/internal/adapters/outbound/fs"
	"sophiacode/internal/adapters/outbound/mcpregistry"
	"sophiacode/internal/adapters/outbound/parsers"
	"sophiacode/internal/core/services/discovery"
	"sophiacode/internal/core/services/harness"
	"sophiacode/internal/core/services/mapper"
	"sophiacode/internal/core/services/specs"
)

type apiServerRunner struct {
	store      *fs.LocalStore
	mapSvc     *mapper.MapService
	initSvc    *discovery.Service
	harnessSvc *harness.Service
	specsSvc   *specs.Service
}

func (a *apiServerRunner) Serve(ctx context.Context, rootDir, addr string) error {
	srv := httpapi.NewServer(httpapi.Deps{
		RootDir:        rootDir,
		Version:        "0.2.0",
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

	mapSvc := mapper.NewMapService(scanner, parsers.DefaultParsers(), store)
	initSvc := discovery.NewService(mapSvc, store, store, store, aiFactory)
	harnessSvc := harness.NewService(store, store, store, mcpReg)
	specsSvc := specs.NewService(store)
	prompter := cli.NewTerminalPrompter(os.Stdin, os.Stdout)
	srvRunner := &apiServerRunner{
		store:      store,
		mapSvc:     mapSvc,
		initSvc:    initSvc,
		harnessSvc: harnessSvc,
		specsSvc:   specsSvc,
	}

	router := cli.NewRouter(mapSvc, initSvc, harnessSvc, srvRunner, prompter, os.Stdout, os.Stderr)
	os.Exit(router.Execute(os.Args[1:]))
}
