# AI Disk Doctor

[**在线体验**](https://haixia-sketch.github.io/AI-Disk-Doctor/) · [**下载 Windows 版**](https://github.com/haixia-sketch/AI-Disk-Doctor/releases/latest) · [English](README.md) · [贡献指南](CONTRIBUTING.md)

**跨硬盘找出重复模型，再从一张 ComfyUI 原图反查工作流里写了哪些模型。**

同一个 24 GB 的模型出现在三个目录里，到底占了三份空间，还是同一份文件的三个硬链接？工具会核对文件内容，并列出能匹配到文件名的成图和工作流，方便你逐一确认。

![AI Disk Doctor 中文界面，示例数据](docs/overview-zh.png)

*截图使用演示数据。扫描全程只读，没有删除或移动功能。另见 [英文操作动图](docs/walkthrough.gif)。*

## 先试一张图

打开[在线演示](https://haixia-sketch.github.io/AI-Disk-Doctor/)或下载[离线单文件网页](https://github.com/haixia-sketch/AI-Disk-Doctor/releases/latest/download/AI-Disk-Doctor.html)。拖入 ComfyUI 原始 PNG 或工作流 JSON，浏览器会在本地解析模型名。也可以拖入[示例工作流](https://haixia-sketch.github.io/AI-Disk-Doctor/workflow.json)，应看到 `aurora.safetensors` 和 `ink-lines.safetensors` 两个名称。这个功能无需安装模型或启动服务。

## 扫描本机模型

Windows x64 用户下载 [AI-Disk-Doctor.exe](https://github.com/haixia-sketch/AI-Disk-Doctor/releases/latest/download/AI-Disk-Doctor.exe)，也可以按下方命令从源码构建。程序目前未签名，运行后会用默认浏览器打开本机页面。

1. 点击 **选择目录**，添加模型文件夹。可以跨盘多选，建议同时添加 ComfyUI 的原始 PNG 输出和工作流目录。
2. 点击 **开始扫描**。进入 **重复模型**，查看完整 SHA-256 一致的文件，核对每份副本的路径、硬链接及最多 5 个引用来源示例。
3. 将原图拖入页面，可进一步匹配本地模型路径。进入 **引用追踪**，选择 **未找到的名称**，可以看到工作流提到、但本次扫描没找到的文件名。
4. 对外反馈时建议选 **导出报告 → 仅导出摘要**。完整报告含私人路径。点击 **退出** 会停止本地服务。

## 怎么读结果

| 磁盘情况 | 统计结果 |
| --- | --- |
| 一个 10 GB 文件有三个硬链接 | 合计 10 GB，重复体积为零 |
| 两个独立的 10 GB 文件，内容相同，名称不同 | 合计 20 GB，重复体积为 10 GB |
| 两个同名的 10 GB 文件，内容不同 | 合计 20 GB，重复体积为零 |

扫描先按文件身份合并硬链接，再按大小分组。对大文件抽样筛选后，读取候选文件计算完整 SHA-256，并复核文件身份、大小与时间戳。体积使用十进制单位。压缩、稀疏文件、扫描范围外的硬链接等都会影响磁盘实际占用。**重复体积不等于可释放空间。工作流可能依赖特定路径。**

## 支持范围与限制

- **缓存名称。** 同时扫描 Ollama 的 `manifests` 和 `blobs` 目录可显示共享层与配置文件的多个模型标签。标签只表示清单引用，不能用作文件内容校验。Hugging Face 缓存显示仓库名，能从同仓库快照符号链接识别文件名时也会列出，程序不会通过链接打开目标。
- **元数据恢复。** 字符串外独立的 `NaN`、`Infinity`、`-Infinity` 按空值处理。PNG 的某个提示或工作流块损坏时保留正常块的结果，并提示部分元数据无法读取。文件结构和大小限制仍然有效。扫描详情中单独统计 Hugging Face 缓存 JSON 和其他超过 8 MiB 的 JSON。

- 按目录和扩展名推测 ComfyUI、Hugging Face Hub、LM Studio、Ollama 及其他模型来源。支持 Safetensors、GGUF、CKPT、ONNX、PyTorch 等格式。缓存中也可能含有辅助文件。
- 识别 ComfyUI 工作流、API 提示图及 PNG 的文本元数据。按文件名匹配，忽略大小写和目录。同名不同版本会造成歧义，模型改名、元数据丢失、自定义节点和哈希文件名都可能导致漏检。工作流中的节点也可能从未执行。**没有匹配到引用不能证明模型闲置。**
- 跳过符号链接、Windows 目录联接等重解析点、空模型、常用虚拟环境和依赖目录。若软件使用链接，请选择实际目录。扫描时尽量暂停写入。
- 每个输入的解码元数据上限为 8 MiB。一次最多检查 25 万个模型路径、25 万个元数据文件和 10 万个未匹配名称。可点击扫描路径查看跳过项和警告。
- 不调用外部 API，不执行模型，不收集遥测。服务仅监听本机 `127.0.0.1` 的随机端口，扫描请求需带本次启动的令牌，请勿分享启动链接。关闭页面后，扫描完成且无请求约 5 分钟服务会自动停止。

## 本地构建

需要 Go 1.23 或更新版本。运行时只用 Go 标准库，网页资源已嵌入程序，前端无需打包。

可选用 `node scripts/standalone.cjs` 生成单文件演示和元数据查看器 `dist/AI-Disk-Doctor.html`。

```powershell
go test ./...
go vet ./...
go run .
```

在 Windows x64 上构建免安装版。

```powershell
go build -trimpath -buildvcs=false -ldflags="-s -w -H=windowsgui" -o AI-Disk-Doctor.exe .
```

若默认浏览器没有打开，可用 `go run . -no-browser` 查看本地链接。Linux 和 macOS 为实验性支持，需手动粘贴本机绝对路径，请避开网络挂载。浏览器解析测试需要 Node 22 或更新版本，执行 `node --test tests/inspect.test.cjs`。

欢迎提交匿名化的最小复现样例，帮助补齐更多模型目录和节点格式。请勿在反馈中附上私人图片、提示词或模型权重。

[MIT 许可证](LICENSE)
