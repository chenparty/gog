package main

import (
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/chenparty/gog/client/mqttcli"
)

// 自定义一个结构体，用于测试 JSON 序列化发布
type SensorData struct {
	Temperature float64 `json:"temp"`
	Humidity    float64 `json:"hum"`
	DeviceID    string  `json:"device_id"`
}

func mqttCliDemo() {
	// 使用当前时间戳生成唯一的 Topic 前缀，防止在公共服务器上和别人冲突
	topicPrefix := fmt.Sprintf("golang/mqttcli/test/%d/", time.Now().UnixMilli())
	topicNormal := topicPrefix + "normal"
	topicPanic := topicPrefix + "panic"

	brokerAddr := "tcp://broker.emqx.io:1883"

	// ========================================================
	// 1. 建立连接
	// ========================================================
	fmt.Printf("正在连接至 %s ...\n", brokerAddr)
	err := mqttcli.Connect(
		brokerAddr,
		mqttcli.WithClientID("test-client-v1", false),
		mqttcli.AuthWithUser("admin", "public"), // EMQX 公共测试服务器的凭证
	)
	if err != nil {
		panic(fmt.Sprintf("连接失败: %v", err))
	}
	defer mqttcli.Close() // 确保程序退出时一定会关闭连接

	fmt.Println("连接成功！")

	// ========================================================
	// 2. 订阅主题
	// ========================================================

	// 2.1 正常订阅
	err = mqttcli.Subscribe(topicNormal, 1, func(ID uint16, topic string, payload []byte) {
		fmt.Printf("[正常订阅] 收到消息 Topic:%s, Payload:%s\n", topic, string(payload))
	})
	if err != nil {
		fmt.Printf("订阅 %s 失败: %v\n", topicNormal, err)
	}

	// 2.2 测试 Panic 恢复的订阅
	err = mqttcli.Subscribe(topicPanic, 1, func(ID uint16, topic string, payload []byte) {
		fmt.Printf("[Panic订阅] 收到消息，准备触发 panic...\n")
		var m map[string]string
		m["force_panic"] = "now" // 向 nil map 写入，必定 panic
	})
	if err != nil {
		fmt.Printf("订阅 %s 失败: %v\n", topicPanic, err)
	}

	// 稍微等一下，确保订阅报文发到服务器
	time.Sleep(500 * time.Millisecond)

	// ========================================================
	// 3. 发布消息 (测试不同的 payload 类型)
	// ========================================================
	fmt.Println("\n--- 开始发布消息 ---")

	// 3.1 发布字符串
	err = mqttcli.Publish(topicNormal, 1, "Hello, MQTT String!")
	if err != nil {
		fmt.Printf("发布字符串失败: %v\n", err)
	}

	// 3.2 发布字节数组
	err = mqttcli.Publish(topicNormal, 1, []byte{0x01, 0x02, 0x03})
	if err != nil {
		fmt.Printf("发布字节失败: %v\n", err)
	}

	// 3.3 发布结构体 (会自动转 JSON)
	sensor := SensorData{Temperature: 26.5, Humidity: 45.2, DeviceID: "device-001"}
	err = mqttcli.Publish(topicNormal, 1, sensor)
	if err != nil {
		fmt.Printf("发布结构体失败: %v\n", err)
	}

	// 3.4 触发 panic 的消息
	err = mqttcli.Publish(topicPanic, 1, "trigger panic")
	if err != nil {
		fmt.Printf("发布 panic 消息失败: %v\n", err)
	}

	// ========================================================
	// 4. 状态查询测试
	// ========================================================
	fmt.Printf("\n当前连接状态: %s\n", mqttcli.GetConnectionStatus())
	fmt.Printf("IsConnected: %v\n", mqttcli.IsConnected())

	// ========================================================
	// 5. 取消订阅测试
	// ========================================================
	time.Sleep(1 * time.Second)
	fmt.Printf("\n正在取消订阅: %s\n", topicNormal)
	err = mqttcli.Unsubscribe(topicNormal)
	if err != nil {
		fmt.Printf("取消订阅失败: %v\n", err)
	} else {
		fmt.Println("取消订阅成功")

		// 再次发布，验证是否还能收到（应该收不到了）
		mqttcli.Publish(topicNormal, 1, "这条消息发出去后，本地应该收不到了")
	}

	// ========================================================
	// 6. 阻塞等待，测试优雅退出
	// ========================================================
	fmt.Println("\n测试完成。按 Ctrl+C 退出并触发优雅关闭...")

	// 监听系统信号，捕获 Ctrl+C
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
	<-sigChan

	fmt.Println("\n收到退出信号，执行 Close()...")
	// defer mqttcli.Close() 会在这里被执行
	time.Sleep(200 * time.Millisecond) // 给点时间让日志打完
	fmt.Println("程序结束。")
}
