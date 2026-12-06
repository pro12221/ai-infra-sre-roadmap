# Kafka 与 RabbitMQ：从零开始，从架构到实战

这份文档分三部分：先学 Kafka，再学 RabbitMQ，最后对比两者并讲怎么选型。每一章都按同一个顺序展开：先看一个真实场景，再讲概念，然后列出容易想错的地方，最后动手验证。

**关于命令的验证情况**（标注在每条命令旁边）：

- ✅ 表示我在本机的 Kafka 4.1.2 上实际运行过，并看到了文中写的结果。
- ⚠️ 表示我没有运行过（本机没有 Docker，也装不了 RabbitMQ）。这些命令是按官方文档写的，请在云主机上执行时留意报错。

文档里的命令默认在 Linux 云主机上执行。

---

## 第 0 部分：准备环境

### 0.1 安装 Kafka（单节点）

```bash
# 1. 下载并解压（如果这个地址失效，去 https://dlcdn.apache.org/kafka/ 看当前有哪些版本）
curl -L -o kafka.tgz https://dlcdn.apache.org/kafka/4.1.2/kafka_2.13-4.1.2.tgz
mkdir -p ~/kafka-lab && tar -xzf kafka.tgz -C ~/kafka-lab --strip-components=1

# 2. 生成集群 ID，并初始化数据目录
cd ~/kafka-lab
bin/kafka-storage.sh random-uuid                      # 会输出一串字符，下一步要用
bin/kafka-storage.sh format --standalone -t <上一步的输出> -c config/server.properties

# 3. 启动
bin/kafka-server-start.sh config/server.properties
```

这一段验证的是：日志最后出现 `Kafka Server started`，说明 Kafka 启动成功。（✅ 我在 Windows 上运行的是同样的步骤，只是把 `.sh` 换成了 `.bat`。）

两点说明：

- 新版本 Kafka 不需要 ZooKeeper，它自己管理集群信息，这种模式叫 KRaft。
- 启动后这个终端会一直被占用，后面的命令请另开一个终端，并先执行 `cd ~/kafka-lab/bin`。

如果你更习惯用 Docker，也可以用下面的命令代替上面三步（⚠️ 我没有验证过镜像标签是否可用）：

```bash
docker run -d --name kafka -p 9092:9092 apache/kafka:4.1.2
docker exec -it kafka bash
cd /opt/kafka/bin
```

### 0.2 安装 RabbitMQ（单节点）

RabbitMQ 依赖 Erlang，用 Docker 安装最省事（⚠️ 未验证）：

```bash
docker run -d --name rabbitmq -p 5672:5672 -p 15672:15672 rabbitmq:3.13-management
```

这一条命令验证的是：浏览器打开 `http://<云主机IP>:15672` 能看到登录页，默认账号和密码都是 `guest`。

| 端口 | 用途 |
|---|---|
| 5672 | 应用连接 RabbitMQ 用的端口（AMQP 协议） |
| 15672 | 管理界面 |

---

# 第一部分：Kafka

## 第 1 章 架构全貌

### 场景

公司有 3 台机器组成 Kafka 集群。大模型网关把每次请求写进 `gw-log` 主题，这个主题有 3 个分区、每个分区 2 个副本。某天其中一台机器断电，网关的写入却没有中断。要理解这是怎么做到的，需要先看清 Kafka 的整体结构。

### 概念

```
                Kafka 集群（3 台 broker）
             broker 1            broker 2            broker 3
            ┌─────────────────────────────────────────────────┐
 生产者 ──▶ │ 分区0 Leader       分区0 Follower                │ ──▶ 消费者组「计费」
（网关）    │ 分区1 Follower     分区1 Leader                  │      （2 个消费者）
            │                   分区2 Follower     分区2 Leader│ ──▶ 消费者组「审计」
            └─────────────────────────────────────────────────┘      （1 个消费者）
```

上图中，每个分区有一份 Leader 和一份 Follower，分别放在不同的机器上。哪个分区放在哪台机器，是 Kafka 自动分配的，也可以人工调整。

**1. Broker：一台 Kafka 服务器**

一个 broker 就是一个 Kafka 进程。集群就是多个 broker 相互配合。

**2. Topic 和 Partition：主题和分区**

- Topic 是一类数据的名字，比如 `gw-log`。
- 一个 topic 被切成多个 partition，分区是 Kafka 处理数据的最小单位。
- 分区可以分布在不同的 broker 上，这样一台机器就能同时处理多个分区的读写。

**3. 副本和 Leader：数据不丢的关键**

- 每个分区可以有多份副本，其中一个是 Leader，其余是 Follower。
- 所有读写默认都找 Leader，Follower 只负责从 Leader 那里复制数据。
- Leader 所在的机器坏了，其余副本中的一个会自动接替成为新的 Leader，写入不会长时间中断。

**4. Controller：集群的「管理员」**

