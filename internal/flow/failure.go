package flow

import (
	"errors"
	"strings"

	"localai/internal/lang"
)

// Failure is an error with a fixed code. Values are the words that belong into its message; they never hold what the person's data says.
type Failure struct {
	Code   string            `json:"code"`
	Values map[string]string `json:"values,omitempty"`
	// Final failures are not tried again. Halt ends the whole run, whatever the node says about errors.
	Final bool `json:"-"`
	Halt  bool `json:"-"`
}

func (f *Failure) Error() string { return "workflow: " + f.Code }

// Message is the text for the person.
func (f *Failure) Message() string {
	s, ok := messages[f.Code]
	if !ok {
		s = messages["unexpected"]
	}
	s = lang.T(s)
	var pairs []string
	for k, v := range f.Values {
		pairs = append(pairs, "{"+k+"}", v)
	}
	return strings.NewReplacer(pairs...).Replace(s)
}

// Fail makes a final failure. The words come in pairs: a name and its value.
func Fail(code string, words ...string) *Failure {
	f := &Failure{Code: code, Final: true}
	for i := 0; i+1 < len(words); i += 2 {
		if f.Values == nil {
			f.Values = map[string]string{}
		}
		f.Values[words[i]] = words[i+1]
	}
	return f
}

// asFailure finds the failure in an error. Any other error has no code of its own: its text may hold a path or a piece of a document.
func asFailure(err error) *Failure {
	if f := (*Failure)(nil); errors.As(err, &f) {
		return f
	}
	return &Failure{Code: "unexpected"}
}

// Errors of whole calls. They are compared with errors.Is.
var (
	ErrFormat     = Fail("workflow_format")
	ErrNewer      = Fail("workflow_newer")
	ErrTooBig     = Fail("workflow_too_big")
	ErrNoWorkflow = Fail("workflow_gone")
	ErrConflict   = Fail("workflow_conflict")
	ErrProblems   = Fail("workflow_problems")
	ErrNoRun      = Fail("workflow_run_gone")
	ErrRunState   = Fail("workflow_run_state")
	ErrNotAsked   = Fail("workflow_not_asked")
	ErrNoNode     = Fail("workflow_node_gone")
	ErrNoResult   = Fail("workflow_result_gone")
	ErrBuiltIn    = Fail("workflow_built_in")
	ErrOriginal   = Fail("workflow_original")
	ErrNoOrigin   = Fail("workflow_no_origin")
)

