package chat

import (
	"strings"
	"testing"

	"localai/internal/agent"
	"localai/internal/lang"
)

func useEnglish(t *testing.T) {
	t.Helper()
	lang.Set(lang.English)
	t.Cleanup(func() { lang.Set(lang.Vietnamese) })
}

func TestAskingForTheWebInEnglish(t *testing.T) {
	useEnglish(t)
	found := Message{Role: "assistant", Steps: []agent.Step{{Tool: agent.WebSearch}}}
	for text, want := range map[string][2]bool{ // alone, and two answers after pages were found
		"Can you look up steel prices online?":      {true, true},
		"Search the web for RTX 5070 prices":        {true, true},
		"open the second link":                      {false, true},
		"Read number 2 for me":                      {false, true},
		"Write a post about running an online shop": {false, false},
		"Explain neural networks":                   {false, false},
		"Thank you":                                 {false, false},
		"Tìm giúp anh giá thép trên mạng":           {true, true},
	} {
		q := Message{Role: "user", Text: text}
		if got := [2]bool{asksForWeb([]Message{q}), asksForWeb([]Message{{Role: "user"}, found, {Role: "user"}, {Role: "assistant"}, q})}; got != want {
			t.Error(text, got)
		}
	}
}

func TestSayingItSearchedInEnglish(t *testing.T) {
	useEnglish(t)
	for text, want := range map[string]bool{
		"I searched for more details on this topic.":         true,
		"I've just looked it up.":                            true,
		"I found a few useful articles.":                     true,
		"I have checked online and the price is 12 million.": true,
		"Scientists have found a new species.":               false,
		"I found three spelling mistakes in this text.":      false,
		"I looked at your request, and here is the letter:":  false,
		"Em đã tìm kiếm chi tiết hơn về chủ đề này.":         true,
	} {
		if saysItSearched(text) != want {
			t.Error(text)
		}
	}
}

func TestKeptLinesInEnglish(t *testing.T) {
	useEnglish(t)
	text := "<tai_lieu ten=\"Source [1]: Rent\">\n1: Hello\n2: The rent is 12 million\n3: Thank you\n4: House number 7\n5: Rent starts in March\n</tai_lieu>"
	if got := keepLines(text, "How much is the rent?", 66); !strings.Contains(got, "2: The rent is 12 million") || !strings.Contains(got, `ten="Source [1]: Rent"`) || !strings.Contains(got, "left out") {
		t.Error(got)
	}
	if left := lang.Missing(); len(left) > 0 {
		t.Errorf("without English: %q", left)
	}
}
