package quickadd

import (
	"encoding/json"
	"math"
	"os"
	"runtime"
	"sort"
	"strings"
	"testing"
	"time"
)

// TestQualityReport измеряет разбор на обоих наборах фраз и пишет результат в файл из QUALITY_REPORT.
// По этому файлу строятся графики в README: make metrics. Без переменной тест пропускается.
func TestQualityReport(t *testing.T) {
	out := os.Getenv("QUALITY_REPORT")
	if out == "" {
		t.Skip("задайте QUALITY_REPORT=путь/к/файлу.json")
	}

	type score struct {
		Simple  int `json:"simple"`
		Right   int `json:"right"`
		Asked   int `json:"asked"`
		Wrong   int `json:"wrong"`
		Complex int `json:"complex"`
		Passed  int `json:"passed_to_ai"`
		Taken   int `json:"taken_without_ai"`
	}
	const rounds = 300
	var micros []float64
	scores := map[string]*score{}
	for _, name := range []string{"corpus", "fresh"} {
		raw, err := os.ReadFile("testdata/" + name + ".json")
		if err != nil {
			t.Fatal(err)
		}
		var cases []corpusCase
		if err := json.Unmarshal(raw, &cases); err != nil {
			t.Fatal(err)
		}
		s := &score{}
		scores[name] = s
		for _, c := range cases {
			start := time.Now()
			for range rounds {
				Parse(c.Text, testNow)
			}
			micros = append(micros, float64(time.Since(start).Nanoseconds())/rounds/1000)

			res := Parse(c.Text, testNow)
			if c.Route == "ai" {
				s.Complex++
				if res.Ready {
					s.Taken++
				} else {
					s.Passed++
				}
				continue
			}
			s.Simple++
			var want, got []string
			for _, w := range c.Tasks {
				want = append(want, w.line())
			}
			for _, g := range res.Tasks {
				got = append(got, taskLine(g))
			}
			switch {
			case !res.Ready:
				s.Asked++
			case strings.Join(want, "\n") == strings.Join(got, "\n"):
				s.Right++
			default:
				s.Wrong++
			}
		}
	}

	sort.Float64s(micros)
	at := func(p float64) float64 { return math.Round(micros[int(p*float64(len(micros)-1))]*10) / 10 }
	hist := map[int]int{}
	for _, m := range micros {
		hist[int(m/2)*2]++
	}
	report := map[string]any{
		"scores": scores,
		"speed": map[string]any{
			"phrases": len(micros), "median_us": at(.5), "p95_us": at(.95), "max_us": at(1), "histogram_2us": hist,
			"go": runtime.Version(), "platform": runtime.GOOS + "/" + runtime.GOARCH,
		},
	}
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(out, append(data, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
}
