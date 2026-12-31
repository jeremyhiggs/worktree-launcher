package rex

import (
	"encoding/json"
	"io"
	"slices"
	"strings"

	"github.com/junegunn/fzf/src/algo"
	"github.com/junegunn/fzf/src/util"
)

// RepositoryMatches reads candidates from the block's local search process.
func RepositoryMatches(reader io.Reader) ([]int, error) {
	var request struct {
		Query      string   `json:"query"`
		Candidates []string `json:"candidates"`
	}
	if err := json.NewDecoder(reader).Decode(&request); err != nil {
		return nil, err
	}
	return matchRepositories(request.Query, request.Candidates), nil
}

func init() {
	algo.Init("default")
}

// matchRepositories returns ranked, one-based indexes for the Rex block.
func matchRepositories(query string, candidates []string) []int {
	words := strings.Fields(query)
	if len(candidates) == 0 || len(words) == 0 {
		indexes := make([]int, len(candidates))
		for i := range indexes {
			indexes[i] = i + 1
		}
		return indexes
	}
	type term struct {
		pattern       []rune
		caseSensitive bool
		normalize     bool
	}
	terms := make([]term, 0, len(words))
	for _, word := range words {
		lower := strings.ToLower(word)
		pattern := []rune(word)
		normalize := slices.Equal(algo.NormalizeRunes(pattern), pattern)
		terms = append(terms, term{pattern, lower != word, normalize})
	}

	type match struct{ index, score int }
	matches := make([]match, 0, len(candidates))
	slab := util.MakeSlab(100*1024, 2048)
candidateLoop:
	for index, candidate := range candidates {
		score := 0
		text := util.ToChars([]byte(candidate))
		for _, term := range terms {
			result, _ := algo.FuzzyMatchV2(term.caseSensitive, term.normalize, true, &text, term.pattern, false, slab)
			if result.Start < 0 {
				continue candidateLoop
			}
			score += result.Score
		}
		matches = append(matches, match{index + 1, score})
	}
	slices.SortStableFunc(matches, func(a, b match) int { return b.score - a.score })
	indexes := make([]int, 0, len(matches))
	for _, match := range matches {
		indexes = append(indexes, match.index)
	}
	return indexes
}
