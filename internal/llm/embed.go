package llm

import (
	"context"
	"math"
)

// Embedder turns texts into vectors: the OpenAI-compatible `/embeddings`
// route, or a fake in tests.
type Embedder interface {
	Embed(ctx context.Context, model string, dims int, texts []string) ([][]float32, error)
}

// Embed returns one vector per text, normalized to length 1 (so cosine
// similarity is a dot product). `dims` > 0 asks for shorter vectors, which
// models that support it (text-embedding-3) honour; if the proxy refuses the
// parameter, it is asked again without it.
func (c Client) Embed(ctx context.Context, model string, dims int, texts []string) ([][]float32, error) {
	type item struct {
		Index     int       `json:"index"`
		Embedding []float32 `json:"embedding"`
	}
	var out struct {
		Data []item `json:"data"`
	}
	body := map[string]any{"model": model, "input": texts}
	if dims > 0 {
		body["dimensions"] = dims
	}
	err := c.do(ctx, "POST", "/embeddings", body, &out)
	if err != nil && dims > 0 {
		delete(body, "dimensions")
		err = c.do(ctx, "POST", "/embeddings", body, &out)
	}
	if err != nil {
		return nil, err
	}
	vecs := make([][]float32, len(texts))
	for i, d := range out.Data {
		at := d.Index
		if at < 0 || at >= len(vecs) {
			at = i
		}
		vecs[at] = Normalize(d.Embedding)
	}
	return vecs, nil
}

// Normalize scales a vector to length 1 (a zero vector stays zero).
func Normalize(v []float32) []float32 {
	var sum float64
	for _, x := range v {
		sum += float64(x) * float64(x)
	}
	if sum == 0 {
		return v
	}
	n := float32(1 / math.Sqrt(sum))
	out := make([]float32, len(v))
	for i, x := range v {
		out[i] = x * n
	}
	return out
}

// Dot is the cosine similarity of two normalized vectors of the same length.
func Dot(a, b []float32) float32 {
	if len(a) != len(b) {
		return 0
	}
	var s float32
	for i := range a {
		s += a[i] * b[i]
	}
	return s
}