- 它负责决定「哪个分区谁是 Leader」「哪些副本还算健康」。
- 旧版本 Kafka 把这项工作交给 ZooKeeper，新版本改由 Kafka 自己完成，模式名叫 KRaft。

**5. 生产者和消费者组**

- 生产者把消息写入某个分区。
- 消费者组是一组一起消费同一个 topic 的消费者，组内每个分区只会分给一个消费者。

### 反例

| 如果理解错了 | 会造成的误判 |
|---|---|
| 以为 Follower 也能分担读请求 | 以为「加机器就能自动分担读压力」。实际上读写默认都压在 Leader 上，新增的机器要等分区迁移过去才有作用。 |
| 以为副本数越多越好 | 副本越多，每条消息要写入的次数越多，写入延迟和磁盘占用都会上升。生产上一般用 3 个副本。 |
| 以为 topic 是一个整体，只能整体迁移 | 不知道可以单独迁移某个分区来做负载均衡，结果一台机器很忙、另一台很闲。 |

### 自测

1. 一个分区有 3 个副本，写入时数据先到哪里，再到哪里？
2. Kafka 4.x 还需要 ZooKeeper 吗？

---

## 第 2 章 数据是怎么存储的

### 场景

审计组只需要最近 3 天的日志。有同事提议：「写个定时任务，每天把 3 天前的消息查出来删掉。」这个提议行不通，因为 Kafka 根本不支持按条件删除单条消息。正确的做法是设置保留时间，让 Kafka 自己清理。

### 概念

**1. 每个分区是一个只能往后追加的文件**

新消息永远写到文件末尾，已经写入的内容不会被修改。每条消息在分区里有一个编号，叫偏移量（offset），从 0 开始递增。

**2. 文件被切成一段一段**

分区在磁盘上不是一个巨大的文件，而是切成多个「段」（segment），默认每段 1GB（`log.segment.bytes=1073741824`）。只有正在写的最后一段可以追加，之前的段都是只读的。

**3. 按时间或大小整体清理**

- 默认保留 7 天（`log.retention.hours=168`），超过时间的旧段会被整段删除。
- 也可以按大小清理（`log.retention.bytes`），或者两者同时设置，满足任一条件就清理。
- 可以对单个 topic 单独设置，比如审计用的 topic 只保留 3 天。

**4. 为什么 Kafka 写入快**

- 顺序写磁盘：只在文件末尾追加，比随机写快很多。
- 利用操作系统的页缓存：读写都先经过内存，很少直接碰磁盘。
- 批量和压缩：生产者把多条消息打包、压缩后再发送。

### 反例

| 如果理解错了 | 会造成的误判 |
|---|---|
| 以为消息被消费后就删除 | 以为「加消费者能降低磁盘占用」。实际上磁盘只和写入量、保留时间有关。 |
| 以为 Kafka 能按内容查询或删除单条消息 | 设计出「查出某个用户的全部消息再删除」这样的方案。Kafka 只能按偏移量范围或按时间清理。 |
| 以为保留时间设得越久越好 | 磁盘被写满，broker 崩溃。保留时间要按磁盘容量来定。 |

### 动手验证

查看 topic 的保留时间（✅）：

```bash
./kafka-configs.sh --bootstrap-server localhost:9092 --describe \
  --entity-type topics --entity-name gw-log --all | tr ' ' '\n' | grep retention.ms
```

这一条命令验证的是：输出 `retention.ms=604800000`，也就是 7 天的毫秒数。

注意要加 `--all`。不加的话只显示「专门为这个 topic 设置过的参数」，如果用的是默认值，输出会是空的。

### 自测

1. 想让某个 topic 只保留 3 天，应该设置哪个参数？
2. 一条消息写入后被 3 个消费者组读过，它在磁盘上占几份？

---

## 第 3 章 可靠性：怎么保证消息不丢

### 场景

计费组负责对每次请求计费，一条消息都不能丢。有同事只把生产者的 `acks` 改成了 `all` 就认为万事大吉，结果一次机器故障后仍然丢了一小段数据。问题出在他没有同时配置副本数和同步副本的最小数量。

### 概念

**1. ISR：跟得上的副本集合**

- ISR 是「和 Leader 保持同步的副本」的名单，Leader 自己也算在内。
- Follower 如果长时间落后，会被移出 ISR。
- 只有 ISR 里的副本才有资格接替成为新的 Leader。

**2. acks：生产者等多久才算发送成功**

| 取值 | 含义 | 会不会丢 |
|---|---|---|
| `0` | 发出去就算成功，不等任何确认 | 网络抖动就会丢 |
| `1` | Leader 写入本地就返回确认 | Leader 刚确认就宕机、Follower 还没同步时会丢 |
| `all` | ISR 里所有副本都写入才返回确认 | 配合下一项的设置后不丢 |

**3. min.insync.replicas：至少要有几个副本写入**

