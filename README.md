# Flip Clock Native 2.0 — Windows x64

Ứng dụng đồng hồ lật độc lập, viết bằng Go và Win32/GDI. Không dùng browser, .NET, Lively Wallpaper, máy chủ hoặc thư viện ngoài Go standard library.

## Sử dụng

1. Đặt `FlipClock_Native.exe` tại Desktop, mở bằng nhấp đúp. Windows 10/11 x64.
2. Nhấn Windows + P → Extend nếu sử dụng nhiều màn hình. Lần đầu app mở trên màn hình chứa con trỏ chuột; nhấp chuột phải hoặc nhấn M để chọn đúng màn hình. App ghi nhớ màn hình bạn chọn nếu vẫn được kết nối.
3. Nhấp chuột phải, phím M hoặc F10 mở menu: chọn màn hình, giữ máy và màn hình thức khi cắm sạc, bật/tắt hiệu ứng lật, thoát. Phím A bật/tắt hiệu ứng. Esc hoặc Alt+F4 để thoát. Di chuột để hiện nút menu và × ở góc trên phải.
4. Khi cắm sạc, Keep Awake mặc định bật. Có thể tắt trong menu. Nếu dùng pin, app không yêu cầu Windows giữ máy thức. Đóng app sẽ dừng timer, giải phóng GDI và hủy yêu cầu nguồn. Không cản trở Shutdown, Sleep chủ động, khóa màn hình, chính sách hệ thống hay hết pin. Yêu cầu nguồn là toàn hệ thống, không dành riêng cho một màn hình.
5. App không tự chạy cùng Windows, không có service hay updater chạy nền; không cần mạng, quyền admin hay trình duyệt. App là cửa sổ toàn màn hình trên màn hình được chọn, không phải wallpaper phía sau icon desktop. App không đặt Always On Top.

Thời gian lấy trực tiếp từ GetLocalTime của Windows, mỗi lần cập nhật dựa trên giờ hiện tại (không tự cộng giây). Không chỉnh giờ, múi giờ hoặc nguồn điện vĩnh viễn. Chỉ lưu lựa chọn app trong `%APPDATA%\FlipClockNative\settings.json` khi người dùng đổi tùy chọn. Muốn gỡ app, đóng và xóa EXE; có thể xóa thư mục cấu hình trên nếu muốn.

## Tối ưu kỹ thuật

- Win32/GDI: không tải browser runtime. Một tiến trình, một UI thread, chặn mở trùng bằng mutex.
- Timer căn theo ranh giới giây, hiệu ứng ~240 ms, tối đa khoảng 30 hình/s trong lúc lật; không có render loop liên tục.
- Cache bitmap riêng cho mỗi thẻ, chỉ invalidate thẻ thay đổi; font và bitmap được tái sử dụng, giải phóng khi resize/thoát.
- Power request chỉ khi tùy chọn bật và có nguồn AC; hủy trên UI thread khi tắt tùy chọn/thoát.

## Build từ mã nguồn

Cài Go 1.23 hoặc mới hơn trên máy dev, mở PowerShell trong thư mục này:

```powershell
go test ./...
go vet ./...
$env:GOOS = 'windows'
$env:GOARCH = 'amd64'
$env:CGO_ENABLED = '0'
go build -trimpath -ldflags='-s -w -H=windowsgui' -o FlipClock_Native.exe .
```

`icon_windows_amd64.syso` là resource icon đã biên dịch; source đi kèm. Nếu muốn tái tạo icon resource bằng clang: `clang -target x86_64-w64-windows-gnu -x assembler -c icon_resource.s.txt -o icon_windows_amd64.syso`. Không cần clang để build app từ source có sẵn resource.

## Kiểm thử và giới hạn

Đã chạy go test (bố cục 5 kích thước màn hình, ngày tiếng Việt, lịch timer, logic nguồn AC), go vet cho Windows amd64, cross-compile Windows GUI x64 và xác nhận PE resource icon. Chưa chạy GUI trên Windows thật, chưa đo RAM/CPU/GPU, chưa ký số. Windows có thể hiện cảnh báo ứng dụng chưa xác định nhà phát hành. Không cần tắt Windows Defender hay SmartScreen để chạy; nếu chính sách máy chặn thì có thể tự build mã nguồn và kiểm tra theo chính sách của máy.

Kiểm thử trên Windows: mở app và so giờ với Windows; chọn từng màn hình; thử mở trùng; bật/tắt hiệu ứng; kiểm tra Sleep tự động khi cắm sạc/không cắm sạc; dùng Task Manager theo dõi CPU, Memory, GPU và xác nhận không còn tiến trình FlipClock_Native.exe sau khi thoát. Thử ngắt/kết nối lại màn hình. Với màn OLED, giảm độ sáng hoặc không hiển thị liên tục nhiều giờ để hạn chế lưu ảnh.
