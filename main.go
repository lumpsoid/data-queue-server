package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type QueueService struct {
	filePath string
	mu       sync.Mutex
	opChan   chan operation
}

type operation struct {
	opType   string // "add" or "read"
	text     string
	respChan chan operationResult
}

type operationResult struct {
	data []string
	err  error
}

type AddRequest struct {
	Text string `json:"text"`
}

type QueueItem struct {
	Time string `json:"time"`
	Item string `json:"item"`
}

type QueueResponse struct {
	Items []QueueItem `json:"items"`
}

func NewQueueService(filePath string) (*QueueService, error) {
	// Ensure parent directory exists
	dir := filepath.Dir(filePath)
	if dir != "." && dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return nil, fmt.Errorf("failed to create directory: %w", err)
		}
	}

	// Create file if it doesn't exist
	if _, err := os.Stat(filePath); os.IsNotExist(err) {
		f, err := os.Create(filePath)
		if err != nil {
			return nil, fmt.Errorf("failed to create queue file: %w", err)
		}
		f.Close()
		log.Printf("Created new queue file: %s", filePath)
	}

	qs := &QueueService{
		filePath: filePath,
		opChan:   make(chan operation, 100),
	}

	// Start the worker that processes operations sequentially
	go qs.worker()

	return qs, nil
}

func (qs *QueueService) worker() {
	for op := range qs.opChan {
		switch op.opType {
		case "add":
			err := qs.appendToFile(op.text)
			op.respChan <- operationResult{err: err}
		case "read":
			items, err := qs.readFromFile()
			op.respChan <- operationResult{data: items, err: err}
		}
	}
}

func (qs *QueueService) appendToFile(text string) error {
	qs.mu.Lock()
	defer qs.mu.Unlock()

	f, err := os.OpenFile(qs.filePath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return fmt.Errorf("failed to open file: %w", err)
	}
	defer f.Close()

	timestamp := time.Now().Format(time.RFC3339)
	line := fmt.Sprintf("%s|%s\n", timestamp, text)

	if _, err := f.WriteString(line); err != nil {
		return fmt.Errorf("failed to write to file: %w", err)
	}

	return nil
}

func (qs *QueueService) readFromFile() ([]string, error) {
	qs.mu.Lock()
	defer qs.mu.Unlock()

	f, err := os.Open(qs.filePath)
	if err != nil {
		if os.IsNotExist(err) {
			return []string{}, nil
		}
		return nil, fmt.Errorf("failed to open file: %w", err)
	}
	defer f.Close()

	var items []string
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		items = append(items, scanner.Text())
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("failed to read file: %w", err)
	}

	return items, nil
}

func (qs *QueueService) AddToQueue(text string) error {
	respChan := make(chan operationResult)
	qs.opChan <- operation{
		opType:   "add",
		text:     text,
		respChan: respChan,
	}

	result := <-respChan
	return result.err
}

func (qs *QueueService) GetQueue() ([]string, error) {
	respChan := make(chan operationResult)
	qs.opChan <- operation{
		opType:   "read",
		respChan: respChan,
	}

	result := <-respChan
	return result.data, result.err
}

func handleAddToQueue(qs *QueueService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}

		var req AddRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, fmt.Sprintf("Invalid JSON: %v", err), http.StatusBadRequest)
			return
		}

		if req.Text == "" {
			http.Error(w, "Text field is required", http.StatusBadRequest)
			return
		}

		if err := qs.AddToQueue(req.Text); err != nil {
			log.Printf("Error adding to queue: %v", err)
			http.Error(w, "Failed to add to queue", http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
	}
}

func handleGetQueue(qs *QueueService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}

		lines, err := qs.GetQueue()
		if err != nil {
			log.Printf("Error reading queue: %v", err)
			http.Error(w, "Failed to read queue", http.StatusInternalServerError)
			return
		}

		// Parse lines into structured format
		items := make([]QueueItem, 0, len(lines))
		for _, line := range lines {
			parts := strings.SplitN(line, "|", 2)
			if len(parts) == 2 {
				items = append(items, QueueItem{
					Time: parts[0],
					Item: parts[1],
				})
			} else {
				// Handle malformed lines
				items = append(items, QueueItem{
					Time: "",
					Item: line,
				})
			}
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(QueueResponse{Items: items})
	}
}

func main() {
	port := flag.String("port", "", "Port to listen on")
	queueFile := flag.String("queue-file", "", "Path to queue file")
	flag.Parse()

	// Check environment variables if flags not set
	if *port == "" {
		*port = os.Getenv("PORT")
		if *port == "" {
			*port = "8080"
		}
	}

	if *queueFile == "" {
		*queueFile = os.Getenv("QUEUE_FILE")
		if *queueFile == "" {
			*queueFile = "queue.txt"
		}
	}

	log.Printf("Starting queue service...")
	log.Printf("Queue file: %s", *queueFile)
	log.Printf("Port: %s", *port)

	qs, err := NewQueueService(*queueFile)
	if err != nil {
		log.Fatalf("Failed to initialize queue service: %v", err)
	}

	http.HandleFunc("/queue", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPost:
			handleAddToQueue(qs)(w, r)
		case http.MethodGet:
			handleGetQueue(qs)(w, r)
		default:
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		}
	})

	addr := ":" + *port
	log.Printf("Server listening on %s", addr)
	if err := http.ListenAndServe(addr, nil); err != nil {
		log.Fatal(err)
	}
}
