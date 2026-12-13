package main

import (
	"context"
	"fmt"

	"github.com/XipHubHQ/xipdrive-go"
)

// quickstart says each item of the folder, oldest first, a page at a time, and answers how many it
// said. The API's refusal stops it, answered as its error, a *xipdrive.GenericOpenAPIError whose
// Model is the API's own, which main.go prints.
func quickstart(ctx context.Context, client *xipdrive.APIClient, folderID string, say func(line string)) (int, error) {
	said, cursor := 0, ""
	for {
		request := client.FilesAPI.ListFolderItems(ctx, folderID)
		if cursor != "" {
			request = request.StartingAfter(cursor)
		}
		page, _, err := request.Execute()
		if err != nil {
			return said, err
		}
		for _, item := range page.Data {
			say(fmt.Sprintf("%s\t%s\t%s", item.Type, item.ID, item.Name))
			said++
		}
		cursor = page.GetNextCursor()
		if !page.HasMore || cursor == "" {
			return said, nil
		}
	}
}
