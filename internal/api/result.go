// Package api is the contract between the page and the Go code: bound services with one answer shape, and small events.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"localai/internal/bots"
	"localai/internal/downloads"
	"localai/internal/driver"
	"localai/internal/fashion"
	"localai/internal/ffmpeg"
	"localai/internal/files"
	"localai/internal/flow"
	"localai/internal/flow/assist"
	"localai/internal/knowledge"
	"localai/internal/lang"
	"localai/internal/llm"
	"localai/internal/logging"
	"localai/internal/media"
	"localai/internal/models"
	"localai/internal/netgate"
	"localai/internal/parsers"
	"localai/internal/pdf"
	"localai/internal/report"
	"localai/internal/reports"
	"localai/internal/settings"
	"localai/internal/speak"
	"localai/internal/storage"
	"localai/internal/update"
	"localai/internal/vcruntime"
	"localai/internal/web"
	"localai/internal/workflows/chat"
	"localai/internal/workflows/dictate"
	"localai/internal/workflows/transcribe"
	"localai/internal/workflows/translate"
)

// Failure is an error the page can show as it is. Code never changes for the same cause.
type Failure struct {
	Code    string `json:"code"`
	Message string `json:"message_vi"`
}

// Result is the answer to every call.
type Result[T any] struct {
	OK    bool     `json:"ok"`
	Data  T        `json:"data"`
	Error *Failure `json:"error"`
}

var (
	errNotReady   = errors.New("data is not open")
	errBusy       = errors.New("data is being deleted")
	errReopen     = errors.New("nothing was deleted, the app must start again")
	errUnfinished = errors.New("an earlier deletion could not be finished")
	errDeleted    = errors.New("data was deleted")
	errNoPack     = errors.New("the engine for outfits is not here")
	errPackBusy   = errors.New("the engine for outfits is at work")
	errTerms      = errors.New("the terms of the model are not accepted")
	errInUse      = errors.New("the model is in use")
	errImporting  = errors.New("an import is running")
	errNoFile     = errors.New("no file was chosen")
)

