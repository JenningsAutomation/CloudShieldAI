package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"strings"

	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/bedrockruntime"
	"github.com/jackc/pgx/v5"
	"github.com/joho/godotenv"
)

// DocumnetChunk represents a single chunkized piece of text ready for embedding
type DocumentChunk struct {
	Index   int
	Content string
}

// BedrockRequest represents the payload format for Amazon Titan Text Embeddings V2
type BedrockRequest struct {
	InputText string `json:"inputText"`
}

// BedrockResponse captures the hig-dimensional vector array from AWS
type BedrockResponse struct {
	Embedding []float32 `json:"embedding"`
}

func main() {
	ctx := context.Background()

	// Load the local .env
	err := godotenv.Load()
	if err != nil {
		log.Println(".env file not found")
	}

	// 1. Establish hig-performance connection to PostgresSQL container
	// Replace localhost with your contianer IP if running outside host networking
	dbURI := os.Getenv("DATABASE_URL")
	if dbURI == "" {
		log.Fatalf("Critical Error, DATABASE_URL not configured")
	}

	conn, err := pgx.Connect(ctx, dbURI)
	if err != nil {
		log.Fatalf("Unable to connect to database: %v\n", err)
	}
	defer conn.Close(ctx)
	fmt.Println(" Connected to CloudShield PostgresSQL successfully!")

	// 2. Initialize the AWS SDK Configuration (Pulls IAM Roles or env credentials)
	awsCfg, err := config.LoadDefaultConfig(ctx, config.WithRegion("us-east-1"))
	if err != nil {
		log.Fatalf("Failed to load AWS configuration: %v\n", err)
	}
	bedrockClient := bedrockruntime.NewFromConfig(awsCfg)

	// Mock incoming document payload
	mockDocumentID := "00000000-0000-0000-0000-000000000000"
	rawText := `AWS IAM Policy Principle: Always enforce Least Privilege. Avoid using wildcard '*' actions in production.
	Ensure all security groups restrict Port 22 SSH access to explicit enterprise corporate CIDR blocks.
	AWS CloudTrail must be enabled globally across all active regions and integrated with AWS KMS keys for log encryption.`

	// 3. Chunk the document using an overlapping sliding window
	chunks := ChunkText(rawText, 150, 30)
	fmt.Sprintf("Splitting document into %d managed chunks.\n", len(chunks))

	// 4. Process chunks sequentially
	for _, chunk := range chunks {
		fmt.Printf("Processing Chunk %d... ", chunk.Index)

		// Call Bedrock to generate 1536-dimension vectors
		embedding, err := GetVectorEmbedding(ctx, bedrockClient, chunk.Content)
		if err != nil {
			log.Printf(" Failed to embed %d: %v\n", chunk.Index, err)
			continue
		}

		// Convert vector array into PostgreSQL format: `[0.11, -0.42, 0.93,....]`
		vectorString := formatVectorForPostgres(embedding)

		// Insert into pgvector layer
		query := `INSERT INTO document_chunks (document_id, chunk_index, content, embedding)
					VALUES ($1, $2, $3, $4);`
		_, err = conn.Exec(ctx, query, mockDocumentID, chunk.Index, chunk.Content, vectorString)
		if err != nil {
			log.Printf("Failed Database insert for chunk %d: %v\n", chunk.Index, err)
			continue
		}
		fmt.Println("Saved to pgvector successfully.")
	}
}

// ChunkText implements a basic words-based sliding window chunker
func ChunkText(text string, chunkSize int, overlap int) []DocumentChunk {
	words := strings.Fields(text)
	var chunks []DocumentChunk
	chunkIndex := 0

	for i := 0; i < len(words); i += (chunkSize - overlap) {
		end := i + chunkSize
		if end > len(words) {
			end = len(words)
		}
		chunkContent := strings.Join(words[i:end], " ")
		chunks = append(chunks, DocumentChunk{
			Index:   chunkIndex,
			Content: chunkContent,
		},
		)
		chunkIndex++
		if end == len(words) {
			break
		}
	}
	return chunks
}

// GetVectorEmbedding invokes Amazon Bedrock Titan v2 to extract text semantics
func GetVectorEmbedding(ctx context.Context, client *bedrockruntime.Client, text string) ([]float32, error) {
	reqPayload := BedrockRequest{InputText: text}
	bodyBytes, err := json.Marshal(reqPayload)
	if err != nil {
		return nil, err
	}

	// Target the production Titan Text Embedding v2 model
	modelID := "amazon.titan-embed-text-v2:0"

	output, err := client.InvokeModel(ctx, &bedrockruntime.InvokeModelInput{
		ModelId:     &modelID,
		ContentType: ptr("application/json"),
		Accept:      ptr("application/json"),
		Body:        bodyBytes,
	})
	if err != nil {
		return nil, err
	}

	var respPayload BedrockResponse
	if err := json.Unmarshal(output.Body, &respPayload); err != nil {
		return nil, err
	}
	return respPayload.Embedding, nil
}

func formatVectorForPostgres(v []float32) string {
	var sb strings.Builder
	sb.WriteString("[")
	for i, f := range v {
		sb.WriteString(fmt.Sprintf("%f", f))
		if i < len(v)-1 {
			sb.WriteString(",")
		}
	}
	sb.WriteString("]")
	return sb.String()
}

func ptr(s string) *string { return &s }
