# 第 1 阶段：编译。CGO_ENABLED=0 表示不调用 C 库，产物是一个不依赖系统动态库的静态文件。
FROM golang:1.26 AS builder
ARG TARGETOS
ARG TARGETARCH

WORKDIR /workspace
# 先拷贝 go.mod / go.sum 并下载依赖，这样源码变动时不用重新下载。
COPY go.mod go.mod
COPY go.sum go.sum
# 国内网络走 goproxy.cn 下载模块。
ENV GOPROXY=https://goproxy.cn,direct
RUN go mod download

# 拷贝源码（不要整个 COPY . .，避免把 bin/ 等本地产物带进镜像）
COPY api/ api/
COPY cmd/ cmd/
COPY internal/ internal/

# 编译。TARGETOS / TARGETARCH 由 docker buildx 自动传入，不传时就是编译机的平台。
RUN CGO_ENABLED=0 GOOS=${TARGETOS:-linux} GOARCH=${TARGETARCH} go build -o manager cmd/main.go

# 第 2 阶段：运行。alpine 约 8 MB，里面只有 busybox 工具，方便用 nc 等命令排查网络问题。
FROM alpine:3.21
WORKDIR /
# 访问 API server 用的是 ServiceAccount 自带的 CA 证书，不依赖系统证书库。
COPY --from=builder /workspace/manager .
# 用非 root 用户（65532:65532 是 "nobody" 一类的固定数字 UID）运行。
USER 65532:65532

ENTRYPOINT ["/manager"]