- 这个参数规定「ISR 里至少要有几个副本，写入才被允许」。
- 推荐组合：副本数 3，`min.insync.replicas=2`，`acks=all`。
- 反例：副本数是 1 的时候，`acks=all` 和 `acks=1` 完全一样，因为 ISR 里只有 Leader 自己。

**4. 不丢的代价是可能重复**

- 生产者没收到确认会重试，如果上一次其实已经写成功，就会出现重复消息。
- 开启生产者幂等（`enable.idempotence=true`，新版本默认开启）后， broker 会自动去掉同一个生产者写入的重复消息。
- 需要跨多个分区「要么全部成功、要么全部失败」时，使用 Kafka 的事务功能。

### 反例

| 如果理解错了 | 会造成的误判 |
|---|---|
| 以为 `acks=all` 单独就能保证不丢 | 副本数是 1 或 `min.insync.replicas=1` 时，Leader 一坏数据就没了。 |
| 以为「不丢」等于「正好一次」 | 不丢靠的是失败重试，重试就会带来重复。业务方必须能处理重复消息，比如用消息 ID 去重。 |
| 以为副本数设为 3 就一定有 3 份数据 | 集群只有 2 台机器时，副本数设不了 3，因为同一个分区的两个副本不能放在同一台机器上。 |

### 动手验证

我用性能测试工具在单节点上分别测试了 `acks=1` 和 `acks=all`（✅ 运行成功），但两者的吞吐没有稳定差别。原因是单节点上 ISR 里只有 Leader 自己，`all` 等于 `1`。这个实验要在 3 节点集群上做才有意义，命令如下，你搭好集群后可以自己试：

```bash
./kafka-producer-perf-test.sh --topic perf --num-records 50000 --record-size 100 \
  --throughput -1 --producer-props bootstrap.servers=localhost:9092 acks=all
```

这一条命令验证的是：输出里有每秒发送条数和平均延迟，把 `acks=all` 改成 `acks=1` 再跑一次就能对比。

### 自测

1. 副本数 3、`min.insync.replicas=2`、`acks=all`，此时坏掉 1 台机器，写入还能继续吗？坏掉 2 台呢？
2. 生产者发送超时后重试，会不会产生重复消息？怎么避免？

---

## 第 4 章 消费者组与再均衡

### 场景

计费组有 4 个消费者。某天其中一个消费者因为处理一条特别慢的消息卡了两分钟，结果整个组所有消费者都暂停了十几秒，然后分区被重新分配。这种现象叫再均衡（rebalance），它是 Kafka 消费端最常见的故障来源。

### 概念

**1. 消费进度按组保存**

- 每个消费者组自己记录「每个分区读到了第几条」，这个记录保存在 Kafka 内部的一个系统 topic 里。
- 新加一个消费者组，对已有的组没有任何影响。

**2. 新的消费者组从哪里开始读**

- 由参数 `auto.offset.reset` 决定，默认是 `latest`，也就是只读启动之后新写入的消息。
- 如果需要读历史数据，要把它改成 `earliest`，命令行工具对应 `--from-beginning`。

**3. 什么时候触发再均衡**

- 消费者加入或退出（包括崩溃、重启、发布新版本）。
- 消费者处理一批消息的时间超过 `max.poll.interval.ms`（默认 5 分钟），被判定为「卡死」而踢出。
- 消费者和 broker 的心跳中断超过 `session.timeout.ms`（默认 45 秒）。

**4. 再均衡的代价**

- 再均衡期间，整个消费者组会暂停消费。
- 分区换人之后，如果进度提交不合理，还可能重复消费或漏消费。

**5. 什么时候提交进度**

- 自动提交（默认开启，每 5 秒一次）最省事，但进程崩溃时最近 5 秒处理过的消息可能被重复处理。
- 手动提交更可控：处理完再提交，最多重复处理，不会漏。

### 反例

| 如果理解错了 | 会造成的误判 |
|---|---|
| 以为先提交进度、再处理消息更安全 | 提交后进程崩溃，这条消息就永远不会再被处理，等于丢了。正确顺序是先处理、后提交。 |
| 以为消费者处理得慢一点没关系 | 超过 5 分钟会被踢出组，引发再均衡；重启后再次超时，又触发再均衡，形成恶性循环。 |
| 以为消费者越多消费越快 | 一个分区在组内只能分给一个消费者，消费者数量超过分区数后，多出来的只会闲置。 |

### 自测

1. 某个消费者每次处理都超过 5 分钟，会发生什么？可以从哪几个方向解决？
2. 自动提交进度时，进程崩溃会导致重复还是丢失？

---

## 第 5 章 实战一：生产与消费

### 场景

网关的日志需要按用户保证顺序：同一个用户的「登录」必须排在「下单」之前。网关该怎么发消息，才能保证这一点？

答案是给每条消息带上用户 ID 作为 key。key 相同的消息一定进入同一个分区，而分区内是严格有序的。

### 动手验证

以下命令都在 `~/kafka-lab/bin` 目录下执行，结果均已在 Kafka 4.1.2 上验证（✅）。

