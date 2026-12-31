package worker

import (
	"bufio"
	"context"
	"dpsystem/configs"
	"dpsystem/domain"
	"dpsystem/internal/constants"
	"dpsystem/internal/queue"
	"dpsystem/internal/storage"
	media_provider_v1 "dpsystem/pkg/gen/media_provider/v1"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	amqp "github.com/rabbitmq/amqp091-go"
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
)

const (
	maxAttempts     = 5
	processedKeyTTL = 3 * time.Hour
	progressChannel = "completed_tasks"
)

type Processor struct {
	client  media_provider_v1.MediaProviderServiceClient
	storage *storage.MinioStorage
	redis   *redis.Client
	cfg     *configs.StorageConfig
	logger  *zap.SugaredLogger
}

func NewProcessor(
	client media_provider_v1.MediaProviderServiceClient,
	storage *storage.MinioStorage,
	redis *redis.Client,
	cfg *configs.StorageConfig,
	logger *zap.SugaredLogger,
) *Processor {
	return &Processor{
		client:  client,
		storage: storage,
		redis:   redis,
		cfg:     cfg,
		logger:  logger,
	}
}

func (p *Processor) Handle(ctx context.Context, msg amqp.Delivery) {
	var task domain.TaskMessage
	if err := json.Unmarshal(msg.Body, &task); err != nil {
		p.logger.Errorw("Failed to decode message", "error", err)
		p.ack(msg)
		return
	}

	if err := p.safeProcess(ctx, task); err != nil {
		p.handleFailure(ctx, msg, task, err)
		return
	}
	p.ack(msg)
}

func (p *Processor) safeProcess(ctx context.Context, task domain.TaskMessage) (err error) {
	defer func() {
		if r := recover(); r != nil {
			p.logger.Errorw("Recovered from panic", "panic", r, "stack", string(debug.Stack()))
			err = fmt.Errorf("panic: %v", r)
		}
	}()
	return p.process(ctx, task)
}

func (p *Processor) handleFailure(ctx context.Context, msg amqp.Delivery, task domain.TaskMessage, cause error) {
	attempt := queue.RejectedCount(msg.Headers) + 1
	p.logger.Errorw("Failed to process task", "taskID", task.TaskID, "attempt", attempt, "error", cause)

	if attempt < maxAttempts {
		if err := msg.Nack(false, false); err != nil {
			p.logger.Errorw("Failed to send task to retry", "taskID", task.TaskID, "error", err)
		}
		return
	}

	if err := p.changeStatus(ctx, task.TaskID, constants.StatusFailed); err != nil {
		p.logger.Errorw("Failed to mark task as failed", "taskID", task.TaskID, "error", err)
	}
	p.publish(ctx, task.TaskID, "Произошла ошибка обработки видео. Попробуйте загрузить файл ещё раз")
	p.ack(msg)
}

func (p *Processor) process(ctx context.Context, task domain.TaskMessage) error {
	processed, err := p.redis.Exists(ctx, task.MessageID).Result()
	if err != nil {
		return fmt.Errorf("check processed message: %w", err)
	}
	if processed == 1 {
		return nil
	}

	inputPath, err := p.storage.GetFile(ctx, p.cfg.UploadsBucket, task.StoragePath)
	if err != nil {
		return fmt.Errorf("get source file: %w", err)
	}
	defer os.Remove(inputPath)

	outputPath := fmt.Sprintf("/tmp/processed_%s.mp4", uuid.New().String())
	defer os.Remove(outputPath)

	if err := p.convert(ctx, task, inputPath, outputPath); err != nil {
		return err
	}

	resultPath, err := p.uploadResult(ctx, outputPath)
	if err != nil {
		return err
	}

	_, err = p.client.ChangeTaskResultPath(ctx, &media_provider_v1.ChangeResultPathRequest{
		TaskId: uint64(task.TaskID),
		Path:   resultPath,
	})
	if err != nil {
		return fmt.Errorf("change task result path: %w", err)
	}

	url, err := p.storage.GeneratePresignedURL(ctx, p.cfg.ResultsBucket, resultPath)
	if err != nil {
		return fmt.Errorf("generate presigned url: %w", err)
	}

	if err := p.changeStatus(ctx, task.TaskID, constants.StatusSuccess); err != nil {
		return fmt.Errorf("change task status: %w", err)
	}

	if err := p.redis.Set(ctx, task.MessageID, "true", processedKeyTTL).Err(); err != nil {
		p.logger.Errorw("Failed to save processed message", "taskID", task.TaskID, "error", err)
	}

	p.publish(ctx, task.TaskID, fmt.Sprintf("Ваше видео готово, результат доступен в течение 12 часов по этой ссылке: %s", url))
	p.logger.Infow("Task done successfully", "taskID", task.TaskID)
	return nil
}

