// Command quickstart lists a team folder's folders and files with a key that reaches the folder,
// from a clone of this repository:
//
//	XIPDRIVE_API_KEY=xipdrive_key_live_… XIPDRIVE_FOLDER_ID=… go run ./examples/quickstart
//
// It only reads.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/XipHubHQ/xipdrive-go"
)

func main() {
	client, err := xipdrive.New(os.Getenv("XIPDRIVE_API_KEY"))
	if err == nil {
		_, err = quickstart(context.Background(), client, os.Getenv("XIPDRIVE_FOLDER_ID"), func(line string) { fmt.Println(line) })
	}
	if err == nil {
		return
	}
	var refused *xipdrive.GenericOpenAPIError
	if errors.As(err, &refused) {
		if refusal, ok := refused.Model().(xipdrive.APIError); ok {
			fmt.Fprintln(os.Stderr, "refused:", refusal.Error.Code)
			os.Exit(1)
		}
	}
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