**第 1 步：创建 3 个分区的主题**

```bash
./kafka-topics.sh --bootstrap-server localhost:9092 --create \
  --topic gw-log --partitions 3 --replication-factor 1
./kafka-topics.sh --bootstrap-server localhost:9092 --describe --topic gw-log
```

这一步验证的是：第一条命令输出 `Created topic gw-log.`，第二条命令能看到分区 0、1、2 共 3 行。

**第 2 步：带 key 发送 6 条消息**

```bash
./kafka-console-producer.sh --bootstrap-server localhost:9092 --topic gw-log \
  --property parse.key=true --property key.separator=:
```

依次输入下面 6 行，每行按一次回车，最后按 `Ctrl+C` 退出：

```
user-a:login
user-a:order
user-b:login
user-a:logout
user-b:order
user-c:login
```

**第 3 步：读出来，并显示 key 和分区号**

```bash
./kafka-console-consumer.sh --bootstrap-server localhost:9092 --topic gw-log \
  --from-beginning --property print.key=true --property print.partition=true
```

按 `Ctrl+C` 退出。我运行时的输出如下：

```
Partition:2    user-c   login
Partition:1    user-a   login
Partition:1    user-a   order
Partition:1    user-b   login
Partition:1    user-a   logout
Partition:1    user-b   order
```

这一步验证了三件事：

- `user-a` 的三条消息都在分区 1，并且顺序和输入一致。
- `user-a` 和 `user-b` 都落在分区 1。分区只有 3 个，不同的 key 完全可能撞到同一个分区，这是正常的。
- 分区 2 的消息排在了最前面。不同分区之间没有顺序，消费输出里各个分区的消息会交错出现。

**第 4 步：两个消费者组各自读到完整数据**

开两个终端，都先进入 `~/kafka-lab/bin`，然后分别执行：

```bash
# 终端 1
./kafka-console-consumer.sh --bootstrap-server localhost:9092 --topic gw-log \
  --group billing --from-beginning

# 终端 2
./kafka-console-consumer.sh --bootstrap-server localhost:9092 --topic gw-log \
  --group audit --from-beginning
```

这一步验证的是：两个终端都输出了全部 6 条消息，而消息只发送了一次。

**第 5 步：消费进度是按组保存的**

在终端 1 按 `Ctrl+C` 退出，然后去掉 `--from-beginning` 重新执行：

```bash
./kafka-console-consumer.sh --bootstrap-server localhost:9092 --topic gw-log \
  --group billing
```

这一步验证的是：终端 1 不再输出那 6 条消息，因为 `billing` 组已经记录了读到的位置。

**第 6 步：查看消费进度**

```bash
./kafka-consumer-groups.sh --bootstrap-server localhost:9092 --describe --group billing
```

我运行时的输出如下：

```
GROUP    TOPIC    PARTITION  CURRENT-OFFSET  LOG-END-OFFSET  LAG
billing  gw-log   0          0               0               0
billing  gw-log   1          5               5               0
billing  gw-log   2          1               1               0
```

这一步验证的是：三个分区的 `CURRENT-OFFSET`（已经读到第几条）和 `LOG-END-OFFSET`（一共有几条）相等，所以 `LAG`（还有几条没读）都是 0。

---

## 第 6 章 实战二：消息堆积的排查

### 场景

凌晨告警：`gw-log` 主题积压了 200 万条消息，计费延迟超过半小时。你需要回答三个问题：积压是不是真的？原因在消费端还是服务端？怎么先恢复？

### 概念

**1. 积压就是「没读的消息数」**

积压（lag）等于「已经写入的条数」减去「已经读到的条数」，按分区分别计算。只要消费速度持续低于写入速度，积压就会不断增长。

**2. 积压的两种典型形态**

- **消费端问题**：消费者处理慢、卡在数据库或外部接口上、反复崩溃重启。这是最常见的原因。
- **服务端问题**：broker 磁盘 IO 打满、网络拥塞、分区数据集中在少数机器上。

**3. 先分清原因再处理**

- 消费者数量是 0：消费者全部掉线，或者组名配置错了。
- 消费者在线但积压增长：处理速度不够，或者反复发生再均衡。
- 只有个别分区积压：数据倾斜，某些 key 的消息量特别大。

### 反例

| 如果理解错了 | 会造成的误判 |
|---|---|
| 以为积压就是 Kafka 太慢 | 一味扩容 broker，但瓶颈在消费端的数据库上，扩容没有效果。 |
| 以为加消费者一定能解决 | 分区数只有 3 个时，消费者加到 10 个，还是有 7 个闲置。 |
| 以为可以随意给 topic 加分区 | 加分区后，同一个 key 的消息可能被分到新的分区，同一个用户的先后顺序会被打乱。 |

### 动手验证

以下命令的结果均已在 Kafka 4.1.2 上验证（✅）。

**第 1 步：制造积压**

