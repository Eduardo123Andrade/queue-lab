package harness

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"time"
)

// Challenge é o que cada challenges/NN-slug/check.go registra.
type Challenge struct {
	ID    string
	Title string
	Run   func(s *Session)
}

type CaseResult struct {
	Section string `json:"section"`
	Name    string `json:"name"`
	OK      bool   `json:"ok"`
	Detail  string `json:"detail,omitempty"`
	Ms      int64  `json:"ms"`
}

type MetricResult struct {
	Name   string  `json:"name"`
	Value  float64 `json:"value"`
	Unit   string  `json:"unit"`
	Target string  `json:"target,omitempty"`
	OK     bool    `json:"ok"`
}

// Session acumula os resultados de uma execução do check.
type Session struct {
	Root  string
	Quick bool

	section string
	Cases   []CaseResult   `json:"cases"`
	Metrics []MetricResult `json:"metrics"`
	aborted string
}

func (s *Session) Section(title string) {
	s.section = title
	fmt.Printf("\n\033[1m%s\033[0m\n", title)
}

// Case roda fn e registra ✅/❌. Retornar erro (ou panic) reprova o caso.
func (s *Session) Case(name string, fn func(ctx context.Context) error) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	start := time.Now()
	err := func() (err error) {
		defer func() {
			if r := recover(); r != nil {
				// panic(string) = falha esperada de um helper (mustCreate etc.); outros = bug no check.
				if msg, ok := r.(string); ok {
					err = fmt.Errorf("%s", msg)
				} else {
					err = fmt.Errorf("panic no check: %v\n%s", r, debug.Stack())
				}
			}
		}()
		return fn(ctx)
	}()
	res := CaseResult{Section: s.section, Name: name, OK: err == nil, Ms: time.Since(start).Milliseconds()}
	if err != nil {
		res.Detail = err.Error()
		fmt.Printf("  ❌ %s\n%s\n", name, indent(err.Error(), "     "))
	} else {
		fmt.Printf("  ✅ %s \033[2m(%dms)\033[0m\n", name, res.Ms)
	}
	s.Cases = append(s.Cases, res)
	return err == nil
}

// Metric registra um número. target vazio = só informativo.
func (s *Session) Metric(name string, value float64, unit, target string, ok bool) {
	m := MetricResult{Name: name, Value: value, Unit: unit, Target: target, OK: ok || target == ""}
	icon := "📊"
	if target != "" {
		icon = map[bool]string{true: "✅", false: "❌"}[ok]
	}
	t := ""
	if target != "" {
		t = fmt.Sprintf("  \033[2m(meta %s)\033[0m", target)
	}
	fmt.Printf("  %s %s: %s %s%s\n", icon, name, fmtNum(value), unit, t)
	s.Metrics = append(s.Metrics, m)
}

// Abort interrompe o check (ex.: o broker nem compila).
func (s *Session) Abort(reason string) {
	s.aborted = reason
	panic(abortSignal{})
}

type abortSignal struct{}

// StartBroker compila e sobe um broker. Encerra o check se falhar.
func (s *Session) StartBroker(race bool) *Broker {
	b, err := BuildBroker(s.Root, race)
	if err != nil {
		s.Abort(err.Error())
	}
	if err := b.Start(); err != nil {
		s.Abort(err.Error())
	}
	return b
}

// FinishBroker para o broker e reprova se ele caiu sozinho ou se o race detector achou algo.
func (s *Session) FinishBroker(b *Broker) {
	crashed := !b.Alive()
	b.Stop()
	logs := b.Logs()
	s.Case("o broker continuou de pé durante todo o teste", func(context.Context) error {
		if crashed {
			return fmt.Errorf("o processo morreu. Fim dos logs:\n%s", tail(logs, 40))
		}
		return nil
	})
	if b.Race {
		s.Case("race detector: nenhum data race", func(context.Context) error {
			if i := strings.Index(logs, "WARNING: DATA RACE"); i >= 0 {
				n := strings.Count(logs, "WARNING: DATA RACE")
				return fmt.Errorf("%d data race(s) detectado(s). Primeiro:\n%s", n, head(logs[i:], 45))
			}
			return nil
		})
	}
	b.Cleanup()
}

// Run executa o desafio, imprime o resumo e salva results/check-NN.json. Retorna o exit code.
func Run(root string, c Challenge, quick bool) int {
	s := &Session{Root: root, Quick: quick}
	fmt.Printf("\033[1mDesafio %s: %s\033[0m\n", c.ID, c.Title)
	func() {
		defer func() {
			if r := recover(); r != nil {
				if _, ok := r.(abortSignal); !ok {
					panic(r)
				}
			}
		}()
		c.Run(s)
	}()

	failed := 0
	for _, r := range s.Cases {
		if !r.OK {
			failed++
		}
	}
	for _, m := range s.Metrics {
		if !m.OK {
			failed++
		}
	}
	fmt.Println()
	if s.aborted != "" {
		fmt.Printf("❌ check interrompido:\n%s\n", indent(s.aborted, "   "))
		failed++
	} else if failed == 0 {
		fmt.Printf("✅ desafio %s: tudo certo (%d casos, %d métricas)\n", c.ID, len(s.Cases), len(s.Metrics))
	} else {
		fmt.Printf("❌ desafio %s: %d item(ns) reprovado(s)\n", c.ID, failed)
	}

	out := map[string]any{
		"challenge": c.ID, "at": time.Now().Format(time.RFC3339), "quick": quick,
		"passed": failed == 0, "aborted": s.aborted, "cases": s.Cases, "metrics": s.Metrics,
	}
	if data, err := json.MarshalIndent(out, "", "  "); err == nil {
		_ = os.MkdirAll(filepath.Join(root, "results"), 0o755)
		_ = os.WriteFile(filepath.Join(root, "results", "check-"+c.ID+".json"), data, 0o644)
	}
	if failed > 0 {
		return 1
	}
	return 0
}

func indent(s, prefix string) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	for i, l := range lines {
		lines[i] = prefix + l
	}
	return strings.Join(lines, "\n")
}

func head(s string, n int) string {
	lines := strings.Split(s, "\n")
	if len(lines) > n {
		lines = append(lines[:n], "...")
	}
	return strings.Join(lines, "\n")
}

func tail(s string, n int) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}

func fmtNum(v float64) string {
	if v == float64(int64(v)) {
		return fmt.Sprintf("%d", int64(v))
	}
	return fmt.Sprintf("%.1f", v)
}
