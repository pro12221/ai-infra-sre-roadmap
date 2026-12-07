# UK8S 实验集群（Terraform）

这个目录用 Terraform 在 UCloud 上创建后面所有 K8s 实验要用的集群。执行一次即可，集群会一直保留到你执行 `terraform destroy`。

> **当前状态（2026-12-07）**：变量已经填好，用真实密钥执行 `terraform plan` 的结果是 `3 to add`。**集群还没有创建**，等你确认费用后执行 `terraform apply`。

## 会创建什么

| 资源 | 规格 | 说明 |
|---|---|---|
| VPC | `10.20.0.0/16` | 新建一套网络，和你现有云主机的网络隔离 |
| 子网 | `10.20.1.0/24` | Master、GPU 节点和 Pod 都在这个子网里 |
| UK8S 专有版集群 | Kubernetes 1.36.5，3 个 Master，每个 2 核 4GB | Master 由 UCloud 托管，高可用，你不能登录 |
| GPU 节点 | 1 张 3090（24GB 显存），16 核 32GB，100GB SSD 系统盘，Ubuntu 24.04 | 镜像自带 NVIDIA 驱动 595.71.05 和 CUDA 13.2；集群自带 GPU 设备插件；绑定弹性 IP，可以从你的电脑 SSH 上去 |

默认值在 `variables.tf` 里，要改的在 `terraform.tfvars` 里改。

## 费用

UK8S 专有版本身不收费，但要为它创建的云主机付费。2026-12-07 用价格查询接口查到的按时付费价格：

| 项目 | 每小时 |
|---|---|
| GPU 节点（3090 × 1，16 核 32GB） | 8.31 元 |
| 3 个 Master（每个 2 核 4GB） | 约 1.4 元 |
| 弹性 IP | 0.07 元，出网流量另外按 GB 计费 |
| 合计 | 约 10 元，一天约 240 元 |

默认按小时付费（`charge_type = "dynamic"`）。这套实验环境用完记得销毁，见最后一节。

想换 GPU 的话，同一天查到 `cn-bj2` 能买到的只有这三种，没有 V100、P40、K80、A800：

| GPU 型号 | 显存 | 单卡对应的规格 | 可用区 | GPU 节点每小时 |
|---|---|---|---|---|
| 3090 | 24GB | 16 核，内存 32 或 64GB | 只有 `cn-bj2-02` | 8.31 元 |
| T4S | 16GB | 4、8 或 10 核，内存 8 到 64GB | `cn-bj2-02`、`cn-bj2-05` | 4.93 元（8 核 16GB） |
| 2080Ti | 11GB | 8 核，内存 16GB | `cn-bj2-02`、`cn-bj2-05` | 5.97 元 |

## 第一次使用

### 1. 准备 API 密钥

Terraform 需要一对 UCloud 的 PublicKey 和 PrivateKey，在控制台“API 密钥”页面创建。有两种给法，任选一种：

- 写在 `terraform.tfvars` 里（`public_key`、`private_key` 两行）。**这台电脑上已经这样配好了**，`terraform.tfvars` 已被 Git 忽略，不会被提交。
- 不写进文件，改用环境变量。在**同一个 PowerShell 窗口**里设置，关掉窗口就失效：

  ```powershell
  $env:UCLOUD_PUBLIC_KEY  = "你的 PublicKey"
  $env:UCLOUD_PRIVATE_KEY = "你的 PrivateKey"
  ```

  这种方式要把 `terraform.tfvars` 里的 `public_key`、`private_key` 两行删掉，文件里的值优先于环境变量。

### 2. 准备变量文件

`terraform.tfvars` 已经填好，这一步可以跳过。换一台电脑或重建这个文件时，从示例复制：

```powershell
Copy-Item terraform.tfvars.example terraform.tfvars
```

然后打开 `terraform.tfvars`，至少改两处：

- `node_password`：三个 Master 和 GPU 节点的登录密码。
- `public_key`、`private_key`：你的 API 密钥。

其余几项 2026-12-07 查到的值已经写进示例文件，不用再查：

| 变量 | 值 | 说明 |
|---|---|---|
| `k8s_version` | `1.36.5` | 当天 `cn-bj2` 可选 1.36.5、1.34.5、1.32.8 |
| `zone` | `cn-bj2-02` | 3090 只有这个可用区有 |
| `gpu_image_id` | `uimage-1y7ucgm3qq06` | `cn-bj2-02` 的 Ubuntu 24.04 GPU 镜像。**镜像 ID 每个可用区不一样**，换了 `zone` 就要重新查 |
| `gpu_node_cpu`、`gpu_node_memory` | `16`、`32768` | 3090 单卡固定 16 核，内存只能选 32 或 64GB |

过了比较久再建集群时，用 `ucloud` 命令行工具重新核对一遍：

```powershell
ucloud uk8s version list --region cn-bj2 --project-id org-j41zws
ucloud uk8s image list --region cn-bj2 --zone cn-bj2-02 --project-id org-j41zws
ucloud api --Action GetUK8SAvailableInstanceTypes --Region cn-bj2 --ProjectId org-j41zws
```

