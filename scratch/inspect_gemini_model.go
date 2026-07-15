package main

import (
	"fmt"
	"reflect"

	"google.golang.org/adk/v2/model/gemini"
	"google.golang.org/adk/v2/agent/llmagent"
)

func main() {
	fmt.Println("--- gemini Package Types & Functions ---")
	
	fmt.Println("Reflecting gemini.NewModel:")
	tNewModel := reflect.TypeOf(gemini.NewModel)
	fmt.Printf("NewModel Type: %s\n", tNewModel)
	if tNewModel.NumOut() > 0 {
		outType := tNewModel.Out(0)
		fmt.Printf("NewModel Output 0 Type: %s, Kind: %s\n", outType, outType.Kind())
		if outType.Kind() == reflect.Ptr || outType.Kind() == reflect.Interface || outType.Kind() == reflect.Struct {
			fmt.Printf("Methods of Output 0:\n")
			for i := 0; i < outType.NumMethod(); i++ {
				method := outType.Method(i)
				fmt.Printf("  Method: %s, Type: %s\n", method.Name, method.Type)
			}
		}
	}

	fmt.Println("\n--- llmagent.Config Fields ---")
	tConfig := reflect.TypeOf(llmagent.Config{})
	for i := 0; i < tConfig.NumField(); i++ {
		field := tConfig.Field(i)
		fmt.Printf("  Field: %s, Type: %s\n", field.Name, field.Type)
	}
}
