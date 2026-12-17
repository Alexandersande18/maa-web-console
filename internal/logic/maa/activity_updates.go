package maa

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"time"

	log "github.com/sirupsen/logrus"
)

const (
	activityTasksPath     = "resource/tasks.json"
	maxActivityTasksSize  = 4 << 20
	activityUpdateTimeout = 8 * time.Second
)

var activityTasksAPI = "https://api.maa.plus/MaaAssistantArknights/api/"

func refreshActivityTasks(ctx context.Context, root, client string) error {
	ctx, cancel := context.WithTimeout(ctx, activityUpdateTimeout)
	defer cancel()
	cache := filepath.Join(root, "cache")
	paths := []string{activityTasksPath}
	if usesGlobalResources(client) {
		paths = append(paths, "resource/global/"+client+"/"+activityTasksPath)
	}
	for _, path := range paths {
		if err := downloadActivityTasks(ctx, cache, path); err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
	}
	return nil
}

func downloadActivityTasks(ctx context.Context, cache, path string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, activityTasksAPI+path, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %s", resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxActivityTasksSize+1))
	if err != nil {
		return err
	}
	if len(data) > maxActivityTasksSize {
		return fmt.Errorf("活动导航文件超过 %d 字节", maxActivityTasksSize)
	}
	var tasks map[string]map[string]json.RawMessage
	if err := json.Unmarshal(data, &tasks); err != nil {
		return fmt.Errorf("活动导航 JSON 无效: %w", err)
	}
	if tasks == nil {
		return fmt.Errorf("活动导航 JSON 必须是对象")
	}
	for name, task := range tasks {
		if task == nil {
			return fmt.Errorf("活动导航任务 %q 必须是对象", name)
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	changed, err := replaceTasksCache(filepath.Join(cache, filepath.FromSlash(path)), data)
	if err != nil {
		return err
	}
	if changed {
		log.WithField("path", path).Info("已下载 MAA 活动关卡热更新")
	}
	return nil
}