第三条命令不加 `--Zone`（加了会报 `Params [Zone] not available`），结果里每个机型自带 `Zone` 和 `Status` 字段，`Status` 是 `Soldout` 的买不了。它提示授权过期时，先执行 `ucloud auth login` 在浏览器里重新授权；不方便的话，在控制台“UK8S → 创建集群”页面也能看到可选的版本、机型和镜像。

### 3. 创建

```powershell
terraform init      # 安装插件，只需要执行一次
terraform plan      # 只演算，应该显示：3 to add
terraform apply     # 真正创建，输入 yes 确认
```

集群初始化大约需要 10 到 15 分钟。完成后查看结果：

```powershell
terraform output k8s_version
terraform output gpu_node_name
terraform output gpu_node_public_ip
```

最后一条输出 GPU 节点的外网 IP。登录节点的密码用 `terraform output -raw node_password` 查看，就是你在 `terraform.tfvars` 里填的 `node_password`。

### 4. 登录 GPU 节点

```powershell
ssh root@<GPU 节点的外网 IP>
```

### 5. 把 kubeconfig 送到 GPU 节点

管理集群的命令都在 GPU 节点上执行，所以要把 kubeconfig 复制过去：

```powershell
# 在 tf 目录下执行。不能直接用 > 重定向，PowerShell 会把文件存成 UTF-16，kubectl 读不了
$kc = (terraform output -raw kubeconfig) -join "`n"
[IO.File]::WriteAllText("$PWD\kubeconfig", $kc)

scp .\kubeconfig root@<GPU 节点的外网 IP>:/root/kubeconfig
```

之后的步骤见 `month-01\教学文档.md` 的模块 1 和模块 4。

## 文件说明

| 文件 | 内容 |
|---|---|
| `versions.tf` | 用的 Terraform 和 UCloud 插件版本（插件固定为 1.51.0） |
| `providers.tf` | 连接 UCloud 的方式，密钥从 `terraform.tfvars` 或环境变量读 |
| `variables.tf` | 所有可调参数和默认值 |
| `main.tf` | VPC、子网、集群（含 1 个 GPU 节点），以及查询节点外网 IP 的数据源 |
| `outputs.tf` | 集群 ID、APIServer 地址、kubeconfig、节点密码、节点外网 IP |
| `terraform.tfvars.example` | 变量示例；复制成 `terraform.tfvars` 后使用 |
| `.terraform.lock.hcl` | 插件校验值，要提交到 Git |

`terraform.tfvars`、`.terraform/`、`*.tfstate`、`kubeconfig` 里有密钥或状态，已在 `.gitignore` 里排除。

## 需要知道的限制

- **GPU 节点和集群是一起创建的。** UCloud 插件只在集群的 `worker` 块里支持 GPU 参数。修改 `worker` 块（换 GPU 型号、加减节点）会让 Terraform 重建**整个集群**。以后要加普通 CPU 节点，可以另外用 `ucloud_uk8s_node` 资源，不影响集群。
- **改下面这些也会重建集群**：`k8s_version`、网段、Master 规格、`enable_external_api_server`。`terraform plan` 会明确告诉你哪些资源要被替换，执行前看清楚。
- **默认不开放外网 APIServer。** 管理集群的命令都在 GPU 节点上用内网地址执行。以后想从自己的电脑直接用 kubectl，可以在控制台“手动增加外网凭证”，不用重建集群。
- **状态文件就是集群本身。** `terraform.tfstate` 丢了，Terraform 就管不了这个集群了，只能去控制台手动删除。不要删它，也不要手工改它。
- **销毁再重建，等于换了一台新机器。** 节点的外网 IP 和 kubeconfig 都会变，第 4、5 步要重做；节点上下载的模型和安装的软件全部丢失，教学文档模块 3 要重做一遍。

## 还没有验证过的部分

集群创建成功之前，下面这些都只是按文档和接口写的：

- `terraform apply` 本身。配置通过了格式检查、配置校验和真实密钥的 `plan`。
- `gpu_node_name`、`gpu_node_public_ip` 两个输出。它们靠“云主机名字以 `gpu-` 开头”来找到节点，如果输出为空，到控制台“UK8S → 集群 → 节点”页面看节点名字和外网 IP。
- GPU 节点的实际状态：驱动版本、`nvidia-smi` 的输出、节点上的污点。教学文档里相关的“运行后应该看到什么”是按 UCloud 文档写的。

## 插件安装失败怎么办

本机直连 GitHub 经常超时，而 UCloud 插件的下载地址在 GitHub 上。已经做了两件事：

1. `%LOCALAPPDATA%\terraform.d\mirror` 里放了一份插件镜像（用 GitHub API 给出的官方 SHA256 校验过）。
2. `%APPDATA%\Roaming\terraform.rc` 里配置了优先用这个镜像。原配置备份在同目录的 `terraform.rc.bak-20261207`。

以后要升级插件版本时，先改 `versions.tf`，等 GitHub 能访问的时候重建镜像，再执行 `terraform init`：

```powershell
terraform providers mirror -platform=windows_amd64 "$env:LOCALAPPDATA\terraform.d\mirror"
```

## 用完销毁

```powershell
terraform destroy
```

会删除集群（连同 GPU 节点和 Master）、VPC 和子网。**只会删除由这套配置创建的资源**，不碰你已有的云主机。长期不用时一定要执行，否则 GPU 节点会一直计费。
