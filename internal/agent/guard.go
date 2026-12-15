package agent

import (
	"crypto/sha256"
	"encoding/json"

	"gcoder/internal/provider/deepseek"
)

type guard struct {
	last  [32]byte
	count int
}

func (g *guard) observe(fn deepseek.Function, result string) int {
	var args any
	if json.Unmarshal([]byte(fn.Arguments), &args) != nil {
		args = fn.Arguments
	}
	data, _ := json.Marshal([]any{fn.Name, args, result})
	sum := sha256.Sum256(data)
	if g.last != sum {
		g.last = sum
		g.count = 0
	}
	g.count++
	return g.count
}
