package translate

import (
	"strings"
	"testing"

	"localai/internal/llm"
	"localai/internal/parsers"
)

type sentence struct{ from, to, original, translation string }

func judge(c sentence) problems {
	_, p := check(llm.Answer{Text: c.translation, Stop: llm.StopDone}, []parsers.Piece{{Text: c.original}}, ask{target: c.to}, c.from)
	return p
}

// A refused translation stays in the original language, so each false alarm here costs the person a paragraph.
func TestCorrectTranslationsPass(t *testing.T) {
	for _, c := range []sentence{
		// contracts
		{"vi", "en", "Hà Nội, ngày 15 tháng 3 năm 2025", "Hanoi, March 15, 2025"},
		{"vi", "en", "Hợp đồng có hiệu lực từ ngày 01/01/2026 đến hết ngày 31/12/2026.", "This contract is effective from January 1, 2026 through December 31, 2026."},
		{"vi", "en", "Hợp đồng có hiệu lực từ ngày 01/01/2026 đến hết ngày 31/12/2026.", "This contract is effective from 1 January 2026 to 31 December 2026."},
		{"vi", "en", "Tổng giá trị hợp đồng: 1.250.000.000 đồng (Bằng chữ: Một tỷ hai trăm năm mươi triệu đồng chẵn).", "Total contract value: VND 1,250,000,000 (In words: One billion two hundred and fifty million dong only)."},
		{"vi", "en", "Bên B thanh toán 30% giá trị hợp đồng trong vòng 07 ngày làm việc kể từ ngày ký.", "Party B shall pay 30% of the contract value within seven (7) working days from the signing date."},
		{"vi", "en", "Hợp đồng được lập thành 04 bản, mỗi bên giữ 02 bản có giá trị pháp lý như nhau.", "This contract is made in four copies, each party keeping two copies of equal legal validity."},
		{"vi", "en", "Bên thứ 3 không được tiết lộ thông tin của hợp đồng này.", "Third parties must not disclose the information of this contract."},
		{"vi", "en", "Phạt chậm thanh toán 0,05%/ngày trên số tiền chậm trả, theo Điều 5.2.", "Late payment penalty of 0.05% per day on the overdue amount, under Article 5.2."},
		{"vi", "en", "Theo Nghị định số 13/2023/NĐ-CP ngày 17/4/2023 của Chính phủ.", "Under Decree No. 13/2023/ND-CP dated April 17, 2023 of the Government."},
		{"vi", "en", "Diện tích thuê: 120 m2 tại tầng 5, thời hạn 3 năm.", "Leased area: 120 m² on the 5th floor, for a term of three years."},
		{"en", "vi", "Either party may terminate this Agreement by giving thirty (30) days' written notice.", "Mỗi bên có thể chấm dứt Hợp đồng này bằng thông báo bằng văn bản trước ba mươi (30) ngày."},
		{"en", "vi", "Party A shall pay Party B within 30 days.", "Bên A thanh toán cho Bên B trong 30 ngày."},
		{"en", "vi", "The liability of the Supplier shall not exceed USD 1.5 million in total.", "Trách nhiệm của Nhà cung cấp không vượt quá tổng cộng 1,5 triệu USD."},
		// quotations and invoices
		{"vi", "en", "Báo giá có hiệu lực trong 30 ngày kể từ ngày 05/3/2025.", "This quotation is valid for 30 days from March 5, 2025."},
		{"vi", "en", "Đơn giá: 2,5 triệu đồng/tháng, chưa bao gồm 10% VAT.", "Unit price: VND 2.5 million/month, excluding 10% VAT."},
		{"vi", "en", "Giá trị gói thầu là 3 tỷ 500 triệu đồng.", "The bid package value is VND 3.5 billion."},
		{"vi", "en", "Giá bán: 2.500 USD/tấn, khối lượng 1.200 tấn.", "Selling price: USD 2,500/ton, quantity 1,200 tons."},
		{"en", "vi", "The price is $1,250.50 per unit, for 1,000 units.", "Giá là 1.250,50 USD mỗi đơn vị, cho 1.000 đơn vị."},
		{"en", "vi", "Discount of 5% for orders above 10,000,000 VND.", "Giảm giá 5% cho đơn hàng trên 10 triệu đồng."},
		{"en", "vi", "Invoice No. INV-2025-0042, due on 04/15/2025.", "Hoá đơn số INV-2025-0042, đến hạn ngày 15/4/2025."},
		// minutes and reports
		{"vi", "en", "Cuộc họp bắt đầu lúc 14h30 ngày 20/11/2025 tại phòng họp tầng 3.", "The meeting started at 2:30 PM on November 20, 2025 in the meeting room on the third floor."},
		{"vi", "en", "Thứ 2, ngày 10/3/2025: họp giao ban lúc 8 giờ sáng.", "Monday, March 10, 2025: briefing meeting at 8 a.m."},
		{"vi", "en", "Ông Trần Đức Thắng, bà Lê Thị Hồng Nhung và ông Phạm Hữu Phước tham dự cuộc họp.", "Mr. Trần Đức Thắng, Ms. Lê Thị Hồng Nhung and Mr. Phạm Hữu Phước attended the meeting."},
		{"vi", "en", "Quý III/2025 doanh thu đạt 3,2 tỷ đồng, tăng 12% so với cùng kỳ.", "In Q3 2025, revenue reached VND 3.2 billion, up 12% year-on-year."},
		{"vi", "en", "Hội chợ diễn ra từ ngày 15 đến ngày 20/3/2025.", "The fair takes place from March 15 to March 20, 2025."},
		{"vi", "en", "Nghiệm thu và thanh toán đợt cuối trong tháng 12/2025.", "Acceptance and final payment in December 2025."},
		{"en", "vi", "The meeting starts at 2:30 PM on the 3rd floor.", "Cuộc họp bắt đầu lúc 14h30 tại tầng 3."},
		{"en", "vi", "Sales grew in March, April and May 2025 by 4%, 5% and 6.5%.", "Doanh số tăng trong tháng 3, 4 và 5 năm 2025 lần lượt 4%, 5% và 6,5%."},
		{"en", "vi", "Two of the five members were absent on Friday, 7 March 2025.", "2 trong 5 thành viên vắng mặt vào thứ Sáu, ngày 7 tháng 3 năm 2025."},
		// letters and addresses
		{"vi", "en", "Địa chỉ: Số 12 Trần Hưng Đạo, phường Hàng Bài, quận Hoàn Kiếm, Hà Nội.", "Address: No. 12 Trần Hưng Đạo, Hàng Bài Ward, Hoàn Kiếm District, Hà Nội."},
		{"vi", "en", "Email: an.nguyen@abc.vn, điện thoại: 0903 123 456, website www.abc.vn.", "Email: an.nguyen@abc.vn, phone: 0903 123 456, website www.abc.vn."},
		{"vi", "en", "Hotline: 0912.345.678 (từ 8h đến 17h các ngày trong tuần).", "Hotline: 0912.345.678 (from 8:00 to 17:00 on weekdays)."},
		{"en", "vi", "Thank you for your letter of October 3, 2025 about the late delivery.", "Cảm ơn quý công ty về bức thư ngày 03/10/2025 về việc giao hàng chậm."},
		{"en", "vi", "We are open 24/7, and support answers within 2 hours.", "Chúng tôi mở cửa 24/7 và bộ phận hỗ trợ trả lời trong vòng hai giờ."},
		// the other languages
		{"zh", "vi", "甲方应在2025年3月15日前支付3万元。", "Bên A phải thanh toán 30.000 tệ trước ngày 15 tháng 3 năm 2025."},
		{"vi", "zh", "Bên A thanh toán 1,5 tỷ đồng trước ngày 15/3/2025.", "甲方应在2025年3月15日前支付15亿越南盾。"},
		{"ja", "vi", "会議は2025年3月10日（月曜日）午後2時30分に開始します。", "Cuộc họp bắt đầu lúc 14 giờ 30 phút, thứ Hai, ngày 10 tháng 3 năm 2025."},
		{"ko", "vi", "계약 금액은 5억 원이며 2025년 3월 15일까지 지급한다.", "Giá trị hợp đồng là 500 triệu won và được thanh toán trước ngày 15/3/2025."},
		// written after the rules, to see how they do on new sentences
		{"vi", "en", "Thời gian bảo hành: 12 tháng, kể từ ngày bàn giao.", "Warranty period: 12 months from the handover date."},
		{"vi", "en", "Bảo hành 1 năm.", "One-year warranty."},
		{"vi", "en", "Căn cứ Bộ luật Dân sự số 91/2015/QH13 ngày 24/11/2015;", "Pursuant to Civil Code No. 91/2015/QH13 dated 24 November 2015;"},
		{"vi", "en", "Mã số thuế: 0101234567-001", "Tax code: 0101234567-001"},
		{"vi", "en", "Tài khoản số 0011 0045 6789 tại Vietcombank chi nhánh Hà Nội", "Account No. 0011 0045 6789 at Vietcombank, Hanoi branch"},
		{"vi", "en", "Đợt 1: thanh toán 50% trong 5 ngày đầu tiên.", "Phase 1: payment of 50% within the first 5 days."},
		{"vi", "en", "Đợt một: thanh toán 50% ngay sau khi ký.", "1st installment: payment of 50% right after signing."},
		{"vi", "en", "Kính gửi: Quý khách hàng, năm mới 2026 xin chúc sức khoẻ.", "Dear customers, we wish you good health in the new year 2026."},
		{"vi", "en", "Lương tháng 13 được trả vào tháng 1 hằng năm.", "The 13th-month salary is paid in January every year."},
		{"vi", "en", "Làm việc từ thứ 2 đến thứ 6, 8h00 - 17h30.", "Working from Monday to Friday, 8:00 AM - 5:30 PM."},
		{"vi", "en", "Khoảng 20-25 người tham dự, chi phí 500k/người.", "About 20-25 people attended, at VND 500,000 per person."},
		{"vi", "en", "Doanh thu 6 tháng đầu năm đạt 120 tỷ, bằng 48,5% kế hoạch.", "Revenue in the first half of the year reached 120 billion, or 48.5% of the plan."},
		{"vi", "en", "Xe chạy 3 vòng/ngày, mỗi vòng 1,5 giờ.", "The bus runs three rounds a day, 1.5 hours each."},
		{"vi", "en", "Kích thước 1.200 x 800 x 15 mm", "Dimensions 1,200 x 800 x 15 mm"},
		{"vi", "en", "Nghỉ lễ 30/4 và 1/5.", "Holidays on April 30 and May 1."},
		{"vi", "en", "Sinh ngày 02 tháng 9 năm 1990", "Born on 2 September 1990"},
		{"vi", "en", "Ngày 5/3, công ty sẽ họp lúc 9h.", "On March 5, the company will meet at 9 AM."},
		{"vi", "en", "Thời hạn thuê là 2 năm 6 tháng.", "The lease term is two and a half years."},
		{"vi", "en", "Phí dịch vụ là 1.5 triệu/tháng.", "The service fee is 1.5 million/month."},
		{"vi", "en", "Lần thứ hai, bên B giao hàng trễ 10 ngày.", "For the second time, Party B delivered 10 days late."},
		{"en", "vi", "Net 60 payment terms apply.", "Áp dụng điều khoản thanh toán 60 ngày."},
		{"en", "vi", "The company was founded in the 1990s.", "Công ty được thành lập vào những năm 1990."},
		{"en", "vi", "Please reply by 5 p.m. on Monday, June 9.", "Vui lòng trả lời trước 5 giờ chiều thứ Hai, ngày 9 tháng 6."},
		{"en", "vi", "He may arrive at noon.", "Anh ấy có thể đến lúc 12 giờ trưa."},
		{"en", "vi", "Revenue rose from $2.3 million to $4.1 million in Q2.", "Doanh thu tăng từ 2,3 triệu USD lên 4,1 triệu USD trong quý 2."},
		{"en", "vi", "Revenue rose in Q2 2025.", "Doanh thu tăng trong quý II năm 2025."},
		{"en", "vi", "A dozen people signed the letter.", "12 người đã ký bức thư."},
		{"en", "vi", "Section 3 (a) applies to all employees of the company.", "Mục 3 (a) áp dụng cho mọi nhân viên của công ty."},
		{"en", "vi", "Dated as of the 1st day of July, 2025.", "Đề ngày 1 tháng 7 năm 2025."},
		{"en", "vi", "Dated 2025-07-01 and valid through 2026-06-30.", "Đề ngày 01/07/2025, có hiệu lực đến 30/06/2026."},
		{"en", "vi", "CO2 emissions fell by 12,5 tons.", "Lượng khí thải CO₂ giảm 12,5 tấn."},
		{"ja", "vi", "価格は1個あたり1,500円です。", "Giá là 1.500 yên mỗi cái."},
		{"ko", "vi", "회의는 매주 월요일 오후 2시에 열립니다.", "Cuộc họp diễn ra lúc 14 giờ thứ Hai hằng tuần."},
		{"zh", "vi", "第三条 本合同一式两份，双方各执一份。", "Điều 3. Hợp đồng này được lập thành 2 bản, mỗi bên giữ 1 bản."},
		{"zh", "vi", "本合同自签字之日起三十日内有效。", "Hợp đồng này có hiệu lực trong 30 ngày kể từ ngày ký."},
	} {
		if p := judge(c); len(p.codes) > 0 {
			t.Errorf("refused: %v, missing %v\n  %s\n  %s", p.codes, p.missing, c.original, c.translation)
		}
	}
}

