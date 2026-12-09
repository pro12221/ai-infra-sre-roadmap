// informer-demo 用 client-go 的 Informer 监视 Node，演示“本地缓存 + 事件回调”这种读法。
//
// 在 GPU 节点上运行：KUBECONFIG=/root/.kube/config ./informer-demo
// 程序运行 20 秒后退出，退出前汇报这段时间收到了多少次 Node 更新事件。
package main

import (
	"fmt"
	"os"
	"reflect"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/client-go/informers"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/cache"
	"k8s.io/client-go/tools/clientcmd"
)

func main() {
	// 1. 读 kubeconfig，建立到 API server 的连接。
	config, err := clientcmd.BuildConfigFromFlags("", os.Getenv("KUBECONFIG"))
	if err != nil {
		panic(err)
	}
	clientset, err := kubernetes.NewForConfig(config)
	if err != nil {
		panic(err)
	}

	// 2. 建一个 Informer：启动时 List 一次全量节点，之后靠 Watch 接收变化。
	// 30 秒是“重新同步”的间隔：即使没有任何变化，也每 30 秒把缓存里的对象当新事件再推一遍。
	factory := informers.NewSharedInformerFactory(clientset, 30*time.Second)
	informer := factory.Core().V1().Nodes().Informer()

	updates, meaningful := 0, 0
	informer.AddEventHandler(cache.ResourceEventHandlerDetailedFuncs{
		// 首次 List 得到的每个节点都会触发一次 Add，isInInitialList 为 true。
		AddFunc: func(obj interface{}, isInInitialList bool) {
			node := obj.(*corev1.Node)
			fmt.Printf("ADD    %-18s Ready=%-5v (initial list: %v)\n", node.Name, isReady(node), isInInitialList)
		},
		UpdateFunc: func(oldObj, newObj interface{}) {
			updates++
			oldNode, newNode := oldObj.(*corev1.Node), newObj.(*corev1.Node)
			// kubelet 每隔几秒就刷新一次节点对象里的时间戳等信息，这类更新对调度没有影响。
			if reflect.DeepEqual(oldNode.Labels, newNode.Labels) && isReady(oldNode) == isReady(newNode) {
				return
			}
			meaningful++
			fmt.Printf("UPDATE %-18s labels: %v -> %v\n", newNode.Name, oldNode.Labels["demo"], newNode.Labels["demo"])
		},
		DeleteFunc: func(obj interface{}) {
			fmt.Printf("DELETE %s\n", obj.(*corev1.Node).Name)
		},
	})

	stop := make(chan struct{})
	factory.Start(stop)

	// 3. 等本地缓存和 API server 对齐。对齐之前读缓存会读不到东西。
	if !cache.WaitForCacheSync(stop, informer.HasSynced) {
		panic("informer cache did not sync")
	}
	fmt.Println("cache synced")

	// 4. 之后读节点走本地缓存，不再请求 API server。
	// List 的参数是标签选择器，必须传 labels.Everything()，传 nil 会直接空指针崩溃。
	nodes, err := factory.Core().V1().Nodes().Lister().List(labels.Everything())
	if err != nil {
		panic(err)
	}
	fmt.Printf("nodes in the cache: %d\n", len(nodes))
	for _, node := range nodes {
		fmt.Printf("  %-18s Ready=%v\n", node.Name, isReady(node))
	}

	// 5. 观察 20 秒。在这 20 秒里用 kubectl label 改一个节点的标签，会看到 UPDATE 行。
	time.Sleep(20 * time.Second)
	close(stop)
	fmt.Printf("20 seconds: %d node update events, %d of them changed labels or Ready\n", updates, meaningful)
}

// isReady 报告节点的 Ready 条件是否为 True。
func isReady(node *corev1.Node) bool {
	for _, condition := range node.Status.Conditions {
		if condition.Type == corev1.NodeReady {
			return condition.Status == corev1.ConditionTrue
		}
	}
	return false
}
