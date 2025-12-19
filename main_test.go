package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"
)

func TestQueueService_AddToQueue(t *testing.T) {
	tmpDir := t.TempDir()
	queueFile := filepath.Join(tmpDir, "test_queue.txt")

	qs, err := NewQueueService(queueFile)
	if err != nil {
		t.Fatalf("Failed to create queue service: %v", err)
	}

	tests := []struct {
		name    string
		text    string
		wantErr bool
	}{
		{
			name:    "Add valid item",
			text:    "https://example.com",
			wantErr: false,
		},
		{
			name:    "Add another valid item",
			text:    "https://test.com",
			wantErr: false,
		},
		{
			name:    "Add duplicate item",
			text:    "https://example.com",
			wantErr: false, // Should not error, just skip
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := qs.AddToQueue(tt.text)
			if (err != nil) != tt.wantErr {
				t.Errorf("AddToQueue() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}

	// Verify only 2 items exist (duplicate was skipped)
	items, err := qs.GetQueue()
	if err != nil {
		t.Fatalf("Failed to get queue: %v", err)
	}

	if len(items) != 2 {
		t.Errorf("Expected 2 items in queue, got %d", len(items))
	}
}

func TestQueueService_DeleteFromQueue(t *testing.T) {
	tmpDir := t.TempDir()
	queueFile := filepath.Join(tmpDir, "test_queue.txt")

	qs, err := NewQueueService(queueFile)
	if err != nil {
		t.Fatalf("Failed to create queue service: %v", err)
	}

	// Add test items
	items := []string{
		"https://example1.com",
		"https://example2.com",
		"https://example3.com",
	}

	for _, item := range items {
		if err := qs.AddToQueue(item); err != nil {
			t.Fatalf("Failed to add item: %v", err)
		}
	}

	// Delete one item
	err = qs.DeleteFromQueue([]string{"https://example2.com"})
	if err != nil {
		t.Fatalf("Failed to delete from queue: %v", err)
	}

	// Verify remaining items
	remaining, err := qs.GetQueue()
	if err != nil {
		t.Fatalf("Failed to get queue: %v", err)
	}

	if len(remaining) != 2 {
		t.Errorf("Expected 2 items after delete, got %d", len(remaining))
	}

	// Verify deleted item is not present
	for _, line := range remaining {
		if line == "https://example2.com" {
			t.Error("Deleted item still present in queue")
		}
	}
}

func TestQueueService_GetQueue(t *testing.T) {
	tmpDir := t.TempDir()
	queueFile := filepath.Join(tmpDir, "test_queue.txt")

	qs, err := NewQueueService(queueFile)
	if err != nil {
		t.Fatalf("Failed to create queue service: %v", err)
	}

	// Test empty queue
	items, err := qs.GetQueue()
	if err != nil {
		t.Fatalf("Failed to get empty queue: %v", err)
	}

	if len(items) != 0 {
		t.Errorf("Expected empty queue, got %d items", len(items))
	}

	// Add items and verify
	testItems := []string{"item1", "item2", "item3"}
	for _, item := range testItems {
		if err := qs.AddToQueue(item); err != nil {
			t.Fatalf("Failed to add item: %v", err)
		}
	}

	items, err = qs.GetQueue()
	if err != nil {
		t.Fatalf("Failed to get queue: %v", err)
	}

	if len(items) != len(testItems) {
		t.Errorf("Expected %d items, got %d", len(testItems), len(items))
	}
}

func TestHandleAddToQueue(t *testing.T) {
	tmpDir := t.TempDir()
	queueFile := filepath.Join(tmpDir, "test_queue.txt")

	qs, err := NewQueueService(queueFile)
	if err != nil {
		t.Fatalf("Failed to create queue service: %v", err)
	}

	handler := handleAddToQueue(qs)

	tests := []struct {
		name           string
		method         string
		body           any
		expectedStatus int
	}{
		{
			name:           "Valid POST request",
			method:         http.MethodPost,
			body:           AddRequest{Text: "https://example.com"},
			expectedStatus: http.StatusOK,
		},
		{
			name:           "Empty text field",
			method:         http.MethodPost,
			body:           AddRequest{Text: ""},
			expectedStatus: http.StatusBadRequest,
		},
		{
			name:           "Invalid method",
			method:         http.MethodGet,
			body:           AddRequest{Text: "test"},
			expectedStatus: http.StatusMethodNotAllowed,
		},
		{
			name:           "Invalid JSON",
			method:         http.MethodPost,
			body:           "invalid json",
			expectedStatus: http.StatusBadRequest,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var body []byte
			if str, ok := tt.body.(string); ok {
				body = []byte(str)
			} else {
				body, _ = json.Marshal(tt.body)
			}

			req := httptest.NewRequest(tt.method, "/queue", bytes.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()

			handler(w, req)

			if w.Code != tt.expectedStatus {
				t.Errorf("Expected status %d, got %d", tt.expectedStatus, w.Code)
			}
		})
	}
}

func TestHandleDeleteFromQueue(t *testing.T) {
	tmpDir := t.TempDir()
	queueFile := filepath.Join(tmpDir, "test_queue.txt")

	qs, err := NewQueueService(queueFile)
	if err != nil {
		t.Fatalf("Failed to create queue service: %v", err)
	}

	// Add test items
	qs.AddToQueue("https://example1.com")
	qs.AddToQueue("https://example2.com")

	handler := handleDeleteFromQueue(qs)

	tests := []struct {
		name           string
		method         string
		body           any
		expectedStatus int
	}{
		{
			name:           "Valid DELETE request",
			method:         http.MethodDelete,
			body:           DeleteRequest{Items: []string{"https://example1.com"}},
			expectedStatus: http.StatusOK,
		},
		{
			name:           "Empty items array",
			method:         http.MethodDelete,
			body:           DeleteRequest{Items: []string{}},
			expectedStatus: http.StatusBadRequest,
		},
		{
			name:           "Invalid method",
			method:         http.MethodPost,
			body:           DeleteRequest{Items: []string{"test"}},
			expectedStatus: http.StatusMethodNotAllowed,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body, _ := json.Marshal(tt.body)
			req := httptest.NewRequest(tt.method, "/queue", bytes.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()

			handler(w, req)

			if w.Code != tt.expectedStatus {
				t.Errorf("Expected status %d, got %d", tt.expectedStatus, w.Code)
			}
		})
	}
}

func TestHandleGetQueue(t *testing.T) {
	tmpDir := t.TempDir()
	queueFile := filepath.Join(tmpDir, "test_queue.txt")

	qs, err := NewQueueService(queueFile)
	if err != nil {
		t.Fatalf("Failed to create queue service: %v", err)
	}

	// Add test items
	qs.AddToQueue("https://example.com")
	qs.AddToQueue("https://test.com")

	handler := handleGetQueue(qs)

	tests := []struct {
		name           string
		method         string
		expectedStatus int
		checkBody      bool
	}{
		{
			name:           "Valid GET request",
			method:         http.MethodGet,
			expectedStatus: http.StatusOK,
			checkBody:      true,
		},
		{
			name:           "Invalid method",
			method:         http.MethodPost,
			expectedStatus: http.StatusMethodNotAllowed,
			checkBody:      false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(tt.method, "/queue", nil)
			w := httptest.NewRecorder()

			handler(w, req)

			if w.Code != tt.expectedStatus {
				t.Errorf("Expected status %d, got %d", tt.expectedStatus, w.Code)
			}

			if tt.checkBody {
				var resp QueueResponse
				if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
					t.Fatalf("Failed to decode response: %v", err)
				}

				if len(resp.Items) != 2 {
					t.Errorf("Expected 2 items in response, got %d", len(resp.Items))
				}

				for _, item := range resp.Items {
					if item.Time == "" {
						t.Error("Expected timestamp in response")
					}
					if item.Item == "" {
						t.Error("Expected item in response")
					}
				}
			}
		})
	}
}

func TestConcurrentOperations(t *testing.T) {
	tmpDir := t.TempDir()
	queueFile := filepath.Join(tmpDir, "test_queue.txt")

	qs, err := NewQueueService(queueFile)
	if err != nil {
		t.Fatalf("Failed to create queue service: %v", err)
	}

	// Concurrent adds
	done := make(chan bool)
	numGoroutines := 10

	for i := range numGoroutines {
		go func(id int) {
			for j := range 5 {
				item := "https://example" + string(rune(id*10+j)) + ".com"
				qs.AddToQueue(item)
			}
			done <- true
		}(i)
	}

	for range numGoroutines {
		<-done
	}

	// Verify queue integrity
	items, err := qs.GetQueue()
	if err != nil {
		t.Fatalf("Failed to get queue after concurrent operations: %v", err)
	}

	if len(items) == 0 {
		t.Error("Expected items in queue after concurrent adds")
	}

	// Verify file format
	for _, line := range items {
		if line == "" {
			t.Error("Found empty line in queue")
		}
	}
}

func TestQueuePersistence(t *testing.T) {
	tmpDir := t.TempDir()
	queueFile := filepath.Join(tmpDir, "test_queue.txt")

	// Create first service instance
	qs1, err := NewQueueService(queueFile)
	if err != nil {
		t.Fatalf("Failed to create queue service: %v", err)
	}

	// Add items
	testItems := []string{"item1", "item2", "item3"}
	for _, item := range testItems {
		if err := qs1.AddToQueue(item); err != nil {
			t.Fatalf("Failed to add item: %v", err)
		}
	}

	// Wait for operations to complete
	time.Sleep(100 * time.Millisecond)

	// Create second service instance (simulating restart)
	qs2, err := NewQueueService(queueFile)
	if err != nil {
		t.Fatalf("Failed to create second queue service: %v", err)
	}

	// Verify items persisted
	items, err := qs2.GetQueue()
	if err != nil {
		t.Fatalf("Failed to get queue: %v", err)
	}

	if len(items) != len(testItems) {
		t.Errorf("Expected %d items after restart, got %d", len(testItems), len(items))
	}
}

func TestDeleteMultipleItems(t *testing.T) {
	tmpDir := t.TempDir()
	queueFile := filepath.Join(tmpDir, "test_queue.txt")

	qs, err := NewQueueService(queueFile)
	if err != nil {
		t.Fatalf("Failed to create queue service: %v", err)
	}

	// Add items
	items := []string{"item1", "item2", "item3", "item4", "item5"}
	for _, item := range items {
		if err := qs.AddToQueue(item); err != nil {
			t.Fatalf("Failed to add item: %v", err)
		}
	}

	// Delete multiple items
	toDelete := []string{"item2", "item4"}
	if err := qs.DeleteFromQueue(toDelete); err != nil {
		t.Fatalf("Failed to delete items: %v", err)
	}

	// Verify correct items remain
	remaining, err := qs.GetQueue()
	if err != nil {
		t.Fatalf("Failed to get queue: %v", err)
	}

	if len(remaining) != 3 {
		t.Errorf("Expected 3 items, got %d", len(remaining))
	}

	// Verify specific items are gone
	for _, line := range remaining {
		if line == "item2" || line == "item4" {
			t.Error("Deleted item still present")
		}
	}
}
