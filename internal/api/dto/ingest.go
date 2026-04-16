package dto

// IngestRequest is the JSON body for POST /v1/documents.
type IngestRequest struct {
	Title   string `json:"title"`
	Content string `json:"content"`
	Source  string `json:"source,omitempty"`
}

// IngestResponse is returned on successful document ingestion.
type IngestResponse struct {
	DocumentID    string `json:"document_id"`
	FragmentCount int    `json:"fragment_count"`
	EmbeddingDim  int    `json:"embedding_dim"`
}
