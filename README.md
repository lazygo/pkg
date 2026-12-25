# gopkg

`gopkg` 是一组面向 Go 服务的实用组件，涵盖结构化日志、并发协调、事件桥接、身份令牌、客户端 IP、对象存储、支付及常用数据处理。各包可以独立引入，不需要统一初始化整个仓库。

## 目录

- [安装与使用约定](#安装与使用约定)
- 基础工具
  - [goutils：通用工具集](#goutils)
  - [feistel：32 位整数可逆变换](#feistel)
  - [version：数字版本号比较](#version)
- 身份、事件与并发
  - [token：令牌会话后缀](#token)
  - [token/jwt：RSA JWT 编解码](#tokenjwt)
  - [waiter：按 ID 等待单次响应](#waiter)
  - [ratelimit：按 key 固定窗口限流](#ratelimit)
  - [ebridge：WebSocket 与宿主事件桥](#ebridge)
  - [subscriber：有容量上限的订阅关系](#subscriber)
  - [single：带引用管理的泛型单例池](#single)
- Web 与可观测性
  - [logger：多实例结构化日志](#logger)
  - [dbg：pprof 调试端点](#dbg)
  - [monitor：进程运行指标](#monitor)
  - [trustip：客户端 IP 提取](#trustip)
- 第三方服务
  - [cos：腾讯云对象存储](#cos)
  - [mail：TLS SMTP 邮件](#mail)
  - [sms：腾讯云短信](#sms)
  - [unipay：支付宝与微信扫码支付](#unipay)
  - [wechat：微信公众号客户端](#wechat)

## 安装与使用约定

仓库要求 Go 1.26 或更高版本：

```bash
go get github.com/lazygo/pkg@latest
```

按组件导入，例如：

```go
import (
    "github.com/lazygo/pkg/goutils"
    "github.com/lazygo/pkg/logger"
)
```

以下示例展示关键调用片段，密钥等敏感配置应从环境变量、密钥管理服务或私有配置中读取。`cos`、`mail`、`sms`、`wechat` 使用包级默认实例，应先调用对应的 `Init`；`logger` 初始化后可按名称获取实例；`unipay` 同时支持独立实例和包级默认实例。

---

## goutils

**使用场景**：处理 Web 服务和数据访问层中常见的类型转换、切片索引、字符串编码、敏感信息脱敏、结构体转 map、路径判断及日历月计算，减少重复工具代码。

**实现思路**：以泛型函数为主，在编译期保留元素类型；仅在动态类型转换和结构体读取时使用反射。字符串截取和脱敏按 rune 处理，避免截断 UTF-8 中文；编码与 Feistel 变换分别由独立函数组合完成。

### 类型转换

| API | 用途与行为 |
| --- | --- |
| `String(value, defVal...)` | 转换字符串、字节切片和数字；空结果或无法转换时可返回默认值 |
| `Int` / `Int64` | 转换为有符号整数；数字字符串会先去除首尾空白 |
| `Uint` / `Uint64` | 转换为无符号整数；转换规则与有符号版本一致 |
| `Float` | 转换为 `float64`，支持数字、字符串和 `[]byte` |
| `Bool` | 对数字、字符串、切片、map、channel 等做真值判断 |

```go
id := goutils.Int64(" 1024 ")       // 1024
port := goutils.Int("bad port", 8080) // 8080
ratio := goutils.Float("0.75")       // 0.75
enabled := goutils.Bool([]int{1})     // true
_ = id
_ = port
_ = ratio
_ = enabled
```

默认值最多传一个；无法转换且未提供默认值时，数值函数返回 `0`，`String` 返回空字符串。`Bool` 将数值零、空字符串和空集合视为 `false`。

### 切片、map 与序列

| 分类 | API | 说明 |
| --- | --- | --- |
| 切片转索引 | `Slice2Map` | 以回调结果为 key、原元素为 value；`first=true` 保留重复 key 的首项，否则保留末项 |
|  | `Slice2KV` | 回调同时生成 key 和 value，回调还能取得元素下标 |
|  | `SliceIndex` | 按 key 分组，value 以 `[]V` 保存 |
| 切片处理 | `SliceColumns` | 提取每个元素的一列组成新切片 |
|  | `SliceFilter` | 保留满足条件的元素，保持原顺序 |
|  | `SliceUnique` | 按回调结果去重，保持首次出现顺序 |
|  | `SliceJoin` | 使用 `fmt.Sprintf("%v", item)` 格式化后拼接 |
| 集合 | `Intersect` | 求交集并去重，保持第一个切片的顺序 |
| map | `MapKeys` / `MapValues` | 提取全部 key 或 value，顺序与 Go map 遍历一致，不保证固定 |
| 序列 | `MaxSeq` / `MinSeq` | 求 `iter.Seq` 最大值或最小值，空序列返回零值 |
|  | `CompareSeq` | 用自定义函数归约有序类型序列 |

```go
type User struct {
    ID   uint64
    Name string
}
users := []User{{ID: 1, Name: "Ada"}, {ID: 2, Name: "Linus"}}

byID := goutils.Slice2Map(users, true, func(u User) uint64 { return u.ID })
names := goutils.SliceColumns(users, func(u User) string { return u.Name })
common := goutils.Intersect([]int{3, 1, 3, 2}, []int{2, 3})
// byID[1].Name == "Ada"，names == []string{"Ada", "Linus"}
// common == []int{3, 1}
```

### 字符串、随机值与编码

| API | 用途与行为 |
| --- | --- |
| `CutRune(str, n)` | 按字符截取前 `n` 个 rune；`n < 0` 或超长时保留原字符串 |
| `RandStr` / `RandLowerStr` | 生成指定长度的字母数字串或小写字母数字串 |
| `RandomBase33String` | 使用去掉易混淆字符的 33 字符字母表生成随机串 |
| `GenerateSerialNumber(mix)` | 组合纳秒时间摘要、进程号、业务混合值和随机字符，生成大写序列号 |
| `EncryptUID` / `DecryptUID` | 使用固定密钥的 Feistel 变换和 Base36 做 32 位 ID 可逆混淆 |
| `EncodeUint64` / `DecodeUint64` | 将 `uint64` 按大端字节序做 Base58 编解码 |
| `Base58Encode` / `Base58Decode` | 编解码任意字节；解码遇到非法字符返回 `nil` |
| `ReverseBytes` | 原地翻转字节切片 |
| `Mask` | 保留首尾字符，中间以 `*` 替代，最多显示 6 个 `*` |
| `ContainsAny` | 判断字符串是否包含候选切片中的任意子串 |
| `Split` | 按逗号拆分、去空白并忽略空项 |
| `SplitUnsigned` | 按逗号解析无符号整数，忽略空项及非法项 |
| `SplitHostPort` | 拆分地址和端口；不含冒号时返回原地址和端口 `0` |
| `ToSnakeString` / `ToCamelString` | 在蛇形命名和大驼峰命名之间转换 |
| `UsernameType` | 依次识别邮箱、中国大陆手机号、数字 ID、用户名，返回 `Type*` 常量 |

```go
short := goutils.CutRune("张三丰的剑", 3)       // "张三丰"
masked := goutils.Mask("13012345678", 2, 3)     // "13******678"
ids := goutils.SplitUnsigned[uint64]("1, 2,x,3") // []uint64{1, 2, 3}
encoded := goutils.EncodeUint64(10000)           // "3yR"
decoded := goutils.DecodeUint64(encoded)          // 10000
_, _, _, _, _ = short, masked, ids, encoded, decoded
```

`RandStr` 等随机函数使用 `math/rand`，适合随机后缀、临时标识等场景，不用于生成密码、令牌或密钥。`EncryptUID` 内部将输入转为 `uint32`，因此只适用于不超过 `math.MaxUint32` 的 ID；它是可逆混淆，不提供密码学安全性。

### 结构体转 map

```go
type User struct {
    ID       uint64 `json:"id"`
    Name     string `json:"name,omitempty"`
    Password string `json:"password"`
    Internal string
}
included, excluded := goutils.Struct2Map(User{ID: 7, Name: "Ada", Password: "secret"}, "password")
// included: map[id:7 name:Ada]，Internal 没有 json tag，不会出现在结果中
// excluded: map[password:secret]
```

`Struct2Map` 接受结构体或其指针，只读取当前结构体的导出字段，并要求字段存在 `json` tag。tag 中 `omitempty` 等选项会被忽略，`json:"-"` 字段自动放入 `excluded`。排除列表使用 tag 名称；非结构体和 nil 指针返回两个空 map。

### 路径、MIME 与时间

| API | 用途 |
| --- | --- |
| `IsAbsoluteLinuxPath` / `IsAbsoluteWindowsPath` / `IsAbsolutePath` | 校验绝对路径格式 |
| `IsValidRelativePath` | 校验相对路径格式，允许 `.`、`..` 及两种分隔符 |
| `IsValidLinuxPath` / `IsValidWindowsPath` / `IsValidPath` | 组合绝对路径与相对路径校验 |
| `PathExists` / `FileExists` / `DirExists` | 分别判断路径存在、普通文件存在、目录存在 |
| `GetMimeType` | 将扩展名转为小写，再通过标准库 `mime.TypeByExtension` 查询 |
| `AddMonths` | 按日历月加减，日号超过目标月末时夹到月末，保留时刻和时区 |

```go
valid := goutils.IsValidPath(`C:\Windows\System32`)
mimeType := goutils.GetMimeType("avatar.PNG") // 通常为 "image/png"
renewAt := goutils.AddMonths(time.Date(2026, 1, 31, 10, 0, 0, 0, time.UTC), 1)
// renewAt 的日期为 2026-02-28
_, _, _ = valid, mimeType, renewAt
```

路径校验只检查字符串格式；`..` 是合法的相对路径片段。用于文件访问时，还应结合业务根目录和 `filepath.Clean` 等机制限制实际访问范围。

---

## feistel

**使用场景**：把 `uint32` ID 映射为另一个 `uint32`，用于订单号、用户 ID 等对外展示时的可逆混淆，并要求相同输入和密钥始终得到相同输出。

**实现思路**：将 32 位输入拆成两个 16 位半块，执行 8 轮 Feistel 变换，两个密钥交替参与。轮函数将右半块循环左移 5 位后与密钥异或，再混入左半块；解密以相反密钥顺序执行相同结构，最后交换半块输出。

```go
key0, key1 := uint16(0x8ff0), uint16(0x4435)
encrypted := feistel.EncryptUint32(123456789, key0, key1)
original := feistel.DecryptUint32(encrypted, key0, key1)
// original == 123456789
```

加解密必须使用相同且顺序一致的 `key0`、`key1`。相同明文和密钥会产生相同密文；该实现侧重确定性与可逆性，不适用于需要语义安全、抗分析或密钥管理的密码学加密。

---

## version

**使用场景**：比较由数字段组成的版本号，例如客户端升级判断、最低版本校验和灰度发布条件。

**实现思路**：先移除所有 `v`/`V`，将 `-` 替换为 `.`，再按段转为整数逐段比较。较短版本缺失的段按 `0` 处理，因此 `2.0` 与 `2.0.0` 相等；无法转为整数的段也按 `0` 处理。

```go
result := version.Compare("v2.1.0", "2.0.9") // 1，表示前者更大
allowed := version.VersionCompare("1.2-3", "1.2.3", "==") // true
needUpgrade := version.VersionCompare("1.9.0", "2.0.0", "<") // true
_, _, _ = result, allowed, needUpgrade
```

`Compare` 的返回值约定为：`0` 相等、`1` 前者大、`2` 前者小。`VersionCompare` 支持 `==`、`<`、`>`、`<=`、`>=`，其他操作符返回 `false`。该算法不是完整 SemVer 比较器，不处理 `alpha`、`beta` 等预发布优先级。

---

## token

**使用场景**：在已有不透明令牌或 JWT 字符串后附带进程会话 ID、登录设备代次等短整型信息，并在解析时拆分两部分。

**实现思路**：使用第一个 `#` 分隔令牌和十进制会话 ID。`WrapToken` 会先移除输入中已有的会话后缀，再添加新后缀；`UnwrapToken` 使用 `SplitN(..., 2)`，因此令牌主体即使包含 `#`，也只按第一个分隔符处理。

```go
wrapped := token.WrapToken("signed-token", 3) // "signed-token#3"
raw, session := token.UnwrapToken(wrapped)     // "signed-token", int64(3)
_, _ = raw, session
```

没有后缀、会话后缀不是合法 `int64` 时，`UnwrapToken` 的会话值均为 `0`，且不返回错误。这个包只负责字符串编排，不提供签名或防篡改能力。

---

## token/jwt

**使用场景**：服务签发 RS256 JWT，由资源服务使用公钥验证，并将 `Subject` 解析为无符号用户 ID。适合认证中心与业务服务分离、私钥只由签发方持有的部署方式。

**实现思路**：基于 `github.com/cristalhq/jwt/v5`，编码器持有 RSA 私钥，解码器持有 RSA 公钥。`Claims` 内嵌标准注册声明并增加 `Extra map[string]any`；`ParseToken` 组合 `token.UnwrapToken`、JWT 验签、可选业务校验和 `Subject` 数字解析。

```go
import (
    corejwt "github.com/cristalhq/jwt/v5"
    tokenpkg "github.com/lazygo/pkg/token"
    jwtpkg "github.com/lazygo/pkg/token/jwt"
)

encoder, err := jwtpkg.NewJwtEncoder(privateKeyPEM)
if err != nil {
    return err
}
decoder, err := jwtpkg.NewJwtDecoder(publicKeyPEM)
if err != nil {
    return err
}

signed, err := encoder.Encode(&jwtpkg.Claims{
    RegisteredClaims: corejwt.RegisteredClaims{
        Subject:  "10001",
        Issuer:   "auth-service",
        Audience: corejwt.Audience{"api"},
    },
    Extra: map[string]any{"role": "admin"},
})
if err != nil {
    return err
}

wrapped := tokenpkg.WrapToken(signed, 2)
uid, session, err := jwtpkg.ParseToken(
    decoder,
    wrapped,
    jwtpkg.VerifyIssuer("auth-service"),
    jwtpkg.VerifyAudience("api"),
)
// uid == 10001，session == 2
```

- 私钥必须是 PEM 编码的 PKCS#1 RSA 私钥（`RSA PRIVATE KEY`）；公钥必须是 PEM 编码的 PKIX 公钥（`PUBLIC KEY`）。
- 导出的解码器类型名是源码中的 `JwtDncoder`，通常通过 `NewJwtDecoder` 的返回值推断类型，无需显式书写该名称。
- `VerifyIssuer`、`VerifyAudience` 是可组合的 `Validator`；也可以传入自定义函数校验 `Extra` 或其他声明。
- `ParseToken` 要求 `Subject` 是十进制 `uint64`，否则返回解析错误。
- `WrapToken` 添加的 `session` 位于 JWT 外部，不参与 JWT 签名，不应单独作为可信安全凭据。

---

## waiter

**使用场景**：为 RPC、WebSocket、插件调用等异步请求建立一次性响应等待点，通过请求 ID 将响应交给对应 goroutine，并统一处理超时、取消和迟到响应。

**实现思路**：每个 ID 对应一个容量为 1 的数据 channel 和一个 `done` 信号。`Get` 注册等待项，`Put` 投递首个结果；`sync.Once` 保证结束信号只关闭一次。数据 channel 始终不关闭，避免并发投递时出现 `send on closed channel`。

```go
responses := waiter.NewWaiter[[]byte]()
ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
defer cancel()

wait, cancelWait := responses.Get(ctx, "request-42")
defer cancelWait()

// 必须先 Get 注册，再由响应接收协程调用 Put。
go func() {
    _, _ = responses.Put(context.Background(), "request-42", []byte("ok"))
}()
body, err := wait()
if err != nil {
    return err
}
_ = body
```

- 同一 ID 同时只能注册一次；重复 `Get` 返回一个立即报错的等待函数。
- `Put` 成功投递返回 `(true, nil)`；ID 不存在、已取消或已有结果时返回 `(false, nil)`。
- 第一个成功投递者获胜，后续投递不会覆盖结果。
- 等待结束或调用 `cancelWait` 后会清理 ID，可再次注册；响应与超时同时就绪时优先返回已投递响应。
- 应为 `Get` 传入带截止时间的 context，防止响应永久缺失时等待无法结束。

---

## ratelimit

**使用场景**：对用户请求、任务执行、通知发送等按业务 key 做固定窗口限流，抑制窗口内的重复操作，并在下一个窗口获得被抑制的次数。适合“同一用户每秒最多执行一次”“同一任务每分钟最多告警一次”等需求。

**实现思路**：每个 key 独立维护一个固定时间窗口，所有操作由互斥锁保护。`Allow` 返回包含 `Allowed` 和 `Suppressed` 的 `Decision`；允许执行的操作失败时，可通过 `Rollback` 恢复窗口。内部使用 LRU 限制 key 数量，并在访问时惰性清理长期未使用的 key，不需要为每个 key 启动 goroutine。

```go
limiter, err := ratelimit.New(
    time.Second,
    ratelimit.WithIdleTTL(30*time.Minute),
    ratelimit.WithMaxKeys(10000),
)
if err != nil {
    return err
}

decision := limiter.Allow("user:1001")
if !decision.Allowed {
    return nil // 当前窗口内的重复操作已被抑制
}
if decision.Suppressed > 0 {
    // 上一个允许窗口之后，已有 decision.Suppressed 次操作被抑制。
}
if err := doSomething(); err != nil {
    limiter.Rollback(decision)
    return err
}
```

- `interval` 必须大于零；同一 key 在窗口内首次 `Allow` 被允许，后续调用被抑制，窗口结束后再次允许。
- `Suppressed` 表示上一次允许之后累计的抑制次数，只在允许执行的 `Decision` 中返回。
- `Rollback` 用于撤销失败操作占用的窗口；对被拒绝、已失效或已被后续操作取代的 Decision 调用不会产生副作用。
- `WithIdleTTL` 设置未使用 key 的保留时间，默认 `30m`；`WithMaxKeys` 设置最大 key 数，默认 `10000`，传 `0` 也使用默认值。
- 每个 `Limiter` 实例拥有独立状态，调用方可以自行创建，也可以注入多个组件共享。`logger` 的后端限流和 `LogEvery` 系列帮助函数均复用此实现。

### 异步节流执行

`NewLimitExec` 适用于日志、告警和状态刷新等需要非阻塞触发的场景。它与 `Limiter` 的区别是：`Limiter` 在调用方 goroutine 中做同步限流判断，`Exec` 则由独立 goroutine 串行执行函数。

```go
ctx, cancel := context.WithCancel(context.Background())
defer cancel()

refresh := ratelimit.NewLimitExec(ctx, time.Minute, func() {
    refreshMetrics()
})
refresh.Trigger() // 立即安排第一次异步执行，调用方不等待 refreshMetrics
refresh.Trigger() // 执行或冷却期间的重复触发会被抑制
```

第一次触发会立即执行函数，函数返回后开始 `t` 时长的冷却期；执行和冷却期间的触发最多暂存一个，并在冷却结束时丢弃，不会追加补跑。`Trigger` 始终非阻塞，多个触发者共享同一 `Exec` 时函数仍串行执行。Context 取消后 worker 退出，之后调用 `Trigger` 仍然安全；触发 channel 不会关闭，避免共享实例上的并发发送 panic。

---

## ebridge

**使用场景**：在 HTTP/WebSocket 服务、进程内回调和 C ABI 宿主之间传递统一事件。典型用途是把外部请求注入桌面程序、脚本宿主或交易终端，再通过 RID 关联异步响应。

**实现思路**：`EventData` 是统一消息模型；`Transport` 抽象完整事件的读写和关闭，`Requester` 抽象请求注入和响应等待，`Bridge` 是二者的组合。`WsBridge` 负责 JSON 文本消息，`CallBridge` 使用 channel 与 `waiter` 做进程内路由，cgo 文件补充共享库宿主所需的事件队列和字符串转换。

```go
type EventData = struct {
    RID    uint64          `json:"rid"`
    URI    string          `json:"uri"`
    Header http.Header     `json:"header,omitempty"`
    Body   json.RawMessage `json:"body"`
}
```

### WebSocket 事件桥

```go
func serveEvents(w http.ResponseWriter, r *http.Request) {
    conn, err := websocket.Accept(w, r, nil)
    if err != nil {
        return
    }
    bridge := ebridge.NewWsBridge(r.Context(), conn)
    defer bridge.Close()

    for {
        event, err := bridge.ReadEvent(r.Context())
        if err != nil {
            return
        }
        // 按 event.URI 处理业务，并复用 RID 回送响应。
        err = bridge.WriteEvent(&ebridge.EventData{
            RID:  event.RID,
            URI:  event.URI,
            Body: json.RawMessage(`{"ok":true}`),
        })
        if err != nil {
            return
        }
    }
}
```

`WsBridge` 使用 `coder/websocket`，读写均采用创建桥时传入的 context。收到文本 `ping`（不区分大小写）时自动回复 `pong`；无法解析为 `EventData` 的消息会被跳过，继续读取下一条。

### 进程内请求与响应

`CallBridge` 的 `Inject` 将请求注入接收 channel；接收方通过 `ReadEvent` 取出并处理，再调用 `WriteEvent`。当事件 `RID > 0` 且存在对应等待项时，`WriteEvent` 投递给等待方；RID 为 `0` 或没有匹配等待项时，交给 `NewCallBridge` 注册的 `callback`，可用于主动推送和广播。

```go
bridge := ebridge.NewCallBridge(ctx, func(event *ebridge.EventData) {
    // 处理无需响应的通知或未匹配事件。
})
defer bridge.Close()

go func() {
    req, err := bridge.ReadEvent(ctx)
    if err != nil {
        return
    }
    _ = bridge.WriteEvent(&ebridge.EventData{RID: req.RID, Body: json.RawMessage(`{"ok":true}`)})
}()

wait, cancelWait := bridge.WaitResponse(ctx, "42")
defer cancelWait()
err := bridge.Inject(ctx, &ebridge.EventData{RID: 42, URI: "/demo"})
if err != nil {
    return err
}
response, err := wait()
```

需要响应的 RID 必须非零，否则 `WaitResponse` 返回 `ErrEventRIDRequired`。`ReadEvent` 支持 context 取消，channel 关闭后返回 `ErrChannelClosed`；`Close` 只应调用一次，回调也不应为 nil。

### cgo 宿主桥接

启用 cgo 时额外提供：

| API | 用途 |
| --- | --- |
| `Request` | 注册 RID 等待项、发送宿主请求，并最多等待 1 分钟，成功时只返回响应 Body |
| `EventQueue` | 返回只读事件 channel，供宿主轮询模式消费 |
| `CallHandle` | 按 `0` 直接回调、`1` Windows `WM_COPYDATA`、`2` 事件队列三种模式投递 |
| `GoStringTChar` / `TCharGoString` | 在 Go string 与 C `TCHAR*` 间转换，兼容 UTF-8、UTF-16 和 UTF-32 ABI |
| `Free` / `CopyString` | 释放转换产生的 C 内存、向宿主缓冲区做带终止符的复制 |

`CallHandle` 的队列容量为 2048，队列满时会尝试丢弃一个旧事件并返回 `event queue is full`。`SEND_MESSAGE` 仅适用于带窗口消息循环的 Windows 宿主；直接回调要求宿主函数可从 Go goroutine 安全重入。`GoStringTChar` 返回的内存使用后必须调用 `Free`。

---

## subscriber

**使用场景**：维护用户与商品、设备与频道、连接与主题之间的多对多内存订阅关系，并限制每个订阅者最多关注的主题数。

**实现思路**：同时维护“主题 → 订阅者集合”和“订阅者 → 有序主题列表”两份索引，另用集合去重。读写由 `RWMutex` 保护；超过额度时从列表头部移除最早订阅，并同步清理反向索引。

```go
subscriptions := subscriber.NewSubscriberManager[uint64, string](2)
subscriptions.Subscribe(1001, "quotes")
subscriptions.Subscribe(1001, "news")
subscriptions.Subscribe(1001, "alerts") // 自动退订最早的 "quotes"

products := subscriptions.ListProducts(1001) // []string{"news", "alerts"}
users := subscriptions.ListSubscribers("news")
subscriptions.Unsubscribe(1001, "news")
_, _ = products, users
```

重复订阅不会重复计数，也不会改变原顺序。`ListProducts` 返回从旧到新的副本；`ListSubscribers` 来自 map，不保证顺序。`max` 应传正整数；数据仅保存在当前进程内，重启后需要由业务层重建。

---

## single

**使用场景**：按名称共享数据库连接、下游客户端或资源句柄，同时记录哪些调用方仍在引用资源，在最后一个引用释放时执行清理。

**实现思路**：`Singletons[R, T]` 以 `sync.Map` 保存名称对应的 holder，holder 内用 `sync.Once` 控制初始化、用另一个 `sync.Map` 保存引用 ID 集合。相同引用 ID 重复 `Get` 不会增加引用数，因为引用按集合而非计数器表示。

```go
type Client struct{ Name string }
pool := single.NewSingletons[string, *Client]()

client := pool.Get("handler-A", "primary", func() *Client {
    return &Client{Name: "primary"}
})
// handler-A 使用 client；其他调用方可用各自 ref 获取同一名称的实例。
_ = client

err := pool.Put("handler-A", "primary", func(c *Client) error {
    // 最后一个引用释放时关闭底层资源。
    return nil
})
```

- `GetWithError` 返回初始化错误并删除失败 holder，允许后续调用重试；`Get` 的初始化结果会被 `sync.Once` 固定。
- `Put` 在引用集合为空时调用 `cleanup` 并尝试删除实例；清理函数返回的错误当前不会由 `Put` 向上传递。
- 引用类型 `R` 必须可比较。`R` 的零值表示匿名引用，不加入引用集合，调用方需自行协调其生命周期。
- `Peek` 只返回存在且仍有引用的实例，`Refs` 返回当前引用 ID 列表，两者均不保证列表顺序。

---

## logger

**使用场景**：同时输出应用日志、访问日志和错误日志，按级别路由到控制台或滚动文件，并通过异步写入和相同消息限流控制 I/O 压力。

**实现思路**：每条日志依次经过“级别路由 → 可选限流 → slog 文本/JSON 序列化 → 可选异步队列 → Backend”。限流算法复用独立的 `ratelimit` 包。一个实例可配置多个后端，同一实例派生的 `With`、`WithGroup` 共享路由、限流和生命周期状态。自定义后端只需实现字节写入、刷新和关闭接口。

### 初始化与记录日志

```go
err := logger.Init(logger.Config{
    DefaultName: "app",
    Instances: []logger.InstanceConfig{
        {
            Name:   "app",
            Caller: true,
            Backends: []logger.BackendConfig{
                {
                    Name:    "console",
                    Adapter: "console",
                    Format:  "text",
                    Levels:  []string{"debug", "info", "warn", "error"},
                    Option:  map[string]string{"output": "stdout"},
                },
                {
                    Name:    "error-file",
                    Adapter: "file",
                    Format:  "json",
                    Levels:  []string{"error"},
                    Async:   &logger.AsyncConfig{QueueSize: 2048, OnFull: "block"},
                    Limit:   &logger.LimitConfig{Interval: "10s", IdleTTL: "30m", MaxKeys: 10000},
                    Option: map[string]string{
                        "filename":  "logs/app-error.log",
                        "max_size":  "104857600",
                        "max_files": "10",
                        "daily":     "true",
                        "max_days":  "14",
                    },
                },
            },
        },
    },
})
if err != nil {
    return err
}
defer logger.Close(context.Background())

log, err := logger.Default()
if err != nil {
    return err
}
log.Info("user login", slog.Uint64("uid", 10001), slog.String("ip", "192.0.2.10"))
log.WithGroup("request").With(slog.String("path", "/login")).Warn("slow request")
```

`Levels` 是精确级别集合，不是“最低级别”阈值；留空表示接收所有标准级别。支持 `debug`、`info`、`warn`、`error`。格式支持 `text` 和 `json`，留空默认为文本。`Caller` 控制是否记录调用位置。

可用 `logger.Instance("name")` 获取命名实例。`Logger` 内嵌 `*slog.Logger`，同时实现 `io.Writer`；`Write` 会去掉一个末尾换行，并将内容作为 Info 消息走相同路由。

### Context 日志选择

`LoggerFor` 优先从 Context 的 `LoggerContextKey` 中读取请求级日志器，并附加 `component` 字段；Context 中没有日志器时，非空 fallback 原样返回，否则使用 `slog.Default()` 并附加组件字段。

```go
ctx = context.WithValue(ctx, logger.LoggerContextKey, requestLog)
componentLog := logger.LoggerFor(ctx, fallbackLog, "subscriber")
componentLog.Info("message received")
```

### Printf 帮助函数

`Printf` 和 `PrintfContext` 返回符合 `func(string, ...any)` 签名的闭包，便于接入需要 printf 风格回调的组件。格式化和参数生成一条日志消息，不会把参数转换成 slog 结构化字段。

```go
infof := logger.Printf(log.Logger, slog.LevelInfo)
infof("user %s logged in %d times", "Ada", 2)

warnf := logger.PrintfContext(ctx, log.Logger, slog.LevelWarn)
warnf("request %s is slow", requestID)
```

`Printf` 使用 `context.Background()`；`PrintfContext` 使用调用方提供的 Context，可将请求取消和 Context 中的值传递到日志 Handler。

### 后端与异步策略

| 配置 | 说明 |
| --- | --- |
| `console.Option["output"]` | `stdout`（默认）或 `stderr` |
| `file.Option["filename"]` | 必填，活动日志路径，父目录会自动创建 |
| `max_size` | 单文件最大字节数；写入前预计超限时滚动，`0` 禁用 |
| `max_lines` | 最大行数；达到后在下次写入前滚动，`0` 禁用 |
| `daily` / `hourly` | 按日或按小时滚动，两者互斥；空闲文件在下一次写入时滚动 |
| `max_files` | 最多保留的滚动文件数，`0` 不按数量清理 |
| `max_days` / `max_hours` | 按日/小时滚动时的保留时长，默认分别为 `7` 和 `168`，`0` 禁用对应过期清理 |
| `perm` / `dir_perm` / `rotate_perm` | 八进制字符串权限，默认 `0644`、`0755`、`0640` |
| `Async.QueueSize` | 队列容量，默认 `1024`；`0` 使用默认值，负数报错 |
| `Async.OnFull` | `block`（默认）等待入队，或 `drop` 在满队列时返回 `ErrQueueFull` |

滚动文件名包含时间戳，同一时刻重名时追加 `.001` 等序号。限流按 `record.Message` 分组，不包含结构化字段；窗口内重复消息被抑制，下一条允许输出的消息会带 `suppressed_count`。`IdleTTL` 默认 `30m`，`MaxKeys` 默认 `10000`，通过 LRU 和定期惰性清理限制内存。

异步 `Write` 成功只表示已经入队。退出或需要确认底层写入结果时，应调用 `Flush`；`Close` 会停止接收新日志、排空队列并关闭后端。两者都通过 context 控制等待时间。包级 `logger.Flush` / `logger.Close` 作用于全部实例，`Init` 只允许成功调用一次。

自定义输出适配器必须在 `Init` 前注册：

```go
type MyBackend struct { /* 实现 logger.Backend 所需字段 */ }

// Write、Flush、Close 的实现省略；Backend 要求并发安全，Write 不得直接持有传入字节切片。
err := logger.Register("remote", func(option map[string]string) (logger.Backend, error) {
    return NewMyBackend(option), nil
})
```

---

## dbg

**使用场景**：在开发、测试或受保护的内网诊断端口暴露 Go 标准库 pprof，用于分析 CPU、堆、goroutine、阻塞和执行轨迹。

**实现思路**：`PProfHandler` 将标准库 `net/http/pprof` 的 Index、Cmdline、Profile、Symbol 和 Trace 注册到独立 `ServeMux`，再作为普通 `http.Handler` 接入现有服务。

```go
mux := http.NewServeMux()
mux.Handle("/debug/pprof/", dbg.PProfHandler())
go func() {
    _ = http.ListenAndServe("127.0.0.1:6060", mux)
}()
```

也可以直接使用 `dbg.PProfHandlerFunc` 适配框架 handler。采集示例：

```bash
go tool pprof http://127.0.0.1:6060/debug/pprof/profile?seconds=30
go tool pprof http://127.0.0.1:6060/debug/pprof/heap
```

pprof 会暴露进程内部信息，应绑定回环或内网地址，并在公网入口前增加访问控制。

---

## monitor

**使用场景**：在健康检查、管理后台或指标上报任务中获取当前进程的 CPU、内存、文件描述符、GC、goroutine 和线程信息。

**实现思路**：通过 `gopsutil/process` 采集当前 PID 的操作系统指标，通过 `runtime.ReadMemStats` 和运行时函数补充 Go 指标。各指标分别采集，错误用 `errors.Join` 汇总。

```go
stats, err := monitor.ReportSysMonitor(ctx)
if stats != nil {
    log.Info("process metrics",
        slog.Float64("cpu_percent", stats.CPUPercent),
        slog.Int("goroutines", stats.NumGoroutine),
    )
}
if err != nil {
    // 返回对象仍可能包含其他成功采集的指标。
    return err
}
```

返回类型名为 `SysMontor`，其中 `MemInfo` 是 `*process.MemoryInfoStat`。Windows 上文件描述符采集错误不会并入返回错误；其他平台某项采集失败时，仍可使用同一对象中的有效字段。

---

## trustip

**使用场景**：HTTP 服务位于直连、单层反向代理或多层代理之后时，以统一函数提取客户端 IP，供限流、审计和访问控制使用。

**实现思路**：`IPExtractor` 是 `func(*http.Request) string` 工厂结果。直连模式解析 `RemoteAddr`；XFF 模式将直连 IP 追加到代理链尾部，从右向左寻找最近的非可信 IP；遇到非法 IP 时回退直连地址。默认可信范围包括回环、链路本地和私有网络，可追加 CIDR。

```go
extractIP := trustip.ExtractIPFromXFFHeader(
    trustip.XffsHeader("X-Forwarded-For"),
    trustip.TrustIPRange("10.0.0.0/8"),
    trustip.TrustPrivateNet(true),
)

handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
    clientIP := extractIP(r)
    _, _ = w.Write([]byte(clientIP))
})
```

三种提取器：

- `ExtractIPDirect()`：只使用 `RemoteAddr`，适合服务直接面对客户端。
- `ExtractIPFromRealIPHeader(RealIPHeader(...), ...)`：读取指定 Real-IP 头部；头部值是合法 IP 且属于可信范围时采用，否则回退 `RemoteAddr`。
- `ExtractIPFromXFFHeader(XffsHeader(...), ...)`：返回最近的非可信 IP；如果整条链均可信，则返回最左侧地址。

可用 `TrustLoopback(false)`、`TrustLinkLocal(false)`、`TrustPrivateNet(false)` 收紧默认可信范围。`TrustIPRange` 的非法 CIDR 会被忽略。代理配置必须与真实部署一致，否则客户端可能伪造转发头影响审计结果。

---

## cos

**使用场景**：将文件、图片或任意 `io.Reader` 数据上传到腾讯云 COS，并按对象键下载流式内容。

**实现思路**：`Init` 解析 Bucket URL，创建带 `AuthorizationTransport` 的 HTTP 客户端；上传和下载分别调用 COS SDK 的 `Object.Put` 和 `Object.Get`。默认客户端配置在包级保存，业务代码无需重复处理签名。

```go
err := cos.Init(cos.Config{
    BucketURL: "https://example-1250000000.cos.ap-guangzhou.myqcloud.com",
    SecretID:  os.Getenv("COS_SECRET_ID"),
    SecretKey: os.Getenv("COS_SECRET_KEY"),
})
if err != nil {
    return err
}

ctx := context.Background()
err = cos.Upload(ctx, "demo/hello.txt", strings.NewReader("hello"))
if err != nil {
    return err
}

body, err := cos.Download(ctx, "demo/hello.txt")
if err != nil {
    return err
}
defer body.Close()
_, err = io.Copy(io.Discard, body)
```

`filePath` 是 COS 对象键，不是本地文件路径；上传本地文件时先 `os.Open` 并传入文件 reader。下载返回的 `io.ReadCloser` 必须由调用方关闭，以释放 HTTP 连接。未初始化时返回 `cos.ErrUninitialized`；包级默认配置适合单 Bucket 使用。

---

## mail

**使用场景**：通过支持隐式 TLS 的 SMTP 服务发送单收件人 HTML 邮件，例如告警、验证码和系统通知。

**实现思路**：`MailTo` 使用包级 `SmtpConfig`，`Smtp` 可显式传入独立配置。发送时组装邮件头，使用 `smtp.PlainAuth` 认证，通过 `tls.Dial` 建立连接后执行 MAIL、RCPT、DATA 和 QUIT。

```go
err := mail.Init(mail.SmtpConfig{
    Host:     "smtp.example.com",
    Port:     465,
    From:     "sender@example.com",
    Password: os.Getenv("SMTP_PASSWORD"),
})
if err != nil {
    return err
}
err = mail.MailTo(
    "user@example.com",
    "登录验证码",
    `<html><body>验证码：<strong>123456</strong></body></html>`,
)
```

- 当前实现使用直连 TLS，常用于 465 端口，不是先明文连接再 `STARTTLS`；TLS 版本范围配置为 1.0～1.2。
- 邮件正文类型固定为 `text/html; charset=UTF-8`，发件人显示名固定为 `P2Link`。
- 多收件人或自定义完整报文时，可使用 `SendMailWithTLS`；`DialSmtp` 可用于需要直接操作 `smtp.Client` 的场景。
- 未调用 `Init` 时，`MailTo` 返回 `mail.ErrUninitialized`。

---

## sms

**使用场景**：通过腾讯云已审核的签名和模板发送单条短信，适用于验证码、登录提醒和业务通知。

**实现思路**：使用腾讯云 SMS `v20210111` SDK，构造带 AK/SK 的客户端，设置 Endpoint、Region、应用 ID、签名、模板及参数。接口返回完整响应 JSON 字符串，并把“当日手机号次数超限”映射为独立错误。

```go
err := sms.Init(sms.TencentConfig{
    SecretID:  os.Getenv("TENCENT_SECRET_ID"),
    SecretKey: os.Getenv("TENCENT_SECRET_KEY"),
    AppID:     "1400000000",
    SignName:  "示例签名",
    Endpoint:  "sms.tencentcloudapi.com",
    Region:    "ap-guangzhou",
})
if err != nil {
    return err
}
response, err := sms.SmsTo("13800138000", "1234567", []string{"123456", "5"})
if errors.Is(err, sms.ErrPhoneNumberDailyLimit) {
    // 对该手机号执行限流提示。
}
```

手机号会统一处理为 `+86` 前缀，模板参数顺序和数量必须与腾讯云模板一致。成功时响应 JSON 为返回值且 error 为 nil；业务发送失败时也可能同时返回响应 JSON 和非空 error，便于排查腾讯侧错误码。独立配置可直接调用 `TencentSMS`；未初始化时 `SmsTo` 返回 `sms.ErrUninitialized`。

---

## unipay

**使用场景**：为支付宝和微信 Native 扫码支付提供一致的下单、查单、异步通知解析和通知应答方式，同时保留底层 SDK 原始响应。

**实现思路**：`Alipay` 和 `Wxpay` 实现相同方法集合。`TradePreCreate` 统一接收商户订单号、标题和以分为单位的金额，返回 SDK 原始对象及二维码链接；`TradeQuery` 和 `Notify` 用 `Trade` 中互斥的字段承载不同渠道的数据。

| 方法 | 支付宝 | 微信支付 |
| --- | --- | --- |
| `TradePreCreate` | `alipay.trade.precreate`，二维码位于第二个返回值 | Native 下单，第二个返回值为 `code_url` |
| `TradeQuery` | 结果存入 `Trade.TradeQueryRsp` | 结果存入 `Trade.Transaction` |
| `Notify` | 验签并解析为 `Trade.Notification` | 解密并转换为 `Trade.Transaction` |
| `AckNotification` | 输出支付宝成功应答 | 输出 HTTP 200 空响应 |
| `Client` | 返回 `*alipay.Client` | 返回 `*payment.Payment`，调用未封装接口 |

### 微信 Native 支付

```go
wx, err := unipay.NewWxpay(&unipay.WxpayConfig{
    Appid:                      os.Getenv("WXPAY_APP_ID"),
    MchID:                      os.Getenv("WXPAY_MCH_ID"),
    MchCertificateSerialNumber: os.Getenv("WXPAY_SERIAL_NO"),
    MchAPIv3Key:                os.Getenv("WXPAY_API_V3_KEY"),
    MchPrivateKey:              os.Getenv("WXPAY_PRIVATE_KEY_PEM"),
    NotifyURL:                  "https://api.example.com/pay/wechat/notify",
})
if err != nil {
    return err
}
raw, codeURL, err := wx.TradePreCreate("ORDER202612160001", "示例商品", 199) // 1.99 元
if err != nil {
    return err
}
trade, err := wx.TradeQuery("ORDER202612160001")
_, _, _ = raw, codeURL, trade
```

`MchAPIv3Key` 必须为 32 字节。商户私钥支持 PEM 编码的 PKCS#1 或 PKCS#8 RSA 格式，内部统一转换为 SDK 所需的 PKCS#8。

### 支付宝 Native 支付

```go
ali, err := unipay.NewAlipay(&unipay.AlipayConfig{
    AppId:        os.Getenv("ALIPAY_APP_ID"),
    AliPublicKey: os.Getenv("ALIPAY_PUBLIC_KEY"),
    PrivateKey:   os.Getenv("ALIPAY_PRIVATE_KEY"),
    NotifyURL:    "https://api.example.com/pay/alipay/notify",
})
if err != nil {
    return err
}
raw, qrCode, err := ali.TradePreCreate("ORDER202612160002", "示例商品", 199)
```

支付宝金额会由分格式化为保留两位小数的元，产品码固定为 `FACE_TO_FACE_PAYMENT`，初始化使用生产环境客户端。

### 异步通知

```go
trade, outTradeNo, err := wx.Notify(r)
if err != nil {
    http.Error(w, "invalid notification", http.StatusInternalServerError)
    return
}
// 校验交易状态、商户号、订单金额，并按 outTradeNo 幂等更新本地订单。
if err := confirmOrder(outTradeNo, trade); err != nil {
    http.Error(w, "retry", http.StatusInternalServerError)
    return
}
_ = wx.AckNotification(w)
```

只有在通知解析成功且本地订单处理成功后才能应答成功，失败响应应允许支付平台重试。订单更新必须幂等。需要包级默认实例时，分别调用 `InitWxPay` 和 `InitAlipay`，再使用 `WxpayClient`、`AlipayClient`；独立构造函数更适合多商户或测试。

---

## wechat

**使用场景**：初始化 PowerWeChat 微信公众号客户端，在业务服务中调用公众号 OAuth、用户、消息、菜单等 SDK 能力，并统一接入缓存。

**实现思路**：`InitOfficialAccount` 将本包配置映射为 PowerWeChat 的 `officialAccount.UserConfig`，创建后保存为包级默认实例；`OfficialAccount` 返回原生 SDK 对象，因此未封装的公众号接口仍可直接使用 SDK 调用。

```go
err := wechat.InitOfficialAccount(wechat.OfficialAccountConfig{
    AppID:          os.Getenv("WECHAT_APP_ID"),
    AppSecret:      os.Getenv("WECHAT_APP_SECRET"),
    Token:          os.Getenv("WECHAT_TOKEN"),
    EncodingAESKey: os.Getenv("WECHAT_ENCODING_AES_KEY"),
}, nil)
if err != nil {
    return err
}
app := wechat.OfficialAccount()
if app == nil {
    return errors.New("official account is unavailable")
}
// 通过 app 上 PowerWeChat 提供的各服务字段调用公众号 API。
```

`cache` 传 `nil` 时使用进程内缓存。多实例部署需要共享 access token 等状态时，可传入 `kernel.NewRedisClient` 创建的缓存实现。未初始化或初始化失败时，`OfficialAccount()` 可能返回 nil；重复初始化会替换默认实例。
