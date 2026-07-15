package main

import (
	"fmt"
	"reflect"

	"github.com/a2aproject/a2a-go/v2/a2asrv"
)

func main() {
	fmt.Println("--- a2asrv RequestHandlerOption Functions/Types ---")
	// Let's inspect package level functions or types in a2asrv that return RequestHandlerOption
	// We can do this by using reflection on a dummy value or looking at package exports if we compile.
	// Since we can't reflect package exports directly without using go/types, let's look at the signatures of known variables or inspect reflect.TypeOf of RequestHandlerOption.
	
	// Let's print the fields/methods of RequestHandler or Server if they exist
	tServer := reflect.TypeOf(a2asrv.Server{})
	if tServer != nil {
		fmt.Println("\n--- a2asrv.Server Fields ---")
		for i := 0; i < tServer.NumField(); i++ {
			fmt.Printf("Field: %s, Type: %s\n", tServer.Field(i).Name, tServer.Field(i).Type)
		}
	}
}
