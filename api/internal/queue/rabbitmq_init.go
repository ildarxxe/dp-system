package queue

import (
	"dpsystem/configs"
	amqp "github.com/rabbitmq/amqp091-go"
	"go.uber.org/zap"
	"strconv"
	"time"
)

const (
	TasksQueue = "media_tasks"

	retryQueue    = "retry_tasks"
	mainExchange  = "main_exchange"
	retryExchange = "retry_exchange"
	taskKey       = "task_key"
	retryKey      = "retry_key"
	retryDelayMs  = 5000
)

func RabbitMQInit(cfg *configs.RabbitConfig, logger *zap.SugaredLogger) *amqp.Connection {
	var conn *amqp.Connection
	var err error

	maxRetries, _ := strconv.ParseInt(cfg.MaxRetries, 10, 64)
	retryInterval, _ := strconv.ParseInt(cfg.RetryInterval, 10, 64)

	for i := 0; i < int(maxRetries); i++ {
		logger.Info("Attempting to connect to RabbitMQ. Attempt ", i+1)
		conn, err = amqp.Dial(cfg.AmqpUrl)
		if err == nil {
			InitQueues(conn, logger)
			return conn
		}
		logger.Errorw("Failed to connect to RabbitMQ", "error", err)
		time.Sleep(time.Duration(retryInterval) * time.Second)
	}

	return nil
}

func InitQueues(conn *amqp.Connection, logger *zap.SugaredLogger) {
	ch, err := conn.Channel()
	if err != nil {
		logger.Errorw("Failed to open a channel", "error", err)
		return
	}
	defer ch.Close()

	if err := declareTopology(ch); err != nil {
		logger.Errorw("Failed to declare queues", "error", err)
	}
}

func declareTopology(ch *amqp.Channel) error {
	for _, exchange := range []string{mainExchange, retryExchange} {
		if err := ch.ExchangeDeclare(exchange, "direct", true, false, false, false, nil); err != nil {
			return err
		}
	}

	_, err := ch.QueueDeclare(TasksQueue, true, false, false, false, amqp.Table{
		"x-dead-letter-exchange":    retryExchange,
		"x-dead-letter-routing-key": retryKey,
	})
	if err != nil {
		return err
	}
	if err := ch.QueueBind(TasksQueue, taskKey, mainExchange, false, nil); err != nil {
		return err
	}

	_, err = ch.QueueDeclare(retryQueue, true, false, false, false, amqp.Table{
		"x-dead-letter-exchange":    mainExchange,
		"x-dead-letter-routing-key": taskKey,
		"x-message-ttl":             int32(retryDelayMs),
	})
	if err != nil {
		return err
	}
	return ch.QueueBind(retryQueue, retryKey, retryExchange, false, nil)
}

func RejectedCount(headers amqp.Table) int64 {
	deaths, ok := headers["x-death"].([]interface{})
	if !ok {
		return 0
	}
	for _, item := range deaths {
		death, ok := item.(amqp.Table)
		if !ok || death["queue"] != TasksQueue || death["reason"] != "rejected" {
			continue
		}
		if count, ok := death["count"].(int64); ok {
			return count
		}
	}
	return 0
}
