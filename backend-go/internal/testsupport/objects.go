package testsupport

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"

	"starterkit/internal/platform/storage"
)

// A server that speaks the S3 protocol and checks signatures, keeping its objects inside the container. The browser
// tests run the same.
const objectImage = "versity/versitygw:v1.11.0"

const (
	objectBucket = "starterkit"
	objectAccess = "test-only"
	objectSecret = "test-only-secret"
	objectRegion = "us-east-1"
)

var objectsOnce = sync.OnceValues(func() (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	container, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		Started: true,
		ContainerRequest: testcontainers.ContainerRequest{
			Image:        objectImage,
			ExposedPorts: []string{"7070/tcp"},
			// A bucket is a folder to this server.
			Entrypoint: []string{"sh", "-c"},
			Cmd: []string{fmt.Sprintf("mkdir -p /tmp/objects/%s && exec /usr/local/bin/versitygw --access %s --secret %s --region %s posix /tmp/objects",
				objectBucket, objectAccess, objectSecret, objectRegion)},
			WaitingFor: wait.ForListeningPort("7070/tcp"),
		},
	})
	if err != nil {
		return "", fmt.Errorf("start object storage: %w", err)
	}
	return container.PortEndpoint(ctx, "7070/tcp", "http")
})

// ObjectStorage says how to reach a real S3-compatible server in a container. prefix keeps one test's objects apart
// from another's.
func ObjectStorage(t *testing.T, prefix string) storage.S3Options {
	t.Helper()
	if testing.Short() {
		t.Skip("needs containers; run without -short")
	}
	address, err := objectsOnce()
	if err != nil {
		t.Fatal(err)
	}
	return storage.S3Options{
		Endpoint: address, Region: objectRegion, Bucket: objectBucket, AccessKey: objectAccess, SecretKey: objectSecret,
		PathStyle: true, Prefix: prefix,
	}
}