var known = []struct {
	err     error
	code    string
	message string
}{
	{errNotReady, "not_ready", "App chưa mở được dữ liệu."},
	{errBusy, "busy", "App đang xoá dữ liệu. Bạn chờ một chút nhé."},
	{errReopen, "delete_reopen", "App chưa xoá được gì, dữ liệu của bạn còn nguyên. Bạn hãy đóng app, mở lại rồi thử lần nữa."},
	{errUnfinished, "delete_unfinished", "App chưa xoá hết dữ liệu như bạn đã yêu cầu vì có tệp đang được chương trình khác dùng. Bạn hãy đóng các chương trình đó, hoặc khởi động lại máy, rồi mở lại app."},
	{chat.ErrBusy, "chat_busy", "App đang viết một câu trả lời. Bạn chờ xong hoặc bấm dừng nhé."},
	{chat.ErrNoSource, "source_gone", "Nguồn này không còn nữa."},
	{web.ErrTooWide, "site_too_wide", "Tên này gồm quá nhiều trang web. Bạn ghi rõ hơn nhé, ví dụ nvidia.com."},
	{web.ErrBadKey, "key_invalid", "Khoá này không đúng dạng. Bạn chép lại giúp nhé."},
	{web.ErrKeychain, "key_not_saved", "Máy chưa cho app cất khoá. Bạn mở khoá kho mật khẩu của máy rồi thử lại nhé."},
	{netgate.ErrLocal, "site_local", "Đây là địa chỉ trong mạng nội bộ nên không dùng được."},
	{netgate.ErrRefused, "site_invalid", "Địa chỉ này không đúng. Bạn ghi tên trang nhé, ví dụ nvidia.com."},
	{chat.ErrNoSession, "chat_gone", "Cuộc trò chuyện này không còn nữa."},
	{chat.ErrEmpty, "text_empty", "Bạn chưa nhập nội dung."},
	{chat.ErrTooBig, "text_too_big", "Nội dung này quá dài. Bạn hãy chia nhỏ ra nhé."},
	{assist.ErrEmpty, "text_empty", "Bạn chưa nhập nội dung."},
	{bots.ErrNoBot, "bot_gone", "Trợ lý này không còn nữa."},
	{bots.ErrBuiltIn, "bot_built_in", "Trợ lý có sẵn của app không xoá được, chỉ đặt lại như ban đầu được."},
	{bots.ErrNoName, "bot_no_name", "Bạn đặt tên giúp nhé."},
	{bots.ErrTooLong, "bot_too_long", "Có phần viết dài hơn mức cho phép. Bạn rút gọn lại giúp nhé."},
	{bots.ErrFile, "bot_file", "Tệp này không phải tệp trợ lý của app, hoặc đã bị hỏng."},
	{bots.ErrTemplate, "bot_template_gone", "Mẫu này không còn nữa."},
	{errInUse, "model_in_use", "Mô hình này đang được dùng. Bạn chờ app trả lời xong rồi thử lại nhé."},
	{models.ErrUnknown, "model_unknown", "Mô hình này chưa được tải về, hoặc không dùng được cho việc này."},
	{downloads.ErrNotListed, "model_not_listed", "App chưa kiểm tra đủ thông tin của mô hình này nên chưa cho tải."},
	{downloads.ErrNoDownload, "download_gone", "Lượt tải này không còn nữa."},
	{downloads.ErrFolderMissing, "folder_missing", "Không tìm thấy thư mục. Có thể ổ đĩa đã được rút ra."},
	{downloads.ErrNothingKnown, "import_nothing", "Trong thư mục này không có mô hình nào mà app nhận ra."},
	{errNoPack, "fashion_no_pack", "Mô hình cho việc này chưa có trên máy. Bạn tải về rồi làm tiếp nhé."},
	{llm.ErrNoEngine, "no_engine", "Phiên bản này chưa chạy được mô hình AI."},
	{llm.ErrNoModel, "no_model", "Trên máy chưa có mô hình nào để làm việc này. Bạn hãy tải một mô hình trước nhé."},
	{llm.ErrNoLook, "no_look", "Trên máy chưa có mô hình nào xem được ảnh. Bạn hãy tải một mô hình Gemma ở trang Mô hình nhé."},
	{llm.ErrNoEar, "no_ear", "Mô hình trên máy chưa nghe được giọng nói. Bạn hãy tải TinyASR ở trang Mô hình nhé, chỉ 76 MB thôi."},
	{dictate.ErrSound, "sound_unusable", "App không nhận được âm thanh từ micro. Bạn thử thu lại giúp nhé."},
	{llm.ErrNoMemory, "no_memory", "Máy đang không đủ bộ nhớ trống. Bạn hãy đóng bớt chương trình khác rồi thử lại."},
	{llm.ErrEngine, "engine", "Mô hình bị lỗi giữa chừng. Bạn thử lại giúp nhé."},
	{context.Canceled, "stopped", "Đã dừng."},
	{translate.ErrBusy, "text_busy", "App đang dịch một đoạn khác. Bạn chờ xong hoặc bấm dừng nhé."},
	{translate.ErrEmpty, "text_empty", "Không có chữ nào để dịch."},
	{translate.ErrTooBig, "text_too_big", "Đoạn này quá dài. Bạn hãy lưu thành tệp rồi dịch cả tệp nhé."},
	{translate.ErrSameLanguage, "language_same", "Nội dung đã ở ngôn ngữ bạn chọn rồi."},
	{translate.ErrLanguage, "language_unknown", "App chưa dịch được ngôn ngữ này."},
	{translate.ErrNoRun, "run_gone", "Bản dịch này không còn nữa."},
	{translate.ErrRunState, "run_state", "Lúc này chưa làm được việc đó với bản dịch này."},
	{translate.ErrBadTerm, "term_invalid", "Từ này trống hoặc quá dài nên chưa lưu được."},
	{transcribe.ErrGone, "transcript_gone", "Bản chép lời này không còn nữa."},
	{transcribe.ErrState, "transcript_state", "Lúc này chưa làm được việc đó với bản chép lời này."},
	{transcribe.ErrOption, "transcript_option", "Có mục dài hơn mức cho phép. Bạn rút gọn lại giúp nhé."},
	{media.ErrLong, "sound_too_long", "File này dài quá, app chỉ nhận tối đa 8 giờ."},
	{media.ErrNoDecoder, "sound_no_decoder", "Máy chưa đọc được loại tệp này. App cần tải thêm FFmpeg, chỉ tải một lần."},
	{errWorking, "app_working", "App đang làm dở việc. Bạn chờ xong rồi cập nhật nhé."},
	{update.ErrBusy, "update_busy", "App đang tải bản mới rồi. Bạn chờ xong nhé."},
	{update.ErrCheck, "update_unknown", "App chưa xem được có bản mới không. Bạn kiểm tra mạng rồi thử lại nhé."},
	{update.ErrFetch, "update_failed", "App chưa tải được bản mới. Bạn kiểm tra mạng rồi thử lại nhé."},
	{update.ErrInstall, "update_not_installed", "Bản mới chưa cài được, bản đang dùng vẫn nguyên. Bạn thử lại nhé."},
	{update.ErrNothing, "update_none", "Bạn đang dùng bản mới nhất."},
	{ffmpeg.ErrBusy, "ffmpeg_busy", "App đang tải FFmpeg rồi. Bạn chờ xong nhé."},
	{ffmpeg.ErrNoBuild, "ffmpeg_none", "Chưa có bản FFmpeg cho loại máy này. Bạn đổi tệp sang WAV rồi thử lại nhé."},
	{ffmpeg.ErrFetch, "ffmpeg_failed", "App chưa tải được FFmpeg. Bạn kiểm tra mạng rồi thử lại nhé."},
	{vcruntime.ErrFetch, "vc_not_fetched", "App chưa tải được Visual C++. Bạn kiểm tra mạng rồi thử lại nhé."},
	{vcruntime.ErrInstall, "vc_not_installed", "Chưa cài được Visual C++. Bạn thử lại và chọn Có khi Windows hỏi nhé."},
	{driver.ErrNoTool, "driver_no_tool", "App chưa tự cài được driver trên máy này. Bạn cài theo hướng dẫn của hãng card nhé."},
	{driver.ErrFailed, "driver_failed", "Chưa cài được driver. Bạn xem lại mạng rồi thử lại nhé."},
	{driver.ErrRestart, "restart_failed", "App chưa khởi động lại máy được. Bạn tự khởi động lại từ menu hệ thống nhé."},
	{netgate.ErrOffline, "offline", "App đang ở chế độ ngoại tuyến. Bạn tắt chế độ này trong Cài đặt rồi thử lại nhé."},
	{media.ErrFormat, "sound_unreadable", "App không đọc được tiếng trong file này. File có thể bị hỏng, không có tiếng hoặc thuộc loại app chưa hỗ trợ."},
	{&parsers.Error{Code: parsers.CodeFormat}, "file_format", "App chưa đọc được loại tệp này. Trò chuyện nhận Word, Excel, CSV, PDF, trang web (.html), tệp chữ và ảnh. Dịch tài liệu nhận Word (.docx), .txt và .md."},
	{&parsers.Error{Code: parsers.CodePicture}, "picture_unreadable", "App không mở được ảnh này. Bạn lưu lại thành PNG hoặc JPG rồi thử nhé."},
	{&parsers.Error{Code: parsers.CodePixels}, "picture_too_large", "Ảnh này quá lớn. Bạn thu nhỏ ảnh lại rồi thử nhé."},
	{&parsers.Error{Code: parsers.CodeTooBig}, "file_too_big", "Tệp này lớn quá, app chỉ nhận tệp dưới 50 MB."},
	{&parsers.Error{Code: parsers.CodeBlocks}, "file_too_long", "Tệp này có quá nhiều chữ. Bạn hãy tách ra phần cần dùng nhé."},
	{&parsers.Error{Code: parsers.CodeLocked}, "file_locked_or_old", "Tệp này có mật khẩu, hoặc là Word, Excel đời cũ (.doc, .xls). Bạn bỏ mật khẩu hoặc lưu lại thành .docx, .xlsx rồi thử lại nhé."},
	{&parsers.Error{Code: parsers.CodeScanned}, "file_scanned", "Tệp này chỉ có ảnh, mà app chưa có mô hình đọc chữ trong ảnh. Bạn xem mục Đọc chữ trong ảnh ở trang Mô hình nhé."},
	{&parsers.Error{Code: parsers.CodeDamaged}, "file_damaged", "Tệp này bị hỏng nên app không đọc được."},
	{&parsers.Error{Code: parsers.CodeEncoding}, "text_encoding", "App chưa đọc được bảng mã của tệp này. Bạn hãy lưu lại thành UTF-8 nhé."},
	{&parsers.Error{Code: parsers.CodeOldViet}, "text_encoding_old_vietnamese", "Tệp này dùng bảng mã tiếng Việt đời cũ như TCVN3 hoặc VNI. Bạn hãy đổi sang Unicode nhé."},
	{&parsers.Error{Code: parsers.CodeTime}, "parse_time", "App đọc tệp này quá lâu nên đã dừng lại."},
	{knowledge.ErrName, "knowledge_name", "Bạn đặt cho bộ này một cái tên ngắn gọn nhé."},
	{knowledge.ErrGone, "knowledge_gone", "Bộ hoặc tài liệu này không còn nữa."},
	{knowledge.ErrFull, "knowledge_full", "Bộ này đã có 500 tài liệu. Bạn tạo thêm một bộ khác nhé."},
	{knowledge.ErrQuestion, "knowledge_question", "Bạn gõ câu hỏi ngắn gọn giúp nhé."},
	{&parsers.Error{Code: parsers.CodeEmpty}, "document_empty", "Tệp này không có chữ nào."},
	{&parsers.Error{Code: parsers.CodeNoWords}, "picture_no_words", "App không thấy chữ nào trong ảnh này."},
	{errImporting, "import_busy", "App đang nhập mô hình rồi. Bạn chờ xong rồi thử lại nhé."},
	{reports.ErrGone, "report_gone", "Mẫu báo cáo này không còn nữa."},
	{reports.ErrBuiltIn, "report_built_in", "Mẫu có sẵn của app không đổi được. Bạn hãy sửa trên một bản sao nhé."},
	{reports.ErrNoBase, "report_no_base", "Mẫu này không được tạo từ mẫu có sẵn nên không khôi phục được."},
	{reports.ErrName, "report_name", "Bạn hãy đặt một tên ngắn gọn cho mẫu."},
	{reports.ErrMany, "report_many", "Bạn đã có 200 mẫu riêng. Bạn xoá bớt mẫu cũ rồi thử lại nhé."},
	{reports.ErrClosed, "report_closed", "Tệp này không còn mở nữa. Bạn hãy chọn lại tệp nhé."},
	{reports.ErrNoDraft, "report_draft_gone", "Bản đang sửa không còn nữa. Bạn mở lại mẫu để sửa nhé."},
	{reports.ErrSample, "report_sample", "Đây là số liệu mẫu, chỉ dùng cho mẫu báo cáo này. Bạn hãy chọn tệp của mình nhé."},
	{reports.ErrTable, "report_table", "Mẫu báo cáo này không nhận thêm bảng đó."},
	{reports.ErrColumn, "report_choice", "Lựa chọn này không có trong tệp."},
	{reports.ErrLarge, "report_large", "Báo cáo này quá lớn để gửi. Bạn tắt bảng chi tiết hoặc chọn kỳ ngắn hơn rồi thử lại nhé."},
	{reports.ErrNothing, "report_nothing", "Không có dòng nào trong kỳ và bộ lọc này."},
	{reports.ErrWaiting, "report_waiting", "Bạn hãy chọn Giữ hoặc Bỏ phần trợ lý vừa sửa trước đã."},
	{reports.ErrNoRemark, "report_no_remark", "Mẫu này không có phần nhận xét."},
	{reports.ErrAsk, "text_empty", "Bạn hãy viết ngắn gọn điều muốn đổi."},
	{report.ErrNewer, "report_newer", "Mẫu này được tạo bằng phiên bản app mới hơn. Bạn cập nhật app rồi thử lại nhé."},
	{report.ErrTemplate, "report_file", "Tệp này không phải mẫu báo cáo của app, hoặc đã bị hỏng."},
	{errPackBusy, "fashion_busy", "Bộ mô hình đang làm việc. Bạn chờ xong hoặc bấm Dừng rồi gỡ nhé."},
	{speak.ErrText, "speak_text", "Chưa có chữ nào để đọc, hoặc văn bản dài quá. Bạn sửa lại rồi thử nhé."},
	{speak.ErrChoice, "speak_choice", "Giọng hoặc tốc độ này không có trong app. Bạn chọn lại nhé."},
	{speak.ErrGone, "speak_gone", "Giọng đọc này không còn nữa. Bạn tạo lại nhé."},
	{speak.ErrState, "speak_state", "App đang đọc dở. Bạn chờ xong hoặc bấm Dừng rồi thử lại nhé."},
	{speak.ErrEngine, "speak_engine", "Bộ giọng đọc không chạy được. Bạn thử lại, nếu vẫn lỗi thì gỡ rồi tải lại nhé."},
	{errTerms, "fashion_terms", "Bạn cần đồng ý với điều khoản của MiniMax H3 trước nhé."},
	{fashion.ErrGone, "fashion_gone", "Ảnh, bộ đồ hoặc clip này không còn nữa."},
	{fashion.ErrState, "fashion_state", "Lúc này chưa làm được việc đó. Bạn chờ việc đang làm xong rồi thử lại nhé."},
	{fashion.ErrWish, "fashion_wish", "Lời dặn còn trống hoặc dài quá. Bạn viết lại giúp nhé."},
	{fashion.ErrRefused, "picture_refused", "App không tạo ảnh nhạy cảm. Bạn đổi mô tả rồi thử lại nhé."},
	{fashion.ErrRealPerson, "picture_real_person", "Mô tả này nhắc tới người có thật."},
	{fashion.ErrRights, "picture_rights", "Bạn cần xác nhận mình có quyền sử dụng ảnh này trước nhé."},
	{fashion.ErrNoWriter, "picture_no_writer", "App cần một mô hình trò chuyện để hiểu mô tả của bạn. Bạn tải một mô hình ở trang Mô hình nhé."},
	{fashion.ErrNoTranslator, "fashion_no_translator", "Động tác tự viết cần một mô hình trò chuyện để dịch sang tiếng Anh. Bạn tải trong mục Mô hình, hoặc chọn động tác có sẵn nhé."},
	{fashion.ErrFull, "fashion_full", "Đã có quá nhiều ảnh hoặc clip. Bạn bỏ bớt cái cũ rồi làm tiếp nhé."},
	{errNotATable, "report_format", "Báo cáo chỉ nhận tệp Excel (.xlsx) hoặc CSV."},
	{pdf.ErrNoPrinter, "no_printer", "Máy chưa có chương trình để tạo PDF. Bạn lưu thành tệp HTML rồi in từ trình duyệt nhé."},
	{pdf.ErrFailed, "pdf_failed", "App chưa tạo được tệp PDF. Bạn thử lại, hoặc lưu thành tệp HTML nhé."},
	{errNoFile, "file_gone", "Bạn hãy chọn lại tệp giúp nhé."},
	{errDeleted, "data_deleted", "Dữ liệu đã được xoá. Bạn có thể đóng app."},
	{storage.ErrNotOurs, "data_not_ours", "Thư mục này không giống nơi lưu dữ liệu của app, nên app không xoá gì cả."},
	{storage.ErrShared, "folder_shared", "Nơi lưu dữ liệu của app trùng hoặc lồng với một thư mục bạn đã cho phép, nên app chưa xoá gì. Bạn hãy bỏ quyền thư mục đó trước."},
	{storage.ErrNewerSchema, "data_newer", "Dữ liệu này được tạo bởi phiên bản mới hơn. Hãy cập nhật ứng dụng."},
	{storage.ErrNoSpace, "disk_full", "Ổ đĩa không đủ chỗ trống. Hãy giải phóng bớt rồi mở lại app."},
	{settings.ErrInvalid, "setting_invalid", "Giá trị này không dùng được."},
	{settings.ErrUnknown, "setting_unknown", "Không có cài đặt này."},
	{files.ErrBadFolder, "folder_refused", "Không thể cho phép thư mục này. Hãy chọn một thư mục nhỏ hơn, không phải cả ổ đĩa hay nơi chứa dữ liệu của app."},
	{files.ErrNoGrant, "folder_not_allowed", "Thư mục này chưa được cho phép."},
	{files.ErrUnavailable, "folder_missing", "Không tìm thấy thư mục. Có thể ổ đĩa đã được rút ra."},
	{files.ErrReadOnly, "folder_read_only", "Thư mục này chỉ được đọc."},
}

