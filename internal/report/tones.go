package report

import (
	"strings"
	"unicode"
)

// Words that say how a thing stands. The first list that has a word of the text decides, so "chưa xong" is not good news.
// The English ones count only as whole words: "unpaid" is not "paid".
var toneWords = []struct {
	tone    string
	words   []string
	english []string
}{
	{Bad, []string{"quá hạn", "trễ", "chậm", "hủy", "huỷ", "không đạt", "nợ xấu", "lỗi", "thất bại", "từ chối"},
		[]string{"overdue", "past due", "late", "delayed", "behind", "cancelled", "canceled", "failed", "rejected", "declined", "returned", "refunded", "blocked", "at risk", "error", "missed", "bad debt", "over budget"}},
	{Warn, []string{"chưa", "đang", "chờ", "sắp", "tạm", "một phần", "hôm nay", "không rõ", "cần"},
		[]string{"not", "unpaid", "unknown", "pending", "progress", "ongoing", "doing", "waiting", "awaiting", "open", "to do", "todo", "on hold", "paused", "partial", "partially", "partly", "incomplete", "unfinished", "processing", "review", "due soon", "today", "in transit", "shipping", "needs"}},
	{Good, []string{"xong", "hoàn thành", "hoàn tất", "đã thu", "đã trả", "đã thanh toán", "đã giao", "đã duyệt", "đạt", "đúng hạn", "done"},
		[]string{"complete", "completed", "finished", "paid", "delivered", "approved", "closed", "resolved", "received", "collected", "on time", "on track", "passed", "success", "successful", "fulfilled", "settled"}},
}

// toneOf reads the tone of a state from its words, unless the column says it.
func toneOf(state string, own map[string]string) string {
	if t := tone(own[state]); t != "" {
		return t
	}
	low := strings.ToLower(state)
	words := strings.Join(strings.FieldsFunc(low, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }), " ")
	for _, list := range toneWords {
		if hasAny(words, list.english) {
			return list.tone
		}
		for _, w := range list.words {
			if strings.Contains(low, w) {
				return list.tone
			}
		}
	}
	return Neutral
}

// The words of an order that did not become a sale, in the form of plainName.
var (
	cancelledWords = []string{"huy", "cancelled", "canceled", "cancel", "void", "voided"}
	returnedWords  = []string{"tra hang", "hoan hang", "da hoan", "hoan tra", "hoan tien", "hoan don", "tra lai", "returned", "return", "refunded", "refund"}
	stillSold      = []string{"khong huy", "chua huy", "mot phan", "hoan thanh", "hoan tat", "not cancelled", "not canceled", "not returned", "not refunded", "partial", "partially", "partly"} // these have one of the words above and mean something else
	occupiedWords  = []string{"dang thue", "da thue", "cho thue", "co khach", "dang o", "occupied", "rented", "leased"}
	vacantWords    = []string{"chua", "trong", "san sang", "het han", "not", "vacant", "available", "expired"}
)

func hasAny(text string, words []string) bool {
	for _, w := range words {
		if hasWord(text, w) {
			return true
		}
	}
	return false
}

func orderStateOf(status string) string {
	switch s := plainName(status); {
	case hasAny(s, stillSold):
		return ""
	case hasAny(s, cancelledWords):
		return "cancelled"
	case hasAny(s, returnedWords):
		return "returned"
	}
	return ""
}

func isOccupied(status string) bool {
	s := plainName(status)
	return hasAny(s, occupiedWords) && !hasAny(s, vacantWords)
}
