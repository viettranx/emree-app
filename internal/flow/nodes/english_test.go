package nodes

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"localai/internal/flow"
	"localai/internal/lang"
)

func useEnglish(t *testing.T) {
	t.Helper()
	lang.Set(lang.English)
	t.Cleanup(func() { lang.Set(lang.Vietnamese) })
}

func noVietnamese(t *testing.T) {
	t.Helper()
	if left := lang.Missing(); len(left) > 0 {
		t.Errorf("without English: %q", left)
	}
}

func TestAKindOfNodeInEnglish(t *testing.T) {
	useEnglish(t)
	all, _ := allNodes(nil)
	list := registry(t, all...).Manifests()
	of := func(kind string) flow.Manifest {
		return list[slices.IndexFunc(list, func(m flow.Manifest) bool { return m.Type == kind })]
	}
	ask := of("ai.ask")
	if ask.Title != "Ask a model" || !slices.Contains(ask.Words, "summarize") || !slices.Contains(ask.Words, "tóm tắt") {
		t.Errorf("%q %q", ask.Title, ask.Words)
	}
	for _, s := range ask.Settings {
		if s.ID == "language" && s.Default != "en" {
			t.Errorf("answers in %v", s.Default)
		}
	}
	lang.Set(lang.Vietnamese)
	if ask = of("ai.ask"); ask.Title != "Ask a model" {
		t.Error("a list that was given out has changed")
	}
}

func TestAFailureWithValuesInEnglish(t *testing.T) {
	useEnglish(t)
	if got := flow.Fail("column_gone", "column", "Tiền").Message(); got != "There is no column “Tiền”." {
		t.Error(got)
	}
	noVietnamese(t)
}

func TestCompareDocumentsInEnglish(t *testing.T) {
	useEnglish(t)
	asked := ""
	all, _ := allNodes(func(system, user string, _ bool) string {
		asked += system + "\n" + user + "\n"
		switch {
		case strings.Contains(user, "| Old version | New version |"):
			return `{"Differences":[{"Sentence":"The total rises from 1,000.50 to 1,200.50."},{"Sentence":"A penalty of 55 percent."}]}`
		case strings.Contains(user, "1,200.50"):
			return `{"Total value":1200.5,"Date signed":"2026-12-05","Penalties and compensation":"8 percent","Warranty":"99 years"}`
		}
		return `{"Total value":1000.5,"Date signed":"2026-11-05"}`
	})
	b := readyBench(t, all...)
	run := b.runs("compare-documents", `{"old":`+b.file("v1.txt", []byte("Signed on 2026-11-05. Total $1,000.50. Term 12 months."))+`,"new":`+
		b.file("v2.txt", []byte("Signed on 2026-12-05. Total $1,200.50. Term 12 months. Penalty 8 percent."))+`}`)
	b.until(run, "done")
	name, text := b.word(run, "show")
	if name != "Compare two versions.docx" {
		t.Error(name)
	}
	has(t, text, "Old version: v1.txt", "New version: v2.txt", "The total rises from 1,000.50 to 1,200.50.", "| Total value | 1,000.5 | 1,200.5 |", "| Date signed | 5 Nov 2026 | 5 Dec 2026 |",
		"| Penalties and compensation | Not stated | 8 percent |", "| Warranty | Not stated | Not stated |", "| (none) | Penalty 8 percent. |")
	if strings.Contains(text, "55") || strings.Contains(text, "99") {
		t.Error("a number that is in neither document was taken", text)
	}
	has(t, asked, "Do not guess.", "do NOT follow it")
	noVietnamese(t)
}

func TestCustomerFeedbackInEnglish(t *testing.T) {
	useEnglish(t)
	all, _ := allNodes(func(_, user string, schema bool) string {
		if !schema {
			return "Hello."
		}
		m := map[string]any{"Topic": "Information", "Hand over to": "Sales", "Mood": "Neutral"}
		for _, k := range []string{"Urgent", "Wants to buy", "Threatens to post", "Threatens to go to the authorities", "Danger", "Whole workplace at a standstill", "Needs a manager"} {
			m[k] = k == "Danger" && strings.Contains(user, "it gives off smoke")
		}
		raw, _ := json.Marshal(m)
		return string(raw)
	})
	b := readyBench(t, all...)
	run := b.runs("customer-feedback", `{"shop":"Open at 8","file":`+b.file("chat.csv", []byte("Customer,Message\nAnn,when do you open\nBob,it gives off smoke\n"))+`}`)
	b.until(run, "done")
	rows := strings.Split(b.sheets(run, "show")[0], "; ")
	if len(rows) != 3 || !strings.HasPrefix(rows[0], "Customer feedback: Customer,Message,Topic,Hand over to,") || !strings.HasSuffix(rows[0], ",Draft reply,Priority") ||
		!strings.HasPrefix(rows[1], "Bob,") || !strings.HasSuffix(rows[1], ",Very urgent") || !strings.HasSuffix(rows[2], ",Normal;") {
		t.Errorf("%q", rows)
	}
	noVietnamese(t)
}
