<p align="center">
  <img src="assets/gemini.png" width="400" alt="Gemini Logo">
</p>

<h1 align="center">Gemini2Antigravity 🚀</h1>

<p align="center">
  <b>Đưa Gemini Web vào Antigravity — chỉ với model và mức suy luận mà tài khoản của bạn thực sự dùng được.</b><br/>
  Gateway Go chạy cục bộ: tự đọc catalog, inject qua CDP, mở API tương thích OpenAI/Claude/Gemini và hiển thị quota thật của Google.
</p>

<p align="center">
  <a href="README.md">English</a> | Tiếng Việt
</p>

<p align="center">
  <b>Chủ sở hữu và duy trì bởi <a href="https://github.com/lapplandkyouji">@lapplandkyouji</a></b><br/>
  Dựa trên <a href="https://github.com/ntthanh2603/gemini-web-to-api">gemini-web-to-api</a> của <a href="https://github.com/ntthanh2603">@ntthanh2603</a>
</p>

> [!NOTE]
> Dự án dành cho **nghiên cứu và học tập**. Hãy dùng có trách nhiệm và không dùng cho mục đích thương mại.

> [!WARNING]
> Dự án không liên kết với Google. Công cụ dùng cookie web đã được reverse-engineer và có thể không tuân thủ [Điều khoản dịch vụ của Google](https://policies.google.com/terms). Bạn tự chịu rủi ro về tài khoản và dữ liệu của mình.

---

## Mục lục

- [Vì sao dùng?](#vì-sao-dùng)
- [Tính năng](#tính-năng)
- [Yêu cầu](#yêu-cầu)
- [Cài đặt nhanh](#cài-đặt-nhanh)
- [Chế độ gateway Antigravity](#chế-độ-gateway-antigravity)
- [Model và mức suy luận](#model-và-mức-suy-luận)
- [Quota và usage](#quota-và-usage)
- [Gọi API](#gọi-api)
- [Tool calling](#tool-calling)
- [Cấu hình](#cấu-hình)
- [Bảo mật và quyền riêng tư](#bảo-mật-và-quyền-riêng-tư)
- [Xử lý sự cố](#xử-lý-sự-cố)
- [Giới hạn đã biết](#giới-hạn-đã-biết)

---

## Vì sao dùng?

Antigravity có model picker cố định, và không phải model nào bạn thấy trong Gemini Web cũng thực sự dùng được với tài khoản Google hiện tại.

**Gemini2Antigravity** là cầu nối cục bộ giúp bạn:

- Dùng lại phiên Gemini Web sẵn có — không cần API key, không cần Google Cloud project.
- Đọc model registry và reasoning level trực tiếp từ tài khoản đang đăng nhập.
- Chỉ công bố model và mức suy luận tài khoản thực sự dùng được.
- Ẩn các lựa chọn không có quyền như **Deeper analysis (Neon)**; gọi trực tiếp trả `403` rõ ràng.
- Inject catalog vào Antigravity qua CDP — không sửa binary Antigravity.
- Phục vụ cùng catalog qua API tương thích OpenAI, Claude và Gemini.
- Hiển thị quota 5 giờ và weekly thật của Google, không bịa phần trăm.

**Phù hợp khi**:

- Bạn muốn Antigravity dùng đúng model Gemini Web mà gói tài khoản của bạn được cấp.
- Bạn cần một gateway cục bộ chung cho Antigravity, OpenAI SDK, Claude SDK và Gemini SDK.
- Bạn muốn lỗi quyền model rõ ràng thay vì tự động fallback.
- Bạn nghiên cứu cầu nối phiên web cục bộ mà không sửa binary closed-source.

---

## Tính năng

- 🌉 Một server, ba giao thức: OpenAI, Claude và Gemini.
- 🧩 Chế độ gateway cho Antigravity App/CLI: thay model picker bằng model Gemini Web, giữ nguyên binary Antigravity.
- 🎯 Model và reasoning level theo quyền tài khoản; ẩn **Deeper analysis (Neon)** khi tài khoản không có Neon.
- 🚫 Yêu cầu trực tiếp model không có quyền trả HTTP `403` rõ ràng, không tự đổi sang model khác.
- 📊 Dashboard usage nội bộ, xuất JSON, panel trong Antigravity và flyout quota trong model picker.
- 🧠 Hiển thị thought summary nếu Gemini Web thực sự gửi; không tự tạo reasoning.
- 🛠 Tool calling chuẩn: model chọn tool, ứng dụng của bạn thực thi rồi gửi kết quả lại.
- 🔄 Tự động xoay cookie để giữ phiên.
- 🐳 Có Docker và build trực tiếp bằng Go.

---

## Yêu cầu

- Go 1.21+ nếu build từ source, hoặc Docker.
- Tài khoản Gemini Web đang đăng nhập.
- Cookie đầy đủ, tối thiểu có `__Secure-1PSID` và `__Secure-1PSIDTS`.
- Antigravity App/CLI nếu muốn dùng chế độ gateway.

> [!IMPORTANT]
> Cookie là thông tin đăng nhập. Không chia sẻ, không commit, không gửi qua chat. Mỗi phiên Gemini Web chỉ nên dùng bởi một tiến trình gateway tại một thời điểm.

---

## Cài đặt nhanh

### Cách A — Docker

```bash
docker run -d -p 4981:4981 \
  -e GEMINI_COOKIES="toàn_bộ_cookie_header" \
  -e GEMINI_AUTH_USER="2" \
  -e GEMINI_REFRESH_INTERVAL=1440 \
  -e GEMINI_MAX_RETRIES=3 \
  -e GEMINI_TEMPORARY=false \
  -e APP_ENV=production \
  -e GEMINI_MAX_CONCURRENT=1 \
  -e GEMINI_MIN_GAP_MS=1500 \
  -e GEMINI_MAX_GAP_MS=4000 \
  -v ./cookies:/home/appuser/.cookies \
  --name gemini2antigravity \
  --restart unless-stopped \
  ghcr.io/lapplandkyouji/gemini2antigravity:latest
```

Nếu URL Gemini có dạng `/u/2/app`, đặt `GEMINI_AUTH_USER=2`. Nếu không có `/u/<số>/`, để trống.

### Cách B — Build từ source

```bash
git clone https://github.com/lapplandkyouji/gemini2antigravity.git
cd gemini2antigravity
cp .env.example .env
```

Điền cookie vào `.env`:

```env
GEMINI_COOKIES=toàn_bộ_cookie_header
GEMINI_AUTH_USER=2
GEMINI_REFRESH_INTERVAL=1440
GEMINI_MAX_RETRIES=3
GEMINI_TEMPORARY=false
APP_ENV=production
GEMINI_MAX_CONCURRENT=1
GEMINI_MIN_GAP_MS=1500
GEMINI_MAX_GAP_MS=4000
```

Chạy:

```bash
go run cmd/server/main.go
```

### Lấy cookie đúng cách

1. Mở [gemini.google.com](https://gemini.google.com) và đăng nhập.
2. Nhấn `F12` → tab **Network**, tải lại trang.
3. Chọn request `batchexecute?rpcids=otAQ7b`.
4. Sao chép **toàn bộ** header `Cookie` của request đó.
5. Lấy cookie và `GEMINI_AUTH_USER` từ **cùng một tab**; không trộn cookie của tab này với slot tài khoản của tab khác.

### Kiểm tra

```bash
curl -X POST http://localhost:4981/openai/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{"model":"gemini-auto","messages":[{"role":"user","content":"Xin chào!"}]}'
```

Gateway mặc định chạy tại `http://127.0.0.1:4981`.

---

## Chế độ gateway Antigravity

`g2a` trỏ Antigravity App/CLI vào gateway cục bộ, thay model picker bằng model Gemini Web và khôi phục cấu hình gốc khi gỡ. Công cụ chỉ sửa file cấu hình dùng chung, sao lưu trước khi sửa và giữ gateway trên loopback.

### Build và chạy

```powershell
go build -o bin\g2a.exe ./cmd/g2a

# Terminal 1: gateway (cần cookie Gemini Web còn hiệu lực)
$env:GEMINI_COOKIES = '__Secure-1PSID=...; __Secure-1PSIDTS=...'
.\bin\g2a.exe serve

# Terminal 2: chọn ID từ GET /v1beta/models rồi cài
.\bin\g2a.exe install --default-model gemini-auto-web --thinking-level high
```

Nếu bỏ `--default-model`, installer tự chọn **Auto** khi tài khoản có Auto; nếu Auto không có level, nó dùng một entry Auto duy nhất.

Antigravity không tự khởi động gateway. Để gateway chạy sau khi đăng nhập, đăng ký binary hiện tại một lần (tùy chọn; gỡ bằng `g2a autostart disable`):

```powershell
.\bin\g2a.exe autostart enable
.\bin\g2a.exe autostart status
```

Trên Windows, lệnh tạo shortcut Startup của người dùng (chạy thu nhỏ); macOS dùng LaunchAgent và Linux dùng mục XDG autostart. `install --autostart` bật luôn trong bước cài. Chạy lại `autostart enable` nếu bạn di chuyển binary.

### Cài đặt ghi gì?

- `gateway.enabled`, URL loopback và `wireProtocol: "genai"`.
- `models.list`: danh mục model thật của tài khoản, ID có hậu tố `-web`.
- Với mỗi model có level, installer tạo các biến thể Low/Medium/High được tài khoản báo.
- Model không có level nhận một entry duy nhất, không có hậu tố effort.
- Model bị policy đánh dấu là nâng cấp (ví dụ Deeper/Neon khi không có quyền) **không được thêm vào picker**.
- `userSettings.verboseConversationSteps: true` để Antigravity hiển thị khối **Thought for Ns** khi Gemini Web thực sự gửi thought summary.

### Model và mức suy luận

Antigravity không có ô chọn effort riêng và luôn gửi `thinkingBudget: 4096`. Gateway giải mã hậu tố trong ID model để chọn mức Gemini:

```text
Auto (Web) · Low     gemini-auto-effort-low-web
Auto (Web) · Medium  gemini-auto-effort-medium-web
Auto (Web) · High    gemini-auto-effort-high-web
```

Quy tắc:

- Chỉ các level tài khoản báo mới được tạo biến thể.
- `GET /v1beta/models` trả về `thinkingLevels` cho từng model. `null` nghĩa là chưa đọc được policy; `[]` nghĩa là model không có level chọn được.
- ID gốc (không có `-effort-`) dùng level đầu tiên được phép, thường là Low, nếu request không đặt level.
- Level không có trong danh sách trả về HTTP `400` kèm danh sách level hợp lệ. Gateway không âm thầm đổi level.
- `install --thinking-level` chỉ chọn biến thể mặc định; không thêm level mà tài khoản không có.

### Deeper analysis / Neon

Một số tài khoản thấy **Deeper analysis** trong giao diện Gemini Web nhưng Google từ chối mọi request (thiếu quyền Neon). Bản phát hành này:

- Ẩn model này khỏi `/v1beta/models`, `/openai/v1/models` và model picker Antigravity.
- Nếu client vẫn gọi trực tiếp ID hoặc alias, trả HTTP `403` với thông báo rõ ràng.
- Chỉ thử một lần; không retry câu trả lời canned và không gợi ý "hội thoại quá dài".
- Không tự chuyển sang Auto/Everyday để tránh che giấu lỗi quyền.

Quyền dùng Neon lấy từ policy model của chính tài khoản: gateway giữ Deeper khi Google báo model đó chọn được, và ẩn khi policy đánh dấu là bản nâng cấp chưa mở. Gateway không dùng hai cờ `isTierNeonConsumerAccount` / `canSeeTierNeonLogo` trên trang usage, vì nhiều tài khoản Pro vẫn dùng được Deeper trong khi hai cờ này là `false`.

Muốn dùng Deeper/Neon, tài khoản phải thực sự có quyền Neon do Google cấp. Không có cách nào bật bằng code.

### Quota và usage

```powershell
.\bin\g2a.exe usage              # tổng hợp, theo model, theo ngày
.\bin\g2a.exe usage --json       # JSON cho script
.\bin\g2a.exe usage --open       # mở dashboard
```

Dashboard: `http://127.0.0.1:4981/usage`, JSON: `/usage.json`.

- Usage nội bộ ghi metadata mỗi lần gọi upstream: model, thời gian, token, lỗi. Không ghi prompt, câu trả lời, cookie hay định danh tài khoản.
- File JSONL mặc định: `~/.gemini/g2a/usage.jsonl`; đổi bằng `AGY_USAGE_PATH`.
- Quota hiển thị số thật của Google từ trang `https://gemini.google.com/u/<slot>/usage` (hai pool `GXU_FIVE_HOURLY` và `GXU_WEEKLY`), cache 1 phút.
- Đây là hạn mức **Gemini Web của tài khoản**, không phải quota riêng của Antigravity hay từng model.
- Nếu không đọc được trang usage, gateway giữ snapshot tốt gần nhất và ghi **cached**; nếu chưa có snapshot, nó dùng số đếm request của gateway và ghi rõ, không bịa `% còn lại`.

### Nhiều tài khoản Google

Cookie dùng chung cho phiên trình duyệt; tài khoản được chọn bằng slot trong URL. Nếu tài khoản cần dùng không phải slot 0:

1. Đặt `GEMINI_AUTH_USER` bằng số slot (`/u/3/app` → `3`).
2. Lấy cookie từ đúng tab đó.
3. Kiểm tra `GET /v1beta/models`; danh mục trả về là nguồn sự thật cho slot đang dùng.

### Model ID

Antigravity giữ các ID gốc như `gemini-3-flash` cho catalog của nó. Gateway vì vậy thêm hậu tố `-web`:

- `gemini-auto-web`
- `gemini-everyday-help-web`
- `gemini-deeper-analysis-web` (chỉ khi có quyền)

Tên không có `-web` vẫn dùng làm alias khi gọi trực tiếp `/openai`, `/claude`, `/gemini` và CLI `--model`. Biến thể effort luôn kết thúc bằng `-web`.

### Gỡ cài đặt

```powershell
# Thoát Antigravity và CLI trước
.\bin\g2a.exe uninstall
```

`uninstall` chỉ xoá `gateway` và `models`, giữ plugin, sidecar và `userSettings`. Nó khôi phục preference Conversation steps nếu vẫn là giá trị installer đã đặt, và khôi phục shortcut Antigravity trên Windows (trừ khi dùng `--keep-usage-menu`). Khởi động lại App để quay về model gốc của Google.

---

## Gọi API

### OpenAI

```bash
curl -X POST http://localhost:4981/openai/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model": "gemini-auto",
    "reasoning_effort": "medium",
    "messages": [{"role":"user","content":"Giải thích ngắn gọn."}]
  }'
```

Danh sách model: `GET /openai/v1/models`.

### Claude

```bash
curl -X POST http://localhost:4981/claude/v1/messages \
  -H "Content-Type: application/json" \
  -d '{
    "model": "gemini-auto",
    "max_tokens": 1024,
    "messages": [{"role":"user","content":"Xin chào"}]
  }'
```

Danh sách model: `GET /claude/v1/models`.

### Gemini native

```bash
curl -X POST "http://localhost:4981/gemini/v1beta/models/gemini-auto:generateContent" \
  -H "Content-Type: application/json" \
  -d '{"contents":[{"role":"user","parts":[{"text":"Xin chào"}]}]}'
```

Danh sách model: `GET /gemini/v1beta/models` hoặc `GET /v1beta/models` (đường dẫn gốc dành cho Antigravity).

### Chọn model

- Luôn dùng ID do endpoint danh sách trả về; đừng dựa vào tên phiên bản cũ.
- Nếu tài khoản chỉ có Auto, dùng `gemini-auto` cho mọi endpoint.
- Tên không tồn tại trả lỗi; gateway không tự chọn model khác.
- Nếu Gemini Web âm thầm phục vụ model thấp hơn sau khi hết quota, response ghi model thật trong `model` và giữ giá trị client gửi trong `requested_model`.

### Reasoning level

- `reasoning_effort` nhận các level trong `thinkingLevels` của model, thường là `low`, `medium`, `high`.
- Bỏ trống: dùng level đầu tiên được phép (thường Low).
- `none`/`minimal` → Low, `xhigh` → High.
- Level không được phép: HTTP `400`, kèm danh sách level hợp lệ.

Thought summary Gemini gửi được trả về dưới dạng `reasoning_content` (OpenAI), block `thinking` (Claude) hoặc part `thought: true` (Gemini). Đây là bản tóm tắt Google công bố, không phải chain-of-thought đầy đủ.

---

## Tool calling

Gemini không tự chạy lệnh. Ứng dụng của bạn khai báo tool trong request; gateway chuyển tiếp và trả về lựa chọn tool chuẩn; **ứng dụng của bạn** thực thi rồi gửi kết quả ở lượt sau.

- OpenAI: `tools` / `tool_calls` / `tool_choice`.
- Claude: `tools`, `tool_use`, `tool_result`.
- Gemini: `tools.functionDeclarations`, `functionCall`, `functionResponse`.

Tool bridge có thể retry khi Gemini trả lời canned hoặc khi cần sửa JSON; không retry vô hạn. Với Deeper/Neon không có quyền, lỗi `403` được trả ngay.

---

## Cấu hình

Các biến quan trọng trong `.env`:

| Biến | Ý nghĩa |
| --- | --- |
| `GEMINI_COOKIES` | Toàn bộ cookie Gemini Web. Bắt buộc. |
| `GEMINI_AUTH_USER` | Slot tài khoản (`/u/N/app` → `N`). |
| `GEMINI_REFRESH_INTERVAL` | Chu kỳ làm mới phiên/cookie (phút). |
| `GEMINI_MAX_RETRIES` | Số lần retry khi Gemini trả lỗi tạm thời. |
| `GEMINI_TEMPORARY` | Dùng Temporary Chat hay không. |
| `GEMINI_MAX_CONCURRENT` | Số request đồng thời lên Gemini. Nên để `1`. |
| `GEMINI_MIN_GAP_MS` / `GEMINI_MAX_GAP_MS` | Khoảng cách ngẫu nhiên giữa request. |
| `GEMINI_COOKIE_API_KEY` | Khoá cho API cập nhật cookie từ extension. |
| `AGY_BRIDGE_API_KEY` | Khoá tuỳ chọn cho các endpoint gateway. |
| `AGY_USAGE_PATH` | Đổi vị trí file usage JSONL. |

Khi đặt `AGY_BRIDGE_API_KEY`, client phải gửi một trong các dạng:

- `Authorization: Bearer <key>`
- `x-api-key: <key>`
- `x-goog-api-key: <key>`

---

## Bảo mật và quyền riêng tư

- Server mặc định bind loopback (`127.0.0.1`); không mở ra Internet nếu không cần.
- Không patch `Antigravity.exe`, `app.asar` hay language server. Phần UI dùng CDP loopback để inject DOM.
- Không lưu prompt, câu trả lời, cookie hoặc định danh tài khoản. Log được che cookie/token.
- File usage chỉ chứa metadata: thời gian, model, token, lỗi.
- Cookie không được ghi vào log, không nằm trong lỗi trả về client.
- Nên dùng một phiên Gemini Web riêng cho gateway. Dùng đồng thời nhiều nơi có thể khiến Google đăng xuất phiên cũ sau vài vòng xoay cookie.
- Không commit `.env`, `.cookies/`, `.debug/` hay file backup cấu hình.

---

## Xử lý sự cố

### `401`/`403`: cookie hết hạn

1. Mở Gemini Web, đăng nhập lại.
2. Lấy lại toàn bộ header `Cookie` từ request `otAQ7b`.
3. Cập nhật `.env` hoặc đẩy cookie qua `GEMINI_COOKIE_API_KEY`.
4. Khởi động lại gateway.

Lưu ý: một số lỗi `403` là do thiếu quyền model, không phải cookie. Đọc nội dung lỗi để phân biệt.

### Deeper/Neon trả `403`

Đây là vấn đề quyền tài khoản, không phải lỗi code. Model bị ẩn khỏi danh sách; request trực tiếp vẫn `403`. Dùng **Auto** hoặc **Everyday help**.

### Danh sách model rỗng hoặc chỉ có Auto

- Danh sách rỗng: phiên chưa hợp lệ hoặc lần đọc model thất bại. Kiểm tra log và đăng nhập lại.
- Chỉ có Auto: tài khoản thực sự chỉ được cấp Auto, hoặc slot đang dùng không đúng. Kiểm tra `GEMINI_AUTH_USER` và danh mục của slot khác.
- Auto không có level: picker chỉ có một entry Auto; đây là dữ liệu thật từ tài khoản.

### Quota ghi "cached" hoặc không có số

- Google đôi khi không trả `getUsageInfo` trên trang usage.
- Gateway giữ snapshot tốt gần nhất, ghi `stale: true` và lý do.
- Nếu chưa từng đọc được, gateway dùng số request nội bộ và ghi rõ; không hiển thị `%` giả.

### Lỗi TLS `x509` khi đi qua proxy

Một số proxy MITM chặn TLS đến Google. Kiểm tra chứng chỉ proxy, thêm CA vào hệ thống, hoặc tạm thời bỏ `HTTPS_PROXY` khi chạy gateway. Không tắt xác minh TLS trong production.

### Antigravity báo không kết nối được gateway

- Chắc chắn `g2a serve` đang chạy ở `127.0.0.1:4981`.
- Kiểm tra `GET /health`.
- Nếu đổi cổng, cài lại để cập nhật `gateway.url`.
- Nếu App đang chạy khi cài, thoát App rồi cài lại (hoặc dùng `--force` nếu hiểu rủi ro).

### Đã đổi IP / mạng

Nếu Google tạm chặn IP cũ, đổi mạng rồi lấy cookie mới. Không spam retry vào trang `/sorry`; chờ một lúc trước khi thử lại.

Xem thêm hướng dẫn chi tiết bằng tiếng Anh tại [docs/TROUBLESHOOTING.md](docs/TROUBLESHOOTING.md).

---

## Giới hạn đã biết

- Gemini Web được reverse-engineer; Google có thể đổi header/RPC bất kỳ lúc nào và làm hỏng việc đọc model hoặc gửi request.
- Không thể tạo quyền Neon nếu tài khoản không được Google cấp.
- Danh mục model phụ thuộc slot tài khoản và thời điểm; luôn đọc lại từ API.
- Thought summary chỉ có khi Gemini Web gửi; đôi khi không có.
- Quota là của Gemini Web, không phải quota API chính thức; độ trễ và độ chính xác phụ thuộc trang usage của Google.
- Một số proxy/TLS inspection có thể chặn kết nối.
- Tool calling phụ thuộc khả năng của model và ứng dụng client; gateway không tự chạy tool.

---

## Đóng góp và giấy phép

- Chủ sở hữu và người duy trì: [@lapplandkyouji](https://github.com/lapplandkyouji).
- Mở issue/PR tại [github.com/lapplandkyouji/gemini2antigravity](https://github.com/lapplandkyouji/gemini2antigravity).
- Mã nguồn gốc: [gemini-web-to-api](https://github.com/ntthanh2603/gemini-web-to-api) của [@ntthanh2603](https://github.com/ntthanh2603).
- Chạy `go test ./...` và `go vet ./...` trước khi gửi PR.
- Giấy phép: xem [LICENSE](LICENSE) (MIT).
