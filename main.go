// Command sqlc-gen-odin is a sqlc plugin that generates type-safe Odin code
// from SQL. sqlc runs it as a WebAssembly module or as a process.
package main

import (
	"context"
	"github.com/CheckPickerUpper/outcome"

	"github.com/sqlc-dev/plugin-sdk-go/codegen"
	"github.com/sqlc-dev/plugin-sdk-go/plugin"

	"github.com/CheckPickerUpper/sqlc-gen-odin/internal/generation"
)

// main answers sqlc's generate request on standard input and output.
func main() {
	// The SDK fixes Handler's tuple return; generation and its internal callers use Result.
	codegen.Run(func(ctx context.Context, request *plugin.GenerateRequest) (*plugin.GenerateResponse, error) {
		response := (*plugin.GenerateResponse)(nil)
		generateError := outcome.Fold(generation.Generate(ctx, request),
			func(generated *plugin.GenerateResponse) error {
				response = generated
				return nil
			},
			func(cause error) error { return cause })
		return response, generateError
	})
}