```bash
./kafka-producer-perf-test.sh --topic perf --num-records 20000 --record-size 100 \
  --throughput -1 --producer-props bootstrap.servers=localhost:9092 acks=all
```

这一步验证的是：输出 `20000 records sent`，表示已经往 `perf` 主题写入了 2 万条测试消息。

**第 2 步：查看积压**

```bash
./kafka-consumer-groups.sh --bootstrap-server localhost:9092 --describe --group billing
```

我运行时 `perf` 那一行的输出如下：

```
GROUP    TOPIC  PARTITION  CURRENT-OFFSET  LOG-END-OFFSET  LAG
billing  perf   0          0               20000           20000
```

这一步验证的是：`LAG` 是 20000，也就是 2 万条消息全部没读。

**第 3 步：把积压的消息消费掉**

```bash
./kafka-console-consumer.sh --bootstrap-server localhost:9092 --topic perf \
  --group billing --from-beginning
```

等它不再有新的输出后按 `Ctrl+C` 退出，然后重新执行第 2 步的命令。这次 `LAG` 变成了 0。

**第 4 步：查看健康状态**

```bash
# 查看没有足够副本的分区。没有输出说明一切正常
./kafka-topics.sh --bootstrap-server localhost:9092 --describe --under-replicated-partitions

# 查看集群管理节点的状态
./kafka-metadata-quorum.sh --bootstrap-server localhost:9092 describe --status

# 查看每个分区在磁盘上占用的空间
./kafka-log-dirs.sh --bootstrap-server localhost:9092 --describe
```

这一组命令验证的是：第一条命令正常时没有输出；第二条命令能看到 `LeaderId` 和 `HighWatermark`；第三条命令能看到每个分区的大小。

**第 5 步：测试单条消息的上限**

```bash
head -c 3000000 /dev/zero | tr '\0' 'a' | ./kafka-console-producer.sh \
  --bootstrap-server localhost:9092 --topic gw-log
```

我运行时的报错如下：

```
RecordTooLargeException: The message is 3000088 bytes when serialized which is larger than 1048576,
which is the value of the max.request.size configuration.
```

这一步验证的是：单条消息默认最大 1MB，超过会直接失败。实际工作中遇到大消息，常见的处理方法是只存文件的存储地址，不存文件内容本身。

### 线上排查顺序

1. **确认积压是真的**：用 `kafka-consumer-groups.sh --describe` 看每个分区的 `LAG`，是在增长还是下降。
2. **看消费端**：消费者数量是否正常，有没有反复重启，日志里有没有处理超时或再均衡的记录。
3. **看处理逻辑**：是否有慢 SQL、外部接口超时、某条消息反复报错。
4. **看服务端**：broker 的磁盘 IO、网络带宽、CPU 是否打满，有没有分区集中在同一台机器上。
5. **止血**：增加消费者（不超过分区数）；暂时停掉不重要的消费者组；对可以丢弃的数据，把消费位置直接跳到最新。

### 自测

1. 积压告警时，`LAG` 在增长和 `LAG` 在下降，分别说明什么？
2. 一个 topic 有 3 个分区，组里有 10 个消费者，实际在工作的有几个？

---

## 第 7 章 Kafka 运维要点

**日常要看的指标**

| 指标 | 含义 | 异常时的含义 |
|---|---|---|
| 副本不足的分区数 | 有分区的副本没有全部同步 | 某台 broker 可能已经宕机或网络不通 |
| 离线分区数 | 没有 Leader 的分区 | 严重故障，这些分区无法读写 |
| 消费积压 | 消费者组落后的消息数 | 消费端处理不过来 |
| 磁盘使用率 | broker 的磁盘占用 | 写满会导致 broker 崩溃 |

**容量估算**

磁盘占用约等于：每天的写入量 × 保留天数 × 副本数，再留出 20% 的余量。

**几个重要参数**

| 参数 | 默认值 | 说明 |
|---|---|---|
| `log.retention.hours` | 168（7 天） | 消息保留时间 |
| `log.segment.bytes` | 1GB | 每个日志段的大小 |
| `message.max.bytes` | 约 1MB | 单条消息的最大值 |
| `num.partitions` | 1 | 新建 topic 的默认分区数 |

**生产环境的基本配置**

- 至少 3 台 broker，重要 topic 使用 3 个副本。
- 生产者使用 `acks=all`，topic 设置 `min.insync.replicas=2`。
- 分区数提前规划好，避免上线后频繁调整。

---

## 第一部分自测参考答案

**第 1 章**

1. 先写到 Leader，Follower 再从 Leader 拉取数据。全部副本都写入后（`acks=all` 时），才向生产者确认。
2. 不需要。4.0 版本已经完全移除了对 ZooKeeper 的支持。

**第 2 章**

1. 给这个 topic 单独设置 `retention.ms`，3 天是 259200000 毫秒。
2. 占 1 份。消费只是读取，不会删除也不会复制数据。

**第 3 章**

