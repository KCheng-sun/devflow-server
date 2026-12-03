# 多阶段构建：纯 Go 无 cgo，产出静态二进制。
# 基础镜像可用 build-arg 换国内镜像源，例如：
#   --build-arg GO_IMG=docker.m.daocloud.io/library/golang:1.27-alpine \
#   --build-arg RUN_IMG=docker.m.daocloud.io/library/alpine:3.21
ARG GO_IMG=golang:1.27-alpine
ARG RUN_IMG=alpine:3.21

FROM ${GO_IMG} AS build
# 国内网络拉依赖
ENV GOPROXY=https://goproxy.cn,direct
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /out/devflow-server ./cmd/devflow

FROM ${RUN_IMG}
COPY --from=build /out/devflow-server /usr/local/bin/devflow-server
# 数据目录预授权给非 root 运行用户（命名卷首次挂载继承属主）
RUN mkdir /data && chown nobody:nobody /data
ENV DB_PATH=/data/devflow-server.db
VOLUME /data
EXPOSE 8080
USER nobody
ENTRYPOINT ["devflow-server"]
