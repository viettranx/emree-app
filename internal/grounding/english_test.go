package grounding

import (
	"strings"
	"testing"

	"localai/internal/lang"
)

const englishPage = `Period: 1 Dec – 24 Dec 2026
Compared with: Nov 2026
- Revenue: 1.25B đ (1,250,000,000 đ), up 12.5% vs. the period before (840M đ)
- Still to collect: 62.3M đ (62,250,000 đ)
- Mr. Lâm: 9,125,000 đ; Due date 5 Oct 2026; overdue by 80 days
- 5–11 Oct: 4 times
- Class 5B: 41 people`

func TestFiguresOfAnEnglishPage(t *testing.T) {
	t.Cleanup(func() { lang.Set(lang.Vietnamese) })
	lang.Set(lang.English)
	s := New(englishPage)
	for _, text := range []string{
		"Revenue reached 1.25B đ, up 12.5% from 840M đ.", "Revenue was 1,250,000,000 đ.", "Revenue was 1.3B đ.", "About 1.25 billion đồng came in.", "62M đ is still to collect.", "62.25M đ is still open.",
		"Mr. Lâm owes 9.13M đ, due on 5 Oct 2026.", "It ended on December 24, 2026.", "It ended on 24 Dec.", "It began on Dec 1.", "Between 5 Oct and 11 Oct people were late 4 times.",
		"Class 5B has 41 people.", "He is 80 days late.", "Revenue in Dec 2026 was good.", "There are 3 points to note.",
	} {
		if wrong := s.Missing(text); len(wrong) > 0 {
			t.Errorf("%q: %q", text, wrong)
		}
	}
	for text, want := range map[string]string{
		"Revenue reached 1.52B đ.": "1.52B", "It was 480M đ before.": "480M", "Up 15.2%.": "15.2%", "Revenue was 1,520,000 đ.": "1,520,000", "It ended on 23 Dec 2026.": "23 Dec 2026", "It ended on 4 Dec.": "4 Dec",
		"It ended on December 23, 2026.": "December 23, 2026", "Due on 5 Nov.": "5 Nov", "He is 13 days late.": "13", "In 24 Dec 2025 it was less.": "24 Dec 2025", "Class 6B has 41 people.": "6B",
	} {
		if wrong := s.Missing(text); strings.Join(wrong, "|") != want {
			t.Errorf("%q: %q, want %q", text, wrong, want)
		}
	}
	if kept, _ := s.Keep("Mr. Lâm owes 7,777,777 đ. Revenue rose vs. the period before.", 0); kept != "Revenue rose vs. the period before." {
		t.Errorf("kept %q", kept)
	}
	if kept, _ := s.Keep("Revenue was 1.250,000.000 đ.", 0); kept != "Revenue was 1,250,000,000 đ." {
		t.Errorf("kept %q", kept)
	}
	if s := New("Revenue (in millions of đồng): 1,250"); len(s.Missing("Revenue was 1,250 million.")) > 0 {
		t.Error("the unit of a heading is not used")
	}
}

func TestLettersAreNoAmountsInVietnamese(t *testing.T) {
	s := New("Lớp 5 có 41 em")
	if wrong := s.Missing("Lớp 5B có 41 em, cao 2M."); len(wrong) > 0 {
		t.Error(wrong)
	}
}
