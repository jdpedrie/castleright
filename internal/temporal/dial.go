package temporal

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"go.temporal.io/api/workflowservice/v1"
	"go.temporal.io/sdk/client"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/protobuf/types/known/durationpb"
)

// Dial connects to Temporal with retries, creating the namespace if it doesn't exist.
func Dial(ctx context.Context, address, namespace string) (client.Client, error) {
	slog.Info("connecting to temporal", "address", address, "namespace", namespace)

	// Ensure the namespace exists before dialing the SDK client.
	if err := ensureNamespace(ctx, address, namespace); err != nil {
		return nil, fmt.Errorf("ensuring namespace %s: %w", namespace, err)
	}

	var tc client.Client
	var err error
	for range 5 {
		dialCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
		tc, err = client.DialContext(dialCtx, client.Options{
			HostPort:  address,
			Namespace: namespace,
			ConnectionOptions: client.ConnectionOptions{
				GetSystemInfoTimeout: 30 * time.Second,
				DialOptions: []grpc.DialOption{
					grpc.WithTransportCredentials(insecure.NewCredentials()),
				},
			},
		})
		cancel()
		if err == nil {
			return tc, nil
		}
		slog.Warn("waiting for temporal", "error", err)
		time.Sleep(2 * time.Second)
	}
	return nil, fmt.Errorf("connecting to temporal at %s (namespace %s): %w", address, namespace, err)
}

func ensureNamespace(ctx context.Context, address, namespace string) error {
	dialCtx, dialCancel := context.WithTimeout(ctx, 10*time.Second)
	defer dialCancel()

	//nolint:staticcheck // grpc.DialContext is deprecated but grpc.NewClient is lazy
	conn, err := grpc.DialContext(dialCtx, address,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithBlock(),
	)
	if err != nil {
		return fmt.Errorf("dialing temporal for namespace check: %w", err)
	}
	defer conn.Close()

	wfClient := workflowservice.NewWorkflowServiceClient(conn)

	// Check if namespace already exists.
	_, err = wfClient.DescribeNamespace(ctx, &workflowservice.DescribeNamespaceRequest{
		Namespace: namespace,
	})
	if err == nil {
		slog.Info("temporal namespace exists", "namespace", namespace)
		return nil
	}

	// Register namespace.
	slog.Info("creating temporal namespace", "namespace", namespace)
	_, err = wfClient.RegisterNamespace(ctx, &workflowservice.RegisterNamespaceRequest{
		Namespace:                        namespace,
		WorkflowExecutionRetentionPeriod: durationpb.New(7 * 24 * time.Hour),
	})
	if err != nil {
		return fmt.Errorf("registering namespace %s: %w", namespace, err)
	}

	slog.Info("created temporal namespace, waiting for it to become ready", "namespace", namespace)

	// Poll until the namespace is describable (ready for use).
	for range 15 {
		time.Sleep(time.Second)
		_, err = wfClient.DescribeNamespace(ctx, &workflowservice.DescribeNamespaceRequest{
			Namespace: namespace,
		})
		if err == nil {
			slog.Info("temporal namespace ready", "namespace", namespace)
			return nil
		}
	}
	return fmt.Errorf("namespace %s created but not ready after 15s", namespace)
}
