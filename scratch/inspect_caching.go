package main

import (
	"fmt"
	"reflect"

	"google.golang.org/genai"
)

func main() {
	fmt.Println("--- genai.GenerateContentConfig Fields ---")
	tConfig := reflect.TypeOf(genai.GenerateContentConfig{})
	for i := 0; i < tConfig.NumField(); i++ {
		field := tConfig.Field(i)
		fmt.Printf("  Field: %s, Type: %s\n", field.Name, field.Type)
	}
}