func (p *Processor) convert(ctx context.Context, task domain.TaskMessage, inputPath, outputPath string) error {
	args := []string{"-i", inputPath}
	switch task.Action {
	case constants.ActionCompress:
		args = append(args, "-vcodec", "libx264", "-crf", "28")
	case constants.ActionToMP4:
		args = append(args, "-f", "mp4")
	default:
		return fmt.Errorf("unsupported action: %s", task.Action)
	}
	args = append(args, "-progress", "pipe:1", "-nostats", outputPath)

	durationMs, err := videoDuration(ctx, inputPath)
	if err != nil {
		return fmt.Errorf("get video duration: %w", err)
	}

	cmd := exec.CommandContext(ctx, "ffmpeg", args...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("open ffmpeg output: %w", err)
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start ffmpeg: %w", err)
	}

	p.trackProgress(ctx, task.TaskID, bufio.NewScanner(stdout), durationMs)

	if err := cmd.Wait(); err != nil {
		return fmt.Errorf("run ffmpeg: %w", err)
	}
	return nil
}

func (p *Processor) trackProgress(ctx context.Context, taskID uint, scanner *bufio.Scanner, durationMs int64) {
	var currentMs int64
	var lastProgress float64 = -1
	var lastUpdate time.Time

	for scanner.Scan() {
		key, value, _ := strings.Cut(scanner.Text(), "=")
		switch key {
		case "out_time_ms":
			microseconds, _ := strconv.ParseInt(value, 10, 64)
			currentMs = microseconds / 1000
		case "progress":
			progress := min(float64(currentMs)/float64(max(durationMs, 1))*100, 100)
			if progress-lastProgress < 1 && time.Since(lastUpdate) < time.Second {
				continue
			}
			lastProgress = progress
			lastUpdate = time.Now()
			p.publish(ctx, taskID, fmt.Sprintf("Процесс обработки: %.1f%%", progress))
		}
	}
}

func (p *Processor) uploadResult(ctx context.Context, path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("open result file: %w", err)
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil {
		return "", fmt.Errorf("stat result file: %w", err)
	}

	resultPath, err := p.storage.Upload(ctx, filepath.Base(path), file, info.Size(), true)
	if err != nil {
		return "", fmt.Errorf("upload result file: %w", err)
	}
	return resultPath, nil
}

func (p *Processor) changeStatus(ctx context.Context, taskID uint, status constants.TaskStatus) error {
	_, err := p.client.ChangeTaskStatus(ctx, &media_provider_v1.ChangeStatusRequest{
		TaskId: uint64(taskID),
		Status: string(status),
	})
	return err
}

func (p *Processor) publish(ctx context.Context, taskID uint, text string) {
	payload, err := json.Marshal(domain.RedisMessage{
		Message: text,
		TaskID:  uint64(taskID),
	})
	if err != nil {
		p.logger.Errorw("Failed to marshal redis message", "taskID", taskID, "error", err)
		return
	}
	if err := p.redis.Publish(ctx, progressChannel, payload).Err(); err != nil {
		p.logger.Errorw("Failed to publish redis message", "taskID", taskID, "error", err)
	}
}

func (p *Processor) ack(msg amqp.Delivery) {
	if err := msg.Ack(false); err != nil {
		p.logger.Errorw("Failed to ack message", "error", err)
	}
}

func videoDuration(ctx context.Context, path string) (int64, error) {
	out, err := exec.CommandContext(ctx, "ffprobe", "-v", "error", "-show_entries", "format=duration", "-of", "default=noprint_wrappers=1:nokey=1", path).Output()
	if err != nil {
		return 0, err
	}
	seconds, err := strconv.ParseFloat(strings.TrimSpace(string(out)), 64)
	if err != nil {
		return 0, err
	}
	return int64(seconds * 1000), nil
}
