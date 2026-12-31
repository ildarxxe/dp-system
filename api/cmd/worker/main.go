package main

import (
	"context"
	"dpsystem/configs"
	"dpsystem/internal/queue"
	"dpsystem/internal/storage"
	"dpsystem/internal/worker"
	media_provider_v1 "dpsystem/pkg/gen/media_provider/v1"
	"dpsystem/pkg/logger"
	"dpsystem/pkg/redis"
	"os/signal"
	"sync"
	"syscall"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

const (
	workerCount = 5
	consumerTag = "media_worker"
	retryPolicy = `{
		"methodConfig": [{
			"name": [{"service": "media_provider_v1.MediaProviderService"}],
			"waitForReady": true,
			"retryPolicy": {
				"MaxAttempts": 5,
				"InitialBackoff": "0.1s",
				"MaxBackoff": "1s",
				"BackoffMultiplier": 2.0,
				"RetryableStatusCodes": ["UNAVAILABLE"]
			}
		}]
	}`
)

func main() {
	appLogger := logger.InitLogger()
	cfg := configs.LoadConfig()
	redisClient := redis.RedisInit(cfg.Redis, appLogger)
	storageClient := storage.NewMinioStorage(appLogger, cfg.Storage)

	grpcConn, err := grpc.NewClient("api:50051", grpc.WithDefaultServiceConfig(retryPolicy), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		appLogger.Fatalw("Failed to connect to grpc", "error", err)
	}
	defer grpcConn.Close()

	conn := queue.RabbitMQInit(cfg.Rabbit, appLogger)
	if conn == nil {
		appLogger.Fatal("Failed to connect to RabbitMQ")
	}
	defer conn.Close()

	ch, err := conn.Channel()
	if err != nil {
		appLogger.Fatalw("Failed to open a channel", "error", err)
	}
	defer ch.Close()

	if err := ch.Qos(workerCount, 0, false); err != nil {
		appLogger.Fatalw("Failed to set prefetch count", "error", err)
	}

	msgs, err := ch.Consume(queue.TasksQueue, consumerTag, false, false, false, false, nil)
	if err != nil {
		appLogger.Fatalw("Failed to register a consumer", "error", err)
	}

	stopCtx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	processor := worker.NewProcessor(
		media_provider_v1.NewMediaProviderServiceClient(grpcConn),
		storageClient,
		redisClient,
		cfg.Storage,
		appLogger,
	)

	var wg sync.WaitGroup
	for range workerCount {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for msg := range msgs {
				if stopCtx.Err() != nil {
					if err := msg.Nack(false, true); err != nil {
						appLogger.Errorw("Failed to requeue message", "error", err)
					}
					continue
				}
				processor.Handle(context.Background(), msg)
			}
		}()
	}

	<-stopCtx.Done()
	appLogger.Info("Shutting down worker...")

	if err := ch.Cancel(consumerTag, false); err != nil {
		appLogger.Errorw("Failed to cancel consumer", "error", err)
	}

	appLogger.Info("Waiting for current tasks to finish...")
	wg.Wait()
	appLogger.Info("Worker exiting")
}
