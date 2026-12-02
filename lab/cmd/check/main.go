// check roda a verificação de um desafio: go run ./lab/cmd/check 01 [--quick]
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"

	c01 "queuelab/challenges/01-fila-em-memoria"
	"queuelab/lab/harness"
)

var challenges = map[string]harness.Challenge{
	c01.Challenge.ID: c01.Challenge,
}

func main() {
	var id string
	quick := false
	for _, a := range os.Args[1:] {
		switch a {
		case "--quick", "-q":
			quick = true
		default:
			id = a
		}
	}
	if len(id) == 1 {
		id = "0" + id
	}
	c, ok := challenges[id]
	if !ok {
		ids := make([]string, 0, len(challenges))
		for k := range challenges {
			ids = append(ids, k)
		}
		sort.Strings(ids)
		fmt.Fprintf(os.Stderr, "uso: make check C=NN [Q=1]   (desafios: %v)\n", ids)
		os.Exit(2)
	}
	root, err := findRoot()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	os.Exit(harness.Run(root, c, quick))
}

func findRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("go.mod não encontrado: rode dentro do queue-lab")
		}
		dir = parent
	}
}
