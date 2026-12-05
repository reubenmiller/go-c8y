package api_test

import (
	"bytes"
	"context"
	"fmt"
	"log"
	"net/http"

	api "github.com/reubenmiller/go-c8y/v2/pkg/c8y/api"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/binaries"
)

// A request hook runs on the final request of every call made with the
// context, typed or raw. Here it adds a header.
func ExampleWithRequestHook() {
	client, err := api.NewClientFromEnvironment(api.ClientOptions{})
	if err != nil {
		log.Fatal(err)
	}
	defer client.Close()

	ctx := api.WithRequestHook(context.Background(), func(req *http.Request) error {
		req.Header.Set("X-Trace", "abc")
		fmt.Println("sending", req.Method, req.URL.Path)
		return nil
	})
	result := client.Request(ctx, api.RequestOptions{Method: http.MethodPost, Path: "/inventory/managedObjects", Body: map[string]any{"name": "sensor-01"}})
	if result.Err != nil {
		log.Fatal(result.Err)
	}
	fmt.Println(result.HTTPStatus, result.Data.Get("name").String())
}

// UploadFileOptions.Progress reports the file bytes uploaded by any typed
// upload (binaries, event binaries, applications, firmware, software, ...).
func ExampleClient_Request_uploadProgress() {
	client, err := api.NewClientFromEnvironment(api.ClientOptions{})
	if err != nil {
		log.Fatal(err)
	}
	defer client.Close()

	data := bytes.Repeat([]byte("x"), 1000)
	var last, total int64
	result := client.Binaries.Create(context.Background(), binaries.CreateOptions{
		Reader: bytes.NewReader(data),
		Name:   "firmware.bin",
		Progress: func(read, size int64) {
			last, total = read, size
		},
	})
	fmt.Println(result.Err, last, total)
}
