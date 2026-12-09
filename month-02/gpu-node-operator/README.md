# gpu-node-operator

第 2 个月教学文档里的小型 GPU Operator（教学项目）。完整讲解见 `../教学文档.md` 的模块 8 和模块 9。

## 它做什么

- 监视自定义资源 `GPUNodePolicy`（简称 `gpunp`）：按 `spec.nodeSelector` 选中节点，给这些节点加上 `spec.labels` 里的标签和 `spec.taints` 里的污点；在 `status` 里记录选中了多少个节点、哪些节点没有就绪。
- 策略被删除时，自动清除它加在节点上的标签和污点（靠 finalizer）。
- 被选中的节点从正常变成 `NotReady` 时产生一条 `NodeNotReady` 事件，恢复时产生 `NodeReadyAgain` 事件；同一次异常只报告一次。
- 同一个程序里还带一个准入 Webhook：在带有 `aiinfra.sre/gpu-policy=enabled` 标签的命名空间里，拒绝“指定了 GPU 节点却不申请显卡”和“申请了显卡却不写 CPU、内存限制”的 Pod。
- 支持多副本：开启 Leader Election 后同一时刻只有一个副本工作。

## 目录

| 路径 | 内容 |
|---|---|
| `api/v1/` | `GPUNodePolicy` 的字段定义 |
| `internal/controller/` | 调谐逻辑和它的单元测试 |
| `internal/webhook/v1/` | 准入 Webhook 的校验逻辑和它的单元测试 |
| `cmd/main.go` | 程序入口 |
| `deploy/` | 手写的部署清单 |
| `hack/gen-webhook-cert.sh` | 生成 Webhook 证书的脚本 |
| `samples/` | 一条策略的示例和四个用于测试 Webhook 的 Pod |
| `config/` | kubebuilder 生成的清单目录，本项目的部署用的是 `deploy/`，这里只保留 `config/crd/bases` 下的 CRD 文件 |

## 常用命令（在项目目录下，本机执行）

```bash
go test ./...
go vet ./...

# 重新生成深拷贝方法、CRD、RBAC
controller-gen object:headerFile="hack/boilerplate.go.txt" paths="aiinfra.sre/gpu-node-operator/..."
controller-gen rbac:roleName=manager-role crd webhook paths="aiinfra.sre/gpu-node-operator/..." output:crd:artifacts:config=config/crd/bases
cp config/crd/bases/ops.aiinfra.sre_gpunodepolicies.yaml deploy/crd.yaml
```

部署、验证和清理的步骤见教学文档模块 8 的片段 5 到 7、模块 9 的片段 2 到 4。
