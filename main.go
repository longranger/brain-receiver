package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"

	"github.com/jackc/pgx/v5"
)

type IngestRequest struct {
	RepoID   string `json:"repo_id"`
	TenantID string `json:"tenant_id"`
	Content  string `json:"content"`
	RepoName string `json:"repo_name"`
}

func main() {
	dbURL := os.Getenv("DATABASE_URL")
	conn, err := pgx.Connect(context.Background(), dbURL)
	if err != nil {
		log.Fatalf("DB Connection Failed: %v", err)
	}
	defer conn.Close(context.Background())

	// Health Check Endpoint
	http.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "OK - Brain is pulsing.")
	})

	// Ingest Endpoint
	http.HandleFunc("/ingest", func(w http.ResponseWriter, r *http.Request) {
		var req IngestRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "Bad JSON", 400)
			return
		}

		// Vectorize using Qwen-3
		vector, err := getEmbedding(req.Content)
		if err != nil {
			log.Printf("Ollama Error: %v", err)
			http.Error(w, "Ollama Failure", 500)
			return
		}

		// Store
		_, err = conn.Exec(context.Background(),
			"INSERT INTO memories (content, embedding, repo_id, tenant_id, repo_name) VALUES ($1, $2, $3, $4, $5)",
			req.Content, vector, req.RepoID, req.TenantID, req.RepoName)

		if err != nil {
			log.Printf("DB Error: %v", err)
			http.Error(w, "DB Failure", 500)
			return
		}
		w.WriteHeader(200)
	})

	log.Println("🧠 Receiver live on :44321")
	log.Fatal(http.ListenAndServe(":44321", nil))
}

func getEmbedding(text string) ([]float32, error) {
	requestBody, _ := json.Marshal(map[string]string{
		"model":  "qwen3-embedding",
		"prompt": text,
	})
	resp, err := http.Post("http://localhost:11434/api/embeddings", "application/json", bytes.NewBuffer(requestBody))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var out struct { Embedding []float32 `json:"embedding"` }
	body, _ := io.ReadAll(resp.Body)
	json.Unmarshal(body, &out)
	return out.Embedding, nil
}