1. 坏 1 台可以继续，因为还剩 2 个副本，满足「至少 2 个」的要求。坏 2 台后只剩 1 个副本，写入会被拒绝，直到有副本恢复。

   （这是按副本数 3、至少 2 个同步副本的配置推算的，我没有在多节点集群上实际验证。）
2. 会重复。开启生产者幂等后，broker 会自动去掉重复；业务侧也应该用消息 ID 做去重。

**第 4 章**

1. 它会被踢出消费者组，触发再均衡，整个组暂停消费。解决方向：缩短单次处理时间；分批处理，每批处理完就提交一次进度；适当调大 `max.poll.interval.ms`。
2. 重复。最近一次自动提交之后处理过的消息，重启后会被再处理一遍。

**第 6 章**

1. 增长说明消费速度低于写入速度，问题还在；下降说明消费速度已经超过写入速度，正在恢复。
2. 3 个。其余 7 个闲置。

---

# 第二部分：RabbitMQ

> 这一部分的命令和代码我都没有运行过（本机装不了 RabbitMQ），标注为 ⚠️。概念部分依据官方文档。

## 第 8 章 架构全貌

### 场景

平台每天要生成几十万个视频。20 台 GPU 机器等待接活，每个任务必须且只能由一台机器处理。这个需求和 Kafka 那种「多个团队各自读一遍全部数据」的场景正好相反，它更适合用 RabbitMQ。

### 概念

```
生产者 ──▶ 交换机 ──▶ 队列 ──▶ 消费者 A
（提交任务） Exchange   Queue ──▶ 消费者 B
                          Queue ──▶ 消费者 C     （多台 GPU 机器分摊任务）
```

**1. Exchange（交换机）：决定消息进哪个队列**

生产者不直接把消息发给队列，而是发给交换机。交换机按规则把消息分发到一个或多个队列。常见的类型：

| 类型 | 规则 | 典型用途 |
|---|---|---|
| direct | 路由键完全相等才投递 | 按任务类型分发 |
| fanout | 发给绑定的所有队列，不看路由键 | 广播通知 |
| topic | 路由键支持通配符匹配 | 按分类订阅，比如 `order.*` |
| 默认交换机 | 路由键就是队列名 | 最简单的点对点发送 |

**2. Queue（队列）：真正存消息的地方**

- 消息在队列里排队，一条消息只会投递给一个消费者。
- 同一个队列的多个消费者共同分担消息。

**3. Binding（绑定）：交换机和队列之间的规则**

绑定规定了「什么样的消息从这个交换机进入这个队列」。

**4. RabbitMQ 的内部特点**

- RabbitMQ 用 Erlang 语言编写。每个连接、每个队列在内部都是一个独立的轻量进程。
- 一个队列同一时刻只由一个进程处理，所以单个队列的处理能力有上限。需要更高吞吐时，要使用多个队列。

### 反例

| 如果理解错了 | 会造成的误判 |
|---|---|
| 以为交换机会保存消息 | 消息找不到匹配的队列时会被直接丢弃，而你以为它还在某处等着。 |
| 以为多个消费者各建一个队列就能「都收到一份」 | 各自的队列确实会各收到一份，但队列名相同就不行。另外任务分发场景下这样做会导致重复处理。 |
| 以为一个队列能无限提高处理速度 | 把全部流量压在一个队列上，吞吐到顶后只能优化代码，无法通过加机器解决。 |

### 自测

1. 生产者把消息发给了交换机，但没有任何队列绑定到这个交换机，消息会怎样？
2. 需求是「一条通知发给三个不同的系统」，应该用哪种交换机？

---

## 第 9 章 核心机制

### 场景

一台 GPU 机器接到视频生成任务，处理到一半时进程崩溃了。这条任务会不会就此丢失？要回答这个问题，需要理解 RabbitMQ 的确认机制。

### 概念

**1. 消费确认（ack）：处理完了才告诉 RabbitMQ**

- 消费者拿到消息后，RabbitMQ 不会立刻删除它，而是等消费者返回「确认」。
- 消费者崩溃导致连接断开时，没有确认的消息会重新入队，并被投递给其他消费者。
- 如果消费者开启的是「自动确认」，消息一发出去就算完成，此时消费者崩溃，消息就丢了。

**2. prefetch（预取数）：每个消费者最多同时拿几条**

- 默认没有上限，所有消息可能都先发给第一个连上来的消费者。
- 如果这个消费者处理得慢，其他消费者闲着，消息却堆在它那里。
- 任务处理比较耗时时，通常设为 1；处理很快时可以设为几十到几百。

**3. 持久化：RabbitMQ 重启后消息还在**

需要以下三项同时满足，缺一不可：

- 交换机是持久化的。
- 队列是持久化的。
- 消息被标记为持久化。

**4. 发送确认（Publisher Confirm）：生产者知道消息是否到达**

开启后，RabbitMQ 收到消息后会回复一个确认。生产者据此判断是否需要重发。

**5. 死信队列：处理不了的消息放到别处**

