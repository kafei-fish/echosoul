package vectorstore

import (
	"context"
	"fmt"
	"strconv"

	milvusclient "github.com/milvus-io/milvus-sdk-go/v2/client"
	"github.com/milvus-io/milvus-sdk-go/v2/entity"
)

// sdkAdapter bridges the internal milvusAPI interface to the real Milvus Go SDK.
type sdkAdapter struct {
	c milvusclient.Client
}

func newSDKAdapter(ctx context.Context, addr string) (*sdkAdapter, error) {
	c, err := milvusclient.NewDefaultGrpcClient(ctx, addr)
	if err != nil {
		return nil, fmt.Errorf("connect milvus %q: %w", addr, err)
	}
	return &sdkAdapter{c: c}, nil
}

func (a *sdkAdapter) hasCollection(ctx context.Context, name string) (bool, error) {
	return a.c.HasCollection(ctx, name)
}

func (a *sdkAdapter) createCollection(ctx context.Context, name string, dim int) error {
	schema := &entity.Schema{
		CollectionName: name,
		AutoID:         false,
		Fields: []*entity.Field{
			{
				Name:       "id",
				DataType:   entity.FieldTypeVarChar,
				PrimaryKey: true,
				TypeParams: map[string]string{"max_length": "128"},
			},
			{
				Name:     "vector",
				DataType: entity.FieldTypeFloatVector,
				TypeParams: map[string]string{
					"dim": strconv.Itoa(dim),
				},
			},
			{
				Name:     "payload",
				DataType: entity.FieldTypeJSON,
			},
		},
	}
	if err := a.c.CreateCollection(ctx, schema, 1); err != nil {
		return fmt.Errorf("create collection: %w", err)
	}

	idx, err := entity.NewIndexIvfFlat(entity.COSINE, 128)
	if err != nil {
		return fmt.Errorf("new ivf-flat index: %w", err)
	}
	if err := a.c.CreateIndex(ctx, name, "vector", idx, false); err != nil {
		return fmt.Errorf("create index: %w", err)
	}

	if err := a.c.LoadCollection(ctx, name, false); err != nil {
		return fmt.Errorf("load collection: %w", err)
	}
	return nil
}

func (a *sdkAdapter) insert(ctx context.Context, name string, ids []string, vectors [][]float32, payloads [][]byte) error {
	dim := len(vectors[0])
	idCol := entity.NewColumnVarChar("id", ids)
	vecCol := entity.NewColumnFloatVector("vector", dim, vectors)
	payloadCol := entity.NewColumnJSONBytes("payload", payloads)
	_, err := a.c.Insert(ctx, name, "", idCol, vecCol, payloadCol)
	return err
}

func (a *sdkAdapter) search(ctx context.Context, name string, vec []float32, topK int) ([]rawHit, error) {
	sp, err := entity.NewIndexIvfFlatSearchParam(16)
	if err != nil {
		return nil, fmt.Errorf("new search param: %w", err)
	}

	vectors := []entity.Vector{entity.FloatVector(vec)}
	results, err := a.c.Search(ctx, name, nil, "", []string{"id", "payload"}, vectors, "vector", entity.COSINE, topK, sp)
	if err != nil {
		return nil, err
	}
	if len(results) == 0 {
		return nil, nil
	}

	sr := results[0]
	hits := make([]rawHit, sr.ResultCount)
	for i := 0; i < sr.ResultCount; i++ {
		id, err := sr.IDs.GetAsString(i)
		if err != nil {
			return nil, fmt.Errorf("read id[%d]: %w", i, err)
		}

		var payload []byte
		for _, col := range sr.Fields {
			if col.Name() == "payload" {
				v, getErr := col.Get(i)
				if getErr != nil {
					return nil, fmt.Errorf("read payload[%d]: %w", i, getErr)
				}
				if b, ok := v.([]byte); ok {
					payload = b
				}
			}
		}

		hits[i] = rawHit{
			ID:      id,
			Score:   sr.Scores[i],
			Payload: payload,
		}
	}
	return hits, nil
}
