// Package xipdrive calls XipDrive's public API.
//
// Make a client from your team's API key:
//
//	client, err := xipdrive.New(os.Getenv("XIPDRIVE_API_KEY"))
//	if err != nil {
//		log.Fatal(err)
//	}
//	page, _, err := client.FilesAPI.ListFolderItems(ctx, folderID).Execute()
//
// Each request carries your key and the version of the API this SDK is generated from, APIVersion.
// Where the API refuses a request, its error is a *GenericOpenAPIError whose Model is the API's
// refusal, an APIError.
//
// https://developer.xipdrive.com/docs/sdks/
package xipdrive