消息在以下情况会变成「死信」：过期、被消费者拒绝且不重新入队、队列已满并且配置为拒绝新消息。如果队列配置了「死信交换机」，这些消息会被转送到另一个队列，也就是死信队列，方便人工排查或重试。

**6. 队列类型**

| 类型 | 特点 | 适用场景 |
|---|---|---|
| Classic（经典队列） | 数据主要在一个节点上，功能全面 | 单机或对可靠性要求一般的场景 |
| Quorum（仲裁队列） | 数据在多个节点间复制，靠多数派保证可靠 | 需要高可用的生产环境，新版本的默认类型 |

**7. 内存和磁盘保护**

- RabbitMQ 使用的内存超过警戒线（默认是机器内存的 60%）时，会暂停接收生产者的消息。
- 磁盘剩余空间过少时，也会暂停接收。

### 反例

| 如果理解错了 | 会造成的误判 |
|---|---|
| 以为拿到消息就算消费成功，使用自动确认 | 消费者崩溃后消息丢失，而且没有任何报错。 |
| 以为多个消费者会自动均摊任务 | 没有设置 prefetch，消息全部发给了一个消费者，其他消费者闲置。 |
| 以为「生产者被阻塞」是网络故障 | 实际是内存超过水位，RabbitMQ 主动暂停了接收。 |

### 自测

1. 消费者拿到消息后崩溃，消息会丢吗？分「自动确认」和「手动确认」两种情况回答。
2. 想让 RabbitMQ 重启后消息不丢，需要做哪几件事？

---

## 第 10 章 实战（⚠️ 全部未运行）

以下示例使用 Python 的 pika 库。

```bash
pip install pika
```

**生产者：发送一条持久化消息，并等待确认**

```python
import pika

conn = pika.BlockingConnection(pika.ConnectionParameters("localhost"))
ch = conn.channel()

ch.queue_declare(queue="task.queue", durable=True)   # 创建持久化的队列
ch.confirm_delivery()                                # 开启发送确认

ok = ch.basic_publish(
    exchange="",                       # 使用默认交换机
    routing_key="task.queue",          # 默认交换机下，路由键就是队列名
    body="render-video-001",
    properties=pika.BasicProperties(delivery_mode=2),   # 消息持久化
    mandatory=True,
)
print("已确认" if ok else "未确认")
conn.close()
```

这段代码验证的是：打印「已确认」，同时管理界面的 Queues 页面里能看到 `task.queue` 有 1 条消息。

**消费者：处理完成后手动确认**

```python
import time
import pika

def handle(ch, method, properties, body):
    print("开始处理:", body.decode())
    time.sleep(2)                                   # 模拟耗时的任务
    ch.basic_ack(delivery_tag=method.delivery_tag)  # 处理完成才确认

conn = pika.BlockingConnection(pika.ConnectionParameters("localhost"))
ch = conn.channel()
ch.basic_qos(prefetch_count=1)                      # 每次只拿 1 条
ch.basic_consume(queue="task.queue", on_message_callback=handle)
print("等待任务，按 Ctrl+C 退出")
ch.start_consuming()
```

这段代码验证的是：启动后 2 秒左右打印「开始处理」，消息随后从队列中消失。

想验证 prefetch 的作用，可以把 `time.sleep(2)` 改成 `time.sleep(30)`，同时启动 5 个生产者各发 1 条消息，再启动两个消费者。结果是两个消费者各拿到 1 条，而不是第一个消费者拿走全部 5 条。

**运维命令**

```bash
# 查看每个队列的积压、未确认数量和消费者数量
docker exec rabbitmq rabbitmqctl list_queues name messages messages_ready messages_unacknowledged consumers

# 查看队列概况
docker exec rabbitmq rabbitmqctl list_queues name messages consumers

# 查看服务状态，包括内存和磁盘的限制
docker exec rabbitmq rabbitmqctl status
```

这几条命令验证的是：第一条命令能看到 `task.queue` 这一行，以及它当前的消息数量。

---

## 第 11 章 RabbitMQ 运维要点

**堆积排查**

`rabbitmqctl list_queues` 输出中有三个关键列：

| 列 | 含义 | 数值高说明什么 |
|---|---|---|
| `messages_ready` | 在队列里排队、还没发给任何消费者的消息数 | 消费者不够或全部掉线 |
| `messages_unacknowledged` | 已发给消费者、但还没确认的消息数 | 消费者处理太慢，或者卡住了 |
| `consumers` | 当前连接的消费者数量 | 为 0 说明消费者全部掉线 |

**处理顺序**

1. `consumers` 为 0：检查消费者进程是否存活，连接的地址、账号、队列名是否正确。
2. `messages_unacknowledged` 很高：消费者处理慢。检查是否有慢接口、死循环，prefetch 是否设置得过大。
3. `messages_ready` 很高而消费者正常：消费者数量不够，增加消费者或增加队列数量。

**内存告警**

