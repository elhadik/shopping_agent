package main

import (
	"fmt"
	"reflect"

	"google.golang.org/adk/v2/cmd/launcher"
	"google.golang.org/adk/v2/cmd/launcher/full"
)

func main() {
	fmt.Println("--- launcher.Config Fields ---")
	tConfig := reflect.TypeOf(launcher.Config{})
	for i := 0; i < tConfig.NumField(); i++ {
		field := tConfig.Field(i)
		fmt.Printf("Field: %s, Type: %s\n", field.Name, field.Type)
	}

	fmt.Println("\n--- full.Launcher Methods ---")
	l := full.NewLauncher()
	tLauncher := reflect.TypeOf(l)
	for i := 0; i < tLauncher.NumMethod(); i++ {
		method := tLauncher.Method(i)
		fmt.Printf("Method: %s, Type: %s\n", method.Name, method.Type)
	}
}
