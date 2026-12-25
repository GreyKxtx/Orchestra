package cli

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/orchestra/orchestra/internal/config"
	"github.com/spf13/cobra"
)

var modelCmd = &cobra.Command{
	Use:   "model",
	Short: "Управление моделью — выбор, контекст, статус",
}

var modelSelectCmd = &cobra.Command{
	Use:   "select",
	Short: "Интерактивный выбор модели и контекста из LM Studio",
	RunE:  runModelSelect,
}

var modelStatusCmd = &cobra.Command{
	Use:   "status",
	Short: "Показать текущую модель и параметры",
	RunE:  runModelStatus,
}

var modelLoadFlag bool

func init() {
	modelSelectCmd.Flags().BoolVar(&modelLoadFlag, "load", true, "запустить lms load после выбора")
	modelCmd.AddCommand(modelSelectCmd)
	modelCmd.AddCommand(modelStatusCmd)
	rootCmd.AddCommand(modelCmd)
}

func runModelStatus(cmd *cobra.Command, args []string) error {
	cfg, err := loadProjectConfig()
	if err != nil {
		return err
	}

	fmt.Printf("Модель:   %s\n", cfg.LLM.Model)
	fmt.Printf("API base: %s\n", cfg.LLM.APIBase)

	numCtx := extraBodyNumCtx(cfg)
	if numCtx > 0 {
		fmt.Printf("num_ctx:  %d токенов\n", numCtx)
	} else {
		fmt.Printf("num_ctx:  не задан (LM Studio использует дефолт)\n")
	}
	return nil
}

func runModelSelect(cmd *cobra.Command, args []string) error {
	cfg, err := loadProjectConfig()
	if err != nil {
		return err
	}

	fmt.Printf("Получаю список моделей из %s...\n", cfg.LLM.APIBase)
	models, err := fetchModels(cfg.LLM.APIBase, cfg.LLM.APIKey)
	if err != nil {
		return fmt.Errorf("не удалось получить список моделей: %w (проверь что LM Studio запущен и API включён)", err)
	}
	if len(models) == 0 {
		return fmt.Errorf("LM Studio не вернул ни одной модели — загрузи модель в LM Studio")
	}

	currentCtx := extraBodyNumCtx(cfg)
	if currentCtx == 0 {
		currentCtx = 4096
	}

	result, err := runModelPicker(models, cfg.LLM.Model, currentCtx)
	if err != nil {
		return err
	}
	if result.Cancelled {
		fmt.Println("Отменено.")
		return nil
	}

	// Update .orchestra.yml
	if err := updateModelInConfig(cfg.ProjectRoot, result.Model, result.NumCtx); err != nil {
		return fmt.Errorf("не удалось обновить .orchestra.yml: %w", err)
	}
	fmt.Printf("\n✅ Сохранено: model=%s  num_ctx=%d\n", result.Model, result.NumCtx)

	// Optionally call lms load
	if modelLoadFlag {
		if err := lmsLoad(result.Model, result.NumCtx); err != nil {
			fmt.Fprintf(os.Stderr, "⚠️  lms load не сработал (%v) — перезагрузи модель в LM Studio вручную.\n", err)
		} else {
			fmt.Printf("✅ lms load выполнен — модель загружена с num_ctx=%d\n", result.NumCtx)
		}
	}
	return nil
}

// loadProjectConfig reads .orchestra.yml from cwd (same logic as other commands).
func loadProjectConfig() (*config.ProjectConfig, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	cfgPath := filepath.Join(cwd, ".orchestra.yml")
	return config.Load(cfgPath)
}

// extraBodyNumCtx reads num_ctx from cfg.LLM.ExtraBody (map[string]any).
func extraBodyNumCtx(cfg *config.ProjectConfig) int {
	if cfg.LLM.ExtraBody == nil {
		return 0
	}
	v, ok := cfg.LLM.ExtraBody["num_ctx"]
	if !ok {
		return 0
	}
	switch n := v.(type) {
	case int:
		return n
	case float64:
		return int(n)
	case int64:
		return int(n)
	}
	return 0
}

// updateModelInConfig sets the model and num_ctx in .orchestra.yml and leaves
// the rest of the file as it is written.
func updateModelInConfig(projectRoot, model string, numCtx int) error {
	return config.SetInFile(filepath.Join(projectRoot, ".orchestra.yml"), map[string]any{
		"llm.model":              model,
		"llm.extra_body.num_ctx": numCtx,
	})
}

// lmsLoad runs "lms load <model> --context-length <numCtx>".
func lmsLoad(model string, numCtx int) error {
	// lms is the LM Studio CLI tool.
	lmsPath, err := exec.LookPath("lms")
	if err != nil {
		return fmt.Errorf("lms не найден в PATH")
	}
	ctxStr := fmt.Sprintf("%d", numCtx)
	// Strip path prefix if model ID contains slashes (LM Studio uses just the model name).
	modelName := model
	if idx := strings.LastIndex(model, "/"); idx >= 0 {
		modelName = model[idx+1:]
	}
	c := exec.Command(lmsPath, "load", modelName, "--context-length", ctxStr)
	c.Stdout = os.Stdout
	c.Stderr = os.Stderr
	return c.Run()
}