- 现象：管理界面节点状态变红，生产者的写入被阻塞。
- 确认：执行 `rabbitmqctl status`，查看内存使用量和水位。
- 处理：先让积压的消息被消费掉；确认队列没有设置得过长；必要时增加机器内存。

**高可用**

- 生产环境部署 3 个以上节点组成集群，使用仲裁队列。
- 定期导出交换机、队列、绑定等配置，以便重建时使用。

---

## 第二部分自测参考答案

**第 8 章**

1. 消息被丢弃。（除非生产者使用了 `mandatory` 参数，此时 RabbitMQ 会把「没有路由到队列」的通知返回给生产者。）
2. fanout 交换机。三个系统各建一个队列并绑定到这个交换机，每个队列都会收到一份。

**第 9 章**

1. 手动确认：消息重新入队，被其他消费者处理，不会丢。自动确认：消息丢失。
2. 三件事：交换机持久化、队列持久化、消息标记为持久化。

---

# 第三部分：Kafka 与 RabbitMQ 的对比

## 两个设计目标的区别

- **Kafka** 设计目标是「高吞吐地流转数据，并且可以重复读取」。它保存的是一份可回放的日志。
- **RabbitMQ** 设计目标是「把每条消息可靠地交给一个处理者」。它保存的是等待处理的任务。

## 对比表

| 对比项 | Kafka | RabbitMQ |
|---|---|---|
| 数据模型 | 追加写的日志，按时间保留 | 队列，确认后删除 |
| 消费方式 | 消费者主动拉取 | RabbitMQ 推送给消费者 |
| 一条消息被处理几次 | 可以被多个消费者组各读一次 | 每个队列里只被处理一次 |
| 历史数据 | 保留期内可以重复读取 | 处理后就没有了 |
| 消息顺序 | 分区内有序 | 单队列单消费者时有序 |
| 路由能力 | 只能按 key 决定分区 | 丰富，支持多种交换机和通配符 |
| 延迟级别 | 毫秒级 | 亚毫秒到毫秒级 |
| 单队列或分区的吞吐 | 高 | 单个队列有上限，靠多队列扩展 |
| 延迟消息 | 不支持，需要自己实现 | 支持，通过消息过期时间配合死信交换机 |
| 管理界面 | 需要另外安装（如 Kafka UI） | 自带管理界面 |
| 消息不丢的保证 | 多副本，配合生产者配置 | 持久化、发送确认、消费确认、仲裁队列 |

## 怎么选

**适合用 RabbitMQ 的场景：需要「每个任务只处理一次」**

- 任务分发：GPU 任务派发、视频转码、邮件发送。
- 命令下发：需要把指令送到某一台具体的机器。
- 复杂路由：按类型、优先级把消息分到不同队列。
- 工作流：需要「处理成功」「处理失败重试」「超时转人工」这类流程的场景。

一句话：消息是**要做的任务**，用 RabbitMQ。

**适合用 Kafka 的场景：需要「一份数据被反复使用」**

- 日志和埋点：网关日志、审计日志，多个团队都要用。
- 数据管道：把数据流式传给 Flink、ClickHouse、Doris 做实时统计。
- 大流量场景：每天上亿条消息。
- 事件回放：程序有 bug，修复后需要从头重新处理一遍数据。

一句话：消息是**要留存的数据**，用 Kafka。

**AI 方向的典型用法**

| 场景 | 选择 | 原因 |
|---|---|---|
| 大模型网关的请求日志、用量统计 | Kafka | 数据量大，计费、审计、统计都要用同一份数据 |
| 视频生成、图片生成的任务排队 | RabbitMQ | 每个任务只能由一台 GPU 机器处理 |
| 训练数据的采集和流转 | Kafka | 吞吐量大，需要回放 |
| 异步的 Python 任务（Celery） | RabbitMQ | Python 生态的默认选择 |
| 服务之间的业务事件、订单状态变更 | Kafka 或 RocketMQ | 需要多个下游系统各自消费 |

## 面试常见问题

**1. Kafka 和 RabbitMQ 最大的区别是什么？**

答：Kafka 是日志，消息消费后不会删除，可以被多个消费者组重复读取，适合高吞吐的数据流；RabbitMQ 是队列，消息被确认后就删除，适合把任务分发给处理者。

**2. 怎么保证 Kafka 消息不丢？**

答：分三段。生产端设置 `acks=all` 并开启重试；服务端设置 3 个副本和 `min.insync.replicas=2`；消费端先处理完再手动提交进度。

**3. RabbitMQ 的消息处理失败了怎么办？**

答：消费者拒绝这条消息并且不要求重新入队，消息会进入死信队列，之后由人工或定时任务重新处理。如果直接重新入队，失败的消息会被反复投递。

**4. 为什么很多公司两个都用？**

答：它们解决的问题不同。日志、埋点、数据管道用 Kafka，任务分发和业务指令用 RabbitMQ。一个系统里同时存在两种需求很常见。