func failure(err error) *Failure {
	if space := (*downloads.SpaceError)(nil); errors.As(err, &space) {
		return &Failure{"disk_full", lang.T("Ổ đĩa không đủ chỗ: cần %s, hiện còn trống %s.", gigabytes(space.Need), gigabytes(space.Free))}
	}
	if storage.IsFull(err) {
		return &Failure{"disk_full", lang.T("Ổ đĩa đã đầy nên app chưa lưu được. Bạn hãy giải phóng bớt rồi thử lại.")}
	}
	if f := (*flow.Failure)(nil); errors.As(err, &f) {
		return &Failure{f.Code, f.Message()}
	}
	if r := (*report.Refused)(nil); errors.As(err, &r) {
		return &Failure{"report_change", r.Text}
	}
	for _, k := range known {
		if errors.Is(err, k.err) {
			return &Failure{k.code, lang.T(k.message)}
		}
	}
	if e := (*parsers.Error)(nil); errors.As(err, &e) {
		return &Failure{e.Code, lang.T("App không đọc được tệp này.")}
	}
	return &Failure{"unexpected", lang.T("Có lỗi ngoài dự kiến. Bạn thử lại giúp nhé.")}
}

func gigabytes(n int64) string { return lang.Fixed(float64(n)/1e9, 1) + " GB" }