func TestWrongTranslationsAreRefused(t *testing.T) {
	for _, c := range []struct {
		sentence
		code string
	}{
		{sentence{"vi", "en", "Bên A thanh toán cho Bên B 50 triệu đồng.", "Party A shall pay Party B VND 15 million."}, ProblemNumber},
		{sentence{"vi", "en", "Bên A thanh toán cho Bên B 50 triệu đồng.", "Party A shall pay Party B VND 50 billion."}, ProblemNumber},
		{sentence{"vi", "en", "Giá trị gói thầu là 3 tỷ 500 triệu đồng.", "The bid package value is VND 3.05 billion."}, ProblemNumber},
		{sentence{"vi", "en", "Giá trị hợp đồng: 1.250.000.000 đồng (Một tỷ hai trăm năm mươi triệu đồng).", "Contract value: VND 1,520,000,000 (One billion two hundred and fifty million dong)."}, ProblemNumber},
		{sentence{"vi", "en", "Lãi suất 7,5% một năm.", "Interest rate of 75% per year."}, ProblemNumber},
		{sentence{"en", "vi", "The price is $1,250.50 per unit.", "Giá là 12.505,0 USD mỗi đơn vị."}, ProblemNumber},
		{sentence{"vi", "en", "Hợp đồng ký ngày 15 tháng 3 năm 2025 tại Hà Nội.", "The contract was signed in Hanoi."}, ProblemNumber},
		{sentence{"vi", "en", "Hợp đồng ký ngày 15 tháng 3 năm 2025 tại Hà Nội.", "The contract was signed in Hanoi on April 15, 2025."}, ProblemNumber},
		{sentence{"vi", "en", "Hợp đồng có hiệu lực từ ngày 05/03/2025.", "The contract is effective from May 3, 2025."}, ProblemNumber},
		{sentence{"en", "vi", "Payment is due on March 15, 2025.", "Thanh toán đến hạn vào ngày 15 năm 2025."}, ProblemNumber},
		{sentence{"vi", "en", "Giao hàng từ ngày 15/3/2025 đến ngày 20/4/2025.", "Delivery from March 20, 2025 to April 15, 2025."}, ProblemNumber},
		{sentence{"vi", "en", "Cuộc họp bắt đầu lúc 14h30 tại tầng 3.", "The meeting starts at 3:30 PM on the 3rd floor."}, ProblemNumber},
		{sentence{"en", "vi", "The meeting starts at 2:30 PM.", "Cuộc họp bắt đầu lúc 2 giờ 30 phút sáng."}, ProblemNumber},
		{sentence{"vi", "en", "Bên B bồi thường toàn bộ thiệt hại cho Bên A.", "Party B shall compensate Party A for all damage, up to USD 10,000."}, ProblemNumber},
		{sentence{"vi", "en", "Hợp đồng này có hiệu lực trong năm nay và được gia hạn một lần.", "This contract is valid for 5 years and may be extended 3 times."}, ProblemNumber},
		{sentence{"vi", "en", "Mỗi bên giữ một bản hợp đồng.", "Each party keeps 2 copies of the contract."}, ProblemNumber},
		{sentence{"en", "vi", "Call 0903 123 456 for support.", "Gọi 0903 123 465 để được hỗ trợ."}, ProblemNumber},
		{sentence{"zh", "vi", "共支付3万元。", "Tổng cộng thanh toán 3.000 tệ."}, ProblemNumber},
		{sentence{"vi", "en", "Bên A thanh toán cho Bên B trong thời hạn đã ghi ở trên.", "Bên A thanh toán cho Bên B trong thời hạn đã ghi ở trên."}, ProblemLanguage},
		{sentence{"en", "vi", "The supplier shall deliver the goods within the agreed time.", "The supplier shall deliver the goods within the agreed time."}, ProblemLanguage},
		{sentence{"en", "vi", "The supplier shall deliver the goods within the agreed time.", "Le fournisseur doit livrer les marchandises dans le temps convenu."}, ProblemLanguage},
		{sentence{"vi", "ja", "Bên A thanh toán cho Bên B trong thời hạn đã ghi ở trên.", "甲方应在上述规定的期限内向乙方支付全部合同款项，不得以任何理由拖延支付。"}, ProblemLanguage},
		{sentence{"vi", "en", "Bảo hành 12 tháng.", "24-month warranty."}, ProblemNumber},
		{sentence{"vi", "en", "Phí 1,25%/tháng.", "Fee of 125% per month."}, ProblemNumber},
		{sentence{"vi", "en", "Từ thứ 2 đến thứ 6.", "From Monday to Saturday."}, ProblemNumber},
		{sentence{"en", "vi", "Due on June 9, 2025.", "Đến hạn ngày 9 tháng 7 năm 2025."}, ProblemNumber},
		{sentence{"en", "vi", "Two copies are signed by the parties.", "3 bản được các bên ký."}, ProblemNumber},
		{sentence{"vi", "en", "Thanh toán 2 triệu rưỡi.", "Payment of 2 million."}, ProblemNumber},
		{sentence{"vi", "en", "Thanh toán 500k.", "Payment of 500 dong."}, ProblemNumber},
		{sentence{"en", "vi", "Pay 1,000 USD in half a year.", "Trả 1.000 USD và 500 USD trong nửa năm."}, ProblemNumber},
		{sentence{"vi", "en", "Mở cửa lúc 8h sáng.", "Open at 8 PM."}, ProblemNumber},
		{sentence{"vi", "en", "Nộp trong tháng 12/2025.", "Submit in November 2025."}, ProblemNumber},
	} {
		if p := judge(c.sentence); !strings.Contains(strings.Join(p.codes, ","), c.code) {
			t.Errorf("accepted (%v):\n  %s\n  %s", p.codes, c.original, c.translation)
		}
	}
}
