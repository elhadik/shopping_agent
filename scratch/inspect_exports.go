package main

import (
	"fmt"
	"go/importer"
	"log"
)

func main() {
	pkg, err := importer.Default().Import("github.com/a2aproject/a2a-go/v2/a2asrv")
	if err != nil {
		log.Fatalf("Failed to import: %v", err)
	}

	fmt.Printf("Package: %s\n", pkg.Path())
	scope := pkg.Scope()
	for _, name := range scope.Names() {
		obj := scope.Lookup(name)
		if obj.Exported() {
			fmt.Printf("%s: %s\n", name, obj.String())
		}
	}
}
