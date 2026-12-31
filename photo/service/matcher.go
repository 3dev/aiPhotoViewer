package service

import (
	"math"

	"github.com/3dev/photo/model"
)

// CosineSimilarity computes the cosine similarity between two vectors, clamped to [-1, 1].
// Returns 0 for empty, mismatched, or zero-norm vectors.
func CosineSimilarity(a, b []float64) float64 {
	if len(a) == 0 || len(a) != len(b) {
		return 0
	}
	var dot, normA, normB float64
	for i := range a {
		dot += a[i] * b[i]
		normA += a[i] * a[i]
		normB += b[i] * b[i]
	}
	if normA == 0 || normB == 0 {
		return 0
	}
	sim := dot / (math.Sqrt(normA) * math.Sqrt(normB))
	if sim > 1 {
		return 1
	}
	if sim < -1 {
		return -1
	}
	return sim
}

// MatchEmbedding compares query against a user's tagged face samples and returns the highest-scoring
// person (by best nearest-neighbor cosine similarity) if it clears threshold.
func MatchEmbedding(query []float64, samples []model.FaceSample, threshold float64) *model.FaceSuggestion {
	if len(query) == 0 || len(samples) == 0 {
		return nil
	}

	bestPerPerson := make(map[string]model.FaceSuggestion)
	for _, s := range samples {
		if s.PersonID == "" || len(s.Embedding) == 0 {
			continue
		}
		score := CosineSimilarity(query, s.Embedding)
		if cur, ok := bestPerPerson[s.PersonID]; !ok || score > cur.Score {
			bestPerPerson[s.PersonID] = model.FaceSuggestion{
				PersonID:   s.PersonID,
				PersonName: s.PersonName,
				Score:      score,
			}
		}
	}

	var best *model.FaceSuggestion
	for _, cand := range bestPerPerson {
		if cand.Score < threshold {
			continue
		}
		if best == nil || cand.Score > best.Score {
			c := cand
			best = &c
		}
	}
	if best == nil {
		return nil
	}
	best.Score = math.Round(best.Score*1000) / 1000
	return best
}
