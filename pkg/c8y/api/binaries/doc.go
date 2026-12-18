// Package binaries covers binaries stored in the inventory: upload, download
// and delete files. Uploads take a path or an io.Reader and report progress
// with UploadFileOptions.Progress.
//
// List returns one page: the Data of its result is the page as a JSON array, so
// Data.ID() is empty. Read the page with Items() or Collect(), and use ListAll
// to read every page.
//
// Reach it from a client with client.Binaries.
//
// Example, with a client and ctx in scope:
//
//	result := client.Binaries.Create(ctx, binaries.CreateOptions{
//		Reader: strings.NewReader("file contents"),
//		Name:   "notes.txt",
//	})
//	fmt.Println(result.Data.ID(), result.Err)
//
// Download returns the content as a stream. Close it when you are done:
//
//	download := client.Binaries.Download(ctx, "12345", binaries.DownloadOptions{})
//	if download.Err != nil {
//		return download.Err
//	}
//	defer download.Data.Close()
//	content, err := io.ReadAll(download.Data.Reader())
//	fmt.Println(string(content), err)
package binaries
