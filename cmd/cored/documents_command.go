package main

import (
	"encoding/json"
	"errors"
	"flag"
	"os"
	"path/filepath"

	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/docimport"
)

func runDocumentsCommand(args []string) error {
	if len(args) > 0 && args[0] == "sync" {
		return runDocumentSync(args[1:])
	}
	if len(args) < 1 || args[0] != "plan" {
		return errors.New("usage: cored documents plan -file <archive>")
	}
	flags := flag.NewFlagSet("documents plan", flag.ContinueOnError)
	path := flags.String("file", "", "document or ZIP attachment to inspect")
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	if *path == "" || flags.NArg() != 0 {
		return errors.New("usage: cored documents plan -file <archive>")
	}
	file, err := os.Open(*path)
	if err != nil {
		return err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return err
	}
	plan, err := docimport.Inspect(filepath.Base(*path), file, info.Size())
	if err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(plan)
}
