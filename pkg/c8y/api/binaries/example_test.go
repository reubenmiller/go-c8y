package binaries_test

import (
	"context"
	"fmt"
	"io"
	"log"
	"strings"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/binaries"
)

// Upload a binary from a reader, read it back, list the binaries and delete it.
// The content of a download is a stream: read it and close it.
func Example() {
	client, err := api.NewClientFromEnvironment(api.ClientOptions{})
	if err != nil {
		log.Fatal(err)
	}
	defer client.Close()
	ctx := context.Background()

	created := client.Binaries.Create(ctx, binaries.CreateOptions{
		Reader:      strings.NewReader("hello binary"),
		Name:        "hello.txt",
		ContentType: "text/plain",
	})
	if created.Err != nil {
		log.Fatal(created.Err)
	}
	id := created.Data.ID()
	fmt.Println("uploaded:", created.Data.Name(), created.HTTPStatus)

	download := client.Binaries.Download(ctx, id, binaries.DownloadOptions{})
	if download.Err != nil {
		log.Fatal(download.Err)
	}
	defer download.Data.Close()
	content, err := io.ReadAll(download.Data.Reader())
	fmt.Println("downloaded:", string(content), err)

	for b, err := range client.Binaries.ListAll(ctx, binaries.ListOptions{}).Items() {
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println("listed:", b.Name())
	}

	deleted := client.Binaries.Delete(ctx, id, binaries.DeleteOptions{})
	fmt.Println("deleted:", deleted.HTTPStatus, deleted.Err)
}
