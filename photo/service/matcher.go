package service

import (
	"math"

	"github.com/3dev/photo/model"
)

// PickSuggestionFromMatches aggregates top-K vector hits by person_id using cumulative similarity
// so multiple corroborating neighbors beat a single borderline outlier. Returns the winning person
// with their highest cosine similarity rounded to 3 decimal places.
func PickSuggestionFromMatches(matches []model.VectorMatch, threshold float64) *model.FaceSuggestion {
	if len(matches) == 0 {
		return nil
	}

	type candidate struct {
		personID   string
		personName string
		totalScore float64
		bestScore  float64
	}
	byPerson := make(map[string]*candidate)
	for _, m := range matches {
		if m.PersonID == "" || m.Score < threshold {
			continue
		}
		cand, ok := byPerson[m.PersonID]
		if !ok {
			byPerson[m.PersonID] = &candidate{
				personID:   m.PersonID,
				personName: m.PersonName,
				totalScore: m.Score,
				bestScore:  m.Score,
			}
			continue
		}
		cand.totalScore += m.Score
		if m.Score > cand.bestScore {
			cand.bestScore = m.Score
			cand.personName = m.PersonName
		}
	}

	var best *candidate
	for _, cand := range byPerson {
		if best == nil ||
			cand.totalScore > best.totalScore ||
			(cand.totalScore == best.totalScore && cand.bestScore > best.bestScore) ||
			(cand.totalScore == best.totalScore && cand.bestScore == best.bestScore && cand.personID < best.personID) {
			best = cand
		}
	}
	if best == nil {
		return nil
	}
	return &model.FaceSuggestion{
		PersonID:   best.personID,
		PersonName: best.personName,
		Score:      math.Round(best.bestScore*1000) / 1000,
	}
}