// answer turns a Go result into the shape the page expects. Only the code is logged, since an error's text may hold a path.
func answer[T any](log *logging.Log, call string, data T, err error) Result[T] {
	if err == nil {
		return Result[T]{OK: true, Data: data}
	}
	f := failure(err)
	if log != nil {
		log.Fail("call.failed", logging.ID("call", call), logging.ID("code", f.Code))
	}
	var none T
	return Result[T]{Data: none, Error: f}
}

// maxEvent keeps events small. Anything larger is fetched by a call.
const maxEvent = 4 << 10

// stepEvent carries what the person has to agree to, with the thinking before it. When it is lost, nobody can answer the question.
const (
	stepEvent    = "chat.step"
	maxStepEvent = 1 << 20
)

// assistEvent carries a whole draft, so that a page that missed an event loses nothing. The assistant itself limits the draft and how often it comes.
const (
	assistEvent    = "workflow.assist"
	maxAssistEvent = 4 << 20
)

func checkEvent(name string, data any) error {
	b, err := json.Marshal(data)
	if err != nil {
		return err
	}
	most := maxEvent
	switch name {
	case assistEvent:
		most = maxAssistEvent
	case stepEvent:
		most = maxStepEvent
	}
	if len(b) > most {
		return fmt.Errorf("event %s has %d bytes, the limit is %d", name, len(b), most)
	}
	return nil
}