var messages = map[string]string{
	// a workflow as a whole
	"workflow_format":      "Tệp này không phải quy trình của app, hoặc đã bị hỏng.",
	"workflow_newer":       "Quy trình này được tạo bởi phiên bản mới hơn. Bạn hãy cập nhật ứng dụng nhé.",
	"workflow_too_big":     "Quy trình này quá lớn.",
	"workflow_gone":        "Quy trình này không còn nữa.",
	"workflow_conflict":    "Quy trình này vừa được sửa ở nơi khác. Bạn hãy mở lại rồi sửa tiếp nhé.",
	"workflow_problems":    "Quy trình còn chỗ cần sửa nên chưa chạy được.",
	"workflow_run_gone":    "Lần chạy này không còn nữa.",
	"workflow_run_state":   "Lúc này chưa làm được việc đó với lần chạy này.",
	"workflow_not_asked":   "Câu hỏi này không còn chờ trả lời nữa.",
	"workflow_node_gone":   "Ô này không còn trong quy trình.",
	"workflow_result_gone": "Kết quả này không còn được lưu. Bạn hãy chạy lại nhé.",

	// found before a run
	"empty":           "Quy trình chưa có ô nào.",
	"node_id_invalid": "Có ô mang mã không hợp lệ.",
	"node_duplicate":  "Có hai ô trùng mã «{node}».",
	"type_unknown":    "App không biết loại ô «{type}», nên quy trình chưa chạy được.",
	"type_newer":      "Ô «{node}» cần phiên bản mới hơn. Bạn hãy cập nhật ứng dụng nhé.",
	"wire_node":       "Có dây nối tới một ô không còn nữa.",
	"wire_port":       "Ô «{node}» không có cổng «{port}».",
	"wire_duplicate":  "Có hai dây giống nhau nối vào «{port}» của ô «{node}».",
	"port_taken":      "Cổng «{port}» của ô «{node}» chỉ nhận một dây.",
	"kind_mismatch":   "Cổng «{port}» của ô «{node}» nhận {want}, không nhận {got}.",
	"kinds_mixed":     "Các mục nối vào «{port}» của ô «{node}» phải cùng một loại.",
	"list_too_deep":   "Cổng «{port}» của ô «{node}» đang nhận nhiều lớp danh sách lồng nhau. Bạn hãy gom hoặc lấy bớt một lớp trước.",
	"input_missing":   "Ô «{node}» chưa có gì nối vào «{port}».",
	"cycle":           "Ô «{node}» nằm trong một vòng lặp: kết quả của nó quay lại chính nó.",
	"setting_invalid": "Mục «{port}» của ô «{node}» chưa đúng.",
	"setting_missing": "Bạn chưa điền mục «{port}» của ô «{node}».",
	"setting_unknown": "Ô «{node}» có mục «{port}» mà app không dùng tới.",
	"policy_invalid":  "Phần «Khi chạy» của ô «{node}» chưa đúng.",
	"form_missing":    "Bạn chưa điền «{port}».",
	"form_invalid":    "«{port}» chưa đúng.",
	"form_unknown":    "Quy trình không có ô nhập «{node}».",

	// found while running
	"unexpected":     "Có lỗi ngoài dự kiến ở ô này. Bạn thử lại giúp nhé.",
	"list_length":    "Các danh sách nối vào ô này không dài bằng nhau.",
	"list_too_long":  "Danh sách này có quá {max} mục.",
	"value_too_big":  "Kết quả của ô này quá lớn.",
	"timeout":        "Ô này chạy quá lâu nên đã dừng.",
	"data_missing":   "Thiếu dữ liệu «{field}» để xét điều kiện.",
	"item_missing":   "Danh sách chỉ có {count} mục, không có mục thứ {n}.",
	"rejected":       "Bạn đã chọn dừng ở bước này.",
	"late":           "Chờ quá lâu chưa có trả lời nên quy trình đã dừng.",
	"answer_missing": "Bạn chưa điền «{field}».",
	"answer_invalid": "«{field}» chưa đúng.",
	"disk_full":      "Ổ đĩa đã đầy nên app chưa lưu được. Bạn hãy giải phóng bớt rồi thử lại.",
	"partial":        "Đã xong, nhưng có mục bị lỗi.",

	// files; the codes of the package parsers, with its words
	"file_name":                    "Tên tệp này không dùng được.",
	"file_gone":                    "Tệp đã chọn không còn được lưu trong app. Bạn hãy chọn lại nhé.",
	"file_unreadable":              "App không đọc được tệp này. Bạn thử chọn lại giúp nhé.",
	"file_kind":                    "Ô này không nhận loại tệp đó.",
	"file_over":                    "Tệp này lớn hơn mức {max} MB của ô.",
	"no_printer":                   "Máy này chưa có Edge, Chrome hay Chromium để làm PDF. Bạn cài một trình duyệt trong số đó rồi thử lại nhé.",
	"report_column":                "App không biết cột nào là «{role}». Bảng có các cột: {columns}. Bạn chỉ cho app cột đó ngay dưới tệp đã chọn, hoặc ở mục “Ý nghĩa của từng cột” trong ô tính số liệu.",
	"report_data":                  "Ô này cần số liệu từ ô “Tính số liệu báo cáo”.",
	"pdf_failed":                   "App chưa làm được PDF từ tệp này. Bạn thử lại giúp nhé.",
	"files_many":                   "Ô này nhận tối đa {max} tệp.",
	"file_format":                  "Ô này chưa đọc được loại tệp đó.",
	"file_too_big":                 "Tệp này lớn quá nên app chưa nhận được.",
	"file_expands_too_much":        "Tệp này quá lớn khi mở ra nên app không đọc.",
	"file_too_many_parts":          "Tệp này có quá nhiều phần nên app không đọc.",
	"file_too_deep":                "Tệp này có cấu trúc quá phức tạp nên app không đọc.",
	"file_too_long":                "Tệp này có quá nhiều chữ. Bạn hãy tách ra phần cần dùng nhé.",
	"file_damaged":                 "Tệp này bị hỏng nên app không đọc được.",
	"file_locked_or_old":           "Tệp này có mật khẩu, hoặc là Word, Excel đời cũ (.doc, .xls). Bạn bỏ mật khẩu hoặc lưu lại thành .docx, .xlsx rồi thử lại nhé.",
	"file_doctype":                 "Tệp này có phần lạ nên app không đọc.",
	"file_scanned":                 "Tệp này chỉ có ảnh, mà app chưa có mô hình đọc chữ trong ảnh. Bạn xem mục Đọc chữ trong ảnh ở trang Mô hình nhé.",
	"picture_no_words":             "App không thấy chữ nào trong ảnh này.",
	"picture_unreadable":           "App không mở được ảnh này. Bạn lưu lại thành PNG hoặc JPG rồi thử nhé.",
	"picture_too_large":            "Ảnh này quá lớn. Bạn thu nhỏ ảnh lại rồi thử nhé.",
	"text_encoding":                "App chưa đọc được bảng mã của tệp này. Bạn hãy lưu lại thành UTF-8 nhé.",
	"text_encoding_old_vietnamese": "Tệp này dùng bảng mã tiếng Việt đời cũ như TCVN3 hoặc VNI. Bạn hãy đổi sang Unicode nhé.",
	"parse_time":                   "App đọc tệp này quá lâu nên đã dừng lại.",
	"parse_memory":                 "Tệp này cần quá nhiều bộ nhớ nên app đã dừng đọc.",
	"parse_crashed":                "App không đọc được tệp này.",
	"write_back":                   "App chưa ghi lại được nội dung vào tệp này.",

	"item_pages": "Tệp này chỉ có {count} trang.",

	// tables
	"table_empty":    "Không thấy dòng tên cột trong bảng này.",
	"table_wide":     "Bảng này có quá nhiều cột, app nhận tối đa {max} cột.",
	"table_long":     "Bảng này có quá nhiều dòng, app nhận tối đa {max} dòng.",
	"sheet_gone":     "Không thấy trang tính «{sheet}».",
	"column_gone":    "Không thấy cột «{column}».",
	"column_twice":   "Bảng đã có cột «{column}» rồi.",
	"column_numbers": "Cột «{column}» có {count} ô không phải số.",
	"cells_many":     "Có {count} giá trị nhưng bảng có {rows} dòng.",
	"join_big":       "Hai bảng quá lớn để so từng dòng với nhau. Bạn hãy thêm một cột phải khớp đúng.",
	"pivot_wide":     "Cột «{column}» có quá nhiều giá trị khác nhau để làm tiêu đề cột.",
	"csv_one":        "Tệp CSV chỉ chứa được một bảng.",

	// models
	"no_model":        "Trên máy chưa có mô hình nào để làm việc này. Bạn hãy tải một mô hình trước nhé.",
	"no_engine":       "Phiên bản này chưa chạy được mô hình AI.",
	"no_memory":       "Máy đang không đủ bộ nhớ trống. Bạn hãy đóng bớt chương trình khác rồi thử lại.",
	"engine":          "Mô hình bị lỗi giữa chừng. Bạn thử lại giúp nhé.",
	"too_long":        "Nội dung đưa vào quá dài với mô hình này.",
	"answer_cut":      "Trả lời bị cắt vì quá dài.",
	"answer_empty":    "Mô hình không trả lời gì.",
	"answer_odd":      "Mô hình trả lời không đúng dạng cần lấy.",
	"variable_empty":  "Chưa có dữ liệu cho chỗ «{name}».",
	"extract_missing": "Không lấy được mục «{field}».",
	"not_translated":  "Mô hình chưa dịch được nội dung này.",
	"language_same":   "Nội dung đã ở ngôn ngữ bạn chọn rồi.",
	"text_empty":      "Không có chữ nào để làm việc.",

	// recordings
	"sound_language":   "Mô hình chép lời đang dùng không nghe được ngôn ngữ này. Bạn chọn Whisper ở trang Mô hình rồi chạy lại nhé.",
	"sound_unreadable": "App không đọc được tiếng trong tệp này. Tệp có thể bị hỏng, không có tiếng hoặc thuộc loại app chưa hỗ trợ.",
	"sound_no_decoder": "Máy chưa đọc được loại tệp này. App cần tải thêm FFmpeg, chỉ tải một lần.",
	"sound_too_long":   "Tệp này dài quá, app chỉ nhận tối đa 8 giờ.",
	"speech_none":      "Không nghe thấy ai nói trong tệp này.",
	"words_many":       "Có quá nhiều từ riêng, hoặc có từ dài quá. App nhận tối đa 100 từ.",

	// pictures and clips
	"picture_refused":  "App không làm ảnh khoả thân hoặc gợi dục. Bạn sửa lời mô tả giúp nhé.",
	"picture_words":    "Lời dặn cho ảnh này trống hoặc dài quá. App nhận tối đa 1.000 chữ, riêng động tác và lời dặn khi mặc đồ là 200 chữ.",
	"pictures_nowhere": "Phần ảnh và clip chỉ chạy trên GPU NVIDIA, máy này chưa chạy được.",
	"pictures_card":    "Máy này chưa đủ mạnh cho ảnh và clip. Cần card NVIDIA từ {card} GB và RAM {ram} GB.",
	"pictures_get":     "Máy chưa có {name} để làm bước này. Bạn tải ở trang làm ảnh rồi chạy lại nhé.",

	// built-in workflows
	"workflow_built_in":  "Quy trình có sẵn của app không sửa hay xoá được. Bạn hãy tạo một bản sao rồi sửa nhé.",
	"workflow_original":  "Đây chính là bản gốc của app nên không cần khôi phục.",
	"workflow_no_origin": "Quy trình này không được tạo từ quy trình có sẵn của app nên không có bản gốc để khôi phục.",
}

// Name is the word of the page for a kind.
func (k Kind) Name() string { return lang.As("kind", kindNames[k]) }

// kindNames are the words of the page for each kind.
var kindNames = map[Kind]string{Text: "chữ", Transcript: "bản chép lời", Image: "ảnh", Video: "video", Audio: "tiếng", Table: "bảng", JSON: "dữ liệu", Bool: "bật tắt", Number: "số", File: "tệp", Any: "mọi loại"}
