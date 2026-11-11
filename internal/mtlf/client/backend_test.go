package client

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestNewBackendClient(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		endpoint string
		timeout  time.Duration
		wantErr  bool
	}{
		{name: "valid", endpoint: "http://127.0.0.1:9092", timeout: time.Second},
		{name: "path rejected", endpoint: "http://127.0.0.1:9092/internal", timeout: time.Second, wantErr: true},
		{name: "userinfo rejected", endpoint: "http://user@127.0.0.1:9092", timeout: time.Second, wantErr: true},
		{name: "invalid timeout", endpoint: "http://127.0.0.1:9092", timeout: 0, wantErr: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			_, err := NewBackendClient(test.endpoint, test.timeout, nil)
			if (err != nil) != test.wantErr {
				t.Fatalf("NewBackendClient() error = %v, wantErr %v", err, test.wantErr)
			}
		})
	}
}

func TestBackendClientRelaysTrainingDataDescriptorOnDomainPath(t *testing.T) {
	t.Parallel()
	const descriptorID = "22222222-2222-4222-8222-222222222222"
	requests := make(chan string, 2)
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		requests <- request.Method + " " + request.URL.Path
		writer.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(server.Close)

	backendClient, err := NewBackendClient(server.URL, time.Second, server.Client())
	if err != nil {
		t.Fatalf("NewBackendClient() error = %v", err)
	}
	if _, err = backendClient.PutTrainingDataDescriptor(
		t.Context(), descriptorID, []byte(`{"correlationId":"`+descriptorID+`"}`),
	); err != nil {
		t.Fatalf("PutTrainingDataDescriptor() error = %v", err)
	}
	if _, err = backendClient.DeleteTrainingDataDescriptor(t.Context(), descriptorID); err != nil {
		t.Fatalf("DeleteTrainingDataDescriptor() error = %v", err)
	}

	wantPath := "/internal/v1/anlf/training-data-descriptors/" + descriptorID
	for _, want := range []string{"PUT " + wantPath, "DELETE " + wantPath} {
		if got := <-requests; got != want {
			t.Fatalf("request = %q, want %q", got, want)
		}
	}
}
